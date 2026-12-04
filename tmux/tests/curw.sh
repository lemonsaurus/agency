#!/usr/bin/env bash
# Grouped sessions never lose their current window, and the server survives the
# sequence that crashed Agency's tmux (cmd-find.c:1153, :830).
#
#   tmux/tests/curw.sh <tmux binary>
#
# Runs on a private -L socket. Exit 0 when the server stays up and every
# session still answers.
set -u

T=${1:?usage: curw.sh <tmux binary>}
T=$(realpath "$T")
L=agency-curw-test-$$
dir=$(mktemp -d)
cd "$dir" || exit 1
t() { "$T" -L "$L" "$@"; }
trap 't kill-server >/dev/null 2>&1; rm -rf "$dir"' EXIT

fail() { echo "FAIL: $*" >&2; exit 1; }
alive() { t list-sessions >/dev/null 2>&1 || fail "server died after: $*"; }
checkall() {
	local s
	for s in $(t list-sessions -F '#{session_name}' 2>/dev/null); do
		t display-message -p -t "=$s:" '#{window_index}' >/dev/null 2>&1 ||
			fail "session $s has no current window after: $*"
	done
}

# 1. The Agency crash: a viewer on window 8 with window 9 as its last, the
# group renumbered by move-window -r, then the window it is on killed.
t -v -f /dev/null new-session -d -s cloud -x 100 -y 30 'sleep 600'
for _ in 1 2 3 4 5 6 7 8 9; do t new-window -d -t cloud: 'sleep 600'; done
t new-session -d -t cloud -s v1
t select-window -t v1:9
t select-window -t v1:8
t kill-window -t cloud:2;       alive "kill-window"; checkall "kill-window"
t move-window -r -t cloud;      alive "move-window -r"; checkall "move-window -r"
t kill-window -t cloud:8;       alive "second kill-window"; checkall "second kill-window"
t has-session -t =v1 || fail "has-session -t =v1"

# 2. Random group traffic. Same seed, same sequence.
RANDOM=4242
views=(v1 v2 v3)
t new-session -d -t cloud -s v2
t new-session -d -t cloud -s v3
for step in $(seq 1 400); do
	n=$(t list-windows -t =cloud -F '#{window_index}' | wc -l)
	idxs=($(t list-windows -t =cloud -F '#{window_index}'))
	pick=${idxs[$((RANDOM % n))]}
	v=${views[$((RANDOM % 3))]}
	case $((RANDOM % 8)) in
	0) op=(new-window -d -t cloud: 'sleep 600') ;;
	1) [ "$n" -gt 4 ] && op=(kill-window -t "cloud:$pick") || op=(new-window -d -t cloud: 'sleep 600') ;;
	2) op=(move-window -r -t cloud) ;;
	3|4) op=(select-window -t "$v:$pick") ;;
	5) op=(select-window -l -t "=$v:") ;;
	6) op=(swap-window -d -s "cloud:$pick" -t "cloud:${idxs[$((RANDOM % n))]}") ;;
	7) [ "$n" -gt 4 ] && op=(kill-window -t "$v:$pick") || op=(select-window -n -t "=$v:") ;;
	esac
	t "${op[@]}" >/dev/null 2>&1
	alive "step $step: ${op[*]}"
	checkall "step $step: ${op[*]}"
done
# The verbose log says when a lookup had to repair a session.
if grep -qh 'has no current window' "$dir"/tmux-server-*.log 2>/dev/null; then
	fail "a session lost its current window (repaired by cmd-find)"
fi
echo "ok: $("$T" -V), server up after $step steps"
