#!/usr/bin/env bash
#
# Render the X10 / Z01 / Z02 / Z03 / Z04 evidence screenshots under Xvfb :107,
# matching the headless QA convention: the sample library is copied to
# /tmp/lib107, the runtime dir is /tmp/xdg107, and the feature-panel shots are
# written to testdata/screenshots by TestFeatureShots.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$ROOT"

export DISPLAY="${DISPLAY:-:107}"
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/tmp/xdg107}"
mkdir -p "$XDG_RUNTIME_DIR" /tmp/lib107
cp -R testdata/sample-library/. /tmp/lib107/
export GEDIT_LIBRARY=/tmp/lib107

if ! pgrep -x Xvfb >/dev/null 2>&1 && command -v Xvfb >/dev/null 2>&1; then
  Xvfb "$DISPLAY" -screen 0 1280x800x24 >/tmp/gedit-xvfb107.log 2>&1 &
  sleep 1
fi

go test -run TestFeatureShots . -count=1 -v
