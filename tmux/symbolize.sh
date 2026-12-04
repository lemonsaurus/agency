#!/usr/bin/env bash
# Run gdb on a tmux core with the archived build that wrote it.
#
#   tmux/symbolize.sh <core> [gdb args...]
#
# With no gdb args it prints `thread apply all bt full`. Builds are archived by
# build.sh under $AGENCY_TMUX_ARCHIVE (default ~/.agents/artifacts/tmux-builds);
# the one gdb accepts for the core, newest first, is used.
set -euo pipefail

core=${1:?usage: symbolize.sh <core> [gdb args]}
shift
archive=${AGENCY_TMUX_ARCHIVE:-$HOME/.agents/artifacts/tmux-builds}

dir=
for d in $(ls -dt "$archive"/*/ 2>/dev/null); do
	d=${d%/}
	[ -x "$d/tmux" ] || continue
	if ! gdb -batch -nx -ex 'bt 1' "$d/tmux" "$core" 2>&1 | grep -q 'may not match'; then
		dir=$d
		break
	fi
done
[ -n "$dir" ] || { echo "no archived build in $archive matches $core" >&2; exit 1; }

if [ ! -d "$dir/src" ]; then
	mkdir -p "$dir/src"
	tar -xzf "$dir/source.tar.gz" -C "$dir/src"
fi
srcdir=$(sed -n 's/^srcdir: //p' "$dir/build-info.txt")

if [ $# -eq 0 ]; then
	set -- -ex 'thread apply all bt full'
fi
echo "build: $dir" >&2
exec gdb -batch -nx -ex "set substitute-path $srcdir $dir/src" "$@" "$dir/tmux" "$core"
