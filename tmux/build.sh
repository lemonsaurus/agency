#!/usr/bin/env bash
# Build Agency's tmux: upstream tarball + patches/*.patch, -g -O2.
#
#   tmux/build.sh [outdir]      outdir defaults to build/tmux next to the repo root
#
# Prints the path of the binary. Archives every build under
# $AGENCY_TMUX_ARCHIVE (default ~/.agents/artifacts/tmux-builds) in a directory
# named by the binary's build-id: the binary with its debug info, the patched
# source and build-info.txt. A core from that binary is symbolized with
# tmux/symbolize.sh from the archive alone.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
root=$(dirname "$here")
# shellcheck source=UPSTREAM
. "$here/UPSTREAM"
full="${UPSTREAM_VERSION}+agency${AGENCY_REVISION}"
out=${1:-$root/build/tmux}
archive=${AGENCY_TMUX_ARCHIVE:-$HOME/.agents/artifacts/tmux-builds}
cache=${XDG_CACHE_HOME:-$HOME/.cache}/agency/tmux
src=$out/src

mkdir -p "$cache" "$out"
tarball=$cache/tmux-$UPSTREAM_VERSION.tar.gz
if ! echo "$UPSTREAM_SHA256  $tarball" | sha256sum -c --status 2>/dev/null; then
	curl -fsSL -o "$tarball.part" "$UPSTREAM_URL"
	echo "$UPSTREAM_SHA256  $tarball.part" | sha256sum -c --status ||
		{ echo "tmux tarball checksum mismatch" >&2; rm -f "$tarball.part"; exit 1; }
	mv "$tarball.part" "$tarball"
fi

rm -rf "$src"
mkdir -p "$src"
tar -xzf "$tarball" -C "$src" --strip-components=1
for p in "$here"/patches/*.patch; do
	patch -s -p1 -d "$src" <"$p"
done

(
	cd "$src"
	./configure >configure.log 2>&1
	sed -i "s/-DTMUX_VERSION='\"[^\"]*\"'/-DTMUX_VERSION='\"$full\"'/" Makefile
	make -j"$(nproc)" CFLAGS='-g -O2' >make.log 2>&1
)

bin=$out/tmux
cp "$src/tmux" "$bin"
[ "$("$bin" -V)" = "tmux $full" ] || { echo "built $("$bin" -V), want tmux $full" >&2; exit 1; }

buildid=$(readelf -n "$bin" | awk '/Build ID/ {print $3}')
dest=$archive/$buildid
if [ ! -e "$dest/tmux" ]; then
	mkdir -p "$dest"
	cp "$bin" "$dest/tmux"
	# Patched source without objects, so gdb shows lines and locals.
	tar -czf "$dest/source.tar.gz" -C "$src" --exclude='*.o' --exclude='*.Po' \
		--exclude=tmux --exclude=.deps --exclude='*.log' .
	{
		echo "version: $full"
		echo "build-id: $buildid"
		echo "built: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
		echo "arch: $(uname -m)"
		echo "cc: $(gcc --version | head -1)"
		echo "srcdir: $src"
		echo "repo: $(git -C "$root" rev-parse HEAD 2>/dev/null || echo unknown)"
		echo "patches:"
		(cd "$here/patches" && sha256sum -- *.patch) | sed 's/^/  /'
	} >"$dest/build-info.txt"
fi
echo "archived: $dest" >&2
echo "$bin"
