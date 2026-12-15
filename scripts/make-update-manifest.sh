#!/usr/bin/env bash
#
# make-update-manifest.sh builds the JSON release manifest consumed by
# `gedit update check|notes|download`. It reads finished builds from a build
# directory, records size + SHA-256 for every asset, and optionally signs
# each asset with an ed25519 seed from GEDIT_UPDATE_SIGN_KEY.
#
# Usage:
#   scripts/make-update-manifest.sh \
#     --build-dir build/0.3.0 --version 0.3.0 --channel stable \
#     --notes "更新日志文本" --out build/0.3.0/manifest.json [--min-os "macOS 12"]
#
# Asset filename convention: <name>-<os>-<arch>[.<ext>], e.g.
#   gedit-darwin-arm64.zip, gedit-darwin-amd64.zip, gedit-linux-amd64.tar.gz
# The manifest asset URL is the bare filename; the release CDN base URL is
# prepended by the download host or edited into the manifest after generation.
#
# Signing is optional. When GEDIT_UPDATE_SIGN_KEY is set (base64 32-byte
# ed25519 seed), each asset is signed through cmd/gedit-update-sign and the
# base64 signature is written to the asset's signature field. Without the key
# the field is empty: the client skips signature verification in that case.
set -euo pipefail

BUILD_DIR=""; VERSION=""; CHANNEL="stable"; NOTES=""; OUT="manifest.json"; MIN_OS=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --build-dir) BUILD_DIR="$2"; shift 2 ;;
    --version)   VERSION="$2";   shift 2 ;;
    --channel)   CHANNEL="$2";   shift 2 ;;
    --notes)     NOTES="$2";     shift 2 ;;
    --out)       OUT="$2";       shift 2 ;;
    --min-os)    MIN_OS="$2";    shift 2 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

if [[ -z "$BUILD_DIR" || -z "$VERSION" ]]; then
  echo "usage: $0 --build-dir DIR --version V [--channel C] [--notes TEXT] [--out FILE] [--min-os OS]" >&2
  exit 2
fi

assets_tsv="$(mktemp)"
trap 'rm -f "$assets_tsv"' EXIT

shopt -s nullglob
for f in "$BUILD_DIR"/*; do
  [[ -f "$f" ]] || continue
  name="$(basename "$f")"
  size="$(stat -c %s "$f")"
  sha="$(sha256sum "$f" | cut -d' ' -f1)"
  sig=""
  if [[ -n "${GEDIT_UPDATE_SIGN_KEY:-}" ]]; then
    sig="$(go run ./cmd/gedit-update-sign -file "$f" -key "$GEDIT_UPDATE_SIGN_KEY")"
  fi
  printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$name" "$size" "$sha" "$sig" "$(uname -s)" "$(uname -m)" >> "$assets_tsv"
done

python3 - "$OUT" "$VERSION" "$CHANNEL" "$NOTES" "$MIN_OS" "$assets_tsv" <<'PY'
import json, os, sys

out, version, channel, notes, min_os, assets_tsv = sys.argv[1:7]
KNOWN_OS = {"darwin", "linux", "windows"}
KNOWN_ARCH = {"amd64", "arm64", "386", "x86_64", "aarch64"}

assets = []
for line in open(assets_tsv, encoding="utf-8"):
    name, size, sha, sig, _, _ = line.rstrip("\n").split("\t")
    stem = os.path.splitext(name)[0]
    parts = stem.split("-")
    platform, arch = "local", "local"
    if len(parts) >= 3 and parts[-2] in KNOWN_OS and parts[-1] in KNOWN_ARCH:
        platform, arch = parts[-2], parts[-1]
    assets.append({
        "platform": platform,
        "arch": arch,
        "url": name,
        "size": int(size),
        "sha256": sha,
        **({"signature": sig} if sig else {}),
    })

manifest = {
    "channel": channel,
    "version": version,
    "minOs": min_os,
    "notes": notes,
    "assets": assets,
}
with open(out, "w", encoding="utf-8") as fh:
    json.dump(manifest, fh, ensure_ascii=False, indent=2)
    fh.write("\n")
print("wrote", out, "with", len(assets), "asset(s)")
PY
