#!/usr/bin/env bash
#
# A14 acceptance smoke for Gedit.
#
# Copies testdata/sample-library into a fresh temporary directory, builds and
# tests the tree, then exercises the CLI against that copy. Every write
# operation happens inside the temporary library; the directory is removed on
# exit unless GEDIT_SMOKE_KEEP=1.
#
# The smoke only reads testdata/** and invokes the existing build / test /
# CLI entry points; it never edits application source.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$ROOT"

SAMPLE="$ROOT/testdata/sample-library"
KEEP="${GEDIT_SMOKE_KEEP:-0}"

if [[ ! -d "$SAMPLE" ]]; then
  echo "FAILED: 样例库目录缺失: $SAMPLE" >&2
  exit 1
fi

LIB="$(mktemp -d "${TMPDIR:-/tmp}/gedit-smoke.XXXXXX")"
cleanup() {
  if [[ "$KEEP" == "1" ]]; then
    echo "==> 保留临时库目录: $LIB"
  else
    rm -rf "$LIB"
  fi
}
trap cleanup EXIT

fail_step() {
  echo "FAILED: $1" >&2
  exit 1
}

step() {
  local name="$1"
  shift
  echo "==> $name"
  if ! "$@"; then
    fail_step "$name"
  fi
}

# --- 1. 样例库约束与完整性检查 ---------------------------------------------

echo "==> 样例库约束与完整性检查"
for banned in .trash .gedit/versions .gedit/lock .gedit/session.json; do
  if [[ -e "$SAMPLE/$banned" ]]; then
    echo "FAILED: 样例库约束与完整性检查（禁止条目 $banned）" >&2
    exit 1
  fi
done
for required in \
  .assets/demo.png \
  .gedit/templates/周报.md \
  文档.xml \
  写作功能.md \
  北京笔记.md \
  子目录/嵌套.md \
  子目录/表格.md
do
  if [[ ! -f "$SAMPLE/$required" ]]; then
    echo "FAILED: 样例库约束与完整性检查（缺少 $required）" >&2
    exit 1
  fi
done

# --- 2. 构建与测试 ---------------------------------------------------------

step "构建 go build ./..." go build ./...
step "单元测试 go test ./..." go test ./...
step "竞态测试 go test -race ./internal/..." go test -race ./internal/...

# --- 3. CLI 验收（全部写操作落在临时库内） ------------------------------------

echo "==> 复制样例库到临时目录"
cp -R "$SAMPLE/." "$LIB/"

step "列出库文档 gedit ls" go run ./cmd/gedit --library "$LIB" ls
step "查看 DocxXML gedit cat 文档.xml" go run ./cmd/gedit --library "$LIB" cat 文档.xml

echo "==> 搜索关键词 gedit search 北京"
search_out="$(go run ./cmd/gedit --library "$LIB" search 北京)"
echo "$search_out"
grep -q '^北京笔记\.md:' <<<"$search_out" \
  || fail_step "搜索关键词 gedit search 北京（未命中 北京笔记.md）"

step "新建文档 gedit new 冒烟/新页 --title 冒烟" \
  go run ./cmd/gedit --library "$LIB" new 冒烟/新页 --title 冒烟
[[ -f "$LIB/冒烟/新页.md" ]] \
  || fail_step "新建文档 gedit new（未生成 冒烟/新页.md）"

step "数据表列表 gedit table list" go run ./cmd/gedit --library "$LIB" table list 项目清单.csv
step "数据表结构化输出 gedit table list --json" go run ./cmd/gedit --library "$LIB" --json table list 项目清单.csv
step "数据表加行 gedit table add-row" go run ./cmd/gedit --library "$LIB" table add-row 项目清单.csv

# --- 3b. 评论 CLI 往返（Markdown sidecar，与 GUI 同一份存储） --------------------
echo "==> 评论 CLI 往返"
step "评论新建 gedit comment add" go run ./cmd/gedit --library "$LIB" comment add 北京笔记.md --body "冒烟评论" --author smoke
step "评论列表 gedit comment list --json" go run ./cmd/gedit --library "$LIB" --json comment list 北京笔记.md
cid="$(go run ./cmd/gedit --library "$LIB" --json comment list 北京笔记.md | python3 -c 'import sys,json; t=json.load(sys.stdin)["threads"]; print(t[0]["id"] if t else "")')"
[[ -n "$cid" ]] || fail_step "评论 CLI（未取到评论 id）"
step "评论回复 gedit comment reply" go run ./cmd/gedit --library "$LIB" comment reply 北京笔记.md "$cid" --body "跟进" --author smoke
step "评论解决 gedit comment resolve" go run ./cmd/gedit --library "$LIB" comment resolve 北京笔记.md "$cid"
step "评论表情 gedit comment react" go run ./cmd/gedit --library "$LIB" comment react 北京笔记.md "$cid" 👍
step "评论删除 gedit comment delete --yes" go run ./cmd/gedit --library "$LIB" comment delete 北京笔记.md "$cid" --yes
comment_count="$(go run ./cmd/gedit --library "$LIB" --json comment list 北京笔记.md | python3 -c 'import sys,json; print(len(json.load(sys.stdin)["threads"]))')"
[[ "$comment_count" == "0" ]] || fail_step "评论 CLI（删除后列表非空: $comment_count）"

# --- 3c. 0.3.0 CLI 往返（blocks / info / insert dry-run+apply / guide） --------

echo "==> 0.3.0 CLI 往返"
step "块列表 gedit blocks --json" go run ./cmd/gedit --library "$LIB" --json blocks 写作功能.md
step "文档信息 gedit info --json" go run ./cmd/gedit --library "$LIB" --json info 写作功能.md
step "插入 dry-run 计划 gedit insert" go run ./cmd/gedit --library "$LIB" insert 冒烟/新页.md --at end --text "冒烟插入段"
step "插入写盘 gedit insert --apply" go run ./cmd/gedit --library "$LIB" insert 冒烟/新页.md --at end --text "冒烟插入段" --apply
grep -q "冒烟插入段" "$LIB/冒烟/新页.md" \
  || fail_step "insert --apply 未落盘到 冒烟/新页.md"
step "指南导入 gedit guide import" go run ./cmd/gedit --library "$LIB" guide import
echo "==> 库体检 gedit check（报告问题不阻断冒烟）"
go run ./cmd/gedit --library "$LIB" check || echo "check: 报告了待处理问题（非阻断）"

# --- 4. DocxXML AllBlocks 往返测试（用例名不存在时跳过并说明） -----------------

echo "==> DocxXML AllBlocks 测试"
all_blocks="$(go test -list 'AllBlocks' ./internal/docxml 2>/dev/null | grep -E '^Test' || true)"
if [[ -z "$all_blocks" ]]; then
  echo "跳过: internal/docxml 中没有名称含 AllBlocks 的测试用例"
else
  echo "匹配到测试: ${all_blocks}"
  go test ./internal/docxml -run AllBlocks -v || fail_step "DocxXML AllBlocks 测试"
fi

echo "==> 冒烟通过"
