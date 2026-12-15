#!/usr/bin/env bash
#
# Builds one platform's release artifacts into dist/<version>/. Invoked by
# the Release workflow with GOOS/GOARCH and PACKAGE_FORMATS set; safe to run
# locally for a single target. macOS artifacts are unsigned: signing and
# notarization stay on the release machine.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$ROOT"

VERSION="${1:?usage: scripts/package.sh <version>}"
: "${GOOS:?set GOOS to the target operating system}"
: "${GOARCH:?set GOARCH to the target architecture}"
FORMATS="${PACKAGE_FORMATS:-tar.gz}"

NAME="gedit-${VERSION}-${GOOS}-${GOARCH}"
DIST="$ROOT/dist/$VERSION"
STAGE="$DIST/stage/$NAME"

rm -rf "$DIST/stage"
mkdir -p "$STAGE" "$DIST"

# Headless CLI binary: cross-compiles on every supported platform without
# the GUI toolchain.
go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o "$STAGE/gedit" ./cmd/gedit

if [[ " $FORMATS " == *"tar.gz"* ]]; then
	tar -C "$STAGE" -czf "$DIST/$NAME.tar.gz" gedit
fi

if [[ "$GOOS" == "linux" && "$GOARCH" == "amd64" ]]; then
	if [[ " $FORMATS " == *"deb"* ]] && command -v dpkg-deb >/dev/null 2>&1; then
		pkg="$DIST/stage/deb"
		install -Dm755 "$STAGE/gedit" "$pkg/root/usr/local/bin/gedit"
		mkdir -p "$pkg/root/DEBIAN"
		cat >"$pkg/root/DEBIAN/control" <<EOF
Package: gedit
Version: ${VERSION}
Section: editors
Priority: optional
Architecture: amd64
Maintainer: Eason <eason@local>
Description: Gedit local-first Markdown and DocxXML notes editor
EOF
		dpkg-deb --build --root-owner-group "$pkg/root" "$DIST/$NAME.deb"
	fi

	if [[ " $FORMATS " == *"rpm"* ]] && command -v rpmbuild >/dev/null 2>&1; then
		top="$DIST/stage/rpmbuild"
		mkdir -p "$top/SPECS" "$top/BUILD" "$top/RPMS" "$top/SOURCES"
		cat >"$top/SPECS/gedit.spec" <<EOF
Name: gedit
Version: ${VERSION}
Release: 1
Summary: Gedit notes editor
License: MIT
BuildArch: x86_64

%description
Gedit local-first Markdown and DocxXML notes editor.

%install
mkdir -p %{buildroot}/usr/local/bin
install -m 755 "$STAGE/gedit" %{buildroot}/usr/local/bin/gedit

%files
/usr/local/bin/gedit
EOF
		rpmbuild --bb --define "_topdir $top" "$top/SPECS/gedit.spec"
		cp "$top"/RPMS/x86_64/*.rpm "$DIST/$NAME.rpm"
	fi
fi

echo "==> 产物: $DIST"
ls -l "$DIST"
