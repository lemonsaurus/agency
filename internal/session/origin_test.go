package session

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/lemonsaurus/agency/internal/control"
)

// fakeOrigins places pid 500 in Lemon's SSH login from 84.215.90.9 and every
// other pid by the table.
func fakeOrigins(labels map[int]string, sessions map[int]string, logins map[string]login) origins {
	return origins{
		label:   func(pid int) string { return labels[pid] },
		session: func(pid int) string { return sessions[pid] },
		login: func(id string) (login, error) {
			if session, ok := logins[id]; ok {
				return session, nil
			}
			return login{}, errors.New("logind does not know it")
		},
		local: func() []net.IP { return []net.IP{net.ParseIP("10.0.0.5"), net.ParseIP("100.64.0.9")} },
	}
}

// Only a remote SSH login acts for Lemon. A systemd-run or user service runs
// under the pane profile; setsid, nohup and a profile change keep the pane's
// session; cron and tmux jobs have no login; SSH from the box itself comes
// from a loopback or a local address.
func TestOnlyARemoteSSHLoginIsLemon(t *testing.T) {
	o := fakeOrigins(
		map[int]string{1: "unconfined", 2: "agency-pane (enforce)", 3: "unconfined", 4: "agency-serve (unconfined)", 5: "unconfined", 6: "unconfined", 7: "unconfined", 8: "docker-default (enforce)", 9: "unconfined"},
		map[int]string{1: "100", 2: "100", 3: "126895", 4: "126895", 5: "4294967295", 6: "200", 7: "201", 8: "126895", 9: "202"},
		map[string]login{
			"100": {Remote: true, Host: "84.215.90.9", Service: "sshd"},
			"200": {Remote: true, Host: "127.0.0.1", Service: "sshd"},
			"201": {Remote: true, Host: "100.64.0.9", Service: "sshd"},
			"202": {Remote: false, Service: "su"},
		})
	for pid, want := range map[int]string{
		1: "",
		2: "agency-pane profile",
		3: "its login session 126895",
		4: "its login session 126895",
		5: "no login started it",
		6: "from the box itself",
		7: "from the box itself",
		8: "its login session 126895",
		9: "not a remote SSH login",
	} {
		err := o.check(pid)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("pid %d: err = %v, want %q", pid, err, want)
		}
	}
}

// On the cloud box a process outside every pane is Lemon only from a remote
// SSH login; a tmux job, which any pane can start with run-shell, is not.
func TestCloudRequesterOutsidePanesMustBeARemoteLogin(t *testing.T) {
	mock := &testMock{listOutput: "1\tcontrol\t%0\t0\tpi\t/tmp\t1\t100\tcontroller\t\t%0"}
	mgr := newTestManager(mock)
	mgr.RemoteIsHuman = true
	mgr.processLineage = lineages(map[int][]int{500: {500, 400}, 300: {300, 42}})
	mgr.origins = fakeOrigins(map[int]string{300: "agency-serve (unconfined)"}, map[int]string{500: "7", 300: "126895"},
		map[string]login{"7": {Remote: true, Host: "84.215.90.9", Service: "sshd"}})
	if err := mgr.AdoptOrphans(context.Background()); err != nil {
		t.Fatal(err)
	}
	req, err := mgr.ResolveRequester(context.Background(), 500)
	if err != nil || !req.Human || req.Role != control.RoleController {
		t.Fatalf("Lemon's SSH login: %+v %v", req, err)
	}
	if req, err := mgr.ResolveRequester(context.Background(), 300); err == nil || req.Human || !strings.Contains(err.Error(), "is not Lemon") {
		t.Fatalf("tmux job: %+v %v", req, err)
	}
}

// On a device a tmux job is the human's keybinding, unless it runs under the
// pane profile.
func TestDeviceTmuxJobUnderThePaneProfileIsNotHuman(t *testing.T) {
	mock := &testMock{listOutput: "1\tjournalia\t%0\t0\tpi\t/tmp\t1\t100\tcontroller\t\t%0"}
	mgr := newTestManager(mock)
	mgr.processLineage = lineages(map[int][]int{300: {300, 42}})
	mgr.origins = fakeOrigins(map[int]string{300: "agency-pane (enforce)"}, nil, nil)
	if err := mgr.AdoptOrphans(context.Background()); err != nil {
		t.Fatal(err)
	}
	if req, err := mgr.ResolveRequester(context.Background(), 300); err == nil || req.Human {
		t.Fatalf("confined tmux job: %+v %v", req, err)
	}
}
