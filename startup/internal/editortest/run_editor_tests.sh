#!/usr/bin/env bash
# Opens the editor on a small project (./project) and fails if it crashes, or
# if what the project's editor plugin checks is not so: without a window, and
# then in one, on an X server and a graphics driver of the CPU's, if the machine
# has Xvfb. Each is given TIMEOUT seconds.
#
#   GD=path/to/gd ./run_editor_tests.sh [headless] [window] [rendering] [mainloop]
#
# The last two are headless, with the project started by startup.Rendering and
# startup.MainLoop in place of startup.Scene.
#
# On Windows it is for Git Bash, and there is only headless.
set -uo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo="$(cd "$here/../../.." && { pwd -W 2>/dev/null || pwd; })" # (as Windows has it, in Git Bash.)
gd="${GD:-gd}"
limit="${TIMEOUT:-300}"
work="$(mktemp -d)"
logs="${LOGS:-$work}" # where what the editor says is written, whole.
trap 'rm -rf "$work"' EXIT

# a project of its own, as a user has it, with this graphics.gd.
cp -r "$here/project/." "$work"
cp "$repo/go.sum" "$work/go.sum"
(
	cd "$work"
	go mod init editortest
	go mod edit -replace "graphics.gd=$repo" -require graphics.gd@v0.0.0
	go get -tool graphics.gd/cmd/gd
	go mod tidy
) >"$work/setup.log" 2>&1 || { cat "$work/setup.log"; exit 1; }

open() { # name, command...
	local name="$1" log="$logs/$1.log" status
	shift
	rm -f "$work/extra.go" "$work"/graphics/*.tres "$work/graphics/gauge.tscn"
	echo "=== the editor, $name"
	(cd "$work" && timeout -k 10 "$limit" "$@") 2>&1 | tee "$log" | grep --line-buffered -a "EDITOR TEST"
	status="${PIPESTATUS[0]}"
	if [ "$status" = 0 ] && grep -qa "EDITOR TEST: passed" "$log"; then
		return 0
	fi
	case "$status" in
	124 | 137) echo "--- the editor did not finish in $limit seconds" ;;
	*) echo "--- the editor ended with status $status" ;;
	esac
	echo "--- its last output:"
	tail -n 400 "$log"
	return 1
}

[ $# = 0 ] && set -- headless window
failed=0
for how in "$@"; do
	case "$how" in
	headless) open headless "$gd" --headless || failed=1 ;;
	rendering | mainloop)
		edit='s|^\tstartup.Scene()|\tfor range startup.Rendering() {}|'
		[ "$how" = mainloop ] && edit='s|^\tstartup.Scene()|\tstartup.MainLoop(MainLoop.Implementation{})|; s|^\t"graphics.gd/classdb/Label"|&\n\t"graphics.gd/classdb/MainLoop"|'
		sed "$edit" "$here/project/main.go" >"$work/main.go"
		open "$how" "$gd" --headless || failed=1
		cp "$here/project/main.go" "$work/main.go"
		;;
	window)
		if ! command -v Xvfb >/dev/null; then
			echo "=== the editor, in a window: skipped, there is no Xvfb"
			continue
		fi
		# it takes the first display that is free, and says which.
		Xvfb -displayfd 3 -screen 0 1280x800x24 -nolisten tcp 3>"$work/display" 2>/dev/null &
		server=$!
		for _ in $(seq 100); do [ -s "$work/display" ] && break; sleep 0.1; done
		DISPLAY=":$(cat "$work/display")" LIBGL_ALWAYS_SOFTWARE=1 \
			open window "$gd" --rendering-method gl_compatibility || failed=1
		kill "$server"
		;;
	esac
done
exit "$failed"
