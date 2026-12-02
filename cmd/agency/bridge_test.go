package main

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/lemonsaurus/agency/internal/ipc"
)

// 2 Dec call: the phone spawned %279 for a cleanup, found the socket a dead %279 left behind, and
// sent before the new Pi listened: "bridge unavailable".
func TestBridgeListeningDialsTheSocket(t *testing.T) {
	home, err := os.MkdirTemp("", "br")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	t.Setenv("HOME", home)
	daemon := filepath.Join(home, "daemon.sock")
	if bridgeListening(daemon, "%7") {
		t.Fatal("no socket reads as listening")
	}
	path, _ := ipc.BridgePath(daemon, "%7")
	os.MkdirAll(filepath.Dir(path), 0o700)
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	if !bridgeListening(daemon, "%7") {
		t.Fatal("a listening bridge reads as down")
	}
	listener.SetUnlinkOnClose(false)
	listener.Close()
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("the dead bridge's socket file should remain: %v", err)
	}
	if bridgeListening(daemon, "%7") {
		t.Fatal("a dead bridge's leftover socket reads as listening")
	}
}
