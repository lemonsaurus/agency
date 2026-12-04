# Agency's tmux

The sky box runs upstream tmux plus the patches in `patches/`, reported as
`<upstream>+agency<N>` (see `UPSTREAM`). Bump `AGENCY_REVISION` with every patch change.

- `make tmux` builds `build/tmux/tmux` (`-g -O2`) and archives it by build-id in
  `~/.agents/artifacts/tmux-builds/<build-id>/`: the binary with debug info,
  `source.tar.gz`, `build-info.txt`.
- `make test-tmux` runs `tests/curw.sh` against the build.
- `make install-tmux` copies it to `~/.local/bin/tmux`. A running server keeps its old binary
  until it restarts, which ends every pane.
- `symbolize.sh <core>` runs gdb on a core with the archived build that wrote it.

Patches 0001-0008 are upstream fixes backported to 3.7c, 0009-0011 are Agency's:
a grouped session whose current window vanished from a renumbered target ended
up with `curw == NULL`, which crashed any lookup of the session.
