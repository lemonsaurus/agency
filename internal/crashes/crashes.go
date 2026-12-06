// Package crashes collects tmux server crashes. Apport keeps one unseen report
// per binary and drops later crashes while it exists, so each report is moved
// out of /var/crash, unpacked, run through gdb with the archived build that
// wrote it, and summarized in a JSONL log beside the pane death log.
package crashes

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/lemonsaurus/agency/internal/deaths"
)

//go:embed command.py
var commandScript string

// MaxBytes is where the crash log rotates into a single .1 generation.
const MaxBytes = 1 << 20

// Keep is how many crash directories stay on disk; older ones go with their cores.
const Keep = 10

// deathWindow is how far before a crash its pane deaths still count as its trigger.
const deathWindow = time.Minute

// Record is one line of the crash log.
type Record struct {
	At         time.Time      `json:"at"`
	Collected  time.Time      `json:"collected"`
	Signal     string         `json:"signal,omitempty"`
	Executable string         `json:"executable,omitempty"`
	Version    string         `json:"version,omitempty"`
	BuildID    string         `json:"buildId,omitempty"`
	Command    string         `json:"command,omitempty"` // tmux command that was running
	Backtrace  string         `json:"backtrace,omitempty"`
	Deaths     []deaths.Event `json:"deaths,omitempty"` // pane deaths in the minute before
	Dir        string         `json:"dir"`
	Note       string         `json:"note,omitempty"`
}

// Collector gathers crash reports into Dir.
type Collector struct {
	// Reports is the glob of apport reports, e.g. /var/crash/*tmux*.1000.crash.
	Reports string
	// Dir holds one directory per crash, named by crash time.
	Dir string
	// LogPath is the JSONL crash log.
	LogPath string
	// Builds is the archive tmux/build.sh fills, one directory per build-id.
	Builds string
	Deaths *deaths.Log
	// Run executes a program and returns its combined output.
	Run func(ctx context.Context, name string, args ...string) ([]byte, error)
	// Settle is how long a report's size must hold still before it is moved.
	Settle time.Duration
	// Patience is how long to wait for apport to finish writing a report.
	Patience time.Duration
}

// Default collects /var/crash tmux reports of this user into
// ~/.agents/run/agency, with builds archived under ~/.agents/artifacts.
func Default() *Collector {
	home, _ := os.UserHomeDir()
	run := filepath.Join(home, ".agents", "run", "agency")
	return &Collector{
		Reports:  "/var/crash/*tmux*." + strconv.Itoa(os.Getuid()) + ".crash",
		Dir:      filepath.Join(run, "crashes"),
		LogPath:  filepath.Join(run, "crashes.jsonl"),
		Builds:   filepath.Join(home, ".agents", "artifacts", "tmux-builds"),
		Deaths:   deaths.Open(),
		Run:      execRun,
		Settle:   time.Second,
		Patience: 2 * time.Minute,
	}
}

func execRun(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

// Collect handles every report apport left for tmux and returns what it wrote.
// A report that cannot be handled stays where it is for the next call.
func (c *Collector) Collect(ctx context.Context) []Record {
	reports, _ := filepath.Glob(c.Reports)
	var records []Record
	for _, report := range reports {
		if err := c.settled(ctx, report); err != nil {
			log.Printf("crashes: %s: %v", report, err)
			continue
		}
		record, err := c.collect(ctx, report)
		if err != nil {
			log.Printf("crashes: %s: %v", report, err)
			continue
		}
		records = append(records, record)
	}
	if len(records) > 0 {
		c.prune()
	}
	return records
}

// settled waits until apport has finished writing report: it is readable and
// its size stopped changing.
func (c *Collector) settled(ctx context.Context, report string) error {
	deadline := time.Now().Add(c.Patience)
	last := int64(-1)
	for {
		info, err := os.Stat(report)
		if err != nil {
			return err
		}
		if info.Mode().Perm()&0o400 != 0 && info.Size() == last {
			return nil
		}
		last = info.Size()
		if time.Now().After(deadline) {
			return errors.New("apport never finished writing it")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(c.Settle):
		}
	}
}

func (c *Collector) collect(ctx context.Context, report string) (Record, error) {
	if err := os.MkdirAll(c.Dir, 0o700); err != nil {
		return Record{}, err
	}
	dir, err := os.MkdirTemp(c.Dir, "incoming-")
	if err != nil {
		return Record{}, err
	}
	kept := filepath.Join(dir, "report.crash")
	if err := move(report, kept); err != nil {
		os.Remove(dir)
		return Record{}, err
	}
	core := filepath.Join(dir, "core")
	record := Record{Collected: time.Now().UTC()}
	if out, err := c.Run(ctx, "apport-unpack", kept, core); err != nil {
		record.Note = fmt.Sprintf("apport-unpack: %v: %s", err, tail(out, 300))
	}
	field := func(name string) string {
		data, _ := os.ReadFile(filepath.Join(core, name))
		return strings.TrimSpace(string(data))
	}
	record.At = crashTime(field("Date"), kept)
	record.Signal = signalOf(field("Signal"))
	record.Executable = field("ExecutablePath")

	if record.Note == "" {
		c.symbolize(ctx, &record, filepath.Join(core, "CoreDump"), filepath.Join(dir, "backtrace.txt"))
	}
	if c.Deaths != nil {
		events, _ := c.Deaths.Read(record.At.Add(-deathWindow))
		for _, e := range events {
			if !e.At.After(record.At) && (e.Kind == deaths.KindKilled || e.Kind == deaths.KindDied || e.Kind == deaths.KindExited || e.Kind == deaths.KindGone) {
				record.Deaths = append(record.Deaths, e)
			}
		}
	}

	stamp := filepath.Join(c.Dir, record.At.UTC().Format("2006-01-02T150405Z"))
	final := stamp
	for n := 2; exists(final); n++ {
		final = fmt.Sprintf("%s-%d", stamp, n)
	}
	if err := os.Rename(dir, final); err != nil {
		final = dir
	}
	record.Dir = final
	if err := c.append(record); err != nil {
		return record, err
	}
	return record, nil
}

// symbolize fills in the build, backtrace and failing command from gdb.
func (c *Collector) symbolize(ctx context.Context, record *Record, core, full string) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	bin, build := c.build(ctx, core, record.Executable)
	record.Version, record.BuildID = build["version"], build["build-id"]
	if bin == "" {
		record.Note = "no tmux binary to symbolize the core with"
		return
	}
	script := filepath.Join(filepath.Dir(full), "command.py")
	if err := os.WriteFile(script, []byte(commandScript), 0o600); err != nil {
		record.Note = err.Error()
		return
	}
	out, err := c.Run(ctx, "gdb", "-batch", "-nx", "-ex", "set pagination off",
		"-ex", "echo ==BT==\\n", "-ex", "bt 30",
		"-ex", "echo ==FULL==\\n", "-ex", "thread apply all bt full",
		"-ex", "echo ==CMD==\\n", "-x", script, bin, core)
	if err != nil && len(out) == 0 {
		record.Note = "gdb: " + err.Error()
		return
	}
	os.WriteFile(full, out, 0o600)
	sections := splitSections(string(out))
	record.Backtrace = strings.TrimSpace(sections["BT"])
	if cmd, ok := strings.CutPrefix(strings.TrimSpace(sections["CMD"]), "FAILING-COMMAND: "); ok && !strings.HasPrefix(cmd, "None") && !strings.HasPrefix(cmd, "unavailable") {
		record.Command = cmd
	}
	if build == nil {
		record.Note = "no archived build matches the core, symbolized with " + bin
		if out, err := c.Run(ctx, bin, "-V"); err == nil {
			record.Version = strings.TrimSpace(string(out))
		}
	}
}

// build picks the archived build gdb accepts for core, newest first, and falls
// back to the executable the report names while it is still the one that
// crashed. The returned info is nil for the fallback.
func (c *Collector) build(ctx context.Context, core, executable string) (string, map[string]string) {
	dirs, _ := filepath.Glob(filepath.Join(c.Builds, "*", "tmux"))
	sort.Slice(dirs, func(i, j int) bool { return modTime(dirs[i]).After(modTime(dirs[j])) })
	for _, bin := range dirs {
		if c.wrote(ctx, bin, core) {
			return bin, parseInfo(filepath.Join(filepath.Dir(bin), "build-info.txt"))
		}
	}
	if _, err := os.Stat(executable); err == nil && c.wrote(ctx, executable, core) {
		return executable, nil
	}
	return "", nil
}

// wrote is whether gdb takes bin for the binary that dumped core.
func (c *Collector) wrote(ctx context.Context, bin, core string) bool {
	out, _ := c.Run(ctx, "gdb", "-batch", "-nx", "-ex", "bt 1", bin, core)
	return !bytes.Contains(out, []byte("may not match"))
}

func parseInfo(path string) map[string]string {
	info := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return info
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if key, value, ok := strings.Cut(scanner.Text(), ": "); ok && !strings.HasPrefix(key, " ") {
			info[key] = value
		}
	}
	return info
}

func splitSections(out string) map[string]string {
	sections := map[string]string{}
	name := ""
	for _, line := range strings.Split(out, "\n") {
		if marker, ok := strings.CutPrefix(line, "=="); ok && strings.HasSuffix(marker, "==") {
			name = strings.TrimSuffix(marker, "==")
			continue
		}
		if name != "" {
			sections[name] += line + "\n"
		}
	}
	return sections
}

// crashTime reads apport's Date field (local time), falling back to the
// report's modification time.
func crashTime(date, report string) time.Time {
	if t, err := time.ParseInLocation("Mon Jan _2 15:04:05 2006", date, time.Local); err == nil {
		return t.UTC()
	}
	return modTime(report).UTC()
}

func signalOf(number string) string {
	if name := deaths.SignalName(number); name != "" {
		return name
	}
	return number
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func modTime(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// move renames src to dst, copying when they are on different filesystems.
func move(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dst)
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Remove(src)
}

func tail(out []byte, n int) string {
	s := strings.TrimSpace(string(out))
	if len(s) > n {
		s = s[len(s)-n:]
	}
	return s
}

func (c *Collector) append(r Record) error {
	line, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(c.LogPath), 0o700); err != nil {
		return err
	}
	if info, err := os.Stat(c.LogPath); err == nil && info.Size()+int64(len(line)) >= MaxBytes {
		if err := os.Rename(c.LogPath, c.LogPath+".1"); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(c.LogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}

// prune removes all but the newest Keep crash directories.
func (c *Collector) prune() {
	entries, err := os.ReadDir(c.Dir)
	if err != nil {
		return
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), "incoming-") {
			dirs = append(dirs, e.Name())
		}
	}
	sort.Strings(dirs)
	for len(dirs) > Keep {
		os.RemoveAll(filepath.Join(c.Dir, dirs[0]))
		dirs = dirs[1:]
	}
}
