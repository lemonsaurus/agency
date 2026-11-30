package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/lemonsaurus/agency/internal/agents"
	"github.com/lemonsaurus/agency/internal/clipboard"
	"github.com/lemonsaurus/agency/internal/cloud"
	"github.com/lemonsaurus/agency/internal/coalesce"
	"github.com/lemonsaurus/agency/internal/config"
	"github.com/lemonsaurus/agency/internal/control"
	"github.com/lemonsaurus/agency/internal/ipc"
	"github.com/lemonsaurus/agency/internal/manifest"
	"github.com/lemonsaurus/agency/internal/order"
	"github.com/lemonsaurus/agency/internal/palette"
	"github.com/lemonsaurus/agency/internal/restore"
	"github.com/lemonsaurus/agency/internal/retry"
	"github.com/lemonsaurus/agency/internal/session"
	"github.com/lemonsaurus/agency/internal/status"
	"github.com/lemonsaurus/agency/internal/tmux"
)

func main() {
	if len(os.Args) < 2 {
		runLaunch("")
		return
	}

	switch os.Args[1] {
	case "--migrate-controller":
		if len(os.Args) != 3 {
			fmt.Fprintln(os.Stderr, "Usage: agency --migrate-controller <pane-id>")
			os.Exit(1)
		}
		runLaunch(os.Args[2])
	case "serve":
		runServe()
	case "cloud":
		runCloud(os.Args[2:])
	case "remind":
		runRemind(os.Args[2:])
	case "restore":
		runRestore(os.Args[2:])
	case "cloud-view":
		runCloudView(os.Args[2:])
	case "sync-cloud":
		runSyncCloud(false)
	case "cloud-act":
		runCloudAct(os.Args[2:])
	case "world":
		runWorld(os.Args[2:])
	case "new-window":
		runNewWindow(os.Args[2:])
	case "send-to-sky":
		runSendToSky(os.Args[2:])
	case "ask":
		runAsk(os.Args[2:])
	case "bridge-path":
		runBridgePath()
	case "spawn":
		runSpawn(os.Args[2:])
	case "spawn-dialog":
		runSpawnDialog(os.Args[2:])
	case "label":
		runLabel(os.Args[2:])
	case "whoami":
		runWhoAmI(os.Args[2:])
	case "capabilities":
		runCapabilities()
	case "replace":
		runReplace(os.Args[2:])
	case "request-promotion":
		runRequestPromotion(os.Args[2:])
	case "approve-promotion":
		runApprovePromotion(os.Args[2:])
	case "reparent":
		runReparent(os.Args[2:])
	case "send":
		runSend(os.Args[2:])
	case "capture":
		runCapture(os.Args[2:])
	case "kill":
		runKill(os.Args[2:])
	case "move":
		runMove(os.Args[2:])
	case "rename-window":
		runRenameWindow(os.Args[2:])
	case "move-window":
		runMoveWindow(os.Args[2:])
	case "window-order":
		runWindowOrder(os.Args[2:])
	case "window-moved":
		runWindowMoved()
	case "handoff-cloud":
		runHandoffCloud(os.Args[2:])
	case "kill-all":
		runKillAll()
	case "list":
		runList(os.Args[2:])
	case "budget":
		runBudget(os.Args[2:])
	case "top":
		runTop()
	case "job":
		runJob(os.Args[2:])
	case "layout":
		runLayout(os.Args[2:])
	case "relayout":
		runRelayout()
	case "visibility", "focus":
		runVisibility(os.Args[1])
	case "broadcast-dialog":
		runBroadcastDialog()
	case "broadcast-keys":
		runBroadcastKeys(os.Args[2:])
	case "attach":
		runAttach()
	case "config":
		runConfig()
	case "palette":
		runPalette()
	case "logs":
		runLogs()
	case "log":
		runLog(os.Args[2:])
	case "pane-exit":
		runPaneExit(os.Args[2:])
	case "debug-mouse":
		runDebugMouse(os.Args[2:])
	case "help", "--help", "-h":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`agency — AI agent session manager for tmux

Usage:
  agency                            Launch new session (or reattach)
  agency --migrate-controller <pane> Migrate a legacy session under the selected controller
  agency serve                      Run the daemon headless on its own tmux server (no attach)
  agency cloud <command> ...        Run a command against the headless server (used over SSH)
  agency cloud attach <window-id>   Attach this terminal to one headless window
  agency cloud ask [--timeout 10m] [--detach] <pane> <text>  Send a prompt and print its final reply, or "accepted" with --detach
  agency cloud transcript <pane> [--limit 200]  Print the pane's conversation as JSON
  agency cloud file <absolute-path>  Print file metadata and base64 (up to 5 MiB)
  agency cloud projects --json      List project directories under ~/git/*/*
  agency cloud watch                Print a line whenever the headless panes change (used over SSH)
  agency cloud live start <json>    Create a GPT-Live session the box drives: {voice, accent, zone, sdp}; prints the answer JSON
  agency cloud live status|said <text>|discord <json>|discord-done <id> [error]|reminder-done <id> [error]|reminders|push-token <token> <zone>|chat-sync <rev>|chat-send <text>|chat-voice <seconds> <peaks> < audio|chat-react <id> [emoji]|close
  agency reparent <pane> <new-parent>    Move a pane under another parent (Lemon only)
  agency restore [--dry-run] [--skip %id,label,...] [--forget]  Rebuild the sky session from its saved panes after tmux died
  agency remind [<+20m|YYYY-MM-DDTHH:MM> <text>]  One-off reminder for the phone and connected desktops, in Lemon's zone; no arguments print the time there
  agency sync-cloud                 Mirror the cloud host's panes into the sky harness
  agency world <client> <session>   Switch a client between local and the sky harness (tmux keybinding)
  agency new-window <session> <name> [dir]  Open a named shell window in that session's world
  agency send-to-sky <client> <window-id>  Move a window's idle Pi panes and shells to the sky harness
  agency handoff-cloud [--label task] [--prompt text] --session <file> <dir>
                                    Push the branch, copy the Pi session, resume it on the cloud host
  agency cloud-view <window-id>     Viewer pane process: attach and reconnect (used by sync-cloud)
  agency spawn <agent> [dir...]     Spawn agent pane(s), one per dir (claude, codex, ...)
  agency spawn --cmd "..." [dir]    Spawn arbitrary command
  agency spawn --window <name> ...   Spawn into a named tmux window
  agency spawn --window <name> --index <n> ...  Open the window at index n instead of the end
  agency spawn --role <role> ...     Request a manager or worker pane
  agency spawn --label "task" ...    Set task label (required for agent spawns)
  agency spawn --prompt "text" ...   Send the agent its first message
  agency label [--pane %N] [-- "task"] Read or write a pane task label
  agency spawn-dialog <agent> [dir] Open directory picker popup, then spawn
  agency whoami [--role]            Print current pane authority
  agency capabilities              Print running daemon protocol and promotion shortcut
  agency replace [--cmd "..." dir] Start a role-preserving successor pane
  agency request-promotion <reason> Request worker promotion
  agency approve-promotion <pane>   Approve a pending worker (tmux keybinding only)
  agency send <pane-id> <text>      Send text to a pane and press Enter
  agency capture <pane-id> [lines]  Capture pane output
  agency kill <pane-id>             Kill a specific pane
  agency kill --window <name>       Kill a specific window
  agency move <pane-id> <window>   Move a pane into a window (created if missing)
  agency rename-window <target> <name> Rename a window by name, index, or id
  agency move-window <target> <index> Place a window at an index, shifting the rest
  agency window-order [moves-json]  Apply a device's moves to the sky's window order and print it (used over SSH)
  agency window-moved               Send the sky a window moved on this device (tmux hook)
  agency kill-all                   Kill all agent panes
  agency list                       List all panes with status
  agency budget [--json]            Box budget: headroom, queue, jobs, and what each pane costs
  agency budget cancel <ticket>     Drop a queued spawn or job
  agency budget scopes              Move tmux and every pane into their systemd scopes now
  agency top                        Live budget view
  agency job [--cost 4c,6g] -- cmd  Run a heavy command once the box has budget for it
  agency layout <layout>            Switch layout (tiled, columns, rows, main-vertical)
  agency attach                     Reattach to existing session
  agency config                     Print resolved config
  agency palette                    Open command palette (used by tmux keybinding)
  agency logs                       Print path to log file (tail -f it)
  agency log deaths [--since 48h|7d|all] [--pane %N] [--json] [-f]
                                    Why panes ended: kills and who asked, exit status or signal, OOM kills, handoffs
  agency pane-exit died|exited <socket> <pane>  Record a pane's exit (tmux pane-died and pane-exited hooks)
  agency debug-mouse [off]          Log mouse click events to a file (diagnose dropped clicks)
  agency help                       Show this help`)
}

func loadConfig() *config.Config {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Loading config: %v", err)
	}
	return cfg
}

func socketPath(sessionName string) string {
	return fmt.Sprintf("/tmp/agency-%s.sock", sessionName)
}

func lockPath(sessionName string) string {
	return fmt.Sprintf("/tmp/agency-%s.lock", sessionName)
}

func agencyBinPath() string {
	bin, err := os.Executable()
	if err != nil {
		return "agency"
	}
	return bin
}

// acquireLock tries to get an exclusive flock. Returns the file (keep open) or error.
func acquireLock(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("opening lock file: %w", err)
	}
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("another agency instance is running — try: agency attach")
	}
	return f, nil
}

func logPath(sessionName string) string {
	return fmt.Sprintf("/tmp/agency-%s.log", sessionName)
}

// pasteLog appends a paste failure's raw error to the daemon log.
func pasteLog(sessionName string, err error) {
	f, openErr := os.OpenFile(logPath(sessionName), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if openErr != nil {
		return
	}
	defer f.Close()
	log.New(f, "", log.Ldate|log.Ltime|log.Lmicroseconds).Printf("paste-image: %v", err)
}

// setupLogging redirects log output to a file and prints the path to stderr.
func setupLogging(sessionName string) {
	path := logPath(sessionName)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: could not open log file %s: %v\n", path, err)
		return
	}
	log.SetOutput(f)
	log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds)
	fmt.Fprintf(os.Stderr, "agency: logging to %s\n", path)
}

// isLemon replaces the daemon's remote-login check in the test binary, whose
// tests act for Lemon from inside a pane; nil in agency itself.
var isLemon func(pid int) error

// daemon is a running Agency backend: tmux session, manager, IPC, poller.
type daemon struct {
	ctx    context.Context
	cancel context.CancelFunc
	tc     *tmux.Client
	close  func()
}

func runLaunch(controllerPane string) {
	d := startDaemon(loadConfig(), false, controllerPane)
	defer d.close()

	// Attach to tmux (this blocks until detach or session end).
	log.Printf("Attaching to tmux session %q...", d.tc.SessionName)
	if err := d.tc.Attach(d.ctx); err != nil {
		// Attach failing is normal on detach.
		if d.ctx.Err() == nil {
			log.Printf("Detached from tmux session.")
		}
	}

	d.cancel()
	log.Println("Shutting down.")
}

// runServe keeps the daemon alive without a terminal, on a tmux server named
// after the session so it never collides with a local interactive Agency.
func runServe() {
	cfg := loadConfig()
	requireServeTmux()
	d := startDaemon(cfg, true, "")
	defer d.close()

	log.Printf("Serving session %q headless.", cfg.Session.Name)
	<-d.ctx.Done()
	log.Println("Shutting down.")
}

// requireServeTmux exits on tmux older than 3.5, which segfaults creating
// windows under the cloud conf's window-size manual.
func requireServeTmux() {
	out, err := exec.Command("tmux", "-V").Output()
	if err != nil {
		log.Fatalf("tmux -V: %v", err)
	}
	version := strings.TrimSpace(string(out))
	var major, minor int
	if m := regexp.MustCompile(`(\d+)\.(\d+)`).FindStringSubmatch(version); m != nil {
		major, _ = strconv.Atoi(m[1])
		minor, _ = strconv.Atoi(m[2])
	}
	if major < 3 || major == 3 && minor < 5 {
		log.Fatalf("agency serve needs tmux 3.5 or newer, found %q", version)
	}
}

// runCloud points the ordinary CLI at the headless server. The IPC socket is
// shared by session name already; only direct tmux calls need the server name.
func runCloud(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: agency cloud <command> ...")
		os.Exit(1)
	}
	cfg := loadConfig()
	os.Setenv("AGENCY_TMUX_SOCKET", "agency-"+cfg.Session.Name)
	switch args[0] {
	case "transcript":
		runTranscript(args[1:])
		return
	case "file":
		runFile(args[1:])
		return
	case "park-screen":
		runParkScreen(args[1:])
		return
	case "fit":
		if err := fitOnce(tmux.NewClient("", "")); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		return
	case "projects":
		runProjects(args[1:])
		return
	case "activity":
		runActivity(cfg)
		return
	case "model":
		runModel(args[1:])
		return
	case "interrupt":
		runInterrupt(cfg.Session.Name, args[1:])
		return
	case "models":
		runModels(cfg.Session.Name)
		return
	case "spend":
		runSpend()
		return
	case "live":
		runLive(cfg.Session.Name, args[1:])
		return
	case "remind":
		runLive(cfg.Session.Name, append([]string{"remind"}, args[1:]...))
		return
	case "watch":
		runCloudWatch(cfg)
		return
	case "restore":
		runHostRestore(args[1:])
		return
	}
	if args[0] == "attach" {
		window, viewer := "", ""
		switch {
		case len(args) == 2:
			window = args[1]
		case len(args) == 4 && args[2] == "--viewer":
			window, viewer = args[1], args[3]
		default:
			fmt.Fprintln(os.Stderr, "Usage: agency cloud attach <window-id> [--viewer <key>]")
			os.Exit(1)
		}
		tc := tmux.NewClient(cfg.Session.Name, "")
		if err := tc.AttachWindow(context.Background(), window, viewer); err != nil {
			fmt.Fprintf(os.Stderr, "Error attaching: %v\n", err)
			os.Exit(1)
		}
		return
	}
	os.Args = append([]string{os.Args[0]}, args...)
	main()
}

// runSyncCloud reconciles the viewers. Keybindings and menus call it quietly:
// tmux would otherwise show the summary in a pane.
func runSyncCloud(quiet bool) {
	cfg := loadConfig()
	resp, err := ipc.SendMessage(socketPath(cfg.Session.Name), "sync-cloud")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if strings.HasPrefix(resp, "error:") {
		fmt.Fprintln(os.Stderr, resp)
		os.Exit(1)
	}
	if !quiet {
		fmt.Println(resp)
	}
}

// runCloudAct is what keybindings and menus call in the remote world: act on
// the remote agent behind a viewer, then re-sync the mirror.
//
//	cloud-act spawn <window> <agent>|--cmd <command>   new remote agent beside that viewer, in its directory
//	cloud-act new-window <name>                        new remote shell in a new remote-world window
//	cloud-act kill <window>                            kill the remote agent
//	cloud-act kill-window <name>                       kill every remote agent in that group
//	cloud-act approve <window>                         approve its pending promotion
//	cloud-act paste-image <window> [local-pane]        upload clipboard files or an image without Enter
func runCloudAct(args []string) {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "Usage: agency cloud-act spawn|new-window|kill|kill-window|approve|paste-image <window-id> ...")
		os.Exit(1)
	}
	cfg := loadConfig()
	remote := &cloud.Client{Host: cfg.Cloud.Host}
	ctx := context.Background()
	localPane := os.Getenv("TMUX_PANE")
	if args[0] == "paste-image" && len(args) > 2 {
		localPane = args[2]
	}
	tc := tmux.NewClient(cfg.Session.Name, "")
	uploadStatus := func(text, color, detail string) {
		if args[0] != "paste-image" || localPane == "" {
			return
		}
		uiCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		clean := func(s string) string {
			return strings.Map(func(r rune) rune {
				if unicode.IsControl(r) {
					return ' '
				}
				return r
			}, s)
		}
		label := []rune(clean(text))
		if len(label) > 80 {
			label = append(label[:77], '.', '.', '.')
		}
		_ = tc.SetPaneOption(uiCtx, localPane, "@agency_upload_color", color)
		_ = tc.SetPaneOption(uiCtx, localPane, "@agency_upload", strings.ReplaceAll(string(label), "#", "##"))
		if detail != "" {
			_ = tc.DisplayMessage(uiCtx, localPane, strings.ReplaceAll(clean(detail), "#", "##"))
		}
	}
	fail := func(err error) {
		if args[0] != "paste-image" {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		// run-shell shows any output or failure status fullscreen, so a paste
		// reports only through the pane border and logs the raw error.
		message := err.Error()
		switch {
		case errors.Is(err, clipboard.ErrEmpty):
			message = "Nothing to paste. Ctrl+Shift+V pastes text"
		case errors.Is(err, clipboard.ErrUnreadable):
			message = "Couldn't read the clipboard"
		case errors.Is(err, cloud.ErrUnreachable):
			message = "Sky unreachable"
		}
		pasteLog(cfg.Session.Name, err)
		uploadStatus("✗ "+message, "#f38ba8", message)
		os.Exit(0)
	}
	if args[0] == "paste-image" {
		uploadStatus("↑ Pasting", "#fab387", "")
		remote.Retrying = func(attempt, attempts int, err error) {
			pasteLog(cfg.Session.Name, err)
			uploadStatus(fmt.Sprintf("↻ Sky not answering, attempt %d/%d", attempt, attempts), "#fab387", "")
		}
	}
	var target cloud.Window
	found := false
	if args[0] != "new-window" && args[0] != "kill-window" {
		windows, err := remote.Windows(ctx)
		if err != nil {
			fail(err)
		}
		for i := range windows {
			if windows[i].ID == args[1] {
				target, found = windows[i], true
			}
		}
	}
	// The placeholder has no remote agent; spawns from it start in the remote home.
	if !found && args[0] != "new-window" && args[0] != "kill-window" && args[0] != "spawn" {
		fail(fmt.Errorf("remote window %s not found", args[1]))
	}
	var remoteArgs []string
	switch args[0] {
	case "spawn":
		if len(args) < 3 {
			fmt.Fprintln(os.Stderr, "Usage: agency cloud-act spawn <window-id> <agent>|--cmd <command>")
			os.Exit(1)
		}
		remoteArgs = append([]string{"spawn", "--window", cloud.Group(target.Pane)}, args[2:]...)
		if found {
			remoteArgs = append(remoteArgs, target.Pane.CWD)
		}
	case "new-window":
		remoteArgs = []string{"spawn", "--window", args[1], "--cmd", "$SHELL"}
	case "kill":
		remoteArgs = []string{"kill", target.Pane.ID}
	case "kill-window":
		remoteArgs = []string{"kill", "--window", args[1]}
	case "approve":
		remoteArgs = []string{"approve-promotion", target.Pane.ID}
	case "paste-image":
		ctx, stop := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
		defer stop()
		uploadStatus("↑ Reading clipboard", "#fab387", "")
		var paths []string
		var image bool
		err := retry.Do(ctx, func(err error) bool { return errors.Is(err, clipboard.ErrUnreadable) }, func(attempt, attempts int, err error) {
			pasteLog(cfg.Session.Name, err)
			uploadStatus(fmt.Sprintf("↻ Clipboard busy, attempt %d/%d", attempt, attempts), "#fab387", "")
		}, func() (err error) {
			paths, image, err = clipboard.Read(ctx)
			return err
		})
		if err != nil {
			fail(err)
		}
		err = remote.UploadAttachments(ctx, target.Pane.ID, paths, func(p cloud.AttachmentProgress) {
			text := fmt.Sprintf("↑ Uploading %d/%d (%.1f MiB)", p.Index, p.Total, float64(p.Size)/(1024*1024))
			uploadStatus(text, "#fab387", text+" "+p.Name)
		})
		if image {
			_ = os.Remove(paths[0])
		}
		if err != nil {
			fail(err)
		}
		text := fmt.Sprintf("✓ Uploaded %d", len(paths))
		uploadStatus(text, "#a6e3a1", text+"; paths inserted without submitting")
		return
	default:
		fmt.Fprintf(os.Stderr, "Error: unknown cloud action %s\n", args[0])
		os.Exit(1)
	}
	if _, err := remote.Run(ctx, 20*time.Second, remoteArgs...); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	runSyncCloud(true)
}

// runWorld switches a client between the local and the remote world. The
// remote session appears on the first sync, so a missing one is synced first.
func runWorld(args []string) {
	if len(args) != 2 {
		fmt.Fprintln(os.Stderr, "Usage: agency world <client> <current-session>")
		os.Exit(1)
	}
	cfg := loadConfig()
	ctx := context.Background()
	tc := tmux.NewClient(cfg.Session.Name, "")
	client, target := args[0], cfg.Session.RemoteName()
	if args[1] == target {
		target = cfg.Session.Name
	} else if cfg.Cloud.Host == "" {
		_, _ = tc.Cmd.Run(ctx, "display-message", "-c", client, "No [cloud] host configured")
		return
	} else if _, err := tc.Cmd.Run(ctx, "has-session", "-t", "="+target); err != nil {
		_, _ = ipc.SendMessage(socketPath(cfg.Session.Name), "sync-cloud")
	}
	if _, err := tc.Cmd.Run(ctx, "switch-client", "-c", client, "-t", "="+target); err != nil {
		_, _ = tc.Cmd.Run(ctx, "display-message", "-c", client, "Sky harness unavailable: "+err.Error())
	}
}

// runNewWindow opens a named window with a shell in the given world.
func runNewWindow(args []string) {
	if len(args) < 2 || strings.TrimSpace(args[1]) == "" {
		fmt.Fprintln(os.Stderr, "Usage: agency new-window <session> <name> [dir]")
		os.Exit(1)
	}
	if args[0] == loadConfig().Session.RemoteName() {
		runCloudAct([]string{"new-window", args[1]})
		return
	}
	spawn := []string{"--window", args[1], "--cmd", os.Getenv("SHELL")}
	if len(args) > 2 {
		spawn = append(spawn, args[2])
	}
	runSpawn(spawn)
}

// runCloudView is the viewer pane's process: it stays attached to one remote
// window, reconnects after a dropped link, and exits once the window is gone.
// It never restarts the agent. Before each attach it waits on the daemon,
// which holds every viewer of the device until the shared link is up and the
// device holds the lease, then lets them through a few at a time. As the
// placeholder it draws the sky screen.
func runCloudView(args []string) {
	cfg := loadConfig()
	if len(args) == 0 || args[0] == cloud.Placeholder {
		runSkyScreen(cfg)
		return
	}
	remote := &cloud.Client{Host: cfg.Cloud.Host}
	ctx := context.Background()
	windowID := args[0]
	pane, viewer := os.Getenv("TMUX_PANE"), ""
	if pane != "" {
		viewer = cloud.ViewerKey(cloud.Device(cfg.Session.Name), pane)
	} else {
		pane = "-"
	}
	failed := 0
	for {
		gate, err := ipc.SendMessage(socketPath(cfg.Session.Name), "cloud:gate "+windowID+" "+pane)
		if err != nil {
			failed++
			delay := cloud.Backoff(failed, cloud.Jitter())
			fmt.Printf("\n☁  Agency is not answering (%v). Asking again in %s...\n", err, delay.Round(time.Second))
			time.Sleep(delay)
			continue
		}
		if gate == "gone" {
			fmt.Printf("\n☁  remote pane %s is gone.\n", windowID)
			return
		}
		started := time.Now()
		_ = remote.Attach(ctx, windowID, viewer)
		if time.Since(started) > time.Minute {
			failed = 0
		}
		failed++
		delay := cloud.Backoff(failed, cloud.Jitter())
		fmt.Printf("\n☁  link dropped. Reconnecting in %s...\n", delay.Round(time.Second))
		time.Sleep(delay)
	}
}

// startDaemon brings up the backend. cloud selects the headless profile: a
// tmux server named agency-<session>, the chrome-free cloud.conf, and one
// window per pane.
func startDaemon(cfg *config.Config, cloud bool, controllerPane string) *daemon {
	sessionName := cfg.Session.Name

	// Set up file logging before anything else.
	setupLogging(sessionName)

	// Acquire lock.
	lockFile, err := acquireLock(lockPath(sessionName))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	// Generate tmux config.
	var confPath string
	if cloud {
		if session.PaneBin, err = writePaneBin(paneBinDir()); err != nil {
			log.Printf("Warning: writing the pane shims: %v", err)
		}
		confPath, err = tmux.GenerateCloudConfig(agencyBinPath())
	} else {
		confPath, err = tmux.GenerateConfig(cfg, agencyBinPath())
	}
	if err != nil {
		log.Fatalf("Generating tmux config: %v", err)
	}

	// Create tmux client.
	tc := tmux.NewClient(sessionName, confPath)
	tmuxSocket := ""
	if cloud {
		tmuxSocket = "agency-" + sessionName
		tc.Cmd = &tmux.ExecCommander{SocketName: tmuxSocket}
	}

	// Set up signal handling with double Ctrl+C.
	ctx, cancel := context.WithCancel(context.Background())

	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	signal.Ignore(syscall.SIGHUP)

	go func() {
		<-sigCh // first signal
		cancel()
		<-sigCh // second signal
		os.Exit(1)
	}()

	// Create agent registry.
	registry := agents.NewRegistry(cfg.Agents, cfg.AgentOrder)

	// Create status poller. Status changes light up window names for
	// windows containing panes that wait for input.
	attention := &attentionTracker{tc: tc, last: make(map[string]bool)}
	var poller *status.Poller
	poller = status.NewPoller(tc, func(paneID, agentType, s string) {
		log.Printf("status: %s (%s) → %s", paneID, agentType, s)
		attention.update(ctx, poller.Snapshot())
	})

	// Create session manager.
	mgr := session.NewManager(tc, registry, cfg, poller)
	mgr.WindowPerPane = cloud
	mgr.RemoteIsHuman = cloud
	mgr.IsLemon = isLemon
	if cloud {
		if mgr.Order, err = order.Open(windowOrderPath()); err != nil {
			log.Fatalf("Loading window order: %v", err)
		}
	}
	startDeathLog(mgr, cloud)

	// Check if tmux session already exists (crash recovery).
	if tc.SessionExists(ctx) {
		if err := tc.SourceConfig(ctx); err != nil {
			log.Printf("Warning: reloading tmux config: %v", err)
		}
		log.Printf("Existing tmux session found, adopting orphan panes...")
	} else {
		if cloud {
			// The saved panes belong to a server that is gone; keep them for the restore.
			if _, _, err := manifest.Freeze(manifestPath(sessionName), pendingPath(sessionName), "", false); err != nil {
				log.Printf("Warning: freezing the manifest: %v", err)
			}
		}
		if err := tc.NewSession(ctx); err != nil {
			log.Fatalf("Creating tmux session: %v", err)
		}
		// Another client may have started the server, which then skipped -f.
		if err := tc.SourceConfig(ctx); err != nil {
			log.Printf("Warning: loading tmux config: %v", err)
		}
		if cloud {
			clearSessions(socketPath(sessionName))
		}
	}
	if err := tc.NameFirstWindow(ctx, "control"); err != nil {
		log.Printf("Warning: naming control window: %v", err)
	}
	if controllerPane != "" {
		if err := mgr.MigrateLegacyRoles(ctx, controllerPane); err != nil {
			log.Fatalf("Migrating legacy roles: %v", err)
		}
	}
	// Label all existing panes (initial shell on fresh start, or orphans on recovery).
	if err := mgr.AdoptOrphans(ctx); err != nil {
		log.Fatalf("Adopting panes: %v", err)
	}

	// Start IPC socket server.
	sockPath := socketPath(sessionName)
	var alert func(string)
	if cloud {
		liveManager := newLiveManager(tc, mgr, sockPath)
		mgr.LiveHandler, alert = liveManager.Handle, liveManager.Alert
	}
	handler, attachBudget := admissionHandler(ctx, cfg, cloud, tc, mgr)
	srv := ipc.NewServer(sockPath, handler)
	attachBudget(srv)
	var writer *manifest.Writer
	if cloud {
		writer = &manifest.Writer{
			Path: manifestPath(sessionName), PendingPath: pendingPath(sessionName), Session: sessionName,
			Source: tc, SessionFile: restore.SessionFile(sockPath),
		}
		srv.OnChange = writer.Poke
	}
	if err := srv.Start(); err != nil {
		log.Fatalf("Starting socket server: %v", err)
	}

	// Set AGENCY_SOCKET in the tmux session environment.
	setupEnv := func(ctx context.Context) {
		if err := tc.SetEnv(ctx, "AGENCY_SOCKET", sockPath); err != nil {
			log.Printf("Warning: setting AGENCY_SOCKET: %v", err)
		}
		if tmuxSocket != "" {
			if err := tc.SetEnv(ctx, "AGENCY_TMUX_SOCKET", tmuxSocket); err != nil {
				log.Printf("Warning: setting AGENCY_TMUX_SOCKET: %v", err)
			}
		}
	}
	setupEnv(ctx)

	dumpProfilesOnSignal(ctx)

	// Start status poller.
	go poller.Run(ctx)

	// Prune panes that die outside agency (crashes, /quit) so the poller
	// stops polling them and spawn limits stay accurate.
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				removed, err := mgr.PruneDead(ctx)
				if err != nil {
					continue
				}
				for _, id := range removed {
					log.Printf("pruned dead pane %s", id)
				}
				if len(removed) > 0 {
					writer.Poke()
				}
				if len(removed) > 0 {
					attention.update(ctx, poller.Snapshot())
				}
			}
		}
	}()

	if cloud {
		go writer.Run(ctx)
		rec := &recovery{tc: tc, mgr: mgr, socket: sockPath, alert: alert, setup: setupEnv, restored: writer.Poke}
		go rec.resume(ctx)
		go rec.watch(ctx)
	}

	if !cloud && cfg.Cloud.Host != "" {
		mgr.Link = newCloudLink(sessionName)
		go watchCloud(ctx, mgr, mgr.Link, cfg.Cloud.Host)
	}

	return &daemon{ctx: ctx, cancel: cancel, tc: tc, close: func() {
		cancel()
		srv.Close()
		lockFile.Close()
		os.Remove(lockPath(sessionName))
	}}
}

// attentionTracker mirrors waiting-pane state onto @agency_attention window
// options so the status bar can highlight windows that need input.
type attentionTracker struct {
	tc   *tmux.Client
	mu   sync.Mutex
	last map[string]bool // window id → attention currently set
}

func (a *attentionTracker) update(ctx context.Context, statuses map[string]string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	panes, err := a.tc.ListPanes(ctx)
	if err != nil {
		return
	}
	waiting := make(map[string]bool)
	sample := make(map[string]string) // window id → any pane ID in it
	for _, p := range panes {
		if _, ok := sample[p.WindowID]; !ok {
			sample[p.WindowID] = p.ID
		}
		if statuses[p.ID] == status.StatusWaiting {
			waiting[p.WindowID] = true
		}
	}
	for id, paneID := range sample {
		if a.last[id] == waiting[id] {
			continue
		}
		val := ""
		if waiting[id] {
			val = "1"
		}
		if err := a.tc.SetWindowOption(ctx, paneID, "@agency_attention", val); err == nil {
			a.last[id] = waiting[id]
		}
	}
}

func runSpawn(args []string) {
	cfg := loadConfig()
	sockPath := socketPath(cfg.Session.Name)

	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: agency spawn [--window name [--index n]] [--role manager|worker] [--label task] [--prompt text] <agent|--cmd> [dir]")
		os.Exit(1)
	}

	windowName := ""
	index := 0
	role := ""
	label := ""
	prompt := ""
	for len(args) > 0 && strings.HasPrefix(args[0], "--") && args[0] != "--cmd" {
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Error: spawn option needs a value")
			os.Exit(1)
		}
		switch args[0] {
		case "--window":
			windowName = args[1]
		case "--index":
			n, err := strconv.Atoi(args[1])
			if err != nil || n < 1 {
				fmt.Fprintln(os.Stderr, "Error: --index must be a window index from 1")
				os.Exit(1)
			}
			index = n
		case "--label":
			label = args[1]
		case "--prompt":
			prompt = args[1]
		case "--role":
			parsed, err := control.ParseRole(args[1])
			if err != nil || parsed == control.RoleController {
				fmt.Fprintln(os.Stderr, "Error: role must be manager or worker")
				os.Exit(1)
			}
			role = string(parsed)
		default:
			fmt.Fprintf(os.Stderr, "Error: unknown spawn option %s\n", args[0])
			os.Exit(1)
		}
		args = args[2:]
	}
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Error: agent or command is required")
		os.Exit(1)
	}
	if index > 0 && windowName == "" {
		fmt.Fprintln(os.Stderr, "Error: --index needs --window")
		os.Exit(1)
	}

	var msgs []string
	if args[0] == "--cmd" {
		if prompt != "" {
			fmt.Fprintln(os.Stderr, "Error: --prompt needs an agent, not --cmd")
			os.Exit(1)
		}
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: agency spawn --cmd \"command\" [dir]")
			os.Exit(1)
		}
		command, dir := extractDirArg(args[1:])
		msgs = []string{spawnCommandMessage(windowName, role, strings.Join(command, " "), dir, label)}
	} else {
		name := args[0]
		dirs := args[1:]
		if len(dirs) == 0 {
			dirs = []string{currentDir()}
		}
		for _, dir := range dirs {
			abs, ok := resolveDir(dir)
			if !ok {
				continue
			}
			msgs = append(msgs, spawnAgentMessage(windowName, role, name, abs, label, prompt))
		}
		if len(msgs) == 0 {
			fmt.Fprintln(os.Stderr, "Error: no valid directories to spawn in")
			os.Exit(1)
		}
	}

	for _, msg := range msgs {
		resp, err := ipc.SendMessage(sockPath, msg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\nIs agency running? Try: agency\n", err)
			os.Exit(1)
		}
		if strings.HasPrefix(resp, "error: ") {
			fmt.Fprintf(os.Stderr, "Error: %s\n", strings.TrimPrefix(resp, "error: "))
			os.Exit(1)
		}
		fmt.Println(resp)
		// A queued spawn opens its window later, at the end.
		if index > 0 && !strings.HasPrefix(resp, ipc.QueuedPrefix) {
			payload, _ := json.Marshal(moveWindowPayload{Target: windowName, Index: index})
			resp, err := ipc.SendMessage(sockPath, "move-window:"+string(payload))
			if err == nil && resp != "ok" {
				err = errors.New(strings.TrimPrefix(resp, "error: "))
			}
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error: placing window %s at %d: %v\n", windowName, index, err)
				os.Exit(1)
			}
			index = 0
		}
	}
}

func labelMessage(args []string) (string, bool, error) {
	payload := struct {
		Pane  string  `json:"pane,omitempty"`
		Label *string `json:"label,omitempty"`
	}{}
	ifEmpty := len(args) > 0 && args[0] == "--if-empty"
	if ifEmpty {
		args = args[1:]
		if len(args) != 2 || args[0] != "--" {
			return "", false, fmt.Errorf("usage: agency label --if-empty -- 'Task name'")
		}
	}
	if len(args) >= 2 && args[0] == "--pane" && strings.HasPrefix(args[1], "%") {
		payload.Pane = args[1]
		args = args[2:]
	}
	if len(args) > 0 {
		if len(args) != 2 || args[0] != "--" {
			return "", false, fmt.Errorf("usage: agency label [--pane %%N] [-- 'New label']")
		}
		if err := control.ValidateTaskLabel(args[1], false); err != nil {
			return "", false, err
		}
		payload.Label = &args[1]
	}
	data, _ := json.Marshal(payload)
	if ifEmpty {
		return "label-if-empty:" + string(data), false, nil
	}
	return "label:" + string(data), payload.Label != nil, nil
}

func runLabel(args []string) {
	message, write, err := labelMessage(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	cfg := loadConfig()
	resp, err := ipc.SendMessage(socketPath(cfg.Session.Name), message)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if strings.HasPrefix(resp, "error:") {
		fmt.Fprintln(os.Stderr, resp)
		os.Exit(1)
	}
	var label string
	if err := json.Unmarshal([]byte(resp), &label); err != nil {
		fmt.Fprintln(os.Stderr, "Agency daemon does not support pane labels. Relaunch Agency.")
		os.Exit(1)
	}
	if !write && label != "" {
		fmt.Println(label)
	}
}

func runWhoAmI(args []string) {
	cfg := loadConfig()
	resp, err := ipc.SendMessage(socketPath(cfg.Session.Name), "whoami")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if strings.HasPrefix(resp, "error:") {
		fmt.Fprintln(os.Stderr, resp)
		os.Exit(1)
	}
	if len(args) > 0 && args[0] == "--role" {
		var requester control.Requester
		if err := json.Unmarshal([]byte(resp), &requester); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(requester.Role)
		return
	}
	fmt.Println(resp)
}

func runCapabilities() {
	cfg := loadConfig()
	resp, err := ipc.SendMessage(socketPath(cfg.Session.Name), "capabilities")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Agency daemon unavailable: %v\n", err)
		os.Exit(1)
	}
	var capabilities control.Capabilities
	if err := json.Unmarshal([]byte(resp), &capabilities); err != nil || capabilities.Protocol != 1 {
		fmt.Fprintln(os.Stderr, "Agency daemon is outdated. Relaunch Agency without killing the tmux session.")
		os.Exit(1)
	}
	fmt.Println(resp)
}

func runReplace(args []string) {
	message := "replace"
	if len(args) > 0 {
		if args[0] != "--cmd" || len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: agency replace [--cmd \"command\" dir]")
			os.Exit(1)
		}
		command, dir := extractDirArg(args[1:])
		payload, _ := json.Marshal(struct {
			Command string `json:"command,omitempty"`
			Dir     string `json:"dir,omitempty"`
		}{Command: strings.Join(command, " "), Dir: dir})
		message += ":" + string(payload)
	}
	cfg := loadConfig()
	resp, err := ipc.SendMessage(socketPath(cfg.Session.Name), message)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if strings.HasPrefix(resp, "error:") {
		fmt.Fprintln(os.Stderr, resp)
		os.Exit(1)
	}
	fmt.Println(resp)
}

func runRequestPromotion(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: agency request-promotion <reason>")
		os.Exit(1)
	}
	payload, _ := json.Marshal(struct {
		Reason string `json:"reason"`
	}{Reason: strings.Join(args, " ")})
	cfg := loadConfig()
	resp, err := ipc.SendMessage(socketPath(cfg.Session.Name), "promotion-request:"+string(payload))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if resp != "ok" {
		fmt.Fprintf(os.Stderr, "Error: %s\n", resp)
		os.Exit(1)
	}
}

// runReparent is `agency reparent <pane> <new-parent>`, for Lemon.
func runReparent(args []string) {
	if len(args) != 2 {
		fmt.Fprintln(os.Stderr, "Usage: agency reparent <pane-id> <new-parent-id>")
		os.Exit(1)
	}
	payload, _ := json.Marshal(control.Reparent{Pane: args[0], Parent: args[1]})
	resp, err := ipc.SendMessage(socketPath(loadConfig().Session.Name), "reparent:"+string(payload))
	if err != nil || resp != "ok" {
		fmt.Fprintf(os.Stderr, "Error: %v %s\n", err, resp)
		os.Exit(1)
	}
}

func runApprovePromotion(args []string) {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "Usage: agency approve-promotion <pane-id>")
		os.Exit(1)
	}
	cfg := loadConfig()
	resp, err := ipc.SendMessage(socketPath(cfg.Session.Name), "promotion-approve:"+args[0])
	message := fmt.Sprintf("Pane %s promoted to manager. Pi refreshes tools on the next prompt.", args[0])
	if err != nil {
		message = fmt.Sprintf("Promotion failed: %v", err)
	} else if resp != "ok" {
		message = "Promotion failed: " + resp
	}
	tc := tmux.NewClient(cfg.Session.Name, "")
	_ = tc.DisplayMessage(context.Background(), args[0], message)
	if err != nil || resp != "ok" {
		fmt.Fprintln(os.Stderr, message)
		os.Exit(1)
	}
}

func runSpawnDialog(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: agency spawn-dialog <agent> [default-dir]")
		os.Exit(1)
	}
	agentName := args[0]
	// Popups opened from a viewer pane carry the remote window; the directory
	// is the remote pane's, so there is nothing to pick locally.
	if window := os.Getenv("AGENCY_CLOUD_WINDOW"); window != "" {
		runCloudAct([]string{"spawn", window, agentName})
		return
	}
	defaultDir := ""
	if len(args) >= 2 {
		defaultDir = args[1]
	}
	if defaultDir == "" {
		defaultDir = currentDir()
	}
	bin := agencyBinPath()
	if err := palette.RunSpawnDialog(agentName, bin, defaultDir); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

type spawnPayload struct {
	Window  string `json:"window,omitempty"`
	Agent   string `json:"agent,omitempty"`
	Command string `json:"command,omitempty"`
	Dir     string `json:"dir,omitempty"`
	Role    string `json:"role,omitempty"`
	Label   string `json:"label,omitempty"`
	Prompt  string `json:"prompt,omitempty"`
}

type sendPayload struct {
	Pane  string `json:"pane"`
	Text  string `json:"text"`
	Enter bool   `json:"enter"`
	Again bool   `json:"again,omitempty"`
}

type movePayload struct {
	Pane   string `json:"pane"`
	Window string `json:"window"`
}

type renameWindowPayload struct {
	Target string `json:"target"`
	Name   string `json:"name"`
}

type moveWindowPayload struct {
	Target string `json:"target"`
	Index  int    `json:"index"`
}

func spawnAgentMessage(windowName, role, name, dir, label, prompt string) string {
	if windowName == "" && role == "" && label == "" && prompt == "" {
		return "spawn:" + name + dirSuffix(dir)
	}
	payload, _ := json.Marshal(spawnPayload{Window: windowName, Agent: name, Dir: dir, Role: role, Label: label, Prompt: prompt})
	if windowName == "" {
		return "spawn-role:" + string(payload)
	}
	return "spawn-window:" + string(payload)
}

func spawnCommandMessage(windowName, role, command, dir, label string) string {
	if windowName == "" && role == "" && label == "" {
		return "spawn:cmd:" + command + dirSuffix(dir)
	}
	payload, _ := json.Marshal(spawnPayload{Window: windowName, Command: command, Dir: dir, Role: role, Label: label})
	if windowName == "" {
		return "spawn-role:" + string(payload)
	}
	return "spawn-window:" + string(payload)
}

// dirSuffix returns the @/path IPC suffix for a directory, or empty string.
func dirSuffix(dir string) string {
	if dir == "" {
		return ""
	}
	return "@" + dir
}

// currentDir returns the working directory, or empty string on error.
func currentDir() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	return dir
}

// resolveDir resolves a path to an absolute directory path.
// Returns the absolute path and true, or warns and returns false if the path
// is not a directory or doesn't exist.
func resolveDir(path string) (string, bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: skipping %q: %v\n", path, err)
		return "", false
	}
	info, err := os.Stat(abs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: skipping %q: %v\n", path, err)
		return "", false
	}
	if !info.IsDir() {
		fmt.Fprintf(os.Stderr, "Warning: skipping %q: not a directory\n", path)
		return "", false
	}
	return abs, true
}

// extractDirArg checks if the last argument in a --cmd invocation is an absolute
// path (the directory). Returns the command args and the dir separately.
func extractDirArg(args []string) (command []string, dir string) {
	if len(args) >= 2 && strings.HasPrefix(args[len(args)-1], "/") {
		return args[:len(args)-1], args[len(args)-1]
	}
	return args, currentDir()
}

func runSend(args []string) {
	enter, again := true, false
	for len(args) > 0 && (args[0] == "--no-enter" || args[0] == "--again") {
		enter = enter && args[0] != "--no-enter"
		again = again || args[0] == "--again"
		args = args[1:]
	}
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "Usage: agency send [--no-enter] [--again] <pane-id> <text>")
		os.Exit(1)
	}
	payload, _ := json.Marshal(sendPayload{Pane: args[0], Text: strings.Join(args[1:], " "), Enter: enter, Again: again})
	cfg := loadConfig()
	resp, err := ipc.SendMessage(socketPath(cfg.Session.Name), "send:"+string(payload))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if at, ok := strings.CutPrefix(resp, ipc.AlreadySent); ok {
		if t, err := time.Parse(time.RFC3339, at); err == nil {
			at = t.Local().Format("15:04:05")
		}
		fmt.Printf("Already delivered to %s at %s; not sent again. Pass --again to send the identical text twice.\n", args[0], at)
		return
	}
	if resp != "ok" {
		fmt.Fprintf(os.Stderr, "Error: %s\n", resp)
		os.Exit(1)
	}
}

// runInterrupt presses Escape in a pane, which stops Pi's running turn.
func runInterrupt(sessionName string, args []string) {
	if len(args) != 1 || !regexp.MustCompile(`^%[0-9]+$`).MatchString(args[0]) {
		fmt.Fprintln(os.Stderr, "Usage: agency cloud interrupt <pane-id>")
		os.Exit(1)
	}
	if _, err := tmux.NewClient(sessionName, "").Cmd.Run(context.Background(), "send-keys", "-t", args[0], "Escape"); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func runCapture(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: agency capture <pane-id> [lines]")
		os.Exit(1)
	}
	lines := 200
	if len(args) >= 2 {
		if _, err := fmt.Sscanf(args[1], "%d", &lines); err != nil || lines <= 0 {
			fmt.Fprintln(os.Stderr, "Error: lines must be a positive integer")
			os.Exit(1)
		}
	}
	cfg := loadConfig()
	tc := tmux.NewClient(cfg.Session.Name, "")
	out, err := tc.CapturePaneContent(context.Background(), args[0], lines)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(out)
}

func runKill(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: agency kill <pane-id> or agency kill --window <name>")
		os.Exit(1)
	}
	cfg := loadConfig()
	message := "kill:" + args[0]
	if args[0] == "--window" {
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: agency kill --window <name>")
			os.Exit(1)
		}
		if agencyRole() == "worker" {
			fmt.Fprintln(os.Stderr, "Error: worker panes cannot kill windows")
			os.Exit(1)
		}
		message = "kill-window:" + args[1]
	} else if agencyRole() == "worker" && os.Getenv("TMUX_PANE") != args[0] {
		fmt.Fprintln(os.Stderr, "Error: worker panes may only kill their own pane")
		os.Exit(1)
	}
	resp, err := ipc.SendMessage(socketPath(cfg.Session.Name), message)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if resp != "ok" {
		fmt.Fprintf(os.Stderr, "Error: %s\n", resp)
		os.Exit(1)
	}
}

func runMove(args []string) {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "Usage: agency move <pane-id> <window-name>")
		os.Exit(1)
	}
	if agencyRole() == "worker" && os.Getenv("TMUX_PANE") != args[0] {
		fmt.Fprintln(os.Stderr, "Error: worker panes may only move their own pane")
		os.Exit(1)
	}
	window := strings.Join(args[1:], " ")
	payload, _ := json.Marshal(movePayload{Pane: args[0], Window: window})
	cfg := loadConfig()
	resp, err := ipc.SendMessage(socketPath(cfg.Session.Name), "move:"+string(payload))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if resp != "ok" {
		fmt.Fprintf(os.Stderr, "Error: %s\n", resp)
		os.Exit(1)
	}
	fmt.Printf("moved %s to window %s\n", args[0], window)
}

func runRenameWindow(args []string) {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "Usage: agency rename-window <target> <name>")
		os.Exit(1)
	}
	payload, _ := json.Marshal(renameWindowPayload{Target: args[0], Name: strings.Join(args[1:], " ")})
	cfg := loadConfig()
	resp, err := ipc.SendMessage(socketPath(cfg.Session.Name), "rename-window:"+string(payload))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if resp != "ok" {
		fmt.Fprintf(os.Stderr, "Error: %s\n", resp)
		os.Exit(1)
	}
	fmt.Printf("renamed window %s to %s\n", args[0], strings.Join(args[1:], " "))
}

func runMoveWindow(args []string) {
	if len(args) != 2 {
		fmt.Fprintln(os.Stderr, "Usage: agency move-window <target> <index>")
		os.Exit(1)
	}
	index, err := strconv.Atoi(args[1])
	if err != nil || index < 0 {
		fmt.Fprintln(os.Stderr, "Usage: agency move-window <target> <index>")
		os.Exit(1)
	}
	payload, _ := json.Marshal(moveWindowPayload{Target: args[0], Index: index})
	cfg := loadConfig()
	resp, err := ipc.SendMessage(socketPath(cfg.Session.Name), "move-window:"+string(payload))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if resp != "ok" {
		fmt.Fprintf(os.Stderr, "Error: %s\n", resp)
		os.Exit(1)
	}
	fmt.Printf("moved window %s to index %d\n", args[0], index)
}

func runWindowOrder(args []string) {
	payload := "[]"
	if len(args) == 1 {
		payload = args[0]
	} else if len(args) > 1 {
		fmt.Fprintln(os.Stderr, "Usage: agency window-order [moves-json]")
		os.Exit(1)
	}
	cfg := loadConfig()
	resp, err := ipc.SendMessage(socketPath(cfg.Session.Name), "window-order:"+payload)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if strings.HasPrefix(resp, "error:") {
		fmt.Fprintln(os.Stderr, resp)
		os.Exit(1)
	}
	fmt.Println(resp)
}

// runWindowMoved is the window-linked hook. One move links every window
// again, so a burst shares one trailing report.
func runWindowMoved() {
	cfg := loadConfig()
	_, err := coalesce.Run(filepath.Join(os.TempDir(), "agency-window-moved-"+cfg.Session.Name), func() error {
		resp, err := ipc.SendMessage(socketPath(cfg.Session.Name), "window-moved")
		if err == nil && strings.HasPrefix(resp, "error:") {
			err = errors.New(resp)
		}
		return err
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func runKillAll() {
	if agencyRole() == "worker" {
		fmt.Fprintln(os.Stderr, "Error: worker panes cannot kill all panes")
		os.Exit(1)
	}
	cfg := loadConfig()
	// Kill all is done via the session manager. For now, use tmux directly.
	tc := tmux.NewClient(cfg.Session.Name, "")
	ctx := context.Background()
	panes, err := tc.ListPanes(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error listing panes: %v\n", err)
		os.Exit(1)
	}
	for _, pane := range panes {
		resp, err := ipc.SendMessage(socketPath(cfg.Session.Name), "kill:"+pane.ID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error killing %s: %v\n", pane.ID, err)
		} else if resp != "ok" {
			fmt.Fprintf(os.Stderr, "Error killing %s: %s\n", pane.ID, resp)
		}
	}
}

func agencyRole() string {
	if role := os.Getenv("AGENCY_ROLE"); role != "" {
		return role
	}
	return "manager"
}

func runList(args []string) {
	cfg := loadConfig()
	tc := tmux.NewClient(cfg.Session.Name, "")
	ctx := context.Background()
	panes, err := tc.ListPanes(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	// On the headless server a pane's window is its group, as the sky harness
	// shows it, and viewer sessions repeat every pane. The window index stays
	// unlisted; earth's sync attaches viewers by window id.
	headless := os.Getenv("AGENCY_TMUX_SOCKET") != ""
	if headless {
		own := panes[:0]
		for _, pane := range panes {
			if pane.Session == cfg.Session.Name {
				pane.WindowName = cloud.Group(pane)
				own = append(own, pane)
			}
		}
		panes = own
	}

	if listAsJSON(args) {
		type bridgedPane struct {
			tmux.PaneInfo
			WindowIndex *int `json:"windowIndex,omitempty"`
			Bridge      bool `json:"bridge"`
		}
		listed := make([]bridgedPane, 0, len(panes))
		for _, pane := range panes {
			entry := bridgedPane{PaneInfo: pane, Bridge: bridgeListening(socketPath(cfg.Session.Name), pane.ID)}
			if !headless {
				entry.WindowIndex = &pane.WindowIndex
			}
			listed = append(listed, entry)
		}
		if err := json.NewEncoder(os.Stdout).Encode(listed); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	registry := agents.NewRegistry(cfg.Agents, cfg.AgentOrder)
	if len(panes) == 0 {
		fmt.Println("No panes.")
		return
	}

	for _, pane := range panes {
		agentType := registry.DetectType(pane.Command)
		icon := ""
		if agentType != "" {
			if agent, ok := registry.Get(agentType); ok {
				icon = agent.Icon + " "
			}
		}
		active := ""
		if pane.Active {
			active = " *"
		}
		window := pane.WindowName
		if window != "" {
			window += " "
		}
		fmt.Printf("  %s  %s%s%s  %s%s\n", pane.ID, window, icon, pane.Command, pane.CWD, active)
	}
}

func bridgeListening(daemonSocket, paneID string) bool {
	path, err := ipc.BridgePath(daemonSocket, paneID)
	if err != nil {
		return false
	}
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSocket != 0
}

func listAsJSON(args []string) bool {
	if len(args) > 0 && args[0] == "--json" {
		return true
	}
	info, err := os.Stdout.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice == 0
}

func runLayout(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: agency layout <tiled|columns|rows|main-vertical>")
		os.Exit(1)
	}
	cfg := loadConfig()
	resp, err := ipc.SendMessage(socketPath(cfg.Session.Name), "layout:"+args[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if resp != "ok" {
		fmt.Fprintf(os.Stderr, "Error: %s\n", resp)
		os.Exit(1)
	}
}

func runBroadcastDialog() {
	agencyBin, _ := os.Executable()
	if agencyBin == "" {
		agencyBin = "agency"
	}
	if err := palette.RunBroadcastDialog(agencyBin); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func runBroadcastKeys(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: agency broadcast-keys <text>")
		os.Exit(1)
	}
	text := strings.Join(args, " ")
	cfg := loadConfig()
	resp, err := ipc.SendMessage(socketPath(cfg.Session.Name), "broadcast-keys:"+text)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if resp != "ok" {
		fmt.Fprintf(os.Stderr, "Error: %s\n", resp)
		os.Exit(1)
	}
}

// runVisibility is what tmux hooks call when the windows on screen change or
// a terminal takes focus.
func runVisibility(message string) {
	cfg := loadConfig()
	resp, err := ipc.SendMessage(socketPath(cfg.Session.Name), message)
	if err != nil || resp != "ok" {
		os.Exit(0)
	}
}

func runRelayout() {
	cfg := loadConfig()
	resp, err := ipc.SendMessage(socketPath(cfg.Session.Name), "relayout")
	if err != nil {
		// Silently fail — this is called from tmux hooks and agency may not be running.
		os.Exit(0)
	}
	if resp != "ok" {
		os.Exit(1)
	}
}

func runAttach() {
	cfg := loadConfig()
	confDir, err := os.UserConfigDir()
	confPath := ""
	if err == nil {
		confPath = filepath.Join(confDir, "agency", "tmux.conf")
		if _, statErr := os.Stat(confPath); statErr != nil {
			confPath = ""
		}
	}
	tc := tmux.NewClient(cfg.Session.Name, confPath)
	ctx := context.Background()
	if !tc.SessionExists(ctx) {
		fmt.Fprintln(os.Stderr, "No agency session running. Start one with: agency")
		os.Exit(1)
	}
	if err := tc.Attach(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "Error attaching: %v\n", err)
		os.Exit(1)
	}
}

func runConfig() {
	cfg := loadConfig()
	fmt.Printf("Session: %s\n", cfg.Session.Name)
	fmt.Printf("Layout:  %s\n", cfg.Session.DefaultLayout)
	fmt.Printf("Theme:\n")
	fmt.Printf("  Active border:   %s\n", cfg.Theme.ActiveBorder)
	fmt.Printf("  Inactive border: %s\n", cfg.Theme.InactiveBorder)
	fmt.Printf("  Status BG:       %s\n", cfg.Theme.StatusBG)
	fmt.Printf("  Status FG:       %s\n", cfg.Theme.StatusFG)
	fmt.Printf("Agents:\n")
	for _, name := range cfg.AgentOrder {
		agent := cfg.Agents[name]
		fmt.Printf("  %s %s: %s\n", agent.Icon, name, agent.Command)
	}
}

func runLogs() {
	cfg := loadConfig()
	path := logPath(cfg.Session.Name)
	fmt.Println(path)
}

// runDebugMouse instruments the live tmux session's click bindings with
// timestamped logging so dropped mouse-down events (e.g. ghostty#11342) can
// be counted. "agency debug-mouse off" restores the normal bindings.
func runDebugMouse(args []string) {
	cfg := loadConfig()
	ctx := context.Background()
	tc := tmux.NewClient(cfg.Session.Name, "")
	logFile := fmt.Sprintf("/tmp/agency-mouse-%s.log", cfg.Session.Name)

	if len(args) > 0 && args[0] == "off" {
		// Restore the default down binding and agency's up fallback.
		if _, err := tc.Cmd.Run(ctx, "bind", "-T", "root", "MouseDown1Pane", "select-pane -t = ; send-keys -M"); err != nil {
			log.Fatalf("restoring MouseDown1Pane: %v", err)
		}
		if _, err := tc.Cmd.Run(ctx, "bind", "-T", "root", "MouseUp1Pane", tmux.MouseUpPaneFallback); err != nil {
			log.Fatalf("restoring MouseUp1Pane: %v", err)
		}
		fmt.Println("Mouse debug logging off.")
		return
	}

	logPart := func(event string) string {
		return fmt.Sprintf(`run-shell -b 'echo "$(date +%%H:%%M:%%S.%%3N) %s pane=#{mouse_pane} x=#{mouse_x} y=#{mouse_y} active=#{pane_id}" >> %s'`, event, logFile)
	}
	down := logPart("down1") + " ; select-pane -t = ; send-keys -M"
	up := logPart("up1") + " ; " + tmux.MouseUpPaneFallback
	if _, err := tc.Cmd.Run(ctx, "bind", "-T", "root", "MouseDown1Pane", down); err != nil {
		log.Fatalf("binding MouseDown1Pane: %v", err)
	}
	if _, err := tc.Cmd.Run(ctx, "bind", "-T", "root", "MouseUp1Pane", up); err != nil {
		log.Fatalf("binding MouseUp1Pane: %v", err)
	}
	fmt.Printf("Mouse debug logging on. Click around, then:\n  tail -f %s\nEach click should log one down1 and one up1. Missing down1 lines = the terminal dropped the press.\nDisable with: agency debug-mouse off\n", logFile)
}

func runPalette() {
	cfg := loadConfig()
	registry := agents.NewRegistry(cfg.Agents, cfg.AgentOrder)
	bin := agencyBinPath()
	if err := palette.Run(registry, bin); err != nil {
		fmt.Fprintf(os.Stderr, "Palette error: %v\n", err)
		os.Exit(1)
	}
}
