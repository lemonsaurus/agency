package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/lemonsaurus/agency/internal/control"
)

// spawnArgs is a parsed `agency spawn` command line.
type spawnArgs struct {
	window, role, label, prompt string
	index                       int
	agent                       string
	dirs                        []string // absolute, existing; the working directory when none were given
	command                     []string // the words after --cmd; nil for an agent spawn
}

// parseSpawnArgs reads options anywhere before --cmd, so a flag after the agent
// name is an option and never a directory. It resolves every directory, and
// any problem fails the whole spawn before a pane exists.
func parseSpawnArgs(args []string) (spawnArgs, error) {
	var req spawnArgs
	var positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--cmd" {
			req.command = args[i+1:]
			break
		}
		if !strings.HasPrefix(arg, "--") {
			positional = append(positional, arg)
			continue
		}
		if i+1 >= len(args) {
			return req, fmt.Errorf("spawn option %s needs a value", arg)
		}
		i++
		value := args[i]
		switch arg {
		case "--window":
			req.window = value
		case "--index":
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 {
				return req, errors.New("--index must be a window index from 1")
			}
			req.index = n
		case "--label":
			req.label = value
		case "--prompt":
			req.prompt = value
		case "--role":
			parsed, err := control.ParseRole(value)
			if err != nil || parsed == control.RoleController {
				return req, errors.New("role must be manager or worker")
			}
			req.role = string(parsed)
		default:
			return req, fmt.Errorf("unknown spawn option %s", arg)
		}
	}
	if req.index > 0 && req.window == "" {
		return req, errors.New("--index needs --window")
	}
	if req.command != nil {
		if len(positional) > 0 {
			return req, fmt.Errorf("unexpected argument %q before --cmd", positional[0])
		}
		if len(req.command) == 0 {
			return req, errors.New("--cmd needs a command")
		}
		if req.prompt != "" {
			return req, errors.New("--prompt needs an agent, not --cmd")
		}
		return req, nil
	}
	if len(positional) == 0 {
		return req, errors.New("agent or command is required")
	}
	req.agent, req.dirs = positional[0], positional[1:]
	if len(req.dirs) == 0 {
		req.dirs = []string{currentDir()}
	}
	for i, dir := range req.dirs {
		abs, err := resolveDir(dir)
		if err != nil {
			return req, err
		}
		req.dirs[i] = abs
	}
	return req, nil
}

// requireCloudPlacement refuses an SSH spawn that names neither a role nor a
// window: it would become a controller in the first window, which only a
// human spawn from a keybinding does on purpose.
func requireCloudPlacement(req spawnArgs) error {
	if req.role == "" && req.window == "" {
		return errors.New("cloud spawn needs --role or --window")
	}
	return nil
}
