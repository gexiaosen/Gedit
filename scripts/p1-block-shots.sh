#!/usr/bin/env bash
#
# Headless screenshots for the P1 rich-block capabilities (B02 callout,
# B03 code, B04 table, B05 image). It uses Xvfb :101 (the only free display
# in this project), a throwaway copy of testdata/sample-library at /tmp/lib101
# so the single-instance lock never collides with a running app, and the
# GEDIT_WRITE_SHOTS=1 hook that makes TestRichP1Screenshots write real PNGs
# to testdata/screenshots/rich-p1-*.png.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
DISPLAY_NUM="101"
DISPLAY=":$DISPLAY_NUM"
export DISPLAY
export XDG_RUNTIME_DIR="/tmp/xdg${DISPLAY_NUM}"
mkdir -p "$XDG_RUNTIME_DIR" /tmp/lib101
rm -rf /tmp/lib101/*
cp -r "$ROOT/testdata/sample-library/." /tmp/lib101/

export GOPROXY=https://goproxy.cn,direct

if ! DISPLAY="$DISPLAY" xdpyinfo >/dev/null 2>&1; then
	Xvfb "$DISPLAY" -screen 0 1600x1000x24 >"$XDG_RUNTIME_DIR/xvfb.log" 2>&1 &
	sleep 1
fi

cd "$ROOT"
GEDIT_WRITE_SHOTS=1 GEDIT_P1_LIB=/tmp/lib101 go test . -run TestRichP1Screenshots -count=1 -v
