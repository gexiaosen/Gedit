#!/usr/bin/env bash
#
# Headless v2 datatable verification: seeds a throwaway library with a CSV,
# a relation target CSV and six saved views (grouped/filtered table, board,
# calendar, form, formula column, relation column), builds the app, launches
# it under Xvfb on display :87 and captures one screenshot per view.
#
# Reachable state uses the GEDIT_OPEN / GEDIT_DT_VIEW test hooks, the same
# pattern as scripts/qa-library-roots.sh. Nothing touches a real library.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
SHOTS="${GEDIT_SHOTS:-/home/user/work/dt2/shots}"
DISPLAY_NUM="${GEDIT_XVFB_DISPLAY:-87}"
DISPLAY=":$DISPLAY_NUM"
export GOPROXY=https://goproxy.cn,direct

rm -rf "$SHOTS"
mkdir -p "$SHOTS/xdg" "$SHOTS/lib"

cat >"$SHOTS/lib/任务.csv" <<'EOF'
任务,负责人,工时,状态,截止日期,对接人
首页改版,张三,8,进行中,2026-12-18,员工.csv@张三
接口联调,李四,5,已完成,2026-12-10,员工.csv@李四
评审会议,张三,3,进行中,2026-12-19,员工.csv@不存在
数据备份,王五,2,进行中,2026-12-17,离职.csv@王五
EOF

cat >"$SHOTS/lib/员工.csv" <<'EOF'
姓名,部门
张三,平台
李四,后端
EOF

# The metadata file name is the first 16 hex chars of the SHA-256 of the
# slashed library-relative path, matching datatable.MetaPath.
hash="$(printf '%s' '任务.csv' | sha256sum | cut -c1-16)"
mkdir -p "$SHOTS/lib/.gedit/datatable"
cat >"$SHOTS/lib/.gedit/datatable/$hash.json" <<'JSON'
{
  "version": 1,
  "fields": [
    {"name": "任务", "type": "text"},
    {"name": "负责人", "type": "text"},
    {"name": "工时", "type": "number"},
    {"name": "状态", "type": "select", "options": ["进行中", "已完成"]},
    {"name": "截止日期", "type": "date"},
    {"name": "成本", "type": "formula", "expression": "{工时}*100"},
    {"name": "对接人", "type": "relation"}
  ],
  "views": [
    {"id": "group", "name": "分组表", "type": "table", "groupBy": "负责人",
     "filter": {"columns": [{"column": "状态", "op": "eq", "value": "进行中"}]},
     "sort": [{"column": "工时"}]},
    {"id": "board", "name": "看板", "type": "board", "boardField": "状态"},
    {"id": "calendar", "name": "日历", "type": "calendar", "calendarField": "截止日期"},
    {"id": "form", "name": "表单", "type": "form"},
    {"id": "formula", "name": "公式列", "type": "table", "visibleFields": ["任务", "工时", "成本"]},
    {"id": "relation", "name": "关联列", "type": "table", "visibleFields": ["任务", "对接人"]}
  ],
  "lastView": "分组表"
}
JSON

cd "$ROOT"
go build -o "$SHOTS/gedit" .

if ! DISPLAY="$DISPLAY" xdpyinfo >/dev/null 2>&1; then
	Xvfb "$DISPLAY" -screen 0 1600x1000x24 >"$SHOTS/xvfb.log" 2>&1 &
	sleep 1
	DISPLAY="$DISPLAY" openbox >"$SHOTS/openbox.log" 2>&1 &
	sleep 1
fi

shot() {
	name="$1"
	view="$2"
	DISPLAY="$DISPLAY" XDG_CONFIG_HOME="$SHOTS/xdg" GEDIT_LIBRARY="$SHOTS/lib" \
		GEDIT_OPEN=任务.csv GEDIT_DT_VIEW="$view" \
		"$SHOTS/gedit" >"$SHOTS/$name.log" 2>&1 &
	app=$!
	sleep 4
	DISPLAY="$DISPLAY" import -window root "$SHOTS/$name.png"
	kill "$app" 2>/dev/null || true
	wait "$app" 2>/dev/null || true
}

shot v2-table-group-filter 分组表
shot v2-board 看板
shot v2-calendar 日历
shot v2-form 表单
shot v2-formula 公式列
shot v2-relation 关联列

echo "Screenshots:"
for f in v2-table-group-filter v2-board v2-calendar v2-form v2-formula v2-relation; do
	echo "  $SHOTS/$f.png"
done
