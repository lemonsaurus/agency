<div align="center">

<img src="assets/logo.png" alt="Agency logo" width="200" />

*a beautiful terminal multiplexer grid for color coded agent sessions*

![Go version](https://img.shields.io/badge/go-1.24+-00ADD8) ![tmux](https://img.shields.io/badge/tmux-3.5%2B-1BB91F) ![License](https://img.shields.io/badge/license-MIT-blue) 
</div>

---

https://github.com/user-attachments/assets/0ddf6f56-4c13-4603-a85e-6e95914c4184

---

## Install

```bash
curl -fsSL https://raw.githubusercontent.com/lemonsaurus/agency/main/install.sh | bash
```

This handles everything — installs tmux 3.5+ (building from source if your distro's version is too old), Go 1.24+, and agency itself. Sudo is only used for system-level installs (`apt`, `/usr/local`); everything else runs as your user.

You'll also need at least one agent CLI: `claude`, `codex`, `gemini`, `pi`, or any command you like.

<details>
<summary>Manual install</summary>

#### Requirements

- **Go 1.24+**
- **tmux 3.5+** (most distros ship an older version — Ubuntu 24.04 has 3.2a)
- `socat` or `nc` for the agent self-spawn script

#### Building tmux 3.5+ from source

```bash
sudo apt install -y build-essential libevent-dev libncurses-dev \
  autoconf automake pkg-config bison

TMUX_VERSION=3.5a
curl -sL "https://github.com/tmux/tmux/releases/download/${TMUX_VERSION}/tmux-${TMUX_VERSION}.tar.gz" \
  | tar xz
cd tmux-${TMUX_VERSION}
./configure && make -j$(nproc) && sudo make install
tmux -V   # should show 3.5a or newer
```

> If `tmux -V` still reports the old version, make sure `/usr/local/bin` comes before `/usr/bin` in your `$PATH`.

After upgrading, kill any running tmux server so it picks up the new binary: `tmux kill-server`

#### Building agency

```bash
git clone https://github.com/lemonsaurus/agency
cd agency
make install          # builds and copies to ~/.local/bin/
```

</details>

---

## What is this?

Agency turns your terminal into a Bloomberg-style multi-terminal workstation. Every pane stays on screen in a tiled grid — no tabs, no alt-tabbing, no context switching. Designed for giant ultrawide monitor nerds who are trying to juggle and keep track of 10+ terminal sessions.

Each pane gets a unique color and its folder name in the top border. A separate task label appears in Pi's input badge. Hotkeys start pi, claudejail, codex and gemini sessions.

<sub>PS: This is not really appropriate for a small monitor - for that use case, maybe check out [agent deck](https://github.com/asheshgoplani/agent-deck).</sub>

---

## Features

- **Everything on screen at once** — tiled grid layout, auto-rebalances on every spawn
- **Per-pane labels**: colored folder borders and editable task labels that survive restarts and handoffs
- **Directory-aware spawning** — `agency spawn claude ~/projects/api ~/projects/frontend` opens one pane per directory
- **Glob support** — `agency spawn claude ~/projects/client-*` expands via your shell
- **Bounded delegation**: controllers create managers, managers create workers, workers cannot spawn
- **Spawn dialog** — `Prefix+2/3/4/5` opens a directory picker pre-filled with the current pane's path
- **Command palette** — `Prefix+a` fuzzy-searches all configured agent types
- **Crash recovery** — if agency restarts, it re-adopts existing tmux panes automatically
- **Isolated tmux config** — agency manages its own `tmux.conf`, never touches your `~/.tmux.conf`
- **Catppuccin Mocha theme** — inline, no plugin dependencies

<img width="2280" height="1045" alt="image" src="https://github.com/user-attachments/assets/23e60f00-ea89-4b4f-920a-54a326983a20" />


---

## Quick start

```bash
agency                            # launch (creates a new tmux session, or reattaches)
```

Inside the session, use `Prefix+a` (`Ctrl+Space, a`) to open the command palette and pick an agent type. Or use the number keys:

| Shortcut | Action |
|---|---|
| `Prefix+1` | New plain terminal (in current pane's directory) |
| `Prefix+2` | Spawn pi (opens directory picker) |
| `Prefix+3` | Spawn claudejail |
| `Prefix+4` | Spawn codex |
| `Prefix+5` | Spawn gemini |
| `Prefix+a` | Command palette (all agent types) |

---

## CLI reference

```
agency                              Launch session (or reattach if one exists)
agency --migrate-controller <pane>   Migrate a legacy session under the selected controller
agency spawn <agent> [dir...]       Spawn one pane per directory, printing each pane id
agency spawn --cmd "htop" [dir]     Spawn an arbitrary command
agency spawn --role <role> --label "task" ...  Programmatic manager or worker spawn
agency spawn --prompt "text" ...               Start the agent on a first prompt
agency label [--pane %N]             Read a pane's task label
agency label [--pane %N] -- "task"    Set a pane's task label (empty clears)
agency restore [--dry-run] [--skip ...]  Rebuild the sky session from its saved panes after tmux died
agency whoami [--role]               Print current pane authority
agency capabilities                 Print running daemon protocol and promotion shortcut
agency replace [--cmd "..." dir]     Start a role-preserving successor
agency send [--no-enter] [--again] <pane-id> <text>  Send text to a pane and press Enter
agency request-promotion <reason>    Request worker promotion
agency approve-promotion <pane>      Approve promotion (human tmux authority only)
agency kill <pane-id>               Kill a specific pane
agency kill-all                     Kill all managed panes
agency list                         List all panes
agency budget [--json]              Box budget: headroom, queue, jobs, and what each pane costs
agency budget cancel <ticket>       Drop a queued spawn or job
agency budget scopes                Move tmux and every pane into their systemd scopes now
agency top                          Live budget view
agency job [--cost 4c,6g] -- <cmd>  Run a heavy command once the box has budget for it
agency layout <name>                Switch layout (tiled, columns, rows, main-vertical)
agency attach                       Reattach to a running session
agency serve                        Headless daemon on its own tmux server (the cloud box)
agency cloud <command> ...          Run a CLI command against the headless server (over SSH)
agency cloud ask [--timeout 10m] <pane> <text>  Print the requested Pi turn's final reply
agency cloud projects --json         List directories under ~/git/*/*
agency cloud models                  Every bridged pane's model and the models Pi offers
agency cloud model <pane> [model]    Read or switch a pane's model: provider/id[:thinking]
agency cloud interrupt <pane>        Press Escape in a pane to stop Pi's running turn
agency cloud spend                   GPT-Live dollars this month (needs OPENAI_ADMIN_KEY)
agency cloud live start <json>       Create a GPT-Live session the box drives: {voice, accent, sdp}
agency cloud live status|said|discord|discord-done|close
agency sync-cloud                   Mirror the cloud host's panes into the sky harness
agency config                       Print resolved config
agency logs                         Print path to the log file (tail -f it)
agency log deaths [--since 7d] [--pane %N] [--json] [-f]  Why panes ended
agency help                         Show help
```

You can also spawn multiple agents across many directories in one shot:

```bash
# One claude pane per client directory
agency spawn claude ~/projects/client-*/

# Three codex panes, explicit paths
agency spawn codex ~/api ~/frontend ~/infra
```

---

## Keyboard shortcuts

The tmux prefix is **`Ctrl+Space`**.

### Spawning

| Shortcut | Action |
|---|---|
| `Prefix+a` | Command palette |
| `Prefix+c` | New named window with a shell (in the current world) |
| `Prefix+1` | New terminal |
| `Prefix+2–5` | Spawn agent (opens directory picker) |

### Navigation

| Shortcut | Action |
|---|---|
| `Prefix+Arrow` | Move focus between panes |
| `Prefix+Shift+Arrow` | Resize pane |
| Click | Focus pane (mouse enabled) |
| Scroll | Scroll pane history |

### Layout

| Shortcut | Action |
|---|---|
| `Prefix+=` | Tiled grid (even distribution) |
| `Prefix+\|` | All columns (ultrawide mode) |
| `Prefix+-` | All rows stacked |
| `Prefix+m` | Main pane left, stacked right |
| `Prefix+Space` | Cycle through layouts |

### Management

| Shortcut | Action |
|---|---|
| `Prefix+x` | Kill focused pane (with confirmation) |
| `Prefix+q` | Kill both worlds (Enter or y to confirm) |
| `Prefix+f` | Zoom/unzoom focused pane |
| `Prefix+b` | Broadcast — type in all panes at once |
| `Prefix+P` | Confirm the focused worker's pending promotion |
| `Prefix+r` | Respawn dead pane |
| `Prefix+d` | Detach (session keeps running) |
| `Prefix+k` | Switch between local and the sky harness |

---

## How delegation works

Agency assigns three pane roles:

- `controller`: human-created, creates managers
- `manager`: creates workers
- `worker`: cannot create panes

Tmux keybindings and popups carry human authority rather than focused-pane authority. New sessions name the first window `control`; default human spawns create controllers there. Agent spawns require an explicit child role and a descriptive task label. `agency-spawn` derives the role from the caller's live authority and accepts `--label`.

Role, parent, root, pending promotion, and task labels live in tmux pane options for restart adoption. `agency replace` starts a successor in the same window and directory, with optional command and directory overrides for context handoff. It preserves the task label, transfers children, and returns the successor pane ID. The old pane stays alive until the caller checks the successor and retires itself.

Workers request promotion with `agency request-promotion <reason>`. A yellow pane badge marks the pending request. Focus that pane, press `Ctrl+Space`, then `Shift+P`, and confirm with `y`. Approval changes the worker to a manager under its root controller and moves it to its former manager's window. Pi refreshes its tools on the next prompt. Managers cannot become controllers through promotion.

Every role can hand off without promotion. Lemon types `/handoff`; a Pi agent calls the agency tool's `handoff` action, with its successor's first step as `text`. Both write a context file, start the successor with `agency replace`, and retire the old pane once the successor is up. Failed handoffs keep the original pane and pending input. `agency capabilities` reports the running daemon protocol, configured approval shortcut, and `paneLabels: true`; Pi reports outdated runtimes explicitly.

Agency's API rejects approval from agent processes. The keyboard flow uses tmux process ancestry and human confirmation. Agents with unrestricted shell access are not sandboxed from the tmux server.

For an existing two-role session, stop the old Agency backend without killing the tmux session, then launch `agency --migrate-controller <root-pane>`. The selected root manager becomes the controller. Other roles remain unchanged, other root managers become its children, and worker roots point to it. Legacy workers attached directly to the controller can request promotion. New spawns follow controller → manager → worker.

## Task labels

```bash
agency spawn --role manager --label 'Cloud Harness Setup' pi ~/git/agency
agency label                                  # current pane, plain stdout
agency label --pane %7                        # another pane
agency label -- 'Cloud Harness Setup'         # edit current pane
agency label --pane %7 -- 'Cloud Harness Setup'
agency label -- ''                            # clear current label
agency label --if-empty -- 'Cloud Setup'       # name current pane only if empty; print resulting label
```

Labels are single-line text, at most 100 Unicode code points, without control characters or Unicode line/paragraph separators. Every programmatic spawn requires a nonblank label; human keybindings and popups can create unnamed panes. Workers can edit their own label. Managers and controllers can edit any pane. All roles can read labels.

`agency label` identifies the caller through authenticated process ancestry. Reads print the label, or nothing when unset. Writes are silent except `--if-empty`, which atomically initializes the current pane's label and prints the resulting label. `agency list --json` includes an optional `taskLabel`. Pi generates a 1 to 3 word label from the first message in an unnamed pane. Pi's `/label` command edits the input badge; folder borders remain separate.

Task labels use `@agency_task_label`; folder borders use `@agency_label`. Both survive daemon restarts. Replacement panes inherit their task label and show the replacement directory in their border.

## Cloud panes

With `[cloud] host` set, Agency has two worlds: the local session and the sky harness (`remote-<session>` on the same tmux server). Click the badge at the bottom left or press `Prefix+k` to switch; it reads `♁ earth` locally and `☁ sky` in the sky harness. Each world keeps its own windows.

Agency mirrors every pane on the host's `agency serve` into the sky harness and keeps one SSH link open to the host's `agency cloud watch`, so panes, windows, groups, and labels created or changed there appear within a second. `agency sync-cloud` syncs by hand. A dropped link reconnects after a pause that doubles from a second to a minute, less up to half of it at random; after 10 failed connects in a row it stops, and the sky harness shows an offline screen where Enter retries. Each sky harness pane is a viewer: an SSH attachment to one remote window that reconnects after a dropped link and exits when the remote pane is gone. Viewers never probe the host themselves: each waits on the daemon until the watch link is up, then viewers on screen attach at once and the rest one every 50 ms. The remote server keeps one agent per window, and has no prefix or status bar. Wheel scroll uses the remote scrollback.

One device streams the sky harness at a time. The host's `@agency_lease` names it, and the first device to connect while nobody holds it takes it. Every other device runs no viewers: its sky harness is one screen saying which machine has it, since when, and when that machine last took focus, and Enter there takes it over. The host then detaches the previous device's viewers, and that device flips to the same screen. A device never takes over by connecting, and the host refuses keyed attaches from devices without the lease. Keyless attaches, such as the phone's, are exempt.

Only viewers on screen stream. Local tmux hooks call `agency visibility` when windows, sessions, clients, zoom, or the active pane change; the daemon sends the host `shown <device> <focused> <viewer keys>` over the watch link whenever the set changes and again after a reconnect. The host moves each hidden viewer's client onto a private `park-<pid>` session that holds a grey snapshot of the agent's pane, so it receives no output, and moves it back to its `view-<pid>` session when it shows again; the local pane keeps the snapshot until the live redraw arrives. Each device (`<hostname>-<session>`) reports separately, and a device that has not reported streams everything. The watch tick removes `view-*` and `park-*` sessions whose agency process died, and an attached viewer whose view session disappears recreates it. The park screen draws its tag at once and fills in the snapshot when a capture succeeds.

Workstations are thin clients that never fight over a window's size. `client-attached` and `client-focus-in` hooks call `agency focus`, which stamps the device's shown line with the time its terminal took focus. The host runs `window-size manual`, and `agency cloud fit` sizes each window to the viewers of the device focused last among those showing it, at the smallest of them; other devices see that size letterboxed or cropped. Fit runs on every shown line and on client attach, detach, resize, and session change, one at a time: events during a fit share one trailing fit, so a burst of any size costs at most two. Viewers that attach without a key, from an Agency without parking, rank last.

Remote agents carry a group (`@agency_group` on the host), and sync puts each viewer in the sky harness window named after it. Agents without one go to `main`; phone spawns go to `phone`. On the host, `spawn --window`, `move`, and `rename-window` set groups instead of tmux windows, and `kill --window` kills a group. The host is the source of truth, so every workstation shows the same windows, and sync moves viewers placed anywhere else. While the sky harness shows no agents, a placeholder pane keeps it open.

The host also keeps the window order, one entry per group, in `~/.local/state/agency/window-order.json`, and arranges its own windows and every grouped view session to it. A new group goes to the end, unless `spawn --window <name> --index <n>` names a place, and a closed one leaves no gap. On the host, `move-window <group|index|window id> <n>` moves a group, counting from 1 like the status bar. On a workstation, any move of a sky window, by `agency move-window`, the menu's **Swap Left** and **Swap Right**, or tmux's own `move-window`, goes to the host as moves, each a window and the window it now follows. The host applies them to its order, so moves from two devices at once both stay. Every sync and every `window-linked` hook then arranges the sky harness to the host's order. A device that reconnects or takes over the lease opens its windows in any order and then takes the host's order, sending no moves of its own. Renaming a group keeps its place. A window renamed in tmux alone keeps the place of the group its viewers show.

Right-click a window or the badge for **New Window**, which asks for a name and opens a shell there: a local shell in the local world, a shell on the host in the sky harness. `Prefix+c` does the same. Renaming a sky harness window renames its group on the host; **Destroy** kills every agent in the group after confirmation. On earth, **Send to Sky** moves the window into the sky window of the same name: idle Pi panes hand off with `/handoff-cloud`, one at a time, and shells reopen in the same folder. Busy panes and other programs stay.

Cloud viewers mirror the remote task label and remote folder name. Label writes targeting a local viewer route to its remote pane after the local role check. Sync refreshes edits made on the host.

The cloud pane's right-click menu has **Destroy** to terminate the remote agent after confirmation and **Close View** to close only the local viewer. `Prefix+x` also confirms remote destruction. Closing a viewer, its local window, or local Agency leaves the remote agent running; `agency sync-cloud` restores its viewer. Local panes keep **Kill**.

From a viewer, the spawn keys and palette create the agent on the host in that pane's directory, `Prefix+x` kills the remote agent, `Prefix+r` reconnects the view, and `Prefix+P` approves the remote worker. The pane menu has a separate Close View. On the host, a request from outside every pane carries human authority only from a remote SSH login: its audit session belongs to a logind session with `Service=sshd` from an address that is not the box's own, and it does not run under the `agency-pane` AppArmor profile. Everything else is refused: systemd units (`systemd-run`, user services), cron jobs, `setsid` or `nohup` children of a pane, tmux `run-shell` jobs, and SSH logins from the box itself. Admitted `agency job`s are moved into their scope by the daemon, since panes may not create systemd units.

In Sky, `Ctrl+V` uploads files copied in the local file manager or an image from the clipboard. Select files, copy them, then press `Ctrl+V` in the target pane. Agency inserts their remote paths into the current prompt without pressing Enter. `Ctrl+Shift+V` remains the terminal's text paste; dragging files still pastes local paths. The pane menu has **Paste Files / Image** for the same action.

Uploads use a unique `/tmp/agency-attachments.*` directory on Sky, with directory mode 0700 and file mode 0600. Agency accepts regular files and rejects directories, symlinks, and nonlocal file URIs. Spaces and punctuation become underscores in remote filenames. A cut selection is copied without changing the source files or clipboard. Agency inserts paths only after the whole batch uploads. The local pane border keeps upload progress, retries, completion, or failure visible; a paste never opens tmux's fullscreen output, and the raw error of a failed or retried step goes to `agency logs`. A clipboard tool that fails or hangs, and an SSH connection that drops or stalls, get three attempts; a stalled shared SSH master is closed so the next attempt opens a fresh one. Linux reads the clipboard with `xclip` through Xwayland when it is installed, since GNOME's `wl-paste` needs a focus grab that GNOME sometimes refuses. Failed batches get cleaned up; completed attachments remain until Sky cleans `/tmp`.

## Resource budget

On the headless server every spawn and every `agency job` goes through a budget, so the box never reaches pressure in the first place. The daemon samples the box every 5 s and learns what each kind of pane (role and command) and each kind of job (program, subcommand, repository) costs. A request is admitted only while box use, plus the estimates of everything admitted but not yet showing, plus its own estimate, stays under 85% of cores and 70% of RAM. Workers stop 1.5 cores and 3 GB short of that, so controllers and managers always find room. A backstop refuses anything while MemAvailable is under 12 GB, memory pressure is high, or load is over twice the core count.

What does not fit queues by the requester's role, then by arrival. A queued spawn answers `queued q-N: position P of W, <reason>` at once, and the requester's Pi gets the pane id when it starts. A controller's or manager's spawn that has waited 10 minutes starts as soon as the backstop allows. Lemon's own spawns always run.

Wrap builds, test suites, Docker builds and headless browsers in `agency job -- <cmd>`. The job waits for a lease, then runs in its own `agency-job-<ticket>.scope` at a CPU weight below every pane.

Each pane runs in `agency-pane-<id>.scope` under `agency.slice` (MemoryHigh is RAM less 8 GB), with a CPU weight of 400, 200 or 100 by role. `agency.service` and the tmux server's `agency-tmux.scope` get weight 1000, so no build starves the harness.

Tune the limits in `[admission]` (see `configs/default.toml`). The daemon rereads the file within 5 s.

## Surviving a tmux crash

The daemon writes `~/.local/state/agency/manifest-<session>.json` atomically whenever a pane changes: every agent pane's id, role, parent, root, task label, window group and order, working directory and command, plus the Pi session file of each Pi pane. A Pi pane's bridge announces its session file in `<pane>.session` next to its socket; a pane started with `pi --session <file>` is found from its command.

`agency serve` asks tmux every 3 s. After two failed checks in a row it starts a new session, writes the dead session's manifest to `restore-<session>.json`, restores every agent pane there, and notifies Lemon's phone and connected desktops through the reminder path when it starts and when it finishes. The same restore runs when the daemon starts and finds the saved manifest belongs to a server that is gone. A tmux server that stops answering for 45 s is reported, not replaced.

`agency restore` does the same by hand, over SSH from earth:

```
agency restore --dry-run             Show what would come back; start nothing
agency restore                       Finish a restore in progress, or rebuild a dead session
agency restore --skip %12,mother     Leave panes dead, by id or label fragment
agency restore --forget              Drop the saved panes and any restore in progress
agency restore --json [--dry-run]    One JSON object per line, for programs (plan, events, done)
```

Panes start one at a time, parents first, windows in order: Pi panes resume with `pi --session <file>`, other commands rerun. Each resumed Pi gets a recovery note with its old and new ID and its parent's and children's new IDs, delivered through its bridge once it is up. Every new pane carries its old ID as `@agency_restored`. A restore that stops keeps its progress in `restore-<session>.json` and picks up where it left off; a finished one leaves nothing to redo. The sky window order lives in its own file and survives. Panes in the `control` window and panes without an agency role are not restored.

## Pane confinement on the sky box

Every pane runs under the `agency-pane` AppArmor profile from Cloud Harness (`setup/apparmor/agency-pane`; see its `docs/architecture.md`). A pane cannot gain privilege (`sudo`, `su`, cron and the other setuid paths are refused, as are the capabilities that rewrite policy), cannot start, stop or restart systemd units, and cannot change what the daemon, the tmux server or Lemon's login shells run: `~/.local/bin`, Agency's conf and state, unit files and shell startup files. The daemon names `aa-exec` by path and puts `~/.local/share/agency/pane-bin` first on each pane's PATH, where `sudo`, `su`, `doas`, `pkexec` and `run0` print the command for the agent to send its controller. `make install` in a pane prints the command for Lemon instead of installing:

```
cd ~/git/lemonsaurus/agency && git log --oneline -5 && make install && systemctl --user restart agency.service
```

## Reminders

`agency remind <when> <text>` files a one-off reminder on the sky host, from earth (over the SSH link) or from sky. `<when>` is `+20m` (a Go duration from now) or `YYYY-MM-DDTHH:MM` in Lemon's zone; the zone is the one the phone last reported, since the host runs UTC. With no arguments it prints the time there. Carla's voice `remind` tool writes to the same store.

The host keeps reminders, the zone and the phone's push token in `~/.agents/run/agency/reminders.json`. Saving a reminder sends the phone a data-only FCM message (service-account key at `~/.config/agency/fcm-service-account.json`); the phone fetches the reminder over SSH and sets its own alarm. Each earth daemon's `agency cloud watch` link also prints `reminder {json}` when one comes due, and the daemon shows a critical `notify-send` notification on Linux or a Windows reminder toast through `powershell.exe` on WSL. A desktop fires only what comes due while its link is up; nothing catches up.

When agency launches it starts a unix socket server at `/tmp/agency-{session}.sock` and exports `AGENCY_SOCKET` into every pane's environment.

The `agency-spawn` script (installed to `~/.local/bin/`) is a tiny wrapper agents can call:

```bash
agency-spawn claude --label 'Review API'   # spawn in the current directory
agency-spawn claude --label 'Fix API' --dir ~/projects/api
agency-spawn --cmd "aider --yes" --label 'Fix API' # arbitrary command
agency-spawn --replace                    # start a role-preserving successor
agency-spawn --request-promotion "reason" # ask the root controller for promotion
```

Controllers request managers, managers request workers, and workers receive an error. Worker-to-manager delegation policy belongs in the agent instructions, not Agency.

The protocol is plain text over the unix socket:

```
spawn-role:{"agent":"pi","role":"worker","label":"Review API"} → programmatic spawn
label:{}                                     → read caller's label as a JSON string
label:{"pane":"%3","label":"Review API"}      → set label (empty string clears)
replace:{"command":"handoff-pi","dir":"/tmp"} → role-preserving successor
promotion-request:{"reason":"need fanout"} → worker promotion request
promotion-approve:%3                         → human promotion approval
kill:%3                                      → kill pane %3
layout:tiled                                 → switch layout
```

---

## Mobile commands

```bash
agency cloud projects --json
agency cloud spawn --role manager --label 'Mobile task' pi ~/git/owner/repo
agency cloud ask %310 'say hi'
agency cloud ask --timeout 2m %310 'Explain the current task'
agency cloud transcript %310 --limit 200
agency cloud models
agency cloud model %310 openai-codex/gpt-6.1-sol:high
agency cloud spend
agency cloud file /home/lemon/git/owner/repo/README.md
agency cloud live status
agency cloud capture %310 200
agency cloud kill %310
```

`list --json` adds `bridge: true` for panes whose Pi bridge socket exists; other panes need `/reload` before `ask` works.

`send` from an agent pane reaches a Pi pane through its bridge as a `[from <pane> <role>]` user message: it starts a turn when the pane is idle and queues as a follow-up when busy, leaving the editor alone. Panes without a bridge, and `send --no-enter`, get the attributed text typed in. A human's `send`, such as a pasted attachment path, lands as one bracketed paste with no attribution.

An agent can retry a `send` safely. For two minutes, the same text from the same pane to the same target joins the delivery still in flight, or prints `Already delivered to %3 at 08:31:02; not sent again.` and exits 0. `--again` sends identical text twice on purpose. A Pi that is slow to confirm still gets the message once, never typed in a second time.

`ask --detach` to a busy pane returns `accepted` at once; the bridge holds it until the turn ends, and `transcript` lists it under `queued`.

The voice backend runs on the ChatGPT plan: `~/.agents/bin/codex-token.mjs` asks Pi for the openai-codex token. Only GPT-Live uses `OPENAI_API_KEY`.

`projects --json` returns `[{"name":"owner/repo","path":"/home/lemon/git/owner/repo"}]`, sorted by owner and directory. It skips hidden directories and symlinks. `cloud spawn` needs `--role` or `--window`; a bare one is refused instead of becoming a controller in the first window. Options may sit anywhere before `--cmd`, an unknown option or a directory that does not exist fails the spawn before any pane is created, and a prompt longer than tmux carries (about 15 KB of pane command) fails the same way. Spawns are silent on success; refresh `list --json` to find the new pane. Requests from agent panes keep their existing child-role restrictions.

`ask` prints only the final assistant text, preserving whitespace, then exits zero. Errors go to stderr and exit nonzero. Busy panes reject immediately. A second prompt interrupts the request's correlation rather than returning that prompt's answer. Ctrl+C, SIGTERM, SIGHUP, client-process exit, and the request deadline cancel the owned turn. The default deadline is 10 minutes; the maximum is 30 minutes. SSH clients use `ask --cancel-on-stdin-close`, keep command stdin open during the request, and close it on explicit cancellation. This flag does not apply to ordinary terminal calls. Closing a non-PTY SSH channel alone may leave its command running until the deadline.

`transcript <pane-id> [--limit 200]` reads the pane's active session branch directly from its Pi socket, including messages before compaction. It works while the pane is busy and leaves running turns alone. The limit is 1 to 500 messages, in conversation order. It prints one JSON line with `{"id":"<32 hex>","entries":[{"role":"user","at":1727000000000,"blocks":[{"type":"text","text":"hello"}]}]}`. Roles are `user`, `assistant`, and `toolResult`; timestamps are Unix milliseconds. Blocks are `text`, `thinking`, `toolCall` (`id`, `name`, `args`), `toolResult` (`id`, `name`, `text`, `error`), or `image` (`note: "image omitted"`). Text and thinking blocks stop at 20,000 characters; tool results stop at 4,000, including a trailing `…` when truncated. Tool arguments keep scalar strings, numbers and booleans, with strings capped at 300 characters. Injected Agency request prefixes are stripped from user text. Image bytes and tool-result details are omitted. The request deadline is 10 seconds and the reply scanner accepts up to 16 MiB. Requests retain the bridge's 128 KiB limit.

`file <absolute-path>` prints a JSON metadata line (`{"name":"README.md","size":1234,"mime":"text/markdown"}`), then a base64 line. Files must be regular, at most 5 MiB, and under `~/git` or `~/.agents` both before and after resolving symlinks. MIME types come from png, jpg, jpeg, gif, webp, svg, md, txt and json extensions; other extensions use `application/octet-stream`.

The daemon authenticates ask callers through process ancestry and adds pane/role attribution for agent callers. Each Pi owns a local Unix socket under `~/.agents/run/agency/`, with a private directory (0700) and socket (0600). `agency bridge-path` resolves the current pane through the daemon, independent of inherited pane-ID environment variables. The protocol uses a request ID and LF-delimited JSON on one connection per request. Pi injects a user message with that ID, captures the last assistant message from `agent_end`, and replies at `agent_settled`. Reload and session replacement close listeners and fail pending requests. The sockets share the OS account's trust boundary.

Install the updated Agency binary, restart the daemon without killing tmux, and `/reload` Pi in each existing target pane. New Pi panes load the bridge at startup. `agency capabilities` reports `promptBridge: true` when the daemon supports it. The CLI checks this before sending a prompt.

`live start` reads `OPENAI_API_KEY` from the environment first, then its literal assignment in `~/.pi/agent/private.env` (optional `export`, single or double quotes, no shell expansion). The key never leaves the box; the phone only receives the SDP answer. The daemon composes the session from `~/.agents/IDENTITY.md`, `SOUL.md`, `LANGUAGE.md` and `~/.agents/voice/live.md`, answers delegations with the Responses API and `~/.agents/voice/backend.md`, and narrates pane progress back into the call. Each delegation sees the last five delegations' tool results and replies, with their ages, plus the last five updates, so follow-ups reuse them; the facts behind each reply also go quietly into the call so the voice model answers follow-ups without delegating. `live status` reports narrated panes, pending spoken updates and Discord replies for the phone to send.

Bridge tests:

```bash
go test ./...
go vet ./...
# In dotagents:
node --test tests/agency-extension.test.mjs tests/agency/ask.test.mjs
```

## Config

Agency looks for `~/.config/agency/config.toml`. If it doesn't exist, built-in defaults are used. Copy `configs/default.toml` as a starting point:

```bash
mkdir -p ~/.config/agency
cp configs/default.toml ~/.config/agency/config.toml
```

```toml
[session]
name = "agency"
default_layout = "tiled"         # tiled | columns | rows | main-vertical
max_panes = 32
max_managers = 12
max_workers_per_manager = 8

[theme]
active_border = "#89b4fa"
inactive_border = "#45475a"
status_bg = "#181825"
status_fg = "#cdd6f4"

[agents.claudejail]
command = "claudejail"
icon = "🔒"
border_color = "#f38ba8"

[agents.claude]
command = "claude"
icon = "🤖"
border_color = "#cba6f7"

# Add your own agent types:
# [agents.aider]
# command = "aider --model ollama_chat/gemma3"
# icon = "🔧"
# border_color = "#a6e3a1"
```

Agents are assigned to the number keys (`Prefix+2` through `Prefix+5`) in the order they appear in the config file.

---

## claudejail — sandboxed Claude Code

Agency ships two sandbox wrappers — one for Linux, one for macOS.

### claudejail (Linux)

Runs Claude Code inside a [bubblewrap](https://github.com/containers/bubblewrap) sandbox. Restricts Claude's filesystem access to **only the current working directory**. Bubblewrap uses unprivileged user namespaces — no SUID root, no kernel modules. Works reliably on WSL2.

What the sandbox does:

- **Starts with an empty `$HOME`**, then bind-mounts only `$PWD` (read-write), `~/.claude` (read-write), and the `claude` binary (read-only)
- **Drops all Linux capabilities**
- **Isolates PID, IPC, and UTS namespaces**
- **Private `/tmp` and `/dev`**
- **Read-only system directories** (`/usr`, `/bin`, `/lib`, `/etc`)
- **Bind-mounts `~/.nvm`, `~/.gitconfig`, `~/.ssh`** read-only (if they exist)
- **Allows network access** (Claude needs the Anthropic API)
- **Allows subprocess execution** (Claude needs git, npm, bash, etc.)
- **Dies with parent** — sandbox is cleaned up if agency exits

```bash
# Install bubblewrap if you don't have it
sudo apt install bubblewrap

# Install the claudejail script
make install-claudejail
```

This copies one file:

- `~/.local/bin/claudejail` — the wrapper script (sandbox config is inline)

### claudejail-mac (macOS)

Runs Claude Code inside a Docker container. Bubblewrap is Linux-only, so this is the macOS equivalent. Requires [Docker Desktop](https://docs.docker.com/desktop/install/mac-install/).

What the sandbox does:

- **Mounts only `$PWD`** into the container — Claude cannot see the rest of your home directory
- **Mounts `~/.claude`** so Claude retains its config, memory, and auth across sessions
- **Allows network access** (Claude needs the Anthropic API)
- **Allows subprocess execution** (Claude needs git, npm, bash, etc.)
- **Uses permissive Claude settings** so long unattended sessions don't stall waiting for permission prompts

The Docker image is built automatically on first run (~1 min).

```bash
make install-claudejail-mac
```

This copies one file:

- `~/.local/bin/claudejail-mac` — the wrapper script

The one-liner installer (`curl ... | bash`) handles this automatically on macOS.

---

Then just use either wrapper anywhere you'd use `claude`:

```bash
cd ~/projects/myapp
claudejail                    # Linux
claudejail-mac                # macOS
```

Inside agency, `claudejail` is the default `Prefix+3` agent (Linux) and `claudejail-mac` is available on macOS. The source files live in `scripts/claudejail` and `scripts/claudejail-mac`.

---

## Pane labels

Each pane gets a top-border label in the format `agent@folder`:

```
 🔒 claudejail@api   🤖 claude@frontend   🧠 codex@infra
```

- The label background color is unique per pane, cycling through a 12-color palette
- Plain terminal panes (spawned with `Prefix+1`) show `zsh@currentfolder` and update live as you `cd`
- Labels are stored as tmux pane options (`@agency_label`) so they survive application title changes

---

## Troubleshooting

**Pane borders are all the same color**
You need tmux 3.4+ for per-pane `pane-border-style`. On older versions the colored badge in the top border status bar still shows per-pane colors; only the border lines themselves won't differ. See [Installing tmux 3.5+](#installing-tmux-35) above.

**`agency spawn` types into the current pane instead of opening a new one**
This means agency isn't running (`AGENCY_SOCKET` isn't set or the socket server isn't listening). Start a session first with `agency`, then spawn from a pane inside it.

**Command palette / spawn dialog doesn't appear**
`display-popup` requires tmux 3.2+. Also verify `agency` is in your `$PATH` — the keybindings call it by name.

**Check the logs**
```bash
tail -f $(agency logs)
```

**The daemon grows or stalls**
`kill -USR1 <daemon pid>` writes goroutine, heap, and thread profiles into a new private `agency-profile-*` directory under `/tmp` and logs the path, goroutine count, and heap size. The daemon runs at most 8 tmux commands at once, each for at most 10 seconds, and serves at most 32 requests at once.

**tmux died and took every pane with it**
The daemon replaces the server and restores the panes on its own; `agency restore --dry-run` shows what it would bring back. Test tmux servers started with the cloud conf refuse `kill-server`, so tests end them with `tmuxtest.Kill`.

**A pane disappeared**
```bash
agency log deaths --since 24h
```
Every pane exit, kill, handoff, and vanish lands in `~/.agents/run/agency/pane-deaths.jsonl` with the pid, exit status or signal, who asked for a kill, and systemd's OOM evidence. [docs/pane-deaths.md](docs/pane-deaths.md) covers the October 2026 overnight deaths and the OOM guard.

---

## Development

Work directly on `main`. Don't create feature branches, worktrees, or pull requests. Start with a clean checkout; if it isn't clean, finish or resolve that work first. Commit every finished change and push `main`. Don't leave dirty files behind.

```bash
make build      # compile
make install    # build + install to ~/.local/bin/ (Lemon's on the sky box; a pane gets the command to send him)
make uninstall  # remove all installed binaries
go test ./...   # run tests
go vet ./...    # static analysis
scripts/stress-send [binary]  # load-test agency send on a throwaway daemon
```

`scripts/stress-send` starts a headless daemon on its own tmux server inside a `CPUQuota` scope, spawns sender panes that also poll `whoami` and `list` like Pi does, and target panes that log every message, half of them behind a fake Pi bridge that sometimes stalls. Each sender retries a failed send the way callers do. It prints failed calls, absorbed retries, messages that arrived twice or never, and send latency. It exits nonzero when a message arrives twice, never arrives, or ends in failure although it arrived. Pass `~/.local/bin/agency` to measure the installed build; the header lists the knobs.

To test the installer against your local checkout instead of cloning from GitHub:

```bash
REPO_DIR=$(pwd) bash install.sh
```

See `CLAUDE.md` for the full architecture spec and development guidelines.
