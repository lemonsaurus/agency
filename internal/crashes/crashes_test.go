package crashes

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lemonsaurus/agency/internal/deaths"
)

const gdbOut = `Program terminated with signal SIGSEGV, Segmentation fault.
==BT==
#0  cmd_find_target (fs=0x1) at cmd-find.c:1153
#1  cmdq_fire_command (item=0x2) at cmd-queue.c:625
==FULL==
Thread 1
#0  cmd_find_target () at cmd-find.c:1153
        fs = 0x1
==CMD==
FAILING-COMMAND: has-session -t =view-1
`

// fake stands in for apport-unpack and gdb. A binary in matching is accepted
// for the core; every other build makes gdb warn.
func fake(matching string, unpack map[string]string) func(context.Context, string, ...string) ([]byte, error) {
	return func(ctx context.Context, name string, args ...string) ([]byte, error) {
		switch name {
		case "apport-unpack":
			dir := args[1]
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return nil, err
			}
			for file, content := range unpack {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600); err != nil {
					return nil, err
				}
			}
			return nil, nil
		case "gdb":
			bin := args[len(args)-2]
			if bin != matching {
				return []byte("warning: core file may not match specified executable file."), nil
			}
			for _, a := range args {
				if a == "echo ==BT==\\n" {
					return []byte(gdbOut), nil
				}
			}
			return []byte("#0 x"), nil
		}
		return nil, fmt.Errorf("unexpected %s", name)
	}
}

func newCollector(t *testing.T) (*Collector, string) {
	t.Helper()
	root := t.TempDir()
	crash := filepath.Join(root, "var-crash")
	if err := os.MkdirAll(crash, 0o755); err != nil {
		t.Fatal(err)
	}
	return &Collector{
		Reports:  filepath.Join(crash, "*tmux*.crash"),
		Dir:      filepath.Join(root, "crashes"),
		LogPath:  filepath.Join(root, "crashes.jsonl"),
		Builds:   filepath.Join(root, "builds"),
		Deaths:   &deaths.Log{Path: filepath.Join(root, "pane-deaths.jsonl")},
		Settle:   time.Millisecond,
		Patience: time.Second,
	}, crash
}

func archive(t *testing.T, c *Collector, id, version string) string {
	t.Helper()
	dir := filepath.Join(c.Builds, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tmux"), nil, 0o755); err != nil {
		t.Fatal(err)
	}
	info := "version: " + version + "\nbuild-id: " + id + "\npatches:\n  abc  0001.patch\n"
	if err := os.WriteFile(filepath.Join(dir, "build-info.txt"), []byte(info), 0o644); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "tmux")
}

func TestCollectMovesUnpacksAndRecords(t *testing.T) {
	c, crash := newCollector(t)
	archive(t, c, "old", "3.7c+agency3")
	c.Run = fake(archive(t, c, "new", "3.7c+agency4"), map[string]string{
		"Date": "Fri Dec  4 10:54:12 2026", "Signal": "11", "ExecutablePath": "/home/lemon/.local/bin/tmux",
	})
	// "new" is the newest archive, so the loop tries it first.
	future := time.Now().Add(time.Hour)
	os.Chtimes(filepath.Join(c.Builds, "new", "tmux"), future, future)

	at := time.Date(2026, 12, 4, 10, 54, 12, 0, time.Local)
	c.Deaths.Record(deaths.Event{Kind: deaths.KindKilled, Pane: "%90", At: at.Add(-5 * time.Second)})
	c.Deaths.Record(deaths.Event{Kind: deaths.KindKilled, Pane: "%1", At: at.Add(-10 * time.Minute)})
	report := filepath.Join(crash, "_home_lemon_.local_bin_tmux.1000.crash")
	os.WriteFile(report, []byte("report"), 0o640)

	records := c.Collect(context.Background())
	if len(records) != 1 {
		t.Fatalf("records = %+v", records)
	}
	r := records[0]
	if r.Signal != "SIGSEGV" || r.Version != "3.7c+agency4" || r.BuildID != "new" || r.Command != "has-session -t =view-1" {
		t.Fatalf("record = %+v", r)
	}
	if !strings.Contains(r.Backtrace, "cmd-find.c:1153") || strings.Contains(r.Backtrace, "fs = 0x1") {
		t.Fatalf("backtrace = %q", r.Backtrace)
	}
	if len(r.Deaths) != 1 || r.Deaths[0].Pane != "%90" {
		t.Fatalf("deaths = %+v", r.Deaths)
	}
	if !r.At.Equal(at) || filepath.Base(r.Dir) != at.UTC().Format("2006-01-02T150405Z") {
		t.Fatalf("at %v dir %s", r.At, r.Dir)
	}
	if _, err := os.Stat(report); !os.IsNotExist(err) {
		t.Fatalf("report still in the crash directory: %v", err)
	}
	for _, file := range []string{"report.crash", "backtrace.txt", "core/Signal"} {
		if _, err := os.Stat(filepath.Join(r.Dir, file)); err != nil {
			t.Fatal(err)
		}
	}
	full, _ := os.ReadFile(filepath.Join(r.Dir, "backtrace.txt"))
	if !strings.Contains(string(full), "fs = 0x1") {
		t.Fatalf("backtrace.txt = %q", full)
	}
	line, _ := os.ReadFile(c.LogPath)
	var logged Record
	if err := json.Unmarshal(line, &logged); err != nil || logged.Dir != r.Dir {
		t.Fatalf("log = %q, %v", line, err)
	}
}

func TestCollectKeepsTheNewestTen(t *testing.T) {
	c, crash := newCollector(t)
	for i := 0; i < Keep+3; i++ {
		date := fmt.Sprintf("Fri Dec  4 10:%02d:00 2026", i)
		c.Run = fake("", map[string]string{"Date": date, "Signal": "6"})
		os.WriteFile(filepath.Join(crash, "_tmux.1000.crash"), []byte("r"), 0o640)
		c.Collect(context.Background())
	}
	entries, _ := os.ReadDir(c.Dir)
	if len(entries) != Keep {
		t.Fatalf("%d crash directories kept", len(entries))
	}
	if entries[0].Name() != "2026-12-04T100300Z" {
		t.Fatalf("oldest kept = %s", entries[0].Name())
	}
	lines, _ := os.ReadFile(c.LogPath)
	if n := strings.Count(string(lines), "\n"); n != Keep+3 {
		t.Fatalf("%d log lines", n)
	}
}

func TestCollectWaitsForApportAndSkipsUnreadableReports(t *testing.T) {
	c, crash := newCollector(t)
	c.Patience = 20 * time.Millisecond
	// apport writes with mode 000 until the report is complete.
	os.WriteFile(filepath.Join(crash, "_tmux.1000.crash"), []byte("partial"), 0o000)

	if records := c.Collect(context.Background()); len(records) != 0 {
		t.Fatalf("collected an unfinished report: %+v", records)
	}
	if _, err := os.Stat(filepath.Join(crash, "_tmux.1000.crash")); err != nil {
		t.Fatalf("unfinished report moved: %v", err)
	}
}

func TestCollectWithoutGdbKeepsTheReportAndSaysWhy(t *testing.T) {
	c, crash := newCollector(t)
	c.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return nil, fmt.Errorf("%s: not found", name)
	}
	os.WriteFile(filepath.Join(crash, "_tmux.1000.crash"), []byte("r"), 0o640)

	records := c.Collect(context.Background())
	if len(records) != 1 || !strings.Contains(records[0].Note, "apport-unpack") {
		t.Fatalf("records = %+v", records)
	}
	if _, err := os.Stat(filepath.Join(records[0].Dir, "report.crash")); err != nil {
		t.Fatal(err)
	}
}

// A binary installed over the one that crashed is not the build that crashed.
func TestCollectDoesNotStampAReplacedBinary(t *testing.T) {
	c, crash := newCollector(t)
	installed := filepath.Join(t.TempDir(), "tmux")
	os.WriteFile(installed, nil, 0o755)
	run := fake("", map[string]string{"Date": "Sun Dec  6 16:53:30 2026", "Signal": "11", "ExecutablePath": installed})
	c.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if name == installed {
			return []byte("tmux 3.7c+agency4"), nil
		}
		return run(ctx, name, args...)
	}
	os.WriteFile(filepath.Join(crash, "_tmux.1000.crash"), []byte("r"), 0o640)

	records := c.Collect(context.Background())
	if len(records) != 1 || records[0].Version != "" || records[0].Note != "no tmux binary to symbolize the core with" {
		t.Fatalf("records = %+v", records)
	}
}
