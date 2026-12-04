package tmux

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	// CommandLogMaxBytes is where the command log rotates into a single .1
	// generation, so it never holds more than twice this.
	CommandLogMaxBytes = 4 << 20
	// loggedArgLen cuts long arguments such as a prompt sent with send-keys.
	loggedArgLen = 100
	// loggedArgs is how many arguments a line keeps.
	loggedArgs = 24
	// loggedFrames is how many callers a line names.
	loggedFrames = 3
)

// CommandLog records every tmux invocation Agency makes, one JSON line each,
// so a server crash shows the command that was running without a core.
// A nil *CommandLog records nothing.
type CommandLog struct {
	Path string
}

// CommandEntry is one line of the command log.
type CommandEntry struct {
	At     time.Time `json:"at"`
	PID    int       `json:"pid"`
	Proc   string    `json:"proc"`   // the agency process: its subcommand
	Argv   []string  `json:"argv"`   // arguments after -L <socket>
	Status string    `json:"status"` // exit code, "timeout", or the error; empty on a start line
	Ms     int64     `json:"ms"`
	Caller string    `json:"caller"` // innermost callers outside this file, newest first
	Exec   bool      `json:"exec,omitempty"`
	Start  bool      `json:"start,omitempty"` // an interactive client has started; its end line follows
}

// DefaultCommandLog is ~/.agents/run/agency/tmux-commands.jsonl, beside the
// pane death log.
func DefaultCommandLog() *CommandLog {
	home, err := os.UserHomeDir()
	if err != nil {
		return &CommandLog{Path: filepath.Join(os.TempDir(), "agency-tmux-commands.jsonl")}
	}
	return &CommandLog{Path: filepath.Join(home, ".agents", "run", "agency", "tmux-commands.jsonl")}
}

// record appends one line. Failures are dropped: logging must never fail the
// command it describes.
func (l *CommandLog) record(argv []string, start time.Time, err error, exec, started bool) {
	if l == nil {
		return
	}
	entry := CommandEntry{
		At:     start.UTC(),
		PID:    os.Getpid(),
		Proc:   procName(),
		Argv:   shortArgs(argv),
		Ms:     time.Since(start).Milliseconds(),
		Caller: callers(),
		Exec:   exec,
		Start:  started,
	}
	if !started {
		entry.Status = statusOf(err)
	}
	line, merr := json.Marshal(entry)
	if merr != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(l.Path), 0o700) != nil {
		return
	}
	l.rotate(int64(len(line)))
	f, ferr := os.OpenFile(l.Path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if ferr != nil {
		return
	}
	defer f.Close()
	f.Write(append(line, '\n'))
}

// rotate moves a full log aside. Every agency process writes here, so the
// size check repeats under a lock.
func (l *CommandLog) rotate(next int64) {
	if info, err := os.Stat(l.Path); err != nil || info.Size()+next < CommandLogMaxBytes {
		return
	}
	lock, err := os.OpenFile(l.Path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return
	}
	defer lock.Close()
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX) != nil {
		return
	}
	if info, err := os.Stat(l.Path); err == nil && info.Size()+next >= CommandLogMaxBytes {
		os.Rename(l.Path, l.Path+".1")
	}
}

func statusOf(err error) string {
	var exit *exec.ExitError
	switch {
	case err == nil:
		return "0"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.As(err, &exit):
		return strconv.Itoa(exit.ExitCode())
	}
	return err.Error()
}

func shortArgs(argv []string) []string {
	out := make([]string, 0, min(len(argv), loggedArgs))
	for _, arg := range argv[:min(len(argv), loggedArgs)] {
		if len(arg) > loggedArgLen {
			arg = arg[:loggedArgLen] + "…"
		}
		out = append(out, arg)
	}
	return out
}

// procName is the agency subcommand this process runs, e.g. "agency cloud park-screen".
func procName() string {
	name := filepath.Base(os.Args[0])
	for _, arg := range os.Args[1:min(len(os.Args), 3)] {
		if strings.HasPrefix(arg, "-") {
			break
		}
		name += " " + arg
	}
	return name
}

const modulePrefix = "github.com/lemonsaurus/agency/"

// callers names the frames above the commander, innermost first, as
// "internal/tmux.(*Client).keepView tmux.go:238".
func callers() string {
	pcs := make([]uintptr, 16)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs)])
	var out []string
	for {
		frame, more := frames.Next()
		if !strings.Contains(frame.Function, "(*ExecCommander)") && !strings.Contains(frame.Function, "(*CommandLog)") {
			name := strings.TrimPrefix(frame.Function, modulePrefix)
			if len(out) == 0 {
				name += " " + filepath.Base(frame.File) + ":" + strconv.Itoa(frame.Line)
			} else {
				name = name[strings.LastIndex(name, "/")+1:]
			}
			out = append(out, name)
		}
		if !more || len(out) == loggedFrames {
			break
		}
	}
	return strings.Join(out, " < ")
}
