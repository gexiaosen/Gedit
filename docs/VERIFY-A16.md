# Gedit 0.2.0（a16）交付与自验报告

- 日期：2026-12-14（Asia/Shanghai）
- 源码仓库：`/home/user/Doubao/chats/38460261161197826/gedit-eason`（module `github.com/gexiaosen/gedit`，Bundle ID `com.eason.gedit`）
- 版本：`mygo.json` `version=0.2.0`
- 规模：Go 源码 25.7k 行（根包 39 个文件 + `internal/` 19 个领域包 + `cmd/gedit`）
- 口径：本文件只记"能复现的事实"；每条结论后面给出可执行命令或文件路径。

## 1. 本轮做了什么

十二项能力，每项都带单测与真实窗口截图：

| # | 能力 | 关键实现 | 证据 |
|---|---|---|---|
| 1 | 多库 | `internal/libraryroots`、`roots.go`：库列表原子写、按库加锁与切换、每库独立会话 | `docs/shots/library-selector.png`、`library-switched.png`、`docs/QA-A16.md` §2-1 |
| 2 | 置顶 | `internal/pins`、`pins.go`：`.gedit/pins.json`，失效路径清理，置顶随移动迁移 | `docs/shots/pinned-group.png`、§2-2 |
| 3 | 拖放移动 | `internal/docmove`：目标解析与执行分离，重名自动改名；状态栏"已移动到 X" | `docs/shots/move-result.png`、§2-3 |
| 4 | 评论 | `internal/comment`：DocxXML `<comments>` 注入/剥离，Markdown sidecar，回复/解决/筛选/删除 | `docs/shots/comments-*.png`、§2-5 |
| 5 | 数据表 v1 | `internal/datatable`：CSV 真源、类型推断、排序筛选、元数据 JSON、原子写回 | `docs/shots/datatable-grid.png`、`datatable-fields.png`、§2-4 |
| 6 | 子文档链接与特殊块 | `doclinks.go`、`docxml.DocLinks`：`<cite type="doc">`/`<doc-link>` 卡片、内部打开、导出降级；脚注/目录/公式/子页面列表按源码保留 | `docs/shots/subdoc-card.png`、`special-blocks.png`、§2-6 |
| 7 | 富文本块 | `internal/docxml/blocks.go`、`richblocks.go`：Callout 属性、图片 width/align/caption、附件 chip、行内文字色 | `docs/shots/rich-blocks-editor.png`、`chip-zoom.png` |
| 8 | 导出导入 | `internal/export`、`internal/importer`、`internal/pdfexport`：HTML/Markdown/PDF/打印；Obsidian/Logseq/Typora/通用目录导入 | `/home/user/work/qa2/export/`、§2-9 |
| 9 | 文档属性 | `internal/props`、`internal/docinfo`、`docprops.go`：标签/别名/icon/封面、字数与阅读时长、模板占位符 | `docs/shots/theme/*props*`、§2 |
| 10 | 外观 | `internal/prefs`、`theme_semantic.go`：浅/深/跟随系统、字号行高页宽、打字机、段落聚焦 | `docs/shots/theme/`（深浅各 17–22 张） |
| 11 | 数据安全 | `internal/safety`：版本快照 5–30、命名/另存、`.writing` 残留清理、锁校验进程启动时间 | §2-12b、`internal/safety/*_test.go` |
| 12 | 反链与搜索 | `internal/links`、`internal/library`：H1/front matter title/`<title>` 标题匹配、相对路径 doc-link 解析；子串搜索 3.61ms、48 allocs | `backlinks 文档.xml` 实测输出见 §5 |

## 2. 质量门（提交 503e2a6 实测）

| 命令 | 结果 |
|---|---|
| `gofmt -l .` | 空输出 |
| `go vet ./...` | 无告警 |
| `go build ./...` | 通过 |
| `go test ./... -count=1` | 21 个包全 `ok`，295 个测试用例 |
| `go test -race ./... -count=1` | 全 `ok` |
| `bash scripts/smoke.sh` | 输出「冒烟通过」（含样例库约束、CLI、DocxXML 全块往返） |
| `GOOS=darwin GOARCH=arm64/amd64 go build ./...` | 通过（macOS 包由本机签名构建） |
| `go tool mygo build -platform linux/amd64` | 产出二进制 + `.deb` / `.rpm` / `.tar.gz` |

搜索基准（10 万字，4 核，`go test -bench`）：子串 3.61ms / 48 allocs/op（a14 为 7.78ms / 101,381），正则 2.48ms，拼音首字母 6.86ms、全拼 7.21ms（仍略高于 5ms 目标，见 §6）。

## 3. Quiet 对比结论

逐项矩阵见 `docs/QUIET-GAP.md`（Quiet v0.2.12 基线，130 项）。本轮关闭了其中 Top15 的 13 项：附件块、图片属性、Callout、子文档、导出 Markdown、别名+icon/封面、Obsidian 导入、PDF、排版设置、版本标签+回收站天数、CLI、评论、快速打开。仍缺的 Top15 项只有两项：**表格合并单元格/结构化列宽**、**分屏与多窗口**。

按"日常写作 + 资料管理"这条主路径核对，Gedit 0.2.0 已经能替代 Quiet 做本地 Markdown/DocxXML 的读写、检索、导航、导出与备份；Quiet 的高阶能力（数据表 v2/v3、同步、移动端、画板、Mermaid/LaTeX）Gedit 没有或只做了简化版，详见 §6。

### 两项 P1 修复的定点复验（`docs/QA-A16-fix.md`）

| 项 | 结论 | 证据 |
|---|---|---|
| 深色活动标签浅灰残留 | 通过 | 活动标签底色采样 `#202020`（原 `#e9e9e7`），搜索选中行 `#2c2c2c`，错误横幅改用 `semDangerTint`；`docs/shots/qa-fix/dark-tabs-fixed.png`、`dark-error-banner.png` |
| 反链四种写法与同来源去重 | 通过 | H1 标题 / front matter 别名 / 库内路径 / 相对路径 doc-link 在 GUI 与 CLI 均命中；`写作功能.md` 得到 4 行来源，README 内三种写法只列 1 次；`docs/shots/qa-fix/gui-backlinks-*.png` |

## 4. 验收证据索引

- `docs/QA-A16.md`：第二轮全量复验（12 项新能力 + 回归 + 缺陷分级）
- `docs/QA-A16-fix.md`：两项 P1 修复后的定点复验
- `docs/shots/`：按功能命名的窗口截图；`docs/shots/qa/`：QA 全流程 28 张；`docs/shots/theme/`：深浅色 39 张
- `docs/QUIET-GAP.md` / `docs/quiet-gap.tsv`：Quiet 逐项对比
- `docs/ROADMAP.md`：批次与状态（含 0.2.0 实际落点）

## 5. 可复现命令

```sh
cd /home/user/Doubao/chats/38460261161197826/gedit-eason
export GOPROXY=https://goproxy.cn,direct
go test ./... -count=1 && go test -race ./... && bash scripts/smoke.sh
go tool mygo build -platform linux/amd64

go run ./cmd/gedit --library testdata/sample-library ls
go run ./cmd/gedit --library testdata/sample-library backlinks 文档.xml
go run ./cmd/gedit --library testdata/sample-library backlinks 写作功能.md
go run ./cmd/gedit --library testdata/sample-library table list 项目清单.csv --json
```

反链实测（同一目标三种写法只列一次）：

```
$ backlinks 文档.xml
子目录/相关文档.xml: … [[文档.xml]] [[DocxXML 示例文档]]
$ backlinks 写作功能.md
README.md: … H1 标题 `[[写作功能样例]]`、别名 `[[功能清单]]`、库内路径 `[[写作功能.md]]` …
```

## 6. 已知限制与未做项（诚实清单）

**功能缺口（相对 Quiet）**
- 表格合并单元格与结构化列宽：GFM 不支持，只能走数据表。
- 分屏、多窗口、快速笔记浮窗、系统托盘、库外单文件窗口：未做（多库切换已覆盖"同时用几个库"的主诉求）。
- 数据表以 CSV 为真源，无 SQLite 查询、关联字段、看板/日历/甘特视图、逐列筛选与单元格级撤销。
- 拼写检查、Vim 键位、i18n/RTL、字体包与多套主题：未做；当前只有浅色/深色/跟随系统。
- 子页面列表、目录块、公式只做源码保留与降级导出，不渲染 LaTeX、不自动生成目录。
- 评论锚点是引文文本匹配，无 Quiet 的 block id；Markdown sidecar 不跟随重命名。
- 未使用附件扫描清理、搜索结果逐行元信息、MCP/编辑器插件、Agent 面板：未做。
- 同步（I7）与移动端/Web（I8）按计划暂缓；画板、LaTeX/Mermaid、分栏、无障碍专项明确不做。

**质量与体验**
- 拼音检索 10 万字 6.86/7.21ms，略高于 5ms 目标（分配已降 80%）。
- 无头环境（Xvfb + XTEST）下头部按钮、页签切换、标签关闭的指针链路无法稳定取证，这些行为由单测与 CLI 覆盖，真实桌面会话建议再补一轮按钮级回归。
- 深色模式下 DocxXML 预设高亮/标注色仍是浅色底（文档级常量不感知主题）。
- 大纲/反链列表只有 hover 态，没有持久选中态。

## 7. 发布

- Linux：`build/linux-amd64/` 下 `gedit`（15MB）、`gedit_0.2.0_amd64.deb`、`gedit-0.2.0-1.x86_64.rpm`、`gedit-0.2.0-linux-amd64.tar.gz`、`install.sh`。
- macOS：`go tool mygo build -platform darwin/universal -skip-dmg` 需在 macOS 上执行并签名；arm64 与 x86_64 的交叉编译已验证通过（`GOOS=darwin` 两种架构均 `go build ./...` 成功），未做任何代码改动适配 macOS。
- 发布纪律：本机（macOS）完整跑一遍 `go test ./...`、`scripts/smoke.sh` 与 GUI 主路径再出正式包，不在本机 CI 之外直接改生产。