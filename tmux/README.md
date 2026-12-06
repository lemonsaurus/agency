# Agency's tmux

The sky box runs upstream tmux plus the patches in `patches/`, reported as
`<upstream>+agency<N>` (see `UPSTREAM`). Bump `AGENCY_REVISION` with every patch change.

- `make tmux` builds `build/tmux/tmux` (`-g -O2`) and archives it by build-id in
  `~/.agents/artifacts/tmux-builds/<build-id>/`: the binary with debug info,
  `source.tar.gz`, `build-info.txt`.
- `make test-tmux` runs `tests/curw.sh` against the build.
- `make install-tmux` copies it to `~/.local/bin/tmux`. A running server keeps its old binary
  until `agency restart-tmux` restarts it; every pane comes back with a new ID.
- `symbolize.sh <core>` runs gdb on a core with the archived build that wrote it.

Patches 0001-0008 are upstream fixes backported to 3.7c, 0009-0011 are Agency's:
a grouped session whose current window vanished from a renumbered target ended
up with `curw == NULL`, which crashed any lookup of the session.

## Crash telemetry

- When the daemon finds the tmux server gone (and at start), it moves every
  `/var/crash/*tmux*.<uid>.crash` apport report into
  `~/.agents/run/agency/crashes/<crash time UTC>/` (`report.crash`, unpacked `core/`,
  `backtrace.txt` with `bt full`, `command.py`). Apport keeps one unseen report per
  binary and drops later crashes while it exists, so the move is what lets the
  next crash through. The newest 10 directories stay.
- `~/.agents/run/agency/crashes.jsonl` gets one line per crash: time, signal,
  version, build-id, the tmux command that was running (from the command queue
  item, needs the archived `-g` build), the backtrace, the pane deaths in the
  minute before, and the directory. Read `command` and `deaths` first.
- `~/.agents/run/agency/tmux-commands.jsonl` gets one line per tmux invocation
  Agency makes: time, process, argv, exit status, duration, callers. It rotates at
  4 MiB into one `.1` generation. Interactive clients (`attach-session`) log a start line
  and an end line.
