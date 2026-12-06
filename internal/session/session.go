package session

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/lemonsaurus/agency/internal/agents"
	"github.com/lemonsaurus/agency/internal/cloud"
	"github.com/lemonsaurus/agency/internal/config"
	"github.com/lemonsaurus/agency/internal/control"
	"github.com/lemonsaurus/agency/internal/deaths"
	"github.com/lemonsaurus/agency/internal/layout"
	"github.com/lemonsaurus/agency/internal/order"
	"github.com/lemonsaurus/agency/internal/status"
	"github.com/lemonsaurus/agency/internal/tmux"
)

// paneColors is a curated palette of vibrant but soft colors. Each new pane
// gets the next color in sequence, cycling back after 12.
var paneColors = []string{
	"#89b4fa", // blue
	"#a6e3a1", // green
	"#fab387", // peach
	"#f38ba8", // red
	"#cba6f7", // mauve
	"#94e2d5", // teal
	"#f9e2af", // yellow
	"#89dceb", // sky
	"#f5c2e7", // pink
	"#b4befe", // lavender
	"#eba0ac", // maroon
	"#74c7ec", // sapphire
}

// TrackedPane holds state for a single managed pane.
type TrackedPane struct {
	PaneID           string
	WindowName       string
	AgentType        string // empty for custom commands
	AgentName        string // display name like "🔒 claudejail@myproject"
	Command          string
	Status           string
	Role             control.Role
	ParentID         string
	RootID           string
	PendingPromotion string
	TaskLabel        string
}

// Manager tracks panes, handles spawn/kill, and satisfies ipc.Handler.
type Manager struct {
	mu       sync.Mutex
	tmux     *tmux.Client
	remote   *tmux.Client // the remote world: cloud viewers on the same tmux server
	registry *agents.Registry
	cfg      *config.Config
	poller   *status.Poller
	cloud    cloudClient

	panes          map[string]*TrackedPane // keyed by pane ID
	counters       map[string]int          // instance counters per agent type (fallback when no dir)
	colorIndex     int                     // cycles through paneColors
	currentLayout  string                  // last applied layout name (for relayout)
	processLineage func(pid int) map[int]bool
	origins        origins // where a process outside the panes came from
	pids           *pidCache

	shownMu   sync.Mutex
	shownSink func(line string) // sends the host a shown set; nil without a host link
	shownLine string            // the last set sent
	focused   int64             // Unix ms a terminal of this device last took focus

	// WindowPerPane gives every spawn its own window, named after the pane
	// label. The headless cloud server runs this way so viewers can attach
	// to exactly one agent. Window names given to spawn, move, and
	// rename-window become the @agency_group that viewers are grouped by, and
	// kill --window kills a whole group.
	WindowPerPane bool
	// LiveHandler serves the phone's voice requests; nil until the daemon wires it.
	LiveHandler func(ctx context.Context, payload string) (string, error)
	// RemoteIsHuman grants human authority to requests from a remote SSH
	// login, which on the cloud box only Lemon's keys open, and to nothing
	// else outside the panes: not tmux's own jobs, which any pane can start
	// with run-shell, nor systemd units, cron jobs or a login from the box.
	RemoteIsHuman bool
	// IsLemon replaces the remote-login check; nil uses it.
	IsLemon func(pid int) error
	// Deaths records kills, handoffs, and vanished panes; nil records nothing.
	Deaths *deaths.Log
	// Link is this device's connection to the cloud host; nil without one.
	Link *cloud.Link
	// Order is the sky box's window order, which every device follows; nil
	// off the box.
	Order *order.Store

	skyBase   []string          // the box's order this device last arranged to; nil until then
	skyGroups map[string]string // remote window id → its group, as of the last sync
}

// NewManager creates a session manager.
func NewManager(tmuxClient *tmux.Client, registry *agents.Registry, cfg *config.Config, poller *status.Poller) *Manager {
	m := &Manager{
		tmux:           tmuxClient,
		remote:         &tmux.Client{Cmd: tmuxClient.Cmd, SessionName: cfg.Session.RemoteName()},
		registry:       registry,
		cfg:            cfg,
		poller:         poller,
		cloud:          &cloud.Client{Host: cfg.Cloud.Host},
		panes:          make(map[string]*TrackedPane),
		counters:       make(map[string]int),
		processLineage: processLineage,
		origins:        hostOrigins,
	}
	m.pids = &pidCache{list: func(ctx context.Context) ([]tmux.PaneInfo, error) { return m.tmux.PanePIDs(ctx) }}
	return m
}

// Live forwards voice requests from the phone to the live manager.
func (m *Manager) Live(ctx context.Context, payload string) (string, error) {
	if m.LiveHandler == nil {
		return "", fmt.Errorf("voice is not available on this server")
	}
	return m.LiveHandler(ctx, payload)
}

// SpawnAgent spawns a new pane running the named agent and returns its pane
// id. A nonempty prompt is the agent's first message.
func (m *Manager) SpawnAgent(ctx context.Context, requester control.Requester, role control.Role, name, dir, label, prompt string) (string, error) {
	agent, ok := m.registry.Get(name)
	if !ok {
		return "", fmt.Errorf("unknown agent type: %q", name)
	}
	return m.spawnPane(ctx, requester, role, "", name, agent.Command, dir, label, prompt)
}

func (m *Manager) SpawnAgentWindow(ctx context.Context, requester control.Requester, role control.Role, windowName, name, dir, label, prompt string) (string, error) {
	agent, ok := m.registry.Get(name)
	if !ok {
		return "", fmt.Errorf("unknown agent type: %q", name)
	}
	return m.spawnPane(ctx, requester, role, windowName, name, agent.Command, dir, label, prompt)
}

// SpawnCommand spawns a pane running an arbitrary command and returns its pane id.
func (m *Manager) SpawnCommand(ctx context.Context, requester control.Requester, role control.Role, command, dir, label string) (string, error) {
	return m.spawnPane(ctx, requester, role, "", "", command, dir, label, "")
}

func (m *Manager) SpawnCommandWindow(ctx context.Context, requester control.Requester, role control.Role, windowName, command, dir, label string) (string, error) {
	return m.spawnPane(ctx, requester, role, windowName, "", command, dir, label, "")
}

// maxPaneCommand is what fits in one tmux command message (16 KiB) beside the
// target, name and directory.
const maxPaneCommand = 15000

func (m *Manager) spawnPane(ctx context.Context, requester control.Requester, role control.Role, windowName, agentType, command, dir, label, prompt string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := control.ValidateTaskLabel(label, !requester.Human); err != nil {
		return "", err
	}
	if err := validateWindowName(windowName); err != nil {
		return "", err
	}
	if err := m.checkSpawnLimit(requester, role); err != nil {
		return "", err
	}
	parentID := requester.PaneID
	rootID := requester.RootID
	if role == control.RoleController {
		parentID = ""
		rootID = ""
	} else if rootID == "" {
		rootID = requester.PaneID
	}
	launch := command
	if prompt != "" {
		// The prompt rides only on this launch; respawns rerun the bare command.
		launch += " '" + strings.ReplaceAll(prompt, "'", `'\''`) + "'"
	}
	spawnCommand := roleCommand(launch, role, parentID, rootID)
	if len(spawnCommand) > maxPaneCommand {
		return "", fmt.Errorf("prompt is too long: the pane command is %d bytes and tmux carries at most %d", len(spawnCommand), maxPaneCommand)
	}
	displayName := m.displayName(agentType, command, dir)

	var paneID string
	var err error
	group := ""
	if m.WindowPerPane {
		if windowName == "" {
			windowName = m.paneGroup(ctx, requester.PaneID)
		}
		group, windowName = windowName, displayName
		paneID, err = m.tmux.NewWindow(ctx, windowName, spawnCommand, dir)
	} else if windowName != "" {
		exists, existsErr := m.tmux.WindowExists(ctx, windowName)
		if existsErr != nil {
			return "", fmt.Errorf("checking window: %w", existsErr)
		}
		if exists {
			paneID, err = m.tmux.SplitWindowInWindow(ctx, windowName, spawnCommand, dir)
		} else if err = m.refuseSkyName(ctx, windowName); err == nil {
			paneID, err = m.tmux.NewWindow(ctx, windowName, spawnCommand, dir)
		}
	} else if requester.Human && role == control.RoleController {
		paneID, windowName, err = m.tmux.SplitWindowInFirstWindow(ctx, spawnCommand, dir)
	} else {
		paneID, err = m.splitBeside(ctx, requester.PaneID, spawnCommand, dir)
	}
	if err != nil {
		return "", fmt.Errorf("spawning pane: %w", err)
	}
	rollback := func(err error) (string, error) {
		_ = m.tmux.KillPane(ctx, paneID)
		m.Deaths.Record(deaths.Event{Kind: deaths.KindKilled, Pane: paneID, Label: label, Role: string(role), Dir: dir, Command: command, Note: "spawn rolled back"})
		return "", err
	}
	if err := m.confineLocal(ctx, paneID); err != nil {
		return rollback(err)
	}
	if err := m.tmux.SetPaneOption(ctx, paneID, "@agency_task_label", label); err != nil {
		return rollback(fmt.Errorf("storing task label: %w", err))
	}
	if group != "" {
		_ = m.tmux.SetPaneOption(ctx, paneID, "@agency_group", group)
	}
	if role == control.RoleController {
		rootID = paneID
	}

	// Pick the next unique color from the palette.
	color := paneColors[m.colorIndex%len(paneColors)]
	m.colorIndex++

	m.stylePaneLabel(ctx, paneID, folderLabel(dir), color)

	tracked := &TrackedPane{
		PaneID:     paneID,
		WindowName: windowName,
		AgentType:  agentType,
		AgentName:  displayName,
		TaskLabel:  label,
		Command:    command,
		Status:     status.StatusRunning,
		Role:       role,
		ParentID:   parentID,
		RootID:     rootID,
	}
	m.panes[paneID] = tracked
	m.pids.forget()
	m.stylePaneControl(ctx, tracked)

	if m.poller != nil {
		m.poller.Track(paneID, agentType)
	}

	_ = m.applyLayoutForWindow(ctx, m.cfg.Session.DefaultLayout, paneID)
	if m.WindowPerPane {
		_, _ = m.boxOrder(ctx, nil)
	}

	return paneID, nil
}

// displayName builds the label "icon agenttype@foldername", or falls back to
// a per-type counter when there is no directory.
func (m *Manager) displayName(agentType, command, dir string) string {
	folder := folderLabel(dir)
	if agentType != "" {
		agent, _ := m.registry.Get(agentType)
		if folder != "" {
			return fmt.Sprintf("%s %s@%s", agent.Icon, agentType, folder)
		}
		m.counters[agentType]++
		return fmt.Sprintf("%s %s #%d", agent.Icon, agentType, m.counters[agentType])
	}
	if folder != "" {
		return fmt.Sprintf(">_ %s@%s", filepath.Base(command), folder)
	}
	m.counters["terminal"]++
	return fmt.Sprintf(">_ terminal #%d", m.counters["terminal"])
}

// paneProfile is the AppArmor profile Cloud Harness loads for panes. It allows
// everything except signalling the systemd user manager or Agency.
const paneProfile = "agency-pane"

// apparmorProfiles holds one directory per loaded AppArmor profile.
var apparmorProfiles = "/sys/kernel/security/apparmor/policy/profiles"

// aaExec is named by path: a pane cannot write the system's bin directories,
// and the shell that runs the pane command sources files before confining.
var aaExec = "/usr/bin/aa-exec"

// PaneBin is a directory put first on a confined pane's PATH, whose sudo and
// su tell the agent to ask Lemon; empty adds nothing.
var PaneBin string

func roleCommand(command string, role control.Role, parentID, rootID string) string {
	rootValue := fmt.Sprintf("%q", rootID)
	if role == control.RoleController {
		rootValue = `"$TMUX_PANE"`
	}
	command = fmt.Sprintf(
		`AGENCY_ROLE=%s AGENCY_PANE_ID="$TMUX_PANE" AGENCY_PARENT_ID=%q AGENCY_ROOT_ID=%s %s`,
		role, parentID, rootValue, command,
	)
	if !profileLoaded(paneProfile) {
		return command
	}
	if PaneBin != "" {
		command = fmt.Sprintf(`PATH=%q:"$PATH" %s`, PaneBin, command)
	}
	return "exec " + aaExec + " -p " + paneProfile + ` -- "$SHELL" -c '` + strings.ReplaceAll(command, "'", `'\''`) + "'"
}

// profileLoaded reports whether AppArmor has the named profile loaded.
func profileLoaded(name string) bool {
	paths, _ := filepath.Glob(filepath.Join(apparmorProfiles, name+".*", "name"))
	for _, path := range paths {
		if loaded, err := os.ReadFile(path); err == nil && strings.TrimSpace(string(loaded)) == name {
			return true
		}
	}
	return false
}

func (m *Manager) checkSpawnLimit(requester control.Requester, role control.Role) error {
	if max := m.cfg.Session.MaxPanes; max > 0 && len(m.panes) >= max {
		return fmt.Errorf("agency pane limit reached (%d)", max)
	}
	if role == control.RoleManager {
		count := 0
		for _, pane := range m.panes {
			if pane.Role == control.RoleManager {
				count++
			}
		}
		if max := m.cfg.Session.MaxManagers; max > 0 && count >= max {
			return fmt.Errorf("agency manager limit reached (%d)", max)
		}
	}
	if role == control.RoleWorker {
		count := 0
		for _, pane := range m.panes {
			if pane.Role == control.RoleWorker && pane.ParentID == requester.PaneID {
				count++
			}
		}
		if max := m.cfg.Session.MaxWorkersPerManager; max > 0 && count >= max {
			return fmt.Errorf("worker limit reached for %s (%d)", requester.PaneID, max)
		}
	}
	return nil
}

func (m *Manager) stylePaneControl(ctx context.Context, pane *TrackedPane) {
	_ = m.tmux.SetPaneOption(ctx, pane.PaneID, "@agency_role", string(pane.Role))
	_ = m.tmux.SetPaneOption(ctx, pane.PaneID, "@agency_parent", pane.ParentID)
	_ = m.tmux.SetPaneOption(ctx, pane.PaneID, "@agency_root", pane.RootID)
	_ = m.tmux.SetPaneOption(ctx, pane.PaneID, "@agency_command", base64.RawStdEncoding.EncodeToString([]byte(pane.Command)))
	pending := ""
	if pane.PendingPromotion != "" {
		pending = base64.RawStdEncoding.EncodeToString([]byte(pane.PendingPromotion))
	}
	_ = m.tmux.SetPaneOption(ctx, pane.PaneID, "@agency_promotion", pending)
}

// stylePaneLabel stores the display label and color as pane user options.
// The pane-focus-in hook in tmux.conf reads @agent_color to dynamically
// set the active border color when a pane gains focus.
func (m *Manager) stylePaneLabel(ctx context.Context, paneID, title, color string) {
	_ = m.tmux.SetPaneOption(ctx, paneID, "@agency_label", title)
	if color != "" {
		_ = m.tmux.SetPaneOption(ctx, paneID, "@agent_color", color)
	}
}

// folderLabel returns the base directory name for use in pane labels.
// Returns empty string when the dir is root, home, or unset.
func folderLabel(dir string) string {
	if dir == "" {
		return ""
	}
	base := filepath.Base(dir)
	if base == "." || base == "/" || base == "" {
		return ""
	}
	return base
}

func (m *Manager) Capabilities() control.Capabilities {
	prefix := strings.ReplaceAll(m.cfg.Keys.Prefix, "C-", "Ctrl+")
	key := m.cfg.Keys.ApprovePromotion
	if len(key) == 1 && key >= "A" && key <= "Z" {
		key = "Shift+" + key
	}
	return control.Capabilities{Protocol: 1, PaneLabels: true, SpawnPrompt: true, PromotionShortcut: prefix + " then " + key}
}

func (m *Manager) TaskLabel(ctx context.Context, requester control.Requester, paneID string, label *string) (string, error) {
	return m.taskLabel(ctx, requester, paneID, label, false)
}

func (m *Manager) InitTaskLabel(ctx context.Context, requester control.Requester, label string) (string, error) {
	return m.taskLabel(ctx, requester, "", &label, true)
}

func (m *Manager) taskLabel(ctx context.Context, requester control.Requester, paneID string, label *string, ifEmpty bool) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if paneID == "" {
		paneID = requester.PaneID
	}
	if paneID == "" {
		return "", fmt.Errorf("no current agency pane; specify --pane")
	}
	pane := m.panes[paneID]
	if pane == nil {
		return "", fmt.Errorf("pane %s is not tracked", paneID)
	}
	if label == nil {
		return pane.TaskLabel, nil
	}
	if !requester.CanLabelPane(paneID) {
		return "", fmt.Errorf("worker panes may only label their own pane")
	}
	if err := control.ValidateTaskLabel(*label, false); err != nil {
		return "", err
	}
	info, err := m.paneInfo(ctx, paneID)
	if err != nil {
		return "", err
	}
	if info.CloudWindow != "" {
		if ifEmpty {
			return "", fmt.Errorf("initialize task labels from the remote pane")
		}
		return m.labelViewer(ctx, paneID, info.CloudWindow, *label)
	}
	if ifEmpty && pane.TaskLabel != "" {
		return pane.TaskLabel, nil
	}
	if err := m.tmux.SetPaneOption(ctx, paneID, "@agency_task_label", *label); err != nil {
		return "", err
	}
	pane.TaskLabel = *label
	return pane.TaskLabel, nil
}

func (m *Manager) ResolveRequester(ctx context.Context, pid int) (control.Requester, error) {
	// Every agency call lands here, so the lookups stay outside the lock and
	// the pane list comes from the cache.
	lineage := m.processLineage(pid)
	panes, paneID, err := m.pids.find(ctx, lineage)
	if err != nil {
		return control.Requester{}, err
	}
	var serverPID int
	var serverErr error
	var outside error
	if paneID == "" && m.RemoteIsHuman {
		outside = m.origins.check(pid)
		if m.IsLemon != nil {
			outside = m.IsLemon(pid)
		}
	} else if paneID == "" {
		serverPID, serverErr = m.tmux.ServerPID(ctx)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if paneID != "" {
		tracked := m.panes[paneID]
		// tmux's own new-window bindings create panes the daemon never saw; their role lives in tmux options.
		if tracked == nil {
			if pane, err := m.paneInfo(ctx, paneID); err == nil && pane.CloudWindow == "" && pane.Role != "" {
				if _, err := control.ParseRole(pane.Role); err == nil {
					tracked = m.adoptPane(ctx, pane, "")
				}
			}
		}
		if tracked == nil || tracked.Role == "" {
			return control.Requester{}, fmt.Errorf("pane %s has no agency role", paneID)
		}
		return control.Requester{PaneID: paneID, Role: tracked.Role, RootID: tracked.RootID, PID: pid}, nil
	}
	if m.RemoteIsHuman && outside != nil {
		return control.Requester{}, fmt.Errorf("requester process %d is not Lemon: %v", pid, outside)
	}
	// On a device, keybindings, hooks, and popups run as children of the tmux
	// server rather than of any pane. They act for the human: controller
	// authority, whether or not a controller pane is still alive.
	if m.RemoteIsHuman || serverErr == nil && lineage[serverPID] && !m.origins.confined(pid) {
		for _, pane := range panes {
			tracked := m.panes[pane.ID]
			if tracked != nil && tracked.Role == control.RoleController {
				return control.Requester{PaneID: pane.ID, Role: control.RoleController, RootID: tracked.RootID, Human: true, PID: pid}, nil
			}
		}
		return control.Requester{Role: control.RoleController, Human: true, PID: pid}, nil
	}
	return control.Requester{}, fmt.Errorf("requester process %d does not belong to an agency pane", pid)
}

// ReplacePane starts a role-preserving successor beside the requester.
// The caller retires the old pane after confirming the successor started.
func (m *Manager) ReplacePane(ctx context.Context, requester control.Requester, command, dir string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if requester.Human || requester.PaneID == "" {
		return "", fmt.Errorf("replacement must be requested from an agency pane")
	}
	old := m.panes[requester.PaneID]
	if old == nil || old.Role != requester.Role {
		return "", fmt.Errorf("pane %s is not tracked with role %s", requester.PaneID, requester.Role)
	}
	paneInfo, err := m.paneInfo(ctx, old.PaneID)
	if err != nil {
		return "", err
	}

	rootID := old.RootID
	replacementCommand := old.Command
	if command != "" {
		replacementCommand = command
	}
	replacementDir := paneInfo.CWD
	if dir != "" {
		replacementDir = dir
	}
	spawnCommand := roleCommand(replacementCommand, old.Role, old.ParentID, rootID)
	paneID, err := m.splitBeside(ctx, old.PaneID, spawnCommand, replacementDir)
	if err != nil {
		return "", fmt.Errorf("spawning replacement: %w", err)
	}
	rollback := func(err error) (string, error) {
		_ = m.tmux.KillPane(ctx, paneID)
		m.Deaths.Record(deaths.Event{Kind: deaths.KindKilled, Pane: paneID, Label: old.TaskLabel, Role: string(old.Role), Dir: replacementDir, Note: "handoff successor rolled back"})
		return "", err
	}
	if err := m.confineLocal(ctx, paneID); err != nil {
		return rollback(err)
	}
	if err := m.tmux.SetPaneOption(ctx, paneID, "@agency_task_label", old.TaskLabel); err != nil {
		return rollback(fmt.Errorf("storing replacement task label: %w", err))
	}
	if paneInfo.Group != "" {
		_ = m.tmux.SetPaneOption(ctx, paneID, "@agency_group", paneInfo.Group)
	}
	m.Deaths.Record(deaths.Event{Kind: deaths.KindHandoff, Pane: old.PaneID, PID: paneInfo.PID, Label: old.TaskLabel, Role: string(old.Role), Group: paneInfo.Group, Dir: paneInfo.CWD, Successor: paneID})
	if old.Role == control.RoleController {
		rootID = paneID
	}

	color := paneColors[m.colorIndex%len(paneColors)]
	m.colorIndex++
	replacement := &TrackedPane{
		PaneID:           paneID,
		WindowName:       paneInfo.WindowName,
		AgentType:        old.AgentType,
		AgentName:        old.AgentName,
		TaskLabel:        old.TaskLabel,
		Command:          old.Command,
		Status:           status.StatusRunning,
		Role:             old.Role,
		ParentID:         old.ParentID,
		RootID:           rootID,
		PendingPromotion: old.PendingPromotion,
	}
	if replacement.Role == control.RoleController {
		replacement.ParentID = ""
	}
	m.panes[paneID] = replacement
	m.stylePaneLabel(ctx, paneID, folderLabel(replacementDir), color)
	m.stylePaneControl(ctx, replacement)

	for _, pane := range m.panes {
		changed := false
		if pane.PaneID != paneID && pane.ParentID == old.PaneID {
			pane.ParentID = paneID
			changed = true
		}
		if old.Role == control.RoleController && pane.PaneID != old.PaneID && pane.RootID == old.PaneID {
			pane.RootID = paneID
			changed = true
		}
		if changed {
			m.stylePaneControl(ctx, pane)
		}
	}
	if m.poller != nil {
		m.poller.Track(paneID, replacement.AgentType)
	}
	_ = m.applyLayoutForWindow(ctx, m.cfg.Session.DefaultLayout, paneID)
	return paneID, nil
}

func (m *Manager) paneInfo(ctx context.Context, paneID string) (tmux.PaneInfo, error) {
	panes, err := m.tmux.ListPanes(ctx)
	if err != nil {
		return tmux.PaneInfo{}, err
	}
	for _, pane := range panes {
		if pane.ID == paneID {
			return pane, nil
		}
	}
	return tmux.PaneInfo{}, fmt.Errorf("pane %s not found", paneID)
}

// RequestPromotion records a worker's request and notifies its root controller.
func (m *Manager) RequestPromotion(ctx context.Context, requester control.Requester, reason string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if requester.Human || requester.Role != control.RoleWorker {
		return fmt.Errorf("only worker panes can request promotion")
	}
	if reason == "" {
		return fmt.Errorf("promotion reason is required")
	}
	worker := m.panes[requester.PaneID]
	if worker == nil || worker.Role != control.RoleWorker {
		return fmt.Errorf("worker pane %s is not tracked", requester.PaneID)
	}
	root := m.panes[worker.RootID]
	if root == nil || root.Role != control.RoleController {
		return fmt.Errorf("root controller %s is not available", worker.RootID)
	}

	worker.PendingPromotion = reason
	encoded := base64.RawStdEncoding.EncodeToString([]byte(reason))
	if err := m.tmux.SetPaneOption(ctx, worker.PaneID, "@agency_promotion", encoded); err != nil {
		worker.PendingPromotion = ""
		return err
	}
	notice, _ := json.Marshal(struct {
		Type     string `json:"type"`
		PaneID   string `json:"paneId"`
		Reason   string `json:"reason"`
		Shortcut string `json:"approvalShortcut"`
	}{Type: "promotion-request", PaneID: worker.PaneID, Reason: reason, Shortcut: m.Capabilities().PromotionShortcut})
	if err := m.tmux.SendText(ctx, root.PaneID, "[agency] "+string(notice), true); err != nil {
		worker.PendingPromotion = ""
		_ = m.tmux.SetPaneOption(ctx, worker.PaneID, "@agency_promotion", "")
		return err
	}
	return nil
}

// ApprovePromotion promotes a pending worker. Approval is reserved for tmux's human authority.
func (m *Manager) ApprovePromotion(ctx context.Context, requester control.Requester, paneID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !requester.Human {
		return fmt.Errorf("promotion approval requires human tmux authority")
	}
	worker := m.panes[paneID]
	if worker == nil || worker.Role != control.RoleWorker {
		return fmt.Errorf("pane %s is not a worker", paneID)
	}
	if worker.PendingPromotion == "" {
		return fmt.Errorf("pane %s has no pending promotion", paneID)
	}
	root := m.panes[worker.RootID]
	if root == nil || root.Role != control.RoleController {
		return fmt.Errorf("root controller %s is not available", worker.RootID)
	}
	parent := m.panes[worker.ParentID]
	if parent == nil || (parent.Role != control.RoleManager && parent.PaneID != root.PaneID) {
		return fmt.Errorf("promotion parent %s is not available", worker.ParentID)
	}
	managerCount := 0
	for _, pane := range m.panes {
		if pane.Role == control.RoleManager {
			managerCount++
		}
	}
	if max := m.cfg.Session.MaxManagers; max > 0 && managerCount >= max {
		return fmt.Errorf("agency manager limit reached (%d)", max)
	}

	parentInfo, err := m.paneInfo(ctx, parent.PaneID)
	if err != nil {
		return err
	}
	workerInfo, err := m.paneInfo(ctx, worker.PaneID)
	if err != nil {
		return err
	}
	if workerInfo.WindowName != parentInfo.WindowName {
		if err := m.tmux.MovePane(ctx, worker.PaneID, parentInfo.WindowName); err != nil {
			return err
		}
	}
	worker.Role = control.RoleManager
	worker.ParentID = root.PaneID
	worker.RootID = root.PaneID
	worker.WindowName = parentInfo.WindowName
	worker.PendingPromotion = ""
	m.stylePaneControl(ctx, worker)
	return nil
}

// KillPane kills a specific pane on requester's behalf.
func (m *Manager) KillPane(ctx context.Context, requester control.Requester, paneID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	info, _ := m.paneInfo(ctx, paneID)
	if err := m.tmux.KillPane(ctx, paneID); err != nil {
		return err
	}
	m.recordKill(requester, paneID, info, "")
	if m.poller != nil {
		m.poller.Untrack(paneID)
	}
	delete(m.panes, paneID)
	m.pids.forget()
	return nil
}

func (m *Manager) KillWindow(ctx context.Context, requester control.Requester, windowName string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.WindowPerPane {
		return m.killGroup(ctx, requester, windowName)
	}
	panes, _ := m.tmux.ListPanes(ctx)
	if err := m.tmux.KillWindow(ctx, windowName); err != nil {
		return err
	}
	for _, pane := range panes {
		if pane.WindowName == windowName {
			m.recordKill(requester, pane.ID, pane, "kill --window "+windowName)
		}
	}
	for id, pane := range m.panes {
		if pane.WindowName != windowName {
			continue
		}
		if m.poller != nil {
			m.poller.Untrack(id)
		}
		delete(m.panes, id)
		m.pids.forget()
	}
	return nil
}

// recordKill logs a kill with the target's last known identity and the
// process that asked for it. Callers hold m.mu.
func (m *Manager) recordKill(requester control.Requester, paneID string, info tmux.PaneInfo, note string) {
	event := deaths.Event{
		Kind:    deaths.KindKilled,
		Pane:    paneID,
		PID:     info.PID,
		Label:   info.TaskLabel,
		Role:    info.Role,
		Group:   info.Group,
		Dir:     info.CWD,
		Command: info.Command,
		Note:    note,
		By: &deaths.Actor{
			Pane:    requester.PaneID,
			Role:    string(requester.Role),
			Human:   requester.Human,
			PID:     requester.PID,
			Command: deaths.Caller(requester.PID),
		},
	}
	if requester == (control.Requester{}) {
		event.By = nil
	}
	if tracked := m.panes[paneID]; tracked != nil {
		event.Label = tracked.TaskLabel
		event.Role = string(tracked.Role)
		event.Command = tracked.Command
	}
	m.Deaths.Record(event)
}

// SendText delivers text to a pane. A human's text lands as a plain paste;
// an agent's is typed behind the sender's pane id and role. The requester is
// resolved server-side from the caller's PID, so the attribution cannot be
// forged or omitted.
func (m *Manager) SendText(ctx context.Context, requester control.Requester, paneID, text string, enter bool) error {
	if requester.Human {
		return m.tmux.PasteText(ctx, paneID, text, enter)
	}
	return m.tmux.SendText(ctx, paneID, requester.From()+" "+text, enter)
}

// MovePane moves a pane into the named window.
func (m *Manager) MovePane(ctx context.Context, paneID, windowName string) error {
	if err := validateWindowName(windowName); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.WindowPerPane {
		if err := m.tmux.SetPaneOption(ctx, paneID, "@agency_group", windowName); err != nil {
			return err
		}
		_, _ = m.boxOrder(ctx, nil)
		return nil
	}
	placements, err := m.tmux.Placements(ctx)
	if err != nil {
		return err
	}
	for _, placement := range placements {
		if placement.PaneID == paneID && placement.Viewer {
			return fmt.Errorf("pane %s is a sky viewer; move its agent in the sky", paneID)
		}
	}
	exists, err := m.tmux.WindowExists(ctx, windowName)
	if err != nil {
		return err
	}
	if !exists {
		if err := m.refuseSkyName(ctx, windowName); err != nil {
			return err
		}
	}
	if err := m.tmux.MovePane(ctx, paneID, windowName); err != nil {
		return err
	}
	if tracked, ok := m.panes[paneID]; ok {
		tracked.WindowName = windowName
	}
	return m.confineLocal(ctx, paneID)
}

// splitBeside splits paneID's window when that is a local window, and
// otherwise the local session's current window.
func (m *Manager) splitBeside(ctx context.Context, paneID, command, dir string) (string, error) {
	if paneID != "" && m.confineLocal(ctx, paneID) == nil {
		return m.tmux.SplitWindowAt(ctx, paneID, command, dir)
	}
	return m.tmux.SplitWindow(ctx, command, dir)
}

// confineLocal errors unless paneID sits in a window of the local session
// that holds no sky viewer and is not in the sky session. Local panes never
// share a window with the sky world.
func (m *Manager) confineLocal(ctx context.Context, paneID string) error {
	placements, err := m.tmux.Placements(ctx)
	if err != nil {
		return fmt.Errorf("checking where %s sits: %w", paneID, err)
	}
	window, local := "", false
	for _, placement := range placements {
		if placement.PaneID == paneID {
			window = placement.WindowID
			local = local || placement.Session == m.tmux.SessionName
		}
	}
	if !local {
		return fmt.Errorf("pane %s is outside session %s", paneID, m.tmux.SessionName)
	}
	for _, placement := range placements {
		if placement.WindowID == window && (placement.Viewer || placement.Session == m.remote.SessionName) {
			return fmt.Errorf("pane %s is in sky window %s", paneID, window)
		}
	}
	return nil
}

// refuseSkyName errors when name is a sky window, for a name with no local
// window of its own.
func (m *Manager) refuseSkyName(ctx context.Context, name string) error {
	if m.cfg.Cloud.Host == "" {
		return nil
	}
	if sky, _ := m.remote.WindowExists(ctx, name); sky {
		return fmt.Errorf("window %q is a sky window; local panes cannot join it", name)
	}
	return nil
}

func (m *Manager) RenameWindow(ctx context.Context, target, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.WindowPerPane {
		group, err := m.renameGroup(ctx, target, name)
		if err != nil {
			return err
		}
		if m.Order != nil {
			if _, err := m.Order.Update(func(names []string) []string { return order.Rename(names, group, name) }); err != nil {
				return err
			}
			_, _ = m.boxOrder(ctx, nil)
		}
		return nil
	}
	renamed, err := m.renameRemoteWindow(ctx, target, name)
	if err != nil {
		return err
	}
	if !renamed {
		if err := m.tmux.RenameWindow(ctx, target, name); err != nil {
			return err
		}
	}
	panes, err := m.tmux.ListPanes(ctx)
	if err != nil {
		return err
	}
	for _, pane := range panes {
		if tracked, ok := m.panes[pane.ID]; ok {
			tracked.WindowName = pane.WindowName
		}
	}
	return nil
}

// MoveWindow places a window at an index. On the box the window is a group
// and every device follows; a device moves its own windows, or its sky
// windows, which tell the box.
func (m *Manager) MoveWindow(ctx context.Context, target string, index int) error {
	if m.WindowPerPane {
		return m.moveGroup(ctx, target, index)
	}
	err := m.tmux.MoveWindow(ctx, target, index)
	if err == nil || m.cfg.Cloud.Host == "" || m.remote.MoveWindow(ctx, target, index) != nil {
		return err
	}
	return m.WindowMoved(ctx)
}

// paneGroup is a pane's group, so a spawn without a window joins the
// requester's window as it does on earth.
// validateWindowName rejects tmux ids such as @3 or %12, which would become a
// new window or group literally named after the id.
func validateWindowName(name string) error {
	if len(name) < 2 || !strings.ContainsRune("@%$", rune(name[0])) {
		return nil
	}
	for _, r := range name[1:] {
		if r < '0' || r > '9' {
			return nil
		}
	}
	return fmt.Errorf("window %q is a tmux id; use the window's name", name)
}

func (m *Manager) paneGroup(ctx context.Context, paneID string) string {
	if paneID == "" {
		return ""
	}
	panes, err := m.tmux.ListPanes(ctx)
	if err != nil {
		return ""
	}
	for _, pane := range panes {
		if pane.ID == paneID {
			return pane.Group
		}
	}
	return ""
}

// KillAll kills all tracked agent panes.
func (m *Manager) KillAll(ctx context.Context, requester control.Requester) error {
	m.mu.Lock()
	ids := make([]string, 0, len(m.panes))
	for id := range m.panes {
		ids = append(ids, id)
	}
	m.mu.Unlock()

	for _, id := range ids {
		if err := m.KillPane(ctx, requester, id); err != nil {
			return err
		}
	}
	return nil
}

// PruneDead removes tracked panes that no longer exist in tmux, so the
// poller stops chasing ghosts and spawn limits stay accurate. Returns the
// pruned pane IDs.
func (m *Manager) PruneDead(ctx context.Context) ([]string, error) {
	panes, err := m.tmux.ListPanes(ctx)
	if err != nil {
		return nil, err
	}
	alive := make(map[string]bool, len(panes))
	for _, pane := range panes {
		alive[pane.ID] = true
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	var removed []string
	for id, pane := range m.panes {
		if alive[id] {
			continue
		}
		m.Deaths.Record(deaths.Event{Kind: deaths.KindGone, Pane: id, Label: pane.TaskLabel, Role: string(pane.Role), Command: pane.Command})
		if m.poller != nil {
			m.poller.Untrack(id)
		}
		delete(m.panes, id)
		m.pids.forget()
		removed = append(removed, id)
	}
	return removed, nil
}

// ListPanes returns all tracked panes.
func (m *Manager) ListPanes() []TrackedPane {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]TrackedPane, 0, len(m.panes))
	for _, p := range m.panes {
		out = append(out, *p)
	}
	return out
}

// SetLayout changes the tmux layout.
func (m *Manager) SetLayout(ctx context.Context, name string) error {
	m.mu.Lock()
	m.currentLayout = name
	m.mu.Unlock()
	return m.applyLayout(ctx, name)
}

// Relayout re-applies the current layout (useful after window resize).
func (m *Manager) Relayout(ctx context.Context) error {
	m.mu.Lock()
	name := m.currentLayout
	m.mu.Unlock()
	if name == "" {
		name = m.cfg.Session.DefaultLayout
	}
	return m.applyLayout(ctx, name)
}

func (m *Manager) applyLayout(ctx context.Context, name string) error {
	return m.applyLayoutForWindow(ctx, name, m.tmux.SessionName)
}

func (m *Manager) applyLayoutForWindow(ctx context.Context, name, target string) error {
	if name == "tiled" {
		return m.applyCustomTiledForWindow(ctx, target)
	}
	return m.tmux.SelectLayoutForWindow(ctx, target, tmuxLayout(name))
}

func (m *Manager) applyCustomTiledForWindow(ctx context.Context, target string) error {
	info, err := m.tmux.GetWindowInfoForWindow(ctx, target)
	if err != nil {
		return m.tmux.SelectLayoutForWindow(ctx, target, "tiled")
	}
	if info.PaneCount <= 1 {
		return nil
	}

	maxRows := m.cfg.Session.MaxRows
	if maxRows <= 0 {
		maxRows = 3
	}
	minColWidth := m.cfg.Session.MinColumnWidth
	if minColWidth <= 0 {
		minColWidth = 90
	}

	rows := layout.Rows(info.Width, info.PaneCount, maxRows, minColWidth)
	columns := layout.Grid(info.PaneCount, rows)
	layoutStr := layout.BuildCustomLayout(info.Width, info.Height, columns)
	return m.tmux.SelectLayoutForWindow(ctx, target, layoutStr)
}

// MigrateLegacyRoles assigns the selected controller and preserves other pane roles.
func (m *Manager) MigrateLegacyRoles(ctx context.Context, controllerID string) error {
	panes, err := m.tmux.ListPanes(ctx)
	if err != nil {
		return err
	}
	byID := make(map[string]tmux.PaneInfo, len(panes))
	for _, pane := range panes {
		if _, err := control.ParseRole(pane.Role); err != nil {
			return fmt.Errorf("pane %s: %w", pane.ID, err)
		}
		if pane.Role == string(control.RoleController) && pane.ID != controllerID {
			return fmt.Errorf("session already has controller %s", pane.ID)
		}
		byID[pane.ID] = pane
	}
	controller, ok := byID[controllerID]
	if !ok || controller.Role == string(control.RoleWorker) || (controller.ParentID != "" && controller.ParentID != controllerID) {
		return fmt.Errorf("select a legacy root manager as controller")
	}
	for i := range panes {
		pane := &panes[i]
		pane.RootID = controllerID
		if pane.ID == controllerID {
			pane.Role = string(control.RoleController)
			pane.ParentID = ""
		} else if pane.Role == string(control.RoleManager) && pane.ParentID == "" {
			pane.ParentID = controllerID
		} else if parent, ok := byID[pane.ParentID]; !ok || parent.Role == string(control.RoleWorker) || parent.ID == pane.ID {
			return fmt.Errorf("pane %s has invalid parent %s", pane.ID, pane.ParentID)
		}
	}
	for _, pane := range panes {
		for _, option := range [][2]string{{"@agency_parent", pane.ParentID}, {"@agency_root", pane.RootID}, {"@agency_role", pane.Role}} {
			if err := m.tmux.SetPaneOption(ctx, pane.ID, option[0], option[1]); err != nil {
				return err
			}
		}
	}
	return nil
}

// AdoptOrphans scans existing tmux panes and rebuilds internal state.
func (m *Manager) AdoptOrphans(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	panes, err := m.tmux.ListPanes(ctx)
	if err != nil {
		return fmt.Errorf("listing panes for adoption: %w", err)
	}
	sort.Slice(panes, func(i, j int) bool {
		if panes[i].WindowIndex != panes[j].WindowIndex {
			return panes[i].WindowIndex < panes[j].WindowIndex
		}
		return panes[i].Index < panes[j].Index
	})

	controllerID := ""
	for _, pane := range panes {
		if pane.Role == string(control.RoleController) {
			controllerID = pane.ID
			break
		}
	}
	if controllerID == "" && len(panes) > 0 {
		for _, pane := range panes {
			if pane.Role == string(control.RoleManager) && (pane.ParentID == "" || pane.ParentID == pane.ID) {
				return fmt.Errorf("legacy session has no controller; relaunch with agency --migrate-controller <root-pane>")
			}
		}
		controllerID = panes[0].ID
	}

	for _, pane := range panes {
		if _, exists := m.panes[pane.ID]; exists {
			continue
		}
		if pane.CloudWindow != "" {
			m.adoptViewer(ctx, pane)
			continue
		}

		m.adoptPane(ctx, pane, controllerID)
	}

	return nil
}

// adoptPane starts tracking a tmux pane Agency did not spawn, taking its role from the pane's
// tmux options. A pane without a valid role becomes the controller when it is controllerID, else a manager.
// The caller holds m.mu.
func (m *Manager) adoptPane(ctx context.Context, pane tmux.PaneInfo, controllerID string) *TrackedPane {
	color := paneColors[m.colorIndex%len(paneColors)]
	m.colorIndex++

	agencyCommand := pane.Command
	if pane.AgencyCommand != "" {
		if decoded, decodeErr := base64.RawStdEncoding.DecodeString(pane.AgencyCommand); decodeErr == nil {
			agencyCommand = string(decoded)
		}
	}
	agentType := m.registry.DetectType(agencyCommand)
	var displayName string
	if agentType != "" {
		agent, _ := m.registry.Get(agentType)
		folder := folderLabel(pane.CWD)
		if folder != "" {
			displayName = fmt.Sprintf("%s %s@%s", agent.Icon, agentType, folder)
		} else {
			m.counters[agentType]++
			displayName = fmt.Sprintf("%s %s #%d", agent.Icon, agentType, m.counters[agentType])
		}
	} else {
		folder := folderLabel(pane.CWD)
		if folder != "" {
			displayName = fmt.Sprintf(">_ %s@%s", pane.Command, folder)
		} else {
			m.counters["terminal"]++
			displayName = fmt.Sprintf(">_ terminal #%d", m.counters["terminal"])
		}
	}

	m.stylePaneLabel(ctx, pane.ID, folderLabel(pane.CWD), color)

	role, err := control.ParseRole(pane.Role)
	if err != nil {
		if pane.ID == controllerID {
			role = control.RoleController
		} else {
			role = control.RoleManager
		}
	}
	parentID := pane.ParentID
	rootID := pane.RootID
	if role == control.RoleController {
		parentID = ""
		rootID = pane.ID
	} else {
		if parentID == "" {
			parentID = controllerID
		}
		if rootID == "" {
			rootID = controllerID
		}
	}

	pendingPromotion := ""
	if pane.PendingPromotion != "" {
		if decoded, decodeErr := base64.RawStdEncoding.DecodeString(pane.PendingPromotion); decodeErr == nil {
			pendingPromotion = string(decoded)
		}
	}
	tracked := &TrackedPane{
		PaneID:           pane.ID,
		WindowName:       pane.WindowName,
		AgentType:        agentType,
		AgentName:        displayName,
		TaskLabel:        pane.TaskLabel,
		Command:          agencyCommand,
		Status:           status.StatusIdle,
		Role:             role,
		ParentID:         parentID,
		RootID:           rootID,
		PendingPromotion: pendingPromotion,
	}
	m.panes[pane.ID] = tracked
	m.stylePaneControl(ctx, tracked)

	if m.poller != nil {
		m.poller.Track(pane.ID, agentType)
	}
	return tracked
}

// BroadcastKeys sends keystrokes to all tracked agent panes (skips
// plain terminal/custom command panes that have no agent type).
func (m *Manager) BroadcastKeys(ctx context.Context, keys string) error {
	m.mu.Lock()
	ids := make([]string, 0, len(m.panes))
	for id, p := range m.panes {
		if p.AgentType != "" {
			ids = append(ids, id)
		}
	}
	m.mu.Unlock()

	for _, id := range ids {
		if err := m.tmux.SendText(ctx, id, keys, true); err != nil {
			return fmt.Errorf("sending keys to pane %s: %w", id, err)
		}
	}
	return nil
}

// PaneCount returns the number of tracked panes.
func (m *Manager) PaneCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.panes)
}

// tmuxLayout maps our layout names to tmux layout names.
func tmuxLayout(layout string) string {
	switch layout {
	case "tiled":
		return "tiled"
	case "columns":
		return "even-horizontal"
	case "rows":
		return "even-vertical"
	case "main-vertical":
		return "main-vertical"
	default:
		return "tiled"
	}
}
