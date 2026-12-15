# GAP a17 核对方法与口径

- 基线：源仓库 master `32545a6`，工作分支 `docs/gap-a17`（本地提交，未 push）。
- 范围：仅核对 `docs/QUIET-GAP.md` 与 `docs/quiet-gap.tsv` 两项文档；未修改任何 `.go` 文件、README、ROADMAP。

## 核对方法

1. 以 tsv 130 行逐项为索引，在仓库内用 Grep / Glob / Read 找代码证据（包、文件、函数或符号）。
2. 每条非「缺失 / 未确认 / 不做 / 暂缓」的记录，evidence 列填写 master 上真实存在的文件路径或函数名；找不到代码证据的记录 evidence 留空。
3. `evidence_gedit` 列保留 a14 快照的历史证据；新增的 `evidence` 列是 a17 在 master `32545a6` 上复核过的证据。
4. 状态只反映源码与 CLI/CI 可见行为；运行时 UI 行为以 `app.go` / `windows.go` / `docprops.go` / `comments.go` / `datatable_view.go` 与 `internal/**` 为准。

## 状态口径

| 状态 | 含义 |
|---|---|
| 已有 | 两侧功能对齐；「已有(反向,Gedit额外)」指 Gedit 额外能力、不构成对 Quiet 缺口，统计时计入已有 |
| 部分 | 有骨架但缺明确子项，缺的部分写在建议列，不为凑数字把部分记成已有 |
| 缺失 | Gedit 无对应实现，evidence 留空 |
| 未确认 | Quiet 侧行为或 Gedit 侧实现未在源码中找到证据，保持未确认并在备注说明 |
| 进行中 | 代码正在做、尚未完成（A06 多语言、A07 RTL/Bidi，i18n 代理进行中），不计入已有 |
| 不做 / 暂缓 | 路线图已决定，不计入本轮缺口 |

## a17 统计（与 tsv 一致，合计 130）

已有 49（含 Gedit 反向额外 2）、部分 44、进行中 2、缺失 16、未确认 3；不做 10、暂缓 6。

## 仍未确认的三点

- B14 脚注：源码引用保留（`internal/docxml/docxml.go:691`），Quiet 编辑路径与 Gedit 编辑链路未确认。
- B16 Markdown 自动排版触发与编辑器 `/` 插入菜单：未见代码证据；命令面板 `palette.go` 不是同一路径。
- I10 DocxXML/HTML 结构粘贴：`media.go:135` 仅图片粘贴，富文本结构粘贴未见证据。

## 门禁

- `go build ./...` 通过；`gofmt -l .` 为空（本轮未改代码，预期为空）。
- tsv 一致性：1 行表头 + 130 行数据，每行 9 列；md 统计桶与 tsv 状态计数一致。
