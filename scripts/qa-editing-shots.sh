#!/usr/bin/env bash
#
# Headless screenshots for the P08 save-as-template dialog, the Z09 editing
# options panel and the Z13 body zoom. It builds the app, prepares throwaway
# copies of the sample library, launches under Xvfb :83 with openbox, and
# captures:
#
#   01-template-dialog.png  save-as-template modal over an open document
#   02-editing-options.png   appearance panel's editing group and zoom row
#   03-zoom-before.png       body zoom 1.0
#   04-zoom-after.png       body zoom 1.4 for the side-by-side comparison
#
# The reachable states use the same GEDIT_* test hooks as the other QA
# scripts; nothing here touches a real document library.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
SHOTS="${GEDIT_SHOTS:-$ROOT/screenshots/editing}"
DISPLAY_NUM="${GEDIT_XVFB_DISPLAY:-83}"
DISPLAY=":$DISPLAY_NUM"
export GOPROXY=https://goproxy.cn,direct

rm -rf "$SHOTS"/lib-* "$SHOTS"/*.png "$SHOTS"/gedit "$SHOTS"/*.log 2>/dev/null || true
mkdir -p "$SHOTS/xdg" /tmp/xdg83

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
	DISPLAY="$DISPLAY" XDG_RUNTIME_DIR=/tmp/xdg83 XDG_CONFIG_HOME="$SHOTS/xdg" GEDIT_LIBRARY="$lib" \
		"$@" "$SHOTS/gedit" >"$SHOTS/$name.log" 2>&1 &
	app=$!
	sleep 4
	DISPLAY="$DISPLAY" import -window root "$SHOTS/$name.png"
	kill "$app" 2>/dev/null || true
	wait "$app" 2>/dev/null || true
}

shot 01-template-dialog env GEDIT_OPEN=北京笔记.md GEDIT_TEMPLATE=1
shot 02-editing-options env GEDIT_SETTINGS=1
shot 03-zoom-before env GEDIT_OPEN=北京笔记.md GEDIT_BODY_ZOOM=1.0
shot 04-zoom-after env GEDIT_OPEN=北京笔记.md GEDIT_BODY_ZOOM=1.4

echo "Screenshots:"
	for f in "$SHOTS"/*.png; do
		echo "  $f"
	done
