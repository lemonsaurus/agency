package main

import (
	"os"
	"path/filepath"
)

// paneShim answers a confined pane that reaches for privilege: the profile
// refuses the real binaries, and this says what to do instead.
const paneShim = `#!/bin/sh
name=$(basename "$0")
{
	echo "$name is not available in Agency panes: privilege, installs and service restarts are Lemon's."
	echo "Send your controller the exact command for Lemon to run from an ssh shell on the box:"
	printf '  %s' "$name"
	for arg in "$@"; do printf ' %s' "$arg"; done
	echo
} >&2
exit 1
`

// paneShims are the privilege commands a pane gets the shim for.
var paneShims = []string{"sudo", "sudoedit", "su", "doas", "pkexec", "run0"}

// writePaneBin writes the shims into dir and returns it.
func writePaneBin(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for _, name := range paneShims {
		path := filepath.Join(dir, name)
		tmp := path + ".new"
		if err := os.WriteFile(tmp, []byte(paneShim), 0o755); err != nil {
			return "", err
		}
		if err := os.Rename(tmp, path); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// paneBinDir is where the shims live.
func paneBinDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "agency", "pane-bin")
}
