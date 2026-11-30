package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A pane that runs sudo is told to hand the exact command to Lemon, and fails.
func TestPaneShimTellsTheAgentToAskLemon(t *testing.T) {
	dir, err := writePaneBin(filepath.Join(t.TempDir(), "pane-bin"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(filepath.Join(dir, "sudo"), "apt", "install", "-y", "gdb").CombinedOutput()
	if err == nil {
		t.Fatal("the shim succeeded")
	}
	for _, want := range []string{"sudo is not available in Agency panes", "ssh shell", "  sudo apt install -y gdb"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("output lacks %q: %s", want, out)
		}
	}
}
