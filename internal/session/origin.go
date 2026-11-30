package session

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// noAuditSession is the session id of a process no login started.
const noAuditSession = "4294967295"

// login is a logind session's origin.
type login struct {
	Remote  bool
	Host    string
	Service string
}

// origins reads where a process came from; tests replace the readers.
type origins struct {
	label   func(pid int) string
	session func(pid int) string
	login   func(id string) (login, error)
	local   func() []net.IP
}

var hostOrigins = origins{label: processLabel, session: auditSession, login: logindSession, local: localAddrs}

// check is nil when pid belongs to a remote SSH login. It refuses a process
// confined like a pane, which every pane and user service is, one no login
// started (tmux jobs, systemd units, cron), and a login from the box.
func (o origins) check(pid int) error {
	if o.confined(pid) {
		return fmt.Errorf("it runs under the %s profile, so a pane or a user service started it", paneProfile)
	}
	id := o.session(pid)
	if id == "" || id == noAuditSession {
		return fmt.Errorf("no login started it")
	}
	session, err := o.login(id)
	if err != nil {
		return fmt.Errorf("its login session %s: %v", id, err)
	}
	if !session.Remote || session.Service != "sshd" {
		return fmt.Errorf("its login session %s is not a remote SSH login", id)
	}
	host := net.ParseIP(session.Host)
	if host == nil {
		return fmt.Errorf("its SSH login came from %q, not an address", session.Host)
	}
	if host.IsLoopback() || host.IsUnspecified() {
		return fmt.Errorf("its SSH login came from the box itself")
	}
	for _, ip := range o.local() {
		if ip.Equal(host) {
			return fmt.Errorf("its SSH login came from the box itself")
		}
	}
	return nil
}

// confined is whether pid runs under the pane profile.
func (o origins) confined(pid int) bool {
	return strings.HasPrefix(o.label(pid), paneProfile)
}

// processLabel is pid's AppArmor label, empty without AppArmor.
func processLabel(pid int) string {
	for _, attr := range []string{"apparmor/current", "current"} {
		if data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/attr/" + attr); err == nil {
			return strings.TrimSpace(strings.TrimRight(string(data), "\x00"))
		}
	}
	return ""
}

// auditSession is the login session pid inherited: set once by the login and
// unchangeable by the process.
func auditSession(pid int) string {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/sessionid")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// logindSession asks logind where a session came from.
func logindSession(id string) (login, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "loginctl", "show-session", id, "--property=Remote", "--property=RemoteHost", "--property=Service").Output()
	if err != nil {
		return login{}, fmt.Errorf("logind does not know it")
	}
	var session login
	for _, line := range strings.Split(string(out), "\n") {
		key, value, _ := strings.Cut(line, "=")
		switch key {
		case "Remote":
			session.Remote = value == "yes"
		case "RemoteHost":
			session.Host = value
		case "Service":
			session.Service = value
		}
	}
	return session, nil
}

// localAddrs are the box's own addresses.
func localAddrs() []net.IP {
	addrs, _ := net.InterfaceAddrs()
	var ips []net.IP
	for _, addr := range addrs {
		if network, ok := addr.(*net.IPNet); ok {
			ips = append(ips, network.IP)
		}
	}
	return ips
}
