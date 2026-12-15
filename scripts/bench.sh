#!/usr/bin/env bash
#
# Runs the benchmark groups in search, docxml, datatable and library,
# writing the combined report to stdout and docs/bench-<date>.txt.
# Benchmark duration per op is controlled by BENCHTIME (default 200ms).

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$ROOT"

DATE="$(date +%Y%m%d-%H%M%S)"
OUT="docs/bench-${DATE}.txt"
BENCHTIME="${BENCHTIME:-200ms}"
mkdir -p docs

{
	echo "# Gedit 基准报告"
	echo "- date: $(date -Is)"
	echo "- go: $(go version)"
	echo "- host: $(uname -a)"
	echo "- benchtime: ${BENCHTIME}"
	echo
	for pkg in ./internal/search ./internal/docxml ./internal/datatable ./internal/library; do
		echo "=== ${pkg} ==="
		go test -bench=. -run='^$' -benchmem -benchtime="${BENCHTIME}" "$pkg"
		echo
	done
} | tee "$OUT"

echo "==> 基准结果已写入 ${OUT}"
