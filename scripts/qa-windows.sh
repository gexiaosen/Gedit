#!/usr/bin/env bash
#
# Headless verification for the split pane, secondary window, quick note and
# shortcut-sheet features. It builds the app, prepares throwaway copies of
# the sample library, launches under Xvfb :86 with openbox, and captures:
#
#   01-split-left-right.png  side-by-side split, two documents on screen
#   02-split-top-bottom.png  stacked split, divider and second pane
#   03-two-windows.png       primary and secondary native window coexisting
#   04-quick-note.png        quick-note overlay with its draft preserved
#   05-shortcut-sheet.png    shortcut sheet listing the new bindings
#
# The reachable states use the same GEDIT_* test hooks as GEDIT_OPEN;
# nothing here touches a real document library.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
SHOTS="${GEDIT_SHOTS:-$ROOT/screenshots/windows}"
DISPLAY_NUM="${GEDIT_XVFB_DISPLAY:-86}"
DISPLAY=":$DISPLAY_NUM"
export GOPROXY=https://goproxy.cn,direct

rm -rf "$SHOTS"
mkdir -p "$SHOTS/xdg"

cd "$ROOT"
go build -o "$SHOTS/gedit" .

if ! DISPLAY="$DISPLAY" xdpyinfo >/dev/null 2>&1; then
	Xvfb "$DISPLAY" -screen 0 1600x1000x24 >"$SHOTS/xvfb.log" 2>&1 &
	sleep 1
	DISPLAY="$DISPLAY" openbox >"$SHOTS/openbox.log" 2>&1 &
	sleep 1
fi

# shot launches one throwaway library copy with the extra GEDIT_* hooks as
# $@, waits for the window, and captures the whole screen.
shot() {
	name="$1"
	shift
	lib="$SHOTS/lib-$name"
	rm -rf "$lib"
	cp -R "$ROOT/testdata/sample-library" "$lib"
	DISPLAY="$DISPLAY" XDG_CONFIG_HOME="$SHOTS/xdg" GEDIT_LIBRARY="$lib" \
		"$@" "$SHOTS/gedit" >"$SHOTS/$name.log" 2>&1 &
	app=$!
	sleep 4
	DISPLAY="$DISPLAY" import -window root "$SHOTS/$name.png"
	kill "$app" 2>/dev/null || true
	wait "$app" 2>/dev/null || true
}

shot 01-split-left-right env GEDIT_SPLIT=1 GEDIT_OPEN2=北京笔记.md
shot 02-split-top-bottom env GEDIT_SPLIT=1 GEDIT_SPLIT_VERT=1 GEDIT_OPEN2=子目录/嵌套.md
shot 03-two-windows env GEDIT_WINDOW2=1 GEDIT_OPEN2=子目录/嵌套.md
shot 04-quick-note env GEDIT_QUICKNOTE=1 GEDIT_QUICKNOTE_TEXT="记得提交周报，回复邮件"
shot 05-shortcut-sheet env GEDIT_SHORTCUTS=1

echo "Screenshots:"
for f in "$SHOTS"/*.png; do
	echo "  $f"
done
