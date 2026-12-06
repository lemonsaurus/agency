package session

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lemonsaurus/agency/internal/cloud"
	"github.com/lemonsaurus/agency/internal/control"
	"github.com/lemonsaurus/agency/internal/order"
	"github.com/lemonsaurus/agency/internal/tmux"
)

func TestCloudViewerMirrorsFolderAndTaskLabel(t *testing.T) {
	ctx := context.Background()
	mock := &testMock{}
	mgr := newTestManager(mock)
	remote := tmux.PaneInfo{CWD: "/srv/cloud-project", TaskLabel: "Cloud Harness Setup"}
	id := mgr.spawnViewer(ctx, cloud.Window{ID: "@9", Name: "π pi@old-folder", Pane: remote}, "pi")
	if id == "" {
		t.Fatal("viewer not created")
	}
	if err := mgr.mirrorViewer(ctx, id, remote); err != nil {
		t.Fatal(err)
	}
	remote.CWD = "/srv/new-project"
	remote.TaskLabel = "Updated cloud task"
	if err := mgr.mirrorViewer(ctx, id, remote); err != nil {
		t.Fatal(err)
	}
	options := map[string]string{}
	for _, call := range mock.findCalls("set-option") {
		options[call[4]] = call[5]
	}
	if options["@agency_label"] != "new-project" || options["@agency_task_label"] != remote.TaskLabel {
		t.Fatalf("mirrored options = %v", options)
	}
	if mgr.ListPanes()[0].TaskLabel != remote.TaskLabel {
		t.Fatal("tracked label was not updated")
	}
	mock.listOutput = "1\tcloud-harness\t%1\t0\tssh\t/tmp/local-folder\t1\t200\t\t\t\t\t\t@1\t@9\tUpdated cloud task"
	restarted := newTestManager(mock)
	if err := restarted.AdoptOrphans(ctx); err != nil {
		t.Fatal(err)
	}
	if got := restarted.ListPanes()[0].TaskLabel; got != remote.TaskLabel {
		t.Fatalf("adopted viewer task label = %q", got)
	}
	label := "Local edit"
	if _, err := restarted.TaskLabel(ctx, control.Requester{Role: control.RoleController}, "%1", &label); err == nil {
		t.Fatal("edited a cloud pane without a configured host")
	}
	remote.TaskLabel = ""
	if err := restarted.mirrorViewer(ctx, "%1", remote); err != nil {
		t.Fatal(err)
	}
	if restarted.ListPanes()[0].TaskLabel != "" {
		t.Fatal("cleared remote label retained locally")
	}
}

func TestAdoptedViewerRestartsOnDaemonBinary(t *testing.T) {
	mock := &testMock{listOutput: "1\tcloud-harness\t%1\t0\tssh\t/tmp\t1\t200\t\t\t\t\t\t@1\t@9\tTask\n" +
		"1\tcloud-harness\t%2\t1\tpi\t/tmp\t0\t201\t\t\t\t\t\t@1\t\t"}
	mgr := newTestManager(mock)
	if err := mgr.AdoptOrphans(context.Background()); err != nil {
		t.Fatal(err)
	}
	calls := mock.findCalls("respawn-pane")
	if len(calls) != 1 || strings.Join(calls[0], " ") != "respawn-pane -t %1 -k "+viewerCommand("@9") {
		t.Fatalf("respawn calls = %v", calls)
	}
}

type mockCloud struct {
	windows    []cloud.Window
	calls      [][]string
	windowsErr error
	runErr     error
}

func (c *mockCloud) Windows(context.Context) ([]cloud.Window, error) {
	return c.windows, c.windowsErr
}

func (c *mockCloud) Run(_ context.Context, _ time.Duration, args ...string) (string, error) {
	c.calls = append(c.calls, args)
	return "", c.runErr
}

func TestLabelCloudViewerRoutesToRemotePane(t *testing.T) {
	ctx := context.Background()
	mock := &testMock{listOutput: "1\tcloud-harness\t%1\t0\tssh\t/tmp/local-folder\t1\t200\t\t\t\t\t\t@1\t@9\tOriginal"}
	mgr := newTestManager(mock)
	mgr.cfg.Cloud.Host = "cloud"
	remote := &mockCloud{windows: []cloud.Window{{ID: "@9", Pane: tmux.PaneInfo{ID: "%42", CWD: "/srv/cloud-project", TaskLabel: "Original"}}}}
	mgr.cloud = remote
	if err := mgr.AdoptOrphans(ctx); err != nil {
		t.Fatal(err)
	}
	label := "Cloud Harness Setup"
	worker := control.Requester{PaneID: "%2", Role: control.RoleWorker}
	if _, err := mgr.TaskLabel(ctx, worker, "%1", &label); err == nil || len(remote.calls) != 0 {
		t.Fatal("worker could route another pane's label write")
	}
	for _, role := range []control.Role{control.RoleManager, control.RoleController} {
		requester := control.Requester{PaneID: "%0", Role: role}
		if got, err := mgr.TaskLabel(ctx, requester, "%1", &label); err != nil || got != label {
			t.Fatalf("remote edit = %q, %v", got, err)
		}
		call := remote.calls[len(remote.calls)-1]
		if strings.Join(call, "|") != "label|--pane|%42|--|Cloud Harness Setup" {
			t.Fatalf("remote command = %v", call)
		}
		if got, err := mgr.TaskLabel(ctx, requester, "%1", nil); err != nil || got != label {
			t.Fatalf("mirrored task label = %q, %v", got, err)
		}
	}
	remote.runErr = fmt.Errorf("remote unavailable")
	rejected := "Not saved"
	if _, err := mgr.TaskLabel(ctx, testController, "%1", &rejected); err == nil {
		t.Fatal("ignored remote failure")
	}
	if got, _ := mgr.TaskLabel(ctx, testController, "%1", nil); got != label {
		t.Fatalf("remote failure changed local label = %q", got)
	}
	remote.runErr = nil
	label = ""
	if got, err := mgr.TaskLabel(ctx, testController, "%1", &label); err != nil || got != "" {
		t.Fatalf("remote clear = %q, %v", got, err)
	}
	remote.windows = nil
	if _, err := mgr.TaskLabel(ctx, testController, "%1", &label); err == nil {
		t.Fatal("accepted vanished cloud window")
	}
}

func TestSyncCloudPlacesViewersByRemoteGroup(t *testing.T) {
	ctx := context.Background()
	// %1 still sits in the old local cloud-harness window; @10 has no viewer yet.
	mock := &testMock{listOutput: "3\tcloud-harness\t%1\t0\tssh\t/tmp\t1\t200\t\t\t\t\t\t@1\t@9\t\t\tagency"}
	mgr := newTestManager(mock)
	mgr.cfg.Cloud.Host = "cloud"
	mgr.cloud = &mockCloud{windows: []cloud.Window{
		{ID: "@9", Pane: tmux.PaneInfo{ID: "%42", CWD: "/srv/journalia", Group: "journalia"}},
		{ID: "@10", Pane: tmux.PaneInfo{ID: "%43", CWD: "/srv/agency"}},
	}}
	if _, err := mgr.SyncCloud(ctx); err != nil {
		t.Fatal(err)
	}
	moved := mock.findCall("break-pane")
	if strings.Join(moved, " ") != "break-pane -d -s %1 -n journalia -t remote-agency:" {
		t.Fatalf("misplaced viewer move = %v", moved)
	}
	created := mock.findCall("new-window")
	if strings.Join(created[:5], " ") != "new-window -t remote-agency: -n "+cloud.DefaultGroup {
		t.Fatalf("new viewer window = %v", created)
	}
	if !strings.HasSuffix(created[len(created)-1], "cloud-view @10") {
		t.Fatalf("new viewer command = %v", created)
	}
}

func TestRenameRemoteWorldWindowRenamesRemoteGroup(t *testing.T) {
	ctx := context.Background()
	mock := &testMock{
		listOutput:   "1\tmain\t%1\t0\tssh\t/tmp\t1\t200\t\t\t\t\t\t@3\t@9\t\t\tremote-agency",
		windowOutput: "@3\t1\tmain",
	}
	mgr := newTestManager(mock)
	mgr.cfg.Cloud.Host = "cloud"
	remote := &mockCloud{}
	mgr.cloud = remote
	if err := mgr.RenameWindow(ctx, "@3", "journalia"); err != nil {
		t.Fatal(err)
	}
	if len(remote.calls) != 1 || strings.Join(remote.calls[0], "|") != "rename-window|main|journalia" {
		t.Fatalf("remote calls = %v", remote.calls)
	}
	if renamed := mock.findCall("rename-window"); strings.Join(renamed, " ") != "rename-window -t @3 journalia" {
		t.Fatalf("local rename = %v", renamed)
	}
}

func TestBoxRenameWindowRegroupsAgents(t *testing.T) {
	ctx := context.Background()
	mock := &testMock{listOutput: "1\tπ pi@a\t%1\t0\tpi\t/tmp\t1\t200\t\t\t\t\t\t@1\t\t\t\tcloud\n" +
		"2\tπ pi@b\t%2\t0\tpi\t/tmp\t1\t201\t\t\t\t\t\t@2\t\t\tphone\tcloud"}
	mgr := newTestManager(mock)
	mgr.WindowPerPane = true
	if err := mgr.RenameWindow(ctx, cloud.DefaultGroup, "journalia"); err != nil {
		t.Fatal(err)
	}
	calls := mock.findCalls("set-option")
	if len(calls) != 1 || strings.Join(calls[0], " ") != "set-option -p -t %1 @agency_group journalia" {
		t.Fatalf("regroup calls = %v", calls)
	}
	if err := mgr.RenameWindow(ctx, "missing", "x"); err == nil {
		t.Fatal("renamed a group with no agents")
	}
}

func TestBoxRenameWindowTakesAWindowIdOrIndex(t *testing.T) {
	ctx := context.Background()
	mock := &testMock{listOutput: "0\tcontrol\t%0\t0\tpi\t/tmp\t1\t200\t\t\t\t\t\t@0\t\t\t\ttest\n" +
		"10\tπ pi@a\t%1\t0\tpi\t/tmp\t1\t201\t\t\t\t\t\t@1\t\t\tjbench\ttest"}
	mgr := newTestManager(mock)
	mgr.WindowPerPane = true
	var err error
	if mgr.Order, err = order.Open(filepath.Join(t.TempDir(), "window-order.json")); err != nil {
		t.Fatal(err)
	}
	if err := mgr.RenameWindow(ctx, "@1", "evals"); err != nil {
		t.Fatal(err)
	}
	if err := mgr.RenameWindow(ctx, "1", "lobby"); err != nil {
		t.Fatal(err)
	}
	var regrouped []string
	for _, call := range mock.findCalls("set-option") {
		if call[4] == "@agency_group" {
			regrouped = append(regrouped, strings.Join(call[3:], " "))
		}
	}
	if want := "%1 @agency_group evals,%0 @agency_group lobby"; strings.Join(regrouped, ",") != want {
		t.Fatalf("regrouped = %v, want %s", regrouped, want)
	}
	if err := mgr.RenameWindow(ctx, "3", "x"); err == nil {
		t.Fatal("renamed past the last window")
	}
}

func TestBoxSpawnJoinsRequesterGroup(t *testing.T) {
	mock := &testMock{listOutput: "1\tπ pi@a\t%0\t0\tpi\t/tmp\t1\t200\t\t\t\t\t\t@1\t\t\tjournalia\tcloud"}
	mgr := newTestManager(mock)
	mgr.WindowPerPane = true
	if _, err := mgr.SpawnCommand(context.Background(), testController, control.RoleManager, "pi", "/tmp", "Task"); err != nil {
		t.Fatal(err)
	}
	for _, call := range mock.findCalls("set-option") {
		if strings.Join(call, " ") == "set-option -p -t %1 @agency_group journalia" {
			return
		}
	}
	t.Fatalf("set-option calls = %v", mock.findCalls("set-option"))
}

func TestBoxRejectsTmuxIdsAsWindowNames(t *testing.T) {
	ctx := context.Background()
	mock := &testMock{listOutput: "1\tπ pi@a\t%0\t0\tpi\t/tmp\t1\t200\t\t\t\t\t\t@1\t\t\tjournalia\tcloud"}
	mgr := newTestManager(mock)
	mgr.WindowPerPane = true
	for _, name := range []string{"@1073", "%12", "$3"} {
		if err := mgr.MovePane(ctx, "%0", name); err == nil {
			t.Fatalf("moved into %q", name)
		}
		if _, err := mgr.SpawnCommandWindow(ctx, testController, control.RoleManager, name, "pi", "/tmp", "Task"); err == nil {
			t.Fatalf("spawned into %q", name)
		}
	}
	if calls := mock.findCalls("set-option"); len(calls) != 0 {
		t.Fatalf("set-option calls = %v", calls)
	}
	if err := mgr.MovePane(ctx, "%0", "@reviews"); err != nil {
		t.Fatal(err)
	}
}

func TestBoxKillWindowKillsGroup(t *testing.T) {
	ctx := context.Background()
	mock := &testMock{listOutput: "1\tπ pi@a\t%1\t0\tpi\t/tmp\t1\t200\t\t\t\t\t\t@1\t\t\tjournalia\tcloud\n" +
		"2\tπ pi@b\t%2\t0\tpi\t/tmp\t1\t201\t\t\t\t\t\t@2\t\t\t\tcloud\n" +
		"1\tπ pi@a\t%1\t0\tpi\t/tmp\t1\t200\t\t\t\t\t\t@1\t\t\tjournalia\tview-7"}
	mgr := newTestManager(mock)
	mgr.WindowPerPane = true
	if err := mgr.KillWindow(ctx, testController, "journalia"); err != nil {
		t.Fatal(err)
	}
	if calls := mock.findCalls("kill-pane"); len(calls) != 1 || calls[0][2] != "%1" {
		t.Fatalf("kill calls = %v", calls)
	}
}

func TestSyncCloudCollapsesToTheSkyScreenWhileTheLeaseIsElsewhere(t *testing.T) {
	ctx := context.Background()
	mock := &testMock{listOutput: "1\tjournalia\t%1\t0\tssh\t/tmp\t1\t200\t\t\t\t\t\t@3\t@9\t\t\tremote-agency\n" +
		"1\tagency\t%2\t0\tssh\t/tmp\t1\t201\t\t\t\t\t\t@4\t@10\t\t\tremote-agency"}
	mgr := newTestManager(mock)
	mgr.cfg.Cloud.Host = "cloud"
	remote := &mockCloud{windows: []cloud.Window{{ID: "@9"}, {ID: "@10"}}}
	mgr.cloud = remote
	mgr.Link = cloud.NewLink("bluefin-agency", "bluefin")
	mgr.Link.Up(time.Now())
	mgr.Link.SetLease(tmux.Lease{Device: "CITRUS-BRUTE-agency", Host: "CITRUS-BRUTE"})
	if _, err := mgr.SyncCloud(ctx); err != nil {
		t.Fatal(err)
	}
	var killed []string
	for _, call := range mock.findCalls("kill-pane") {
		killed = append(killed, call[len(call)-1])
	}
	if strings.Join(killed, " ") != "%1 %2" && strings.Join(killed, " ") != "%2 %1" {
		t.Fatalf("killed %v, want every viewer", killed)
	}
	created := mock.findCall("new-window")
	if created == nil || !strings.HasSuffix(created[len(created)-1], "cloud-view "+cloud.Placeholder) {
		t.Fatalf("sky screen = %v", created)
	}
	if len(remote.calls) != 0 {
		t.Fatalf("collapsed sync reached the host: %v", remote.calls)
	}
}

func TestCloudEnterTakesOverOnlyWhenAsked(t *testing.T) {
	mgr := newTestManager(&testMock{})
	mgr.cfg.Cloud.Host = "cloud"
	mgr.Link = cloud.NewLink("bluefin-agency", "bluefin")
	mgr.Link.Up(time.Now())
	mgr.Link.SetLease(tmux.Lease{Device: "CITRUS-BRUTE-agency", Host: "CITRUS-BRUTE"})
	if reply, err := mgr.Cloud(context.Background(), "enter"); err != nil || reply != "taking over" {
		t.Fatalf("enter = %q, %v", reply, err)
	}
	if got := <-mgr.Link.Requests(); got != "take bluefin-agency bluefin" {
		t.Fatalf("request = %q", got)
	}
}

func TestSpawnWithoutWindowSplitsTheRequesterWindow(t *testing.T) {
	mock := &testMock{}
	mgr := newTestManager(mock)
	if _, err := mgr.SpawnCommand(context.Background(), testController, control.RoleManager, "pi", "/tmp", "Task"); err != nil {
		t.Fatal(err)
	}
	if call := mock.findCall("split-window"); call[2] != "%0" {
		t.Fatalf("split = %v", call)
	}
}

func TestSpawnBesideASkyRequesterSplitsTheLocalSession(t *testing.T) {
	mock := &testMock{placementOutput: "%0\t@9\tremote-agency\t\n%7\t@9\tremote-agency\t@3\n%1\t@1\ttest\t"}
	mgr := newTestManager(mock)
	if _, err := mgr.SpawnCommand(context.Background(), testController, control.RoleManager, "pi", "/tmp", "Task"); err != nil {
		t.Fatal(err)
	}
	if call := mock.findCall("split-window"); call[2] != "test:" {
		t.Fatalf("split = %v", call)
	}
}

func TestSpawnRollsBackAPaneOutsideTheLocalWorld(t *testing.T) {
	for name, placements := range map[string]string{
		"sky session":   "%0\t@1\ttest\t\n%1\t@9\tremote-agency\t",
		"viewer window": "%0\t@1\ttest\t\n%1\t@1\ttest\t\n%7\t@1\ttest\t@3",
		"other session": "%0\t@1\ttest\t\n%1\t@4\telsewhere\t",
		"unlisted":      "%0\t@1\ttest\t",
	} {
		t.Run(name, func(t *testing.T) {
			mock := &testMock{placementOutput: placements}
			mgr := newTestManager(mock)
			if _, err := mgr.SpawnCommand(context.Background(), testController, control.RoleManager, "pi", "/tmp", "Task"); err == nil {
				t.Fatal("kept a pane outside the local world")
			}
			if call := mock.findCall("kill-pane"); strings.Join(call, " ") != "kill-pane -t %1" || mgr.PaneCount() != 0 {
				t.Fatalf("kill = %v, panes = %d", call, mgr.PaneCount())
			}
			for _, call := range mock.findCalls("set-option") {
				if call[4] == "@agency_task_label" {
					t.Fatalf("labelled the rolled-back pane: %v", call)
				}
			}
		})
	}
}

func TestSpawnRefusesASkyWindowName(t *testing.T) {
	mock := &testMock{skyWindowOutput: "@9\t1\tagency"}
	mgr := newTestManager(mock)
	mgr.cfg.Cloud.Host = "cloud"
	if _, err := mgr.SpawnCommandWindow(context.Background(), testController, control.RoleManager, "agency", "pi", "/tmp", "Task"); err == nil {
		t.Fatal("spawned into a sky window name")
	}
	if mock.findCall("new-window") != nil || mock.findCall("split-window") != nil {
		t.Fatalf("calls = %v", mock.calls)
	}
}

func TestMoveKeepsPanesOutOfTheSky(t *testing.T) {
	ctx := context.Background()
	mock := &testMock{skyWindowOutput: "@9\t1\tagency", placementOutput: "%1\t@1\ttest\t\n%7\t@9\tremote-agency\t@3"}
	mgr := newTestManager(mock)
	mgr.cfg.Cloud.Host = "cloud"
	if err := mgr.MovePane(ctx, "%1", "agency"); err == nil {
		t.Fatal("moved a pane into a sky window name")
	}
	if err := mgr.MovePane(ctx, "%7", "work"); err == nil {
		t.Fatal("moved a sky viewer into a local window")
	}
	if mock.findCall("join-pane") != nil || mock.findCall("break-pane") != nil {
		t.Fatalf("calls = %v", mock.calls)
	}
	if err := mgr.MovePane(ctx, "%1", "work"); err != nil {
		t.Fatal(err)
	}
	if call := mock.findCall("break-pane"); strings.Join(call, " ") != "break-pane -d -s %1 -n work -t test:" {
		t.Fatalf("break = %v", call)
	}
}
