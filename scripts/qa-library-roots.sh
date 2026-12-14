#!/usr/bin/env bash
#
# Headless verification for the multi-library, document-pin and sidebar
# drag-move feature. It builds the app, prepares throwaway libraries,
# launches under Xvfb :94 with openbox, and captures three screenshots:
#
#   01-library-selector.png  the sidebar selector listing two recent libraries
#   02-pinned-group.png      the top "置顶" group with a pinned document
#   03-move-result.png       a document moved into a folder, selected there,
#                            with the "已移动到 …" status message
#
# The reachable states use the same GEDIT_QA_* test hooks as GEDIT_OPEN:
# GEDIT_QA_LIBRARY switches library, GEDIT_QA_PIN pins a document,
# GEDIT_QA_MOVE moves "srcRel:dstRel", and GEDIT_QA_ROOTS_OPEN opens the
# selector popover. Nothing here touches the real document libraries.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
SHOTS="${GEDIT_SHOTS:-/home/user/work/library2/shots}"
DISPLAY_NUM="${GEDIT_XVFB_DISPLAY:-94}"
DISPLAY=":$DISPLAY_NUM"
export GOPROXY=https://goproxy.cn,direct

rm -rf "$SHOTS"
mkdir -p "$SHOTS/xdg" "$SHOTS/libA/项目" "$SHOTS/libB" "$SHOTS/libMove/项目"

cat >"$SHOTS/libA/笔记A.md" <<'EOF'
# 笔记 A

库 A 的笔记。
EOF
cat >"$SHOTS/libA/项目/plan.md" <<'EOF'
# 计划

库 A 项目计划。
EOF
cat >"$SHOTS/libB/笔记B.md" <<'EOF'
# 笔记 B

库 B 的笔记。
EOF
cat >"$SHOTS/libMove/笔记A.md" <<'EOF'
# 笔记 A

待移动的笔记。
EOF

cd "$ROOT"
go build -o "$SHOTS/gedit" .

if ! DISPLAY="$DISPLAY" xdpyinfo >/dev/null 2>&1; then
	Xvfb "$DISPLAY" -screen 0 1600x1000x24 >"$SHOTS/xvfb.log" 2>&1 &
	sleep 1
	DISPLAY="$DISPLAY" openbox >"$SHOTS/openbox.log" 2>&1 &
	sleep 1
fi

# shot launches the app with GEDIT_LIBRARY as the starting root, the extra
# GEDIT_QA_* hooks as $@, waits for the window, and captures the whole screen.
shot() {
	name="$1"
	root="$2"
	shift 2
	DISPLAY="$DISPLAY" XDG_CONFIG_HOME="$SHOTS/xdg" GEDIT_LIBRARY="$root" \
		"$@" "$SHOTS/gedit" >"$SHOTS/$name.log" 2>&1 &
	app=$!
	sleep 4
	DISPLAY="$DISPLAY" import -window root "$SHOTS/$name.png"
	kill "$app" 2>/dev/null || true
	wait "$app" 2>/dev/null || true
}

shot 01-library-selector "$SHOTS/libA" env GEDIT_QA_LIBRARY="$SHOTS/libB" GEDIT_QA_ROOTS_OPEN=1
shot 02-pinned-group "$SHOTS/libA" env GEDIT_QA_PIN=项目/plan.md
shot 03-move-result "$SHOTS/libMove" env GEDIT_QA_MOVE=笔记A.md:项目

echo "Screenshots:"
echo "  $SHOTS/01-library-selector.png"
echo "  $SHOTS/02-pinned-group.png"
echo "  $SHOTS/03-move-result.png"
