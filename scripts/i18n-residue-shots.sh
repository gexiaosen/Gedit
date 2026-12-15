#!/usr/bin/env bash
#
# Evidence screenshots and CLI help text for the i18n residue sweep.
# Uses Xvfb :93, a throwaway copy of testdata/sample-library at /tmp/lib93,
# and captures the main window (comment badge, split / edit / property buttons,
# property panel) plus `gedit --help` in each supported locale.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
SHOTS="$ROOT/screenshots/i18n-residue"
DISPLAY_NUM=93
DISPLAY=":$DISPLAY_NUM"
export GOPROXY=https://goproxy.cn,direct

rm -rf "$SHOTS" "$SHOTS"/lib-* "$SHOTS"/*.png "$SHOTS"/*.txt "$SHOTS"/gedit "$SHOTS"/*.log 2>/dev/null || true
mkdir -p "$SHOTS/xdg" /tmp/xdg93

cd "$ROOT"
go build -o "$SHOTS/gedit" .
go build -o "$SHOTS/gedit-cli" ./cmd/gedit

if ! DISPLAY="$DISPLAY" xdpyinfo >/dev/null 2>&1; then
	Xvfb "$DISPLAY" -screen 0 1600x1000x24 >"$SHOTS/xvfb.log" 2>&1 &
	sleep 1
	DISPLAY="$DISPLAY" openbox >"$SHOTS/openbox.log" 2>&1 &
	sleep 1
fi

rm -rf /tmp/lib93
cp -R "$ROOT/testdata/sample-library" /tmp/lib93

for loc in zh-Hans en ja ar; do
	rm -f /tmp/lib93/.gedit/lock /tmp/lib93/.gedit/session.json
	DISPLAY="$DISPLAY" XDG_RUNTIME_DIR=/tmp/xdg93 XDG_CONFIG_HOME="$SHOTS/xdg" \
		GEDIT_LIBRARY=/tmp/lib93 GEDIT_OPEN=北京笔记.md GEDIT_PROPS=1 \
		"$SHOTS/gedit" --lang "$loc" >"$SHOTS/$loc.log" 2>&1 &
	app=$!
	sleep 4
	DISPLAY="$DISPLAY" import -window root "$SHOTS/$loc.png"
	kill "$app" 2>/dev/null || true
	wait "$app" 2>/dev/null || true

	"$SHOTS/gedit-cli" --library /tmp/lib93 --lang "$loc" --help >"$SHOTS/help-$loc.txt"
	"$SHOTS/gedit-cli" --library /tmp/lib93 --lang "$loc" comment -h >"$SHOTS/help-comment-$loc.txt"
done

echo "Evidence:"
for f in "$SHOTS"/*.png "$SHOTS"/*.txt; do
	echo "  $f"
done
