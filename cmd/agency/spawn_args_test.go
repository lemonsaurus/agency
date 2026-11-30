package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// Options after the agent name are options: the line that once turned
// "--prompt" and the whole prompt into directories and spawned a bare controller.
func TestParseSpawnArgsTakesOptionsAfterTheAgent(t *testing.T) {
	dir := t.TempDir()
	prompt := "Read ~/brief.md\n\nIt has `ticks`, 'quotes' and \"doubles\".\n"
	req, err := parseSpawnArgs([]string{"pi", "--role", "manager", "--label", "Odds Port", "--window", "silicon-city", "--index", "2", "--prompt", prompt, dir})
	if err != nil {
		t.Fatal(err)
	}
	want := spawnArgs{window: "silicon-city", role: "manager", label: "Odds Port", prompt: prompt, index: 2, agent: "pi", dirs: []string{dir}}
	if !reflect.DeepEqual(req, want) {
		t.Fatalf("parsed %+v, want %+v", req, want)
	}
	flagsFirst, err := parseSpawnArgs([]string{"--prompt", prompt, "--index", "2", "--window", "silicon-city", "--label", "Odds Port", "--role", "manager", "pi", dir})
	if err != nil || !reflect.DeepEqual(flagsFirst, want) {
		t.Fatalf("flags first parsed %+v, %v", flagsFirst, err)
	}
}

func TestParseSpawnArgsCommand(t *testing.T) {
	req, err := parseSpawnArgs([]string{"--window", "runtimes", "--cmd", "htop", "-d", "5", "/tmp"})
	if err != nil || req.window != "runtimes" || !reflect.DeepEqual(req.command, []string{"htop", "-d", "5", "/tmp"}) {
		t.Fatalf("parsed %+v, %v", req, err)
	}
}

func TestParseSpawnArgsRejects(t *testing.T) {
	dir := t.TempDir()
	for name, args := range map[string][]string{
		"unknown option after the agent": {"pi", "--bogus", "x", dir},
		"option without a value":         {"pi", dir, "--label"},
		"missing directory":              {"pi", dir, dir + "/missing"},
		"file as directory":              {"pi", "/etc/hostname"},
		"no agent":                       {"--label", "x"},
		"no command":                     {"--label", "x", "--cmd"},
		"agent before --cmd":             {"pi", "--cmd", "htop"},
		"prompt on a command":            {"--prompt", "hi", "--cmd", "htop"},
		"controller role":                {"--role", "controller", "pi", dir},
		"bad index":                      {"--window", "w", "--index", "0", "pi", dir},
		"index without window":           {"--index", "2", "pi", dir},
	} {
		if req, err := parseSpawnArgs(args); err == nil {
			t.Errorf("%s: parsed %+v", name, req)
		}
	}
}

// A multi-KB prompt survives the IPC message the CLI builds.
func TestSpawnMessageCarriesALargePromptExactly(t *testing.T) {
	prompt := strings.Repeat("line with `ticks`, 'quotes', \"doubles\", $HOME and \\n\n", 200)
	msg := spawnAgentMessage("silicon-city", "manager", "pi", "/tmp", "Odds Port", prompt)
	var payload spawnPayload
	if err := json.Unmarshal([]byte(strings.TrimPrefix(msg, "spawn-window:")), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Prompt != prompt || payload.Window != "silicon-city" || payload.Role != "manager" || payload.Label != "Odds Port" {
		t.Fatalf("payload = %+v", payload)
	}
	if strings.Contains(msg, "\n") {
		t.Fatal("message spans several lines, which the socket reads as one request")
	}
}

func TestCloudSpawnNeedsARoleOrAWindow(t *testing.T) {
	for args, wantErr := range map[string]bool{
		"pi":                         true,
		"--label x pi":               true,
		"--role manager pi":          false,
		"--window silicon-city pi":   false,
		"--window ctl --cmd sleep 1": false,
	} {
		req, err := parseSpawnArgs(strings.Fields(args))
		if err != nil {
			t.Fatalf("%s: %v", args, err)
		}
		if got := requireCloudPlacement(req) != nil; got != wantErr {
			t.Errorf("%s: refused = %v, want %v", args, got, wantErr)
		}
	}
}
