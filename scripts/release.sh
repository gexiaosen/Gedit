#!/usr/bin/env bash
#
# One-command release: full quality gates → annotated tag → three-platform
# tarballs into dist/<version>/. The script never pushes the tag or the
# artifacts; macOS signing and notarization stay on the release machine.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$ROOT"

VERSION="${1:-$(python3 -c 'import json,sys;print(json.load(open("mygo.json"))["version"])')}"
TAG="v${VERSION}"
DIST="dist/${VERSION}"

echo "==> 质量门: gofmt"
unformatted="$(gofmt -l .)"
if [ -n "$unformatted" ]; then
	echo "未格式化文件: $unformatted" >&2
	exit 1
fi

echo "==> 质量门: go vet"
go vet ./...

echo "==> 质量门: go build"
go build ./...

echo "==> 质量门: go test ./... -count=1"
go test ./... -count=1

echo "==> 质量门: go test -race ./..."
go test -race ./...

echo "==> 质量门: smoke"
bash scripts/smoke.sh

echo "==> 打 tag ${TAG}（不 push）"
if git rev-parse "$TAG" >/dev/null 2>&1; then
	echo "tag ${TAG} 已存在，跳过"
else
	git tag -a "$TAG" -m "Release ${TAG}"
fi

mkdir -p "$DIST"
for target in linux/amd64 darwin/arm64 darwin/amd64; do
	GOOS="${target%/*}"
	GOARCH="${target#*/}"
	echo "==> 构建 ${target}"
	mkdir -p "$DIST/$target"
	GOOS="$GOOS" GOARCH="$GOARCH" go build -trimpath -ldflags "-s -w" -o "$DIST/$target/gedit" ./cmd/gedit
	tar -C "$DIST/$target" -czf "$DIST/gedit-${VERSION}-${GOOS}-${GOARCH}.tar.gz" gedit
done

echo "==> 产物: ${DIST}"
ls -l "$DIST"

cat <<'HINT'
macOS 签名与公证由本地完成（CI / 本脚本只出未签名 tar.gz）：
  1. go tool mygo build -platform darwin/arm64   （以及 darwin/amd64）
  2. codesign --deep --force --options runtime --sign "Developer ID Application: <身份>" <Gedit.app>
  3. xcrun notarytool submit <Gedit.zip> --keychain-profile "<profile>"
  4. xcrun stapler staple <Gedit.app>
Linux deb / rpm 由 Release workflow 在推送 tag 时生成；本机默认只出 tar.gz。
HINT
