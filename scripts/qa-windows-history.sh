#!/usr/bin/env bash
#
# Headless verification for the 0.3.0 window/history gaps. It builds the app,
# prepares /tmp/lib104 from testdata/sample-library, launches under Xvfb :104
# with XDG_RUNTIME_DIR=/tmp/xdg104, and captures one real-window screenshot per
# feature:
#
#   01-w02-split.png        editable second pane, split with two documents
#   02-w03-two-windows.png  secondary native window over the same library
#   03-w04-quick-note.png   quick-note overlay (template / folder settings)
#   04-w06-url-scheme.png   gedit://doc/<rel> link opened through the URL parser
#   05-w07-autostart.png    settings panel: autostart toggle and history policy
#   06-h02-snapshot-policy.png settings panel: retention / interval / budget
#   07-h03-versions.png     versions modal: label, delete, save-as-copy
#   08-h04-trash-policy.png  trash pane with retention policy and dry-run list
#
# The reachable states use the same GEDIT_* test hooks as the other QA scripts;
# nothing here touches a real document library or system association.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
SHOTS="${GEDIT_SHOTS:-$ROOT/screenshots/windows-history}"
DISPLAY_NUM="104"
DISPLAY=":$DISPLAY_NUM"
export XDG_RUNTIME_DIR="/tmp/xdg104"
LIB="/tmp/lib104"
export GOPROXY=https://goproxy.cn,direct

rm -rf "$SHOTS"
mkdir -p "$SHOTS/xdg" "$XDG_RUNTIME_DIR"

cd "$ROOT"
go build -o "$SHOTS/gedit" .

if ! DISPLAY="$DISPLAY" xdpyinfo >/dev/null 2>&1; then
	Xvfb "$DISPLAY" -screen 0 1600x1000x24 >"$SHOTS/xvfb.log" 2>&1 &
	sleep 1
	DISPLAY="$DISPLAY" openbox >"$SHOTS/openbox.log" 2>&1 &
	sleep 1
fi

launch() {
	local name="$1"
	shift
	rm -rf "$LIB"
	cp -R "$ROOT/testdata/sample-library" "$LIB"
	DISPLAY="$DISPLAY" XDG_RUNTIME_DIR="$XDG_RUNTIME_DIR" XDG_CONFIG_HOME="$SHOTS/xdg" \
		GEDIT_LIBRARY="$LIB" GEDIT_NO_AUTOSTART=1 "$@" >"$SHOTS/$name.log" 2>&1 &
	local app=$!
	sleep 4
	DISPLAY="$DISPLAY" import -window root "$SHOTS/$name.png"
	kill "$app" 2>/dev/null || true
	wait "$app" 2>/dev/null || true
}

launch 01-w02-split env GEDIT_SPLIT=1 GEDIT_OPEN2=子目录/嵌套.md "$SHOTS/gedit"
launch 02-w03-two-windows env GEDIT_WINDOW2=1 GEDIT_OPEN2=北京笔记.md "$SHOTS/gedit"
launch 03-w04-quick-note env GEDIT_QUICKNOTE=1 GEDIT_QUICKNOTE_TEXT="记得提交周报，回复邮件" "$SHOTS/gedit"
launch 05-w07-autostart env GEDIT_SETTINGS=1 "$SHOTS/gedit"
launch 06-h02-snapshot-policy env GEDIT_SETTINGS=1 "$SHOTS/gedit"
launch 07-h03-versions env GEDIT_SNAPSHOT=1 GEDIT_VERSIONS=1 "$SHOTS/gedit"
launch 08-h04-trash-policy env GEDIT_TRASH=1 "$SHOTS/gedit"

# The URL-scheme shot passes a gedit:// link as the app argument; the parser
# resolves it to a library document instead of opening an empty window.
rm -rf "$LIB"
cp -R "$ROOT/testdata/sample-library" "$LIB"
DISPLAY="$DISPLAY" XDG_RUNTIME_DIR="$XDG_RUNTIME_DIR" XDG_CONFIG_HOME="$SHOTS/xdg" \
	GEDIT_LIBRARY="$LIB" GEDIT_NO_AUTOSTART=1 \
	"$SHOTS/gedit" "gedit://doc/北京笔记.md" >"$SHOTS/04-w06-url-scheme.log" 2>&1 &
app=$!
sleep 4
DISPLAY="$DISPLAY" import -window root "$SHOTS/04-w06-url-scheme.png"
kill "$app" 2>/dev/null || true
wait "$app" 2>/dev/null || true

echo "Screenshots:"
for f in "$SHOTS"/*.png; do
	echo "  $f"
done
