package tmux

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func readEntries(t *testing.T, path string) []CommandEntry {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var entries []CommandEntry
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var e CommandEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		entries = append(entries, e)
	}
	return entries
}

func TestRunLogsCommandStatusAndCaller(t *testing.T) {
	c := fakeTmux(t, "exit 3\n")
	c.Log = &CommandLog{Path: filepath.Join(t.TempDir(), "run", "tmux-commands.jsonl")}
	c.SocketName = "agency-cloud"

	c.Run(context.Background(), "has-session", "-t", "="+strings.Repeat("x", 300))
	c.Log.record([]string{"list-panes"}, time.Now(), nil, false, false)

	entries := readEntries(t, c.Log.Path)
	if len(entries) != 2 {
		t.Fatalf("entries = %+v", entries)
	}
	e := entries[0]
	if e.Argv[0] != "has-session" || len(e.Argv[2]) > loggedArgLen+len("…") || e.Status != "3" || e.PID != os.Getpid() || e.At.IsZero() {
		t.Fatalf("entry = %+v", e)
	}
	if !strings.Contains(e.Caller, "TestRunLogsCommandStatusAndCaller") || !strings.Contains(e.Caller, "cmdlog_test.go") {
		t.Fatalf("caller = %q", e.Caller)
	}
	if entries[1].Status != "0" {
		t.Fatalf("entry = %+v", entries[1])
	}
}

func TestExecLogsStartAndEnd(t *testing.T) {
	c := fakeTmux(t, "exit 0\n")
	c.Log = &CommandLog{Path: filepath.Join(t.TempDir(), "tmux-commands.jsonl")}

	if err := c.Exec(context.Background(), "attach-session", "-t", "view-1"); err != nil {
		t.Fatal(err)
	}
	entries := readEntries(t, c.Log.Path)
	if len(entries) != 2 || !entries[0].Start || entries[0].Status != "" || entries[1].Start || entries[1].Status != "0" || !entries[1].Exec {
		t.Fatalf("entries = %+v", entries)
	}
}

func TestCommandLogRotatesIntoOneGeneration(t *testing.T) {
	l := &CommandLog{Path: filepath.Join(t.TempDir(), "tmux-commands.jsonl")}
	if err := os.WriteFile(l.Path, []byte(strings.Repeat("junk\n", CommandLogMaxBytes/5)), 0o600); err != nil {
		t.Fatal(err)
	}
	l.record([]string{"list-sessions"}, time.Now(), nil, false, false)

	if info, err := os.Stat(l.Path + ".1"); err != nil || info.Size() < CommandLogMaxBytes-10 {
		t.Fatalf("rotated file: %v %v", info, err)
	}
	if entries := readEntries(t, l.Path); len(entries) != 1 || entries[0].Argv[0] != "list-sessions" {
		t.Fatalf("entries = %+v", entries)
	}
}

func TestNilCommandLogRecordsNothing(t *testing.T) {
	var l *CommandLog
	l.record([]string{"list-panes"}, time.Now(), nil, false, false)
}
