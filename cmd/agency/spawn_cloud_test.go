package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/lemonsaurus/agency/internal/tmuxtest"
)

// cloudBox is a real headless daemon with an agent, cap, that writes its first
// argument to $HOME/prompt.txt.
type cloudBox struct {
	t    *testing.T
	home string
	sock string
}

func startCloudBox(t *testing.T) *cloudBox {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not installed")
	}
	home := t.TempDir()
	session := fmt.Sprintf("spawn-test-%d", os.Getpid())
	os.MkdirAll(filepath.Join(home, ".config", "agency"), 0o700)
	capture := filepath.Join(home, "cap.sh")
	os.WriteFile(capture, []byte("#!/bin/sh\nprintf %s \"$1\" > \"$HOME/prompt.tmp\" && mv \"$HOME/prompt.tmp\" \"$HOME/prompt.txt\"\nexec sleep 600\n"), 0o755)
	os.WriteFile(filepath.Join(home, ".config", "agency", "config.toml"), []byte("[session]\nname = \""+session+"\"\n\n[agents.cap]\ncommand = \""+capture+"\"\n"), 0o600)
	t.Cleanup(func() {
		tmuxtest.Kill("agency-" + session)
		for _, suffix := range []string{".sock", ".lock", ".log"} {
			os.Remove(fmt.Sprintf("/tmp/agency-%s%s", session, suffix))
		}
	})
	b := &cloudBox{t: t, home: home, sock: "agency-" + session}
	daemon := b.agency("serve")
	if err := daemon.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		daemon.Process.Signal(syscall.SIGTERM)
		daemon.Wait()
	})
	for deadline := time.Now().Add(15 * time.Second); !strings.Contains(b.log(), "Serving session"); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("daemon never served: %s", b.log())
		}
	}
	time.Sleep(time.Second) // the daemon's startup still reshuffles windows after it logs this
	// The controller a human spawns first, so child roles have a parent.
	if out, err := b.spawn("--window", "control", "--cmd", "sleep", "600"); err != nil {
		t.Fatalf("controller spawn: %v: %s\n%s", err, out, b.log())
	}
	return b
}

func (b *cloudBox) agency(args ...string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], args...)
	// The caller's login environment, minus anything that ties it to a pane.
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "TMUX") && !strings.HasPrefix(kv, "AGENCY_") && !strings.HasPrefix(kv, "HOME=") && !strings.HasPrefix(kv, "SHELL=") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, "AGENCY_TEST_MAIN=1", "HOME="+b.home, "SHELL=/bin/sh")
	cmd.Dir = b.home
	return cmd
}

func (b *cloudBox) log() string {
	data, _ := os.ReadFile("/tmp/" + b.sock + ".log")
	return string(data)
}

func (b *cloudBox) tmux(args ...string) string {
	out, _ := exec.Command("tmux", append([]string{"-L", b.sock}, args...)...).CombinedOutput()
	return strings.TrimSpace(string(out))
}

// spawn runs `agency cloud spawn`, as an SSH client does.
func (b *cloudBox) spawn(args ...string) (string, error) {
	out, err := b.agency(append([]string{"cloud", "spawn"}, args...)...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (b *cloudBox) panes() []string {
	out := b.tmux("list-panes", "-a", "-F", "#{pane_id}|#{@agency_role}|#{@agency_task_label}|#{@agency_group}")
	return strings.Split(out, "\n")
}

func (b *cloudBox) waitPrompt() string {
	b.t.Helper()
	path := filepath.Join(b.home, "prompt.txt")
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if data, err := os.ReadFile(path); err == nil {
			return string(data)
		}
	}
	b.t.Fatal("agent never received a prompt")
	return ""
}

// A prompt of several KB with newlines, quotes, backticks and shell syntax
// reaches the agent byte for byte, with the options that follow the agent name
// applied to the pane.
func TestCloudSpawnDeliversALargePromptAndEveryOption(t *testing.T) {
	b := startCloudBox(t)
	prompt := "Agency bugfix.\n\n"
	for i := 0; prompt == "" || len(prompt) < 4500; i++ {
		prompt += fmt.Sprintf("%d. run `agency cloud spawn --role \"manager\"`, it's $HOME and $(rm -rf /) and 'single' \\n \\\\ ünïcode; echo done > /tmp/x &\n", i)
	}
	prompt += "  trailing spaces and newline\n\n"
	work := filepath.Join(b.home, "work")
	os.Mkdir(work, 0o755)

	out, err := b.spawn("--window", "ctl", "cap", "--role", "manager", "--label", "Big Prompt Lane", "--window", "silicon-city", "--prompt", prompt, work)
	if err != nil {
		t.Fatalf("spawn: %v: %s", err, out)
	}
	if got := b.waitPrompt(); got != prompt {
		t.Fatalf("prompt changed in transit: got %d bytes, want %d\n%q", len(got), len(prompt), got)
	}
	var found bool
	for _, pane := range b.panes() {
		if strings.HasPrefix(pane, out+"|") {
			found = true
			if want := out + "|manager|Big Prompt Lane|silicon-city"; pane != want {
				t.Errorf("pane = %q, want %q", pane, want)
			}
		}
	}
	if !found {
		t.Fatalf("pane %q not listed: %v", out, b.panes())
	}
}

// The first pane of the box's session starts with the daemon's environment,
// and `agency list` from a pane without it still lists every pane once, in
// its group, while view sessions repeat every window.
func TestCloudListFromAPaneWithoutTheDaemonEnvironment(t *testing.T) {
	b := startCloudBox(t)
	session := strings.TrimPrefix(b.sock, "agency-")
	b.tmux("new-session", "-d", "-t", session, "-s", "view-1")
	b.tmux("new-session", "-d", "-t", session, "-s", "view-2")

	first := strings.Fields(b.tmux("list-panes", "-t", session+":^", "-F", "#{pane_id} #{pane_pid}"))
	environ, err := os.ReadFile("/proc/" + first[1] + "/environ")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(environ), "\x00AGENCY_TMUX_SOCKET="+b.sock+"\x00") {
		t.Errorf("first pane %s lacks AGENCY_TMUX_SOCKET", first[0])
	}

	cmd := b.agency("list", "--json")
	cmd.Env = append(cmd.Env, "TMUX="+b.tmux("display-message", "-p", "#{socket_path},#{pid},0"), "TMUX_PANE="+first[0])
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("list: %v: %s", err, out)
	}
	var listed []struct {
		ID         string `json:"id"`
		WindowName string `json:"windowName"`
	}
	if err := json.Unmarshal(out, &listed); err != nil {
		t.Fatalf("list: %v: %s", err, out)
	}
	var got []string
	for _, pane := range listed {
		got = append(got, pane.ID+" "+pane.WindowName)
	}
	want := strings.Split(b.tmux("list-panes", "-s", "-t", session, "-F", "#{pane_id} #{?@agency_group,#{@agency_group},main}"), "\n")
	if strings.Join(got, ", ") != strings.Join(want, ", ") {
		t.Errorf("listed %v, want %v", got, want)
	}
}

// A spawn that cannot apply everything it was asked for creates no pane.
func TestCloudSpawnFailureLeavesNoPane(t *testing.T) {
	b := startCloudBox(t)
	work := filepath.Join(b.home, "work")
	os.Mkdir(work, 0o755)
	before := b.panes()
	for name, args := range map[string][]string{
		"flag after the agent that spawn does not know": {"cap", "--bogus", "x", work},
		"flag without a value":                          {"cap", work, "--prompt"},
		"missing directory":                             {"cap", "--role", "manager", "--label", "Lane", filepath.Join(work, "missing")},
		"one missing directory of two":                  {"cap", "--role", "manager", "--label", "Lane", work, filepath.Join(work, "missing")},
		"controller role":                               {"cap", "--role", "controller", "--label", "Lane", work},
		"no role and no window":                         {"cap", work},
		"label without a role or window":                {"cap", "--label", "Lane", work},
		"invalid label":                                 {"cap", "--role", "manager", "--label", "two\nlines", work},
		"prompt on a command":                           {"--role", "manager", "--label", "Lane", "--prompt", "hi", "--cmd", "sleep", "600"},
		"prompt past what tmux carries":                 {"cap", "--role", "manager", "--label", "Lane", "--prompt", strings.Repeat("x", 20000), work},
		"unknown agent":                                 {"nope", "--role", "manager", "--label", "Lane", work},
	} {
		if out, err := b.spawn(args...); err == nil {
			t.Errorf("%s: spawned %q", name, out)
		}
	}
	if after := b.panes(); strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Errorf("panes changed: before %v, after %v", before, after)
	}
}
