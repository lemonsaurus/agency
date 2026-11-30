package tmux

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/lemonsaurus/agency/internal/config"
)

// MouseUpPaneFallback selects the clicked pane on mouse-up, mirroring the
// default MouseDown1Pane behavior. Ghostty drops some mouse-down events with
// tmux mouse mode on (ghostty#11342), so clicks needed 2-3 tries; acting on
// mouse-up as well makes a single click reliable.
const MouseUpPaneFallback = "if-shell -F '#{||:#{pane_in_mode},#{mouse_any_flag}}' { select-pane -t = ; send-keys -M } { select-pane -t = }"
const PaneContextMenu = `display-menu -t = -x M -y M -T '#[align=centre,fg=#{@agent_color},bold] #{@agency_label} '` +
	` '#{?#{m/r:(copy|view)-mode,#{pane_mode}},⇡  Go To Top,}' '<' {send -X history-top}` +
	` '#{?#{m/r:(copy|view)-mode,#{pane_mode}},⇣  Go To Bottom,}' '>' {send -X history-bottom}` +
	` '' '' ''` +
	` '#{?mouse_word,⌕  Search For #[underscore]#{=/9/...:mouse_word},}' 'C-r' {if -F '#{?#{m/r:(copy|view)-mode,#{pane_mode}},0,1}' 'copy-mode -t='; send -Xt= search-backward -- "#{q:mouse_word}"}` +
	` '#{?mouse_word,⌨  Type #[underscore]#{=/9/...:mouse_word},}' 'C-y' {copy-mode -q; send-keys -l -- "#{q:mouse_word}"}` +
	` '#{?mouse_word,⧉  Copy #[underscore]#{=/9/...:mouse_word},}' 'c' {copy-mode -q; set-buffer -- "#{q:mouse_word}"}` +
	` '#{?mouse_line,≡  Copy Line,}' 'l' {copy-mode -q; set-buffer -- "#{q:mouse_line}"}` +
	` '' '' ''` +
	` '#{?mouse_hyperlink,↗  Type #[underscore]#{=/9/...:mouse_hyperlink},}' 'C-h' {copy-mode -q; send-keys -l -- "#{q:mouse_hyperlink}"}` +
	` '#{?mouse_hyperlink,⛓  Copy #[underscore]#{=/9/...:mouse_hyperlink},}' 'h' {copy-mode -q; set-buffer -- "#{q:mouse_hyperlink}"}` +
	` '' '' ''` +
	` '↔  Horizontal Split' 'h' {if -F '#{@agency_cloud}' {run-shell -b "agency cloud-act spawn #{@agency_cloud} --cmd '\$SHELL'"} {split-window -h}}` +
	` '↕  Vertical Split' 'v' {if -F '#{@agency_cloud}' {run-shell -b "agency cloud-act spawn #{@agency_cloud} --cmd '\$SHELL'"} {split-window -v}}` +
	` '' '' ''` +
	` '#{?#{>:#{window_panes},1},,-}⇡  Swap Up' 'u' {swap-pane -U}` +
	` '#{?#{>:#{window_panes},1},,-}⇣  Swap Down' 'd' {swap-pane -D}` +
	` '#{?pane_marked_set,,-}⇄  Swap Marked' 's' {swap-pane}` +
	` '' '' ''` +
	` '#[fg=#f38ba8,bold]×  #{?@agency_cloud,Destroy,Kill}#[default]' 'X' {if -F '#{@agency_cloud}' {run-shell "agency cloud-act kill #{@agency_cloud}"} {kill-pane}}` +
	` '#{?@agency_cloud,⨯  Close View,}' 'V' {kill-pane}` +
	` '#{?@agency_cloud,📋  Paste Files / Image,}' 'p' {run-shell -b "agency cloud-act paste-image #{@agency_cloud} #{pane_id}"}` +
	` '#[fg=#f9e2af]↻  Respawn#[default]' 'R' {respawn-pane -k}` +
	` '#{?pane_marked,◇  Unmark,◆  Mark}' 'm' {select-pane -m}` +
	` '#{?#{>:#{window_panes},1},,-}□  #{?window_zoomed_flag,Unzoom,Zoom}' 'z' {resize-pane -Z}`

// clipboardCommand returns the system clipboard command, or empty if none found.
func clipboardCommand() string {
	// WSL2: clip.exe pipes to Windows clipboard.
	if _, err := exec.LookPath("clip.exe"); err == nil {
		return "clip.exe"
	}
	if runtime.GOOS == "darwin" {
		return "pbcopy"
	}
	// Linux: prefer wl-copy on Wayland, then xclip, then xsel.
	if _, err := exec.LookPath("wl-copy"); err == nil {
		return "wl-copy"
	}
	if _, err := exec.LookPath("xclip"); err == nil {
		return "xclip -selection clipboard"
	}
	if _, err := exec.LookPath("xsel"); err == nil {
		return "xsel --clipboard --input"
	}
	return ""
}

// GenerateConfig writes an agency-specific tmux.conf and returns its path.
func GenerateConfig(cfg *config.Config, agencyBin string) (string, error) {
	return writeConf("tmux.conf", buildTmuxConf(cfg, agencyBin))
}

// GenerateCloudConfig writes the headless server's tmux.conf and returns its path.
func GenerateCloudConfig(agencyBin string) (string, error) {
	return writeConf("cloud.conf", buildCloudConf(agencyBin))
}

func writeConf(name, content string) (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("finding config dir: %w", err)
	}
	dir := filepath.Join(configDir, "agency")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("creating config dir: %w", err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("writing %s: %w", name, err)
	}
	return path, nil
}

// buildCloudConf configures the headless server that viewer panes attach to
// over SSH. The local Agency owns keybindings, borders, and layout, so this
// server has no prefix and no chrome; each window holds exactly one agent.
func buildCloudConf(agencyBin string) string {
	var b strings.Builder
	b.WriteString("# Agency cloud.conf — auto-generated, do not edit\n\n")
	b.WriteString("set -g prefix None\n")
	b.WriteString("set -s exit-empty off\n")
	// A pane's bare `tmux kill-server` reaches this server and ends every pane.
	b.WriteString("set -s command-alias[100] 'kill-server=run-shell \"echo kill-server is disabled on the Agency server; exit 1\"'\n")
	b.WriteString("set -g status off\n")
	b.WriteString("set -g pane-border-status off\n")
	// agency cloud fit sizes each window to the device focused last.
	b.WriteString("set -g window-size manual\n")
	for _, hook := range []string{"client-attached", "client-detached", "client-resized", "client-session-changed"} {
		fmt.Fprintf(&b, "set-hook -g %s \"run-shell -b '%s cloud fit'\"\n", hook, agencyBin)
	}
	// Mouse on so wheel scroll lands in this server's copy-mode, which holds
	// the real scrollback; the viewer's local history only starts at attach.
	b.WriteString("set -g mouse on\n")
	b.WriteString("set -s set-clipboard on\n")
	b.WriteString("set -g history-limit 50000\n")
	b.WriteString("set -g mode-keys emacs\n")
	b.WriteString("set -g default-terminal \"tmux-256color\"\n")
	b.WriteString("set -ga terminal-overrides \",*256col*:Tc\"\n")
	// No extended-keys-format: the box runs tmux 3.4, which lacks it.
	b.WriteString("set -g extended-keys always\n")
	b.WriteString("set -as terminal-features 'tmux*:extkeys'\n")
	b.WriteString("set -as terminal-features 'tmux*:clipboard'\n")
	b.WriteString("set -ga terminal-features 'tmux*:hyperlinks'\n")
	b.WriteString("bind -n C-Enter send-keys -l '\\033[13;5u'\n")
	b.WriteString(deathHooks(agencyBin))
	return b.String()
}

// deathHooks records every pane exit in the death log. Failed panes stay
// dead until the pane-died hook has read their pid and exit status or signal;
// the hook then kills them. Clean exits close at once, and tmux reports only
// their pane id.
func deathHooks(agencyBin string) string {
	return "set -g remain-on-exit failed\n" +
		fmt.Sprintf("set-hook -g pane-died 'run-shell -b \"%s pane-exit died #{q:socket_path} #{hook_pane}\"'\n", agencyBin) +
		fmt.Sprintf("set-hook -g pane-exited 'run-shell -b \"%s pane-exit exited #{q:socket_path} #{hook_pane}\"'\n", agencyBin)
}

func buildTmuxConf(cfg *config.Config, agencyBin string) string {
	var b strings.Builder

	// Header.
	b.WriteString("# Agency tmux.conf — auto-generated, do not edit\n\n")

	// Prefix.
	b.WriteString("# Prefix\n")
	fmt.Fprintf(&b, "unbind C-b\n")
	fmt.Fprintf(&b, "set -g prefix %s\n", cfg.Keys.Prefix)
	fmt.Fprintf(&b, "bind %s send-prefix\n\n", cfg.Keys.Prefix)

	// General settings.
	b.WriteString("# General\n")
	b.WriteString("set -g mouse on\n")
	b.WriteString("set -s set-clipboard on\n")
	b.WriteString("set -g history-limit 50000\n")
	b.WriteString("set -g mode-keys emacs\n")
	b.WriteString("set -g status-keys emacs\n")
	b.WriteString("set -g base-index 1\n")
	b.WriteString("set -g pane-base-index 1\n")
	b.WriteString("set -g renumber-windows on\n")
	b.WriteString("set -g default-terminal \"tmux-256color\"\n")
	b.WriteString("set -ga terminal-overrides \",*256col*:Tc\"\n")
	// Extended keys (CSI u): required for tmux to decode modified keys like
	// Ctrl+Shift+C from modern terminals. Paste bug with csi-u was fixed
	// in tmux 3.6 (tmux#4175).
	b.WriteString("set -g extended-keys always\n")
	b.WriteString("set -gs extended-keys-format csi-u\n")
	b.WriteString("set -as terminal-features 'xterm*:extkeys'\n")
	b.WriteString("set -as terminal-features 'tmux*:extkeys'\n")
	b.WriteString("set -as terminal-features 'xterm*:clipboard'\n")
	// Hyperlinks: tmux 3.4+ relays OSC 8 natively when the terminal-features
	// 'hyperlinks' flag is set — no DCS passthrough required. allow-passthrough
	// was previously enabled here but caused outer-terminal scrollback to record
	// tmux's full-screen redraws, which made wheel-scroll appear to "loop" the
	// latest screen.
	b.WriteString("set -ga terminal-features 'xterm*:hyperlinks'\n")
	b.WriteString("set -ga terminal-features 'tmux*:hyperlinks'\n")
	// Ctrl+Enter workaround: tmux strips the Ctrl modifier from Enter,
	// sending plain \r which apps can't distinguish from regular Enter.
	// Explicitly send the CSI u encoded form so crossterm-based apps
	// (like Claude Code) see it as Ctrl+Enter.
	b.WriteString("bind -n C-Enter send-keys -l '\\033[13;5u'\n")
	b.WriteString("unbind -n Home\n")
	b.WriteString("unbind -n End\n")
	b.WriteString(deathHooks(agencyBin))
	// Ctrl+V uploads clipboard files or an image from Earth. Text paste stays
	// with the terminal's Ctrl+Shift+V binding.
	fmt.Fprintf(&b, "bind -n C-v if -F '#{@agency_cloud}' { run-shell -b \"%s cloud-act paste-image #{@agency_cloud} #{pane_id}\" } { send-keys C-v }\n\n", agencyBin)

	// Keep the pane menu available when a fullscreen application captures mouse input.
	fmt.Fprintf(&b, "bind -T root MouseDown3Pane %s\n", PaneContextMenu)
	// Mouse-up click fallbacks: Ghostty drops some mouse-down events
	// (ghostty#11342), so pane/status clicks needed multiple tries.
	b.WriteString("# Mouse-up click fallbacks (Ghostty drops some mouse-downs, ghostty#11342)\n")
	fmt.Fprintf(&b, "bind -T root MouseUp1Pane %s\n", MouseUpPaneFallback)
	b.WriteString("bind -T root MouseUp1Status select-window -t =\n\n")

	// Worlds: the local session and the remote one holding cloud viewers. The
	// status-left badge toggles on mouse-up only, so a click never fires twice.
	remote := cfg.Session.RemoteName()
	inRemote := fmt.Sprintf("#{==:#{session_name},%s}", remote)
	world := fmt.Sprintf(`run-shell -b "%s world '#{client_name}' '#{session_name}'"`, agencyBin)
	newWindow := fmt.Sprintf(`command-prompt -p 'New window:' { run-shell -b "%s new-window '#{session_name}' '%%%%' '#{pane_current_path}'" }`, agencyBin)
	rename := fmt.Sprintf(`command-prompt -F -I '#W' -p 'Rename window:' { run-shell -b "%s rename-window '#{window_id}' '%%%%' >/dev/null" }`, agencyBin)
	worldItem := fmt.Sprintf(`'#{?%s,♁  Earth,☁  Sky}' 'k' { %s }`, inRemote, world)
	// A swap links no window, so the window-linked hook below misses it.
	swapped := ""
	if cfg.Cloud.Host != "" {
		swapped = fmt.Sprintf(` ; run-shell -b "%s window-moved"`, agencyBin)
	}
	b.WriteString("# Worlds\n")
	fmt.Fprintf(&b, "bind %s %s\n", cfg.Keys.World, world)
	fmt.Fprintf(&b, "bind %s %s\n", cfg.Keys.NewWindow, newWindow)
	fmt.Fprintf(&b, "bind -T root MouseUp1StatusLeft %s\n", world)
	fmt.Fprintf(&b, "bind -T root MouseDown3StatusLeft display-menu -T '#[align=centre] #{session_name} ' -t = -x M -y W '+  New Window' 'n' { %s } '' %s\n", newWindow, worldItem)
	fmt.Fprintf(&b, "bind -T root MouseDown3Status display-menu -T '#[align=centre] #{window_index}:#{window_name} ' -t = -x W -y W"+
		" '+  New Window' 'n' { %s }"+
		" '✎  Rename' 'r' { %s }"+
		" '#{?#{>:#{session_windows},1},,-}⇠  Swap Left' 'l' { swap-window -t :-1%s }"+
		" '#{?#{>:#{session_windows},1},,-}⇢  Swap Right' 'R' { swap-window -t :+1%s }"+
		" '#{?%s,,☁  Send to Sky}' 's' { confirm-before -p 'Send #W to the sky? (y/n)' { run-shell -b \"%s send-to-sky '#{client_name}' '#{window_id}'\" } }"+
		" '#[fg=#f38ba8,bold]×  #{?%s,Destroy,Kill}#[default]' 'X' { if -F '%s' { run-shell -b \"%s cloud-act kill-window '#{window_name}'\" } { kill-window } }"+
		" '' %s\n", newWindow, rename, swapped, swapped, inRemote, agencyBin, inRemote, inRemote, agencyBin, worldItem)
	b.WriteString("\n")

	// Clipboard: drag to select, Ctrl+C to copy.
	// MouseDragEnd keeps the selection without auto-copying to clipboard.
	// This prevents spurious drags from overwriting the clipboard.
	clipCmd := clipboardCommand()
	if clipCmd != "" {
		b.WriteString("# Clipboard\n")
		fmt.Fprintf(&b, "set -s copy-command '%s'\n", clipCmd)
		// If the drag was zero-distance (same start/end cell), it was a phantom
		// drag from WezTerm — cancel copy-mode silently. Otherwise keep the selection.
		b.WriteString("bind-key -T copy-mode MouseDragEnd1Pane if-shell -F '#{&&:#{==:#{selection_start_x},#{selection_end_x}},#{==:#{selection_start_y},#{selection_end_y}}}' 'send-keys -X cancel' 'send-keys -X stop-selection'\n")
		b.WriteString("bind-key -T copy-mode C-c send-keys -X copy-pipe-and-cancel\n")
		b.WriteString("\n")
	}

	// Catppuccin Mocha colors.
	b.WriteString("# Catppuccin Mocha theme\n")
	fmt.Fprintf(&b, "set -g pane-border-style fg=%s\n", cfg.Theme.InactiveBorder)
	// Active border: dynamically resolves to the focused pane's @agent_color.
	fmt.Fprintf(&b, "set -g pane-active-border-style \"#{?#{@agent_color},fg=#{@agent_color},fg=%s}\"\n", cfg.Theme.ActiveBorder)
	fmt.Fprintf(&b, "set -g menu-style bg=%s,fg=%s\n", cfg.Theme.StatusBG, cfg.Theme.StatusFG)
	fmt.Fprintf(&b, "set -g menu-selected-style bg=%s,fg=%s,bold\n", cfg.Theme.ActiveBorder, cfg.Theme.StatusBG)
	fmt.Fprintf(&b, "set -g menu-border-style fg=%s\n", cfg.Theme.ActiveBorder)
	b.WriteString("set -g menu-border-lines rounded\n")
	b.WriteString("set -g pane-border-status top\n")
	b.WriteString("set -g pane-border-lines single\n")
	// Label format: show @agency_label with colored badge for agency panes,
	// fall back to the live folder for plain terminal panes.
	// Note: #, is tmux's escape for a literal comma inside format strings.
	fmt.Fprintf(&b, "set -g pane-border-format \"#{?#{@agency_label},#[bg=#{@agent_color}#,fg=#1e1e2e#,bold] #{@agency_label} #[default] ,#[fg=#585b70] #{b:pane_current_path} }#{?#{@agency_promotion},#[fg=#f9e2af#,bold] promotion pending: Prefix+%s #[default],}#{?#{@agency_upload},#[fg=#{@agency_upload_color}#,bold] #{@agency_upload} #[default],}\"\n\n", cfg.Keys.ApprovePromotion)

	// Status bar.
	b.WriteString("# Status bar\n")
	b.WriteString("set -g status on\n")
	b.WriteString("set -g status-position bottom\n")
	b.WriteString("set -g status-interval 5\n")
	fmt.Fprintf(&b, "set -g status-style bg=%s,fg=%s\n", cfg.Theme.StatusBG, cfg.Theme.StatusFG)
	// No leading space: the terminal's window padding takes the badge color.
	fmt.Fprintf(&b, "set -g status-left \"#{?#{==:#{session_name},%s},#[bg=#fab387#,fg=#1e1e2e#,bold]☁ sky  ,#[bg=#a6e3a1#,fg=#1e1e2e#,bold]♁ earth  }#[default] \"\n", cfg.Session.RemoteName())
	b.WriteString("set -g status-left-length 30\n")
	b.WriteString("set -g status-right \"#{pane_count} panes | %H:%M \"\n")
	b.WriteString("set -g status-right-length 50\n\n")

	// Window/pane styling.
	b.WriteString("# Window styling\n")
	fmt.Fprintf(&b, "set -g window-status-style fg=%s\n", cfg.Theme.StatusFG)
	b.WriteString("set -g window-status-current-style fg=#89b4fa,bold\n")
	// Attention: window name lights up when an agent inside waits for input.
	b.WriteString("set -g window-status-format \"#{?#{@agency_attention},#[fg=#f9e2af#,bold],}#I:#W#F\"\n")
	fmt.Fprintf(&b, "set -g message-style bg=%s,fg=%s\n\n", cfg.Theme.StatusBG, cfg.Theme.StatusFG)

	// Spawn keybindings. Popups carry AGENCY_CLOUD_WINDOW so that, from a
	// viewer pane, the palette and spawn dialogs create the agent on the box.
	b.WriteString("# Agent spawn keybindings\n")
	fmt.Fprintf(&b, "bind %s display-popup -e 'AGENCY_CLOUD_WINDOW=#{@agency_cloud}' -E -w 40 -h 15 \"%s palette\"\n", cfg.Keys.Palette, agencyBin)

	// Terminal: spawn a tracked terminal pane via agency (so it gets a label + color)
	// in the window the key was pressed in. stdout is the new pane id, which
	// run-shell would otherwise show in view mode over the new pane.
	fmt.Fprintf(&b, "bind %s if -F '#{@agency_cloud}' { run-shell \"%s cloud-act spawn #{@agency_cloud} --cmd '\\$SHELL' >/dev/null\" } { run-shell \"%s spawn --window \\\"#{window_name}\\\" --cmd \\\"$SHELL\\\" #{pane_current_path} >/dev/null\" }\n", cfg.Keys.Terminal, agencyBin, agencyBin)

	// Keys 2-5: agent spawn dialogs pre-filled with focused pane's directory.
	i := 2
	for _, name := range cfg.AgentOrder {
		if _, ok := cfg.Agents[name]; ok {
			fmt.Fprintf(&b, "bind %d display-popup -e 'AGENCY_CLOUD_WINDOW=#{@agency_cloud}' -E -w 50 -h 7 \"%s spawn-dialog %s #{pane_current_path}\"\n", i, agencyBin, name)
			i++
			if i > 5 {
				break
			}
		}
	}
	b.WriteString("\n")

	// Auto-reshuffle on window resize.
	b.WriteString("# Auto-reshuffle layout on resize\n")
	fmt.Fprintf(&b, "set-hook -g client-resized \"run-shell -b '%s relayout'\"\n\n", agencyBin)

	// The cloud host streams only the sky viewers on screen: tell the daemon
	// whenever what is on screen may have changed.
	if cfg.Cloud.Host != "" {
		b.WriteString("# Park sky viewers that leave the screen; size sky windows to the focused device; keep the sky's window order\n")
		b.WriteString("set -g focus-events on\n")
		for _, hook := range []string{"session-window-changed", "client-session-changed", "client-detached", "window-pane-changed", "after-resize-pane"} {
			fmt.Fprintf(&b, "set-hook -g %s \"run-shell -b '%s visibility'\"\n", hook, agencyBin)
		}
		for _, hook := range []string{"client-attached", "client-focus-in"} {
			fmt.Fprintf(&b, "set-hook -g %s \"run-shell -b '%s focus'\"\n", hook, agencyBin)
		}
		// Every move of a sky window relinks it; the box keeps the order for all devices.
		fmt.Fprintf(&b, "set-hook -g window-linked \"if -F '#{==:#{hook_session_name},%s}' { run-shell -b '%s window-moved' }\"\n", remote, agencyBin)
		b.WriteString("\n")
	}

	// Navigation.
	b.WriteString("# Navigation\n")
	b.WriteString("bind Up select-pane -U\n")
	b.WriteString("bind Down select-pane -D\n")
	b.WriteString("bind Left select-pane -L\n")
	b.WriteString("bind Right select-pane -R\n")
	b.WriteString("bind S-Up resize-pane -U 5\n")
	b.WriteString("bind S-Down resize-pane -D 5\n")
	b.WriteString("bind S-Left resize-pane -L 5\n")
	b.WriteString("bind S-Right resize-pane -R 5\n\n")

	// Layout keybindings.
	b.WriteString("# Layout\n")
	fmt.Fprintf(&b, "bind %s run-shell \"%s layout tiled\"\n", cfg.Keys.LayoutTiled, agencyBin)
	fmt.Fprintf(&b, "bind %s run-shell \"%s layout columns\"\n", cfg.Keys.LayoutColumns, agencyBin)
	fmt.Fprintf(&b, "bind %s run-shell \"%s layout rows\"\n", cfg.Keys.LayoutRows, agencyBin)
	fmt.Fprintf(&b, "bind %s run-shell \"%s layout main-vertical\"\n", cfg.Keys.LayoutMainVert, agencyBin)
	fmt.Fprintf(&b, "bind %s next-layout\n\n", cfg.Keys.LayoutCycle)

	// Management.
	b.WriteString("# Management\n")
	fmt.Fprintf(&b, "bind %s if -F '#{@agency_cloud}' { confirm-before -p 'Destroy remote agent #{@agency_label}? (y/n)' 'run-shell \"%s cloud-act kill #{@agency_cloud}\"' } { confirm-before -y -p 'Kill pane? (y/n)' kill-pane }\n", cfg.Keys.KillPane, agencyBin)
	// Killing Agency takes both worlds; the remote one goes first so the client
	// lands in the local session before it closes.
	fmt.Fprintf(&b, "bind %s confirm-before -y -p 'Kill session? (y/n)' \"run-shell 'tmux kill-session -t =%s; tmux kill-session -t =%s'\"\n", cfg.Keys.KillSession, cfg.Session.RemoteName(), cfg.Session.Name)
	fmt.Fprintf(&b, "bind %s resize-pane -Z\n", cfg.Keys.Zoom)
	fmt.Fprintf(&b, "bind %s set-window-option synchronize-panes\n", cfg.Keys.Broadcast)
	fmt.Fprintf(&b, "bind %s display-popup -E -w 64 -h 7 \"%s broadcast-dialog\"\n", cfg.Keys.BroadcastInput, agencyBin)
	fmt.Fprintf(&b, "bind %s if -F '#{@agency_cloud}' { confirm-before -p 'Promote remote worker #{@agency_label} to manager? (y/n)' 'run-shell \"%s cloud-act approve #{@agency_cloud}\"' } { confirm-before -p 'Promote worker #{pane_id} to manager? (y/n)' 'run-shell \"%s approve-promotion #{pane_id}\"' }\n", cfg.Keys.ApprovePromotion, agencyBin, agencyBin)
	fmt.Fprintf(&b, "bind %s detach-client\n", cfg.Keys.Detach)
	fmt.Fprintf(&b, "bind %s respawn-pane -k\n", cfg.Keys.Respawn)
	fmt.Fprintf(&b, "bind %s copy-mode\n", cfg.Keys.CopyMode)
	fmt.Fprintf(&b, "bind %s paste-buffer\n", cfg.Keys.Paste)
	return b.String()
}
