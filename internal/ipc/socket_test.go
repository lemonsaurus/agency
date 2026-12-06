package ipc

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/lemonsaurus/agency/internal/control"
	"github.com/lemonsaurus/agency/internal/order"
)

type spawnRecord struct {
	window string
	name   string
	dir    string
	role   control.Role
	label  string
	prompt string
}

type commandRecord struct {
	window  string
	command string
	dir     string
	role    control.Role
	label   string
}

type renameRecord struct {
	target string
	name   string
}

type sendRecord struct {
	requester control.Requester
	pane      string
	text      string
	enter     bool
}

type moveRecord struct {
	pane   string
	window string
}

type moveWindowRecord struct {
	target string
	index  int
}

type mockHandler struct {
	mu                 sync.Mutex
	spawns             []spawnRecord
	commands           []commandRecord
	kills              []string
	windowKills        []string
	renames            []renameRecord
	moves              []moveRecord
	windowMoves        []moveWindowRecord
	sends              []sendRecord
	layouts            []string
	relayouts          int
	broadcastKeys      []string
	replacements       []control.Requester
	replacementSpecs   []string
	promotionRequests  []string
	promotionApprovals []string
	failNext           bool
	requester          control.Requester
	labelRequester     control.Requester
	labelPane          string
	labelValue         string
}

func (m *mockHandler) Capabilities() control.Capabilities {
	return control.Capabilities{Protocol: 1, PaneLabels: true, PromotionShortcut: "Ctrl+Space then Shift+P"}
}

func (m *mockHandler) ResolveRequester(_ context.Context, _ int) (control.Requester, error) {
	if m.requester.Role != "" {
		return m.requester, nil
	}
	return control.Requester{PaneID: "%0", Role: control.RoleController, RootID: "%0", Human: true}, nil
}

func (m *mockHandler) Live(_ context.Context, payload string) (string, error) { return "live:" + payload, nil }

func (m *mockHandler) SpawnAgent(_ context.Context, _ control.Requester, role control.Role, name, dir, label, prompt string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failNext {
		m.failNext = false
		return "", fmt.Errorf("spawn failed")
	}
	m.spawns = append(m.spawns, spawnRecord{name: name, dir: dir, role: role, label: label, prompt: prompt})
	return fmt.Sprintf("%%%d", len(m.spawns)+len(m.commands)), nil
}

func (m *mockHandler) SpawnAgentWindow(_ context.Context, _ control.Requester, role control.Role, windowName, name, dir, label, prompt string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.spawns = append(m.spawns, spawnRecord{window: windowName, name: name, dir: dir, role: role, label: label, prompt: prompt})
	return fmt.Sprintf("%%%d", len(m.spawns)+len(m.commands)), nil
}

func (m *mockHandler) SpawnCommand(_ context.Context, _ control.Requester, role control.Role, command, dir, label string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.commands = append(m.commands, commandRecord{command: command, dir: dir, role: role, label: label})
	return fmt.Sprintf("%%%d", len(m.spawns)+len(m.commands)), nil
}

func (m *mockHandler) SpawnCommandWindow(_ context.Context, _ control.Requester, role control.Role, windowName, command, dir, label string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.commands = append(m.commands, commandRecord{window: windowName, command: command, dir: dir, role: role, label: label})
	return fmt.Sprintf("%%%d", len(m.spawns)+len(m.commands)), nil
}

func (m *mockHandler) TaskLabel(_ context.Context, requester control.Requester, paneID string, label *string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.labelRequester = requester
	m.labelPane = paneID
	if label != nil {
		m.labelValue = *label
	}
	return m.labelValue, nil
}

func (m *mockHandler) InitTaskLabel(_ context.Context, requester control.Requester, label string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.labelRequester = requester
	if m.labelValue == "" {
		m.labelValue = label
	}
	return m.labelValue, nil
}

func (m *mockHandler) KillPane(_ context.Context, _ control.Requester, paneID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.kills = append(m.kills, paneID)
	return nil
}

func (m *mockHandler) KillWindow(_ context.Context, _ control.Requester, windowName string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.windowKills = append(m.windowKills, windowName)
	return nil
}

func (m *mockHandler) RenameWindow(_ context.Context, target, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.renames = append(m.renames, renameRecord{target: target, name: name})
	return nil
}

func (m *mockHandler) SendText(_ context.Context, requester control.Requester, paneID, text string, enter bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sends = append(m.sends, sendRecord{requester: requester, pane: paneID, text: text, enter: enter})
	return nil
}

func (m *mockHandler) MoveWindow(_ context.Context, target string, index int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.windowMoves = append(m.windowMoves, moveWindowRecord{target: target, index: index})
	return nil
}

func (m *mockHandler) WindowOrder(_ context.Context, moves []order.Move) ([]string, error) {
	return order.Apply([]string{"control", "journalia", "agency"}, moves), nil
}

func (m *mockHandler) WindowMoved(context.Context) error { return nil }

func (m *mockHandler) Reparent(context.Context, control.Reparent) error { return nil }
func (m *mockHandler) RestartTmux(context.Context) (string, error)       { return "", nil }

func (m *mockHandler) RestorePane(context.Context, control.RestoreSpec) (string, error) {
	return "%9", nil
}

func (m *mockHandler) MovePane(_ context.Context, paneID, windowName string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.moves = append(m.moves, moveRecord{pane: paneID, window: windowName})
	return nil
}

func (m *mockHandler) SetLayout(_ context.Context, layout string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.layouts = append(m.layouts, layout)
	return nil
}

func (m *mockHandler) Relayout(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.relayouts++
	return nil
}

func (m *mockHandler) SyncCloud(_ context.Context) (string, error) {
	return "", nil
}

func (m *mockHandler) Visibility(_ context.Context) error {
	return nil
}

func (m *mockHandler) Focus(_ context.Context) error {
	return nil
}

func (m *mockHandler) Cloud(_ context.Context, payload string) (string, error) {
	return payload, nil
}

func (m *mockHandler) BroadcastKeys(_ context.Context, keys string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.broadcastKeys = append(m.broadcastKeys, keys)
	return nil
}

func (m *mockHandler) ReplacePane(_ context.Context, requester control.Requester, command, dir string) (string, error) {
	m.replacements = append(m.replacements, requester)
	m.replacementSpecs = append(m.replacementSpecs, command+"\t"+dir)
	return "%9", nil
}

func (m *mockHandler) RequestPromotion(_ context.Context, requester control.Requester, reason string) error {
	m.promotionRequests = append(m.promotionRequests, requester.PaneID+":"+reason)
	return nil
}

func (m *mockHandler) ApprovePromotion(_ context.Context, _ control.Requester, paneID string) error {
	m.promotionApprovals = append(m.promotionApprovals, paneID)
	return nil
}

func TestServerSpawnAgent(t *testing.T) {
	h := &mockHandler{}
	sockPath := filepath.Join(t.TempDir(), "test.sock")
	srv := NewServer(sockPath, h)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	resp, err := SendMessage(sockPath, "spawn:claude")
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if resp != "%1" {
		t.Errorf("expected pane id %%1, got %q", resp)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.spawns) != 1 || h.spawns[0].name != "claude" || h.spawns[0].dir != "" {
		t.Errorf("expected spawn of 'claude' with no dir, got %v", h.spawns)
	}
}

func TestServerSpawnAgentWithDir(t *testing.T) {
	h := &mockHandler{}
	sockPath := filepath.Join(t.TempDir(), "test.sock")
	srv := NewServer(sockPath, h)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	resp, err := SendMessage(sockPath, "spawn:claude@/home/user/project")
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if resp != "%1" {
		t.Errorf("expected pane id %%1, got %q", resp)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.spawns) != 1 || h.spawns[0].name != "claude" || h.spawns[0].dir != "/home/user/project" {
		t.Errorf("expected spawn of 'claude' in '/home/user/project', got %v", h.spawns)
	}
}

func TestServerSpawnCommand(t *testing.T) {
	h := &mockHandler{}
	sockPath := filepath.Join(t.TempDir(), "test.sock")
	srv := NewServer(sockPath, h)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	resp, err := SendMessage(sockPath, "spawn:cmd:aider --yes")
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if resp != "%1" {
		t.Errorf("expected pane id %%1, got %q", resp)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.commands) != 1 || h.commands[0].command != "aider --yes" || h.commands[0].dir != "" {
		t.Errorf("expected command 'aider --yes' with no dir, got %v", h.commands)
	}
}

func TestServerSpawnCommandWithDir(t *testing.T) {
	h := &mockHandler{}
	sockPath := filepath.Join(t.TempDir(), "test.sock")
	srv := NewServer(sockPath, h)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	resp, err := SendMessage(sockPath, "spawn:cmd:aider --yes@/tmp/work")
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if resp != "%1" {
		t.Errorf("expected pane id %%1, got %q", resp)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.commands) != 1 || h.commands[0].command != "aider --yes" || h.commands[0].dir != "/tmp/work" {
		t.Errorf("expected command 'aider --yes' in '/tmp/work', got %v", h.commands)
	}
}

func TestServerSpawnWindow(t *testing.T) {
	h := &mockHandler{}
	sockPath := filepath.Join(t.TempDir(), "test.sock")
	srv := NewServer(sockPath, h)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	resp, err := SendMessage(sockPath, `spawn-window:{"window":"casts-review","agent":"pi","dir":"/tmp/work"}`)
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if resp != "%1" {
		t.Errorf("expected pane id %%1, got %q", resp)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.spawns) != 1 || h.spawns[0].window != "casts-review" || h.spawns[0].name != "pi" || h.spawns[0].dir != "/tmp/work" {
		t.Errorf("expected windowed spawn, got %v", h.spawns)
	}
}

func TestSpawnRoleTransitions(t *testing.T) {
	tests := []struct {
		name       string
		requester  control.Requester
		message    string
		wantRole   control.Role
		wantPrompt string
		wantError  bool
	}{
		{
			name:      "human defaults to controller",
			requester: control.Requester{PaneID: "%0", Role: control.RoleController, Human: true},
			message:   "spawn:pi@/tmp",
			wantRole:  control.RoleController,
		},
		{
			name:      "programmatic spawn requires role",
			requester: control.Requester{PaneID: "%0", Role: control.RoleController},
			message:   "spawn:pi@/tmp",
			wantError: true,
		},
		{
			name:      "controller requests manager",
			requester: control.Requester{PaneID: "%0", Role: control.RoleController},
			message:   `spawn-role:{"agent":"pi","dir":"/tmp","role":"manager","label":"Test task"}`,
			wantRole:  control.RoleManager,
		},
		{
			name:      "controller cannot create worker",
			requester: control.Requester{PaneID: "%0", Role: control.RoleController},
			message:   `spawn-role:{"agent":"pi","dir":"/tmp","role":"worker","label":"Test task"}`,
			wantError: true,
		},
		{
			name:      "manager requests worker",
			requester: control.Requester{PaneID: "%1", Role: control.RoleManager},
			message:   `spawn-role:{"agent":"pi","dir":"/tmp","role":"worker","label":"Test task"}`,
			wantRole:  control.RoleWorker,
		},
		{
			name:       "manager passes a prompt",
			requester:  control.Requester{PaneID: "%1", Role: control.RoleManager},
			message:    `spawn-role:{"agent":"pi","dir":"/tmp","role":"worker","label":"Test task","prompt":"Fix it"}`,
			wantRole:   control.RoleWorker,
			wantPrompt: "Fix it",
		},
		{
			name:      "prompt needs an agent",
			requester: control.Requester{PaneID: "%1", Role: control.RoleManager},
			message:   `spawn-role:{"command":"zsh","dir":"/tmp","role":"worker","label":"Test task","prompt":"Fix it"}`,
			wantError: true,
		},
		{
			name:      "manager cannot create manager",
			requester: control.Requester{PaneID: "%1", Role: control.RoleManager},
			message:   `spawn-role:{"agent":"pi","dir":"/tmp","role":"manager","label":"Test task"}`,
			wantError: true,
		},
		{
			name:      "worker cannot spawn",
			requester: control.Requester{PaneID: "%2", Role: control.RoleWorker},
			message:   "spawn:pi@/tmp",
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &mockHandler{requester: tt.requester}
			srv := NewServer("", h)
			_, err := srv.dispatch(tt.message, 123)
			if (err != nil) != tt.wantError {
				t.Fatalf("error = %v, wantError %v", err, tt.wantError)
			}
			if tt.wantError {
				return
			}
			if len(h.spawns) != 1 || h.spawns[0].role != tt.wantRole || h.spawns[0].prompt != tt.wantPrompt {
				t.Fatalf("spawns = %+v, want role %s prompt %q", h.spawns, tt.wantRole, tt.wantPrompt)
			}
		})
	}
}

func TestSplitDirSuffix(t *testing.T) {
	tests := []struct {
		input     string
		wantValue string
		wantDir   string
	}{
		{"claude", "claude", ""},
		{"claude@/home/user", "claude", "/home/user"},
		{"aider --yes@/tmp/work", "aider --yes", "/tmp/work"},
		{"claude@relative", "claude@relative", ""},
		{"@/root", "", "/root"},
	}
	for _, tt := range tests {
		value, dir := splitDirSuffix(tt.input)
		if value != tt.wantValue || dir != tt.wantDir {
			t.Errorf("splitDirSuffix(%q) = (%q, %q), want (%q, %q)",
				tt.input, value, dir, tt.wantValue, tt.wantDir)
		}
	}
}

func TestServerKillPane(t *testing.T) {
	h := &mockHandler{}
	sockPath := filepath.Join(t.TempDir(), "test.sock")
	srv := NewServer(sockPath, h)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	_, err := SendMessage(sockPath, "kill:3")
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.kills) != 1 || h.kills[0] != "3" {
		t.Errorf("expected kill of '3', got %v", h.kills)
	}
}

func TestWorkerRequesterCanOnlyKillOwnPane(t *testing.T) {
	req := control.Requester{Role: control.RoleWorker, PaneID: "%7"}
	if !req.CanKillPane("%7") {
		t.Fatal("worker should be allowed to kill its own pane")
	}
	if req.CanKillPane("%8") {
		t.Fatal("worker should not be allowed to kill another pane")
	}
	if req.CanKillWindow() {
		t.Fatal("worker should not be allowed to kill windows")
	}
}

func TestServerKillWindow(t *testing.T) {
	h := &mockHandler{}
	sockPath := filepath.Join(t.TempDir(), "test.sock")
	srv := NewServer(sockPath, h)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	_, err := SendMessage(sockPath, "kill-window:casts-review")
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.windowKills) != 1 || h.windowKills[0] != "casts-review" {
		t.Errorf("expected kill of casts-review, got %v", h.windowKills)
	}
}

func TestServerRenameWindow(t *testing.T) {
	h := &mockHandler{}
	sockPath := filepath.Join(t.TempDir(), "test.sock")
	srv := NewServer(sockPath, h)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	_, err := SendMessage(sockPath, `rename-window:{"target":"pi","name":"hammerbound"}`)
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.renames) != 1 || h.renames[0].target != "pi" || h.renames[0].name != "hammerbound" {
		t.Errorf("expected rename pi to hammerbound, got %v", h.renames)
	}
}

func TestServerMoveWindow(t *testing.T) {
	h := &mockHandler{}
	sockPath := filepath.Join(t.TempDir(), "test.sock")
	srv := NewServer(sockPath, h)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	_, err := SendMessage(sockPath, `move-window:{"target":"Journalia","index":2}`)
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.windowMoves) != 1 || h.windowMoves[0].target != "Journalia" || h.windowMoves[0].index != 2 {
		t.Errorf("expected move of Journalia to 2, got %v", h.windowMoves)
	}
}

func TestServerSendText(t *testing.T) {
	h := &mockHandler{requester: control.Requester{PaneID: "%1", Role: control.RoleWorker, RootID: "%0"}}
	sockPath := filepath.Join(t.TempDir(), "test.sock")
	srv := NewServer(sockPath, h)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	_, err := SendMessage(sockPath, `send:{"pane":"%8","text":"hello","enter":true}`)
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.sends) != 1 {
		t.Fatalf("expected 1 send, got %v", h.sends)
	}
	send := h.sends[0]
	if send.pane != "%8" || send.text != "hello" || !send.enter {
		t.Errorf("unexpected send %+v", send)
	}
	if send.requester.PaneID != "%1" || send.requester.Role != control.RoleWorker {
		t.Errorf("expected server-resolved worker requester, got %+v", send.requester)
	}
}

func TestServerMovePane(t *testing.T) {
	h := &mockHandler{}
	sockPath := filepath.Join(t.TempDir(), "test.sock")
	srv := NewServer(sockPath, h)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	_, err := SendMessage(sockPath, `move:{"pane":"%7","window":"journalia"}`)
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.moves) != 1 || h.moves[0].pane != "%7" || h.moves[0].window != "journalia" {
		t.Errorf("expected move %%7 to journalia, got %v", h.moves)
	}
}

func TestServerMovePaneWorkerDenied(t *testing.T) {
	h := &mockHandler{requester: control.Requester{PaneID: "%1", Role: control.RoleWorker, RootID: "%0"}}
	sockPath := filepath.Join(t.TempDir(), "test.sock")
	srv := NewServer(sockPath, h)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	resp, err := SendMessage(sockPath, `move:{"pane":"%7","window":"journalia"}`)
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if !strings.Contains(resp, "only move their own pane") {
		t.Errorf("expected denial, got %q", resp)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.moves) != 0 {
		t.Errorf("expected no moves, got %v", h.moves)
	}
}

func TestServerSetLayout(t *testing.T) {
	h := &mockHandler{}
	sockPath := filepath.Join(t.TempDir(), "test.sock")
	srv := NewServer(sockPath, h)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	_, err := SendMessage(sockPath, "layout:tiled")
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.layouts) != 1 || h.layouts[0] != "tiled" {
		t.Errorf("expected layout 'tiled', got %v", h.layouts)
	}
}

func TestServerInvalidMessage(t *testing.T) {
	h := &mockHandler{}
	sockPath := filepath.Join(t.TempDir(), "test.sock")
	srv := NewServer(sockPath, h)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	resp, err := SendMessage(sockPath, "bogus")
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if resp != "" && resp == "ok" {
		t.Error("expected error response for invalid message")
	}
}

func TestServerUnknownCommand(t *testing.T) {
	h := &mockHandler{}
	sockPath := filepath.Join(t.TempDir(), "test.sock")
	srv := NewServer(sockPath, h)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	resp, err := SendMessage(sockPath, "restart:all")
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if resp == "ok" {
		t.Error("expected error response for unknown command")
	}
}

func TestServerHandlerError(t *testing.T) {
	h := &mockHandler{failNext: true}
	sockPath := filepath.Join(t.TempDir(), "test.sock")
	srv := NewServer(sockPath, h)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	resp, err := SendMessage(sockPath, "spawn:claude")
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if !strings.HasPrefix(resp, "error: ") {
		t.Errorf("expected error response when handler fails, got %q", resp)
	}
}

func TestCapabilitiesDescribeRunningDaemon(t *testing.T) {
	srv := NewServer("", &mockHandler{})
	response, err := srv.dispatch("capabilities", 0)
	if err != nil {
		t.Fatal(err)
	}
	var capabilities control.Capabilities
	if err := json.Unmarshal([]byte(response), &capabilities); err != nil {
		t.Fatal(err)
	}
	if capabilities.Protocol != 1 || !capabilities.PaneLabels || capabilities.PromotionShortcut != "Ctrl+Space then Shift+P" {
		t.Fatalf("capabilities = %+v", capabilities)
	}
}

func TestReplacementAndPromotionDispatch(t *testing.T) {
	worker := control.Requester{PaneID: "%2", Role: control.RoleWorker, RootID: "%0"}
	h := &mockHandler{requester: worker}
	srv := NewServer("", h)

	response, err := srv.dispatch(`replace:{"command":"handoff-pi","dir":"/tmp/work"}`, 123)
	if err != nil || response != "%9" {
		t.Fatalf("replace = (%q, %v), want %%9", response, err)
	}
	if len(h.replacementSpecs) != 1 || h.replacementSpecs[0] != "handoff-pi\t/tmp/work" {
		t.Fatalf("replacement specs = %v", h.replacementSpecs)
	}
	if _, err := srv.dispatch(`promotion-request:{"reason":"need fanout"}`, 123); err != nil {
		t.Fatalf("promotion request: %v", err)
	}
	if len(h.promotionRequests) != 1 || h.promotionRequests[0] != "%2:need fanout" {
		t.Fatalf("promotion requests = %v", h.promotionRequests)
	}

	h.requester = control.Requester{Role: control.RoleController, Human: true}
	if _, err := srv.dispatch("promotion-approve:%2", 123); err != nil {
		t.Fatalf("promotion approval: %v", err)
	}
	if len(h.promotionApprovals) != 1 || h.promotionApprovals[0] != "%2" {
		t.Fatalf("promotion approvals = %v", h.promotionApprovals)
	}
}

func TestServerClose(t *testing.T) {
	h := &mockHandler{}
	sockPath := filepath.Join(t.TempDir(), "test.sock")
	srv := NewServer(sockPath, h)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := srv.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	// Sending after close should fail.
	_, err := SendMessage(sockPath, "spawn:claude")
	if err == nil {
		t.Error("expected error sending to closed server")
	}
}
