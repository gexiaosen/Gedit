#!/usr/bin/env bash
#
# Builds Gedit for the three shipping platforms in one go:
#
#   linux/amd64     binary + .deb + .rpm + .tar.gz + PKGBUILD + install.sh
#   linux/arm64     binary + .tar.gz
#   darwin/universal .app (arm64 + x86_64), unsigned off a Mac
#   windows/amd64   .exe (the NSIS installer needs Windows; skipped elsewhere)
#
# Every output directory gets LICENSE and docs/LICENSE-NOTES.md, which the
# GPL-3.0 distribution requires. Nothing is uploaded: the artifacts stay in
# build/ for the release machine to sign and publish.
#
# Usage: bash scripts/build-all.sh [--linux-only|--no-windows|--no-darwin]

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$ROOT"

WANT_LINUX=1
WANT_DARWIN=1
WANT_WINDOWS=1
for arg in "$@"; do
	case "$arg" in
	--linux-only) WANT_DARWIN=0 WANT_WINDOWS=0 ;;
	--no-windows) WANT_WINDOWS=0 ;;
	--no-darwin) WANT_DARWIN=0 ;;
	*)
		echo "未知参数: $arg" >&2
		echo "用法: bash scripts/build-all.sh [--linux-only|--no-windows|--no-darwin]" >&2
		exit 2
		;;
	esac
done

VERSION="$(python3 -c 'import json;print(json.load(open("mygo.json"))["version"])')"
echo "==> Gedit ${VERSION}：三平台构建"
echo "==> 版本与许可自检"
python3 - <<'PY'
import json, os, sys
cfg = json.load(open("mygo.json"))
problems = []
if cfg.get("license") != "GPL-3.0":
    problems.append('mygo.json license 应为 GPL-3.0，实际 %r' % cfg.get("license"))
for p in ["LICENSE", "docs/LICENSE-NOTES.md", cfg.get("icon", ""), cfg.get("macos", {}).get("icon", "")]:
    if p and not os.path.exists(p):
        problems.append("缺少 %s" % p)
if problems:
    print("\n".join(problems), file=sys.stderr)
    sys.exit(1)
print("  license=GPL-3.0, icon=%s, icns=%s, version=%s" % (cfg.get("icon"), cfg.get("macos", {}).get("icon"), cfg.get("version")))
PY

install_license() {
	local dir="$1"
	[ -d "$dir" ] || return 0
	cp -f LICENSE "$dir/LICENSE"
	mkdir -p "$dir/docs"
	cp -f docs/LICENSE-NOTES.md "$dir/docs/LICENSE-NOTES.md"
}

ports=()
if [ "$WANT_LINUX" = 1 ]; then ports+=("linux/amd64" "linux/arm64"); fi
if [ "$WANT_DARWIN" = 1 ]; then ports+=("darwin/universal"); fi
if [ "$WANT_WINDOWS" = 1 ]; then ports+=("windows/amd64"); fi

for port in "${ports[@]}"; do
	echo
	echo "==> 构建 ${port}"
	extra=()
	case "$port" in
	darwin/*) extra+=("-skip-dmg") ;;           # the .dmg needs macOS tools
	windows/*) extra+=("-skip-installer") ;;    # NSIS only builds on Windows
	esac
	go tool mygo build -platform "$port" ${extra[@]+"${extra[@]}"}
done

echo
echo "==> 随包许可"
for dir in build/*/; do install_license "${dir%/}"; done

echo
echo "==> 产物清单"
find build -maxdepth 2 -type f \
	\( -name 'gedit' -o -name 'gedit.exe' -o -name '*.deb' -o -name '*.rpm' \
	   -o -name '*.tar.gz' -o -name '*.app' -o -name 'LICENSE' \) \
	-printf '%10s  %p\n' 2>/dev/null | sort -k2 || true
if [ "$WANT_DARWIN" = 1 ] && [ -d build/darwin-universal ]; then
	echo "  darwin 产物需要 macOS 签名/公证后才可分发：见 scripts/release.sh 尾部提示"
fi
echo "==> 完成（未上传，未签名）"