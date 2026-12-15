#!/usr/bin/env bash
#
# Headless v3 datatable verification: seeds a throwaway library with a 100k-row
# table, an XLSX round-trip sample, an Obsidian-style `.base` external view and
# a folder data source, builds the app, launches it under Xvfb on display :79
# and captures one screenshot per v3 surface. Reachable state uses the
# GEDIT_OPEN / GEDIT_OPEN_DIR / GEDIT_DT_BASE / GEDIT_DT_SCROLL test hooks.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
SHOTS="${GEDIT_SHOTS:-/home/user/work/dt3/shots}"
DISPLAY_NUM="${GEDIT_XVFB_DISPLAY:-79}"
DISPLAY=":$DISPLAY_NUM"
export GOPROXY=https://goproxy.cn,direct

# The shots directory may carry FUSE placeholders for still-open files, so
# only the per-run library and config dirs are wiped; screenshots overwrite.
rm -rf "$SHOTS/lib" "$SHOTS/xdg"
mkdir -p "$SHOTS/xdg" "$SHOTS/lib"
LIB="$SHOTS/lib"

# ---- seed data ----

python3 - "$LIB" <<'PY'
import csv, datetime, os, sys
lib = sys.argv[1]

# 100k-row table for the virtualised scroll check.
with open(os.path.join(lib, "big.csv"), "w", newline="", encoding="utf-8") as f:
    w = csv.writer(f)
    w.writerow(["任务", "负责人", "工时", "状态", "日期"])
    for i in range(100_000):
        w.writerow([
            f"任务-{i}",
            f"负责人-{i % 7}",
            i % 100,
            "进行中" if i % 2 == 0 else "已完成",
            f"2026-01-{(i % 28) + 1:02d}",
        ])

# Small sample used by the base external view and the xlsx export check.
with open(os.path.join(lib, "sample.csv"), "w", newline="", encoding="utf-8") as f:
    w = csv.writer(f)
    w.writerow(["任务", "负责人", "工时", "状态", "截止日期"])
    w.writerow(["首页改版", "张三", 8, "进行中", "2026-12-18"])
    w.writerow(["接口联调", "李四", 5, "已完成", "2026-12-19"])
    w.writerow(["数据备份", "王五", 2, "进行中", "2026-12-17"])

# Obsidian-style base: filters and visible columns for a read-only external view.
with open(os.path.join(lib, "进行中.base"), "w", encoding="utf-8") as f:
    f.write("""name: 进行中
columns:
  - 任务
  - 负责人
  - 工时
filters:
  - column: 状态
    op: eq
    value: 进行中
""")

# Folder data source: regular files become virtual-table rows; the hidden
# file and the subdirectory are skipped.
os.makedirs(os.path.join(lib, "资料", "子目录"), exist_ok=True)
with open(os.path.join(lib, "资料", "周报.md"), "w", encoding="utf-8") as f:
    f.write("周报首行：本周进度\n正文段落\n")
with open(os.path.join(lib, "资料", "采购清单.txt"), "w", encoding="utf-8") as f:
    f.write("采购清单首行：显示器、键盘\n")
with open(os.path.join(lib, "资料", ".hidden.md"), "w", encoding="utf-8") as f:
    f.write("隐藏首行\n")
with open(os.path.join(lib, "资料", "子目录", "嵌套.md"), "w", encoding="utf-8") as f:
    f.write("嵌套首行\n")

# openpyxl-written workbook: shared strings, number, boolean and date serial.
try:
    import openpyxl, datetime
    wb = openpyxl.Workbook()
    ws = wb.active
    ws.append(["任务", "负责人", "工时", "完成", "日期"])
    ws.append(["页面改版", "张三", 8, True, datetime.date(2026, 12, 18)])
    ws.append(["接口联调", "李四", 5.5, False, datetime.date(2026, 12, 19)])
    wb.save(os.path.join(lib, "check.xlsx"))
    print("openpyxl: wrote check.xlsx")
except ImportError:
    print("openpyxl unavailable: skipped openpyxl seed")
PY

# ---- CLI round-trip ----

cd "$ROOT"
go run ./cmd/gedit --library "$LIB" table import-xlsx check.xlsx 导入.csv
go run ./cmd/gedit --library "$LIB" table export-xlsx sample.csv "$SHOTS/sample.xlsx"

# Cross-check the exported workbook is readable by openpyxl (when present),
# and the imported CSV keeps Chinese, number, boolean and date values.
python3 - "$LIB" "$SHOTS/sample.xlsx" <<'PY'
import csv, os, sys
lib, xlsx = sys.argv[1], sys.argv[2]
try:
    import openpyxl
    wb = openpyxl.load_workbook(xlsx)
    ws = wb.active
    assert ws["A2"].value == "首页改版", ws["A2"].value
    assert str(ws["C2"].value) == "8", ws["C2"].value
    print("openpyxl: exported xlsx readable")
except ImportError:
    print("openpyxl unavailable: export read-back skipped")

with open(os.path.join(lib, "导入.csv"), encoding="utf-8") as f:
    rows = list(csv.reader(f))
assert rows[1][0] == "页面改版", rows[1]
assert rows[1][2] == "8", rows[1]
assert rows[1][3] == "true", rows[1]
assert rows[1][4].startswith("2026-12-18"), rows[1][4]
assert rows[2][2] == "5.5", rows[2]
print("import-xlsx: Chinese / number / boolean / date round-trip OK")
PY

# ---- build and screenshots ----

go build -o "$SHOTS/gedit" .

if ! DISPLAY="$DISPLAY" xdpyinfo >/dev/null 2>&1; then
	Xvfb "$DISPLAY" -screen 0 1600x1000x24 >"$SHOTS/xvfb.log" 2>&1 &
	sleep 1
	DISPLAY="$DISPLAY" openbox >"$SHOTS/openbox.log" 2>&1 &
	sleep 1
fi

shot() {
	name="$1"; shift
	env DISPLAY="$DISPLAY" XDG_CONFIG_HOME="$SHOTS/xdg" GEDIT_LIBRARY="$LIB" \
		"$@" "$SHOTS/gedit" >"$SHOTS/$name.log" 2>&1 &
	app=$!
	sleep 4
	DISPLAY="$DISPLAY" import -window root "$SHOTS/$name.png"
	kill "$app" 2>/dev/null || true
	wait "$app" 2>/dev/null || true
}

shot v3-big-scroll   GEDIT_OPEN=big.csv          GEDIT_DT_SCROLL=50000
shot v3-xlsx-import  GEDIT_OPEN=导入.csv
shot v3-base-view    GEDIT_OPEN=sample.csv       GEDIT_DT_BASE=进行中
shot v3-folder-source GEDIT_OPEN_DIR=资料

echo "Screenshots:"
for f in v3-big-scroll v3-xlsx-import v3-base-view v3-folder-source; do
	echo "  $SHOTS/$f.png"
done
