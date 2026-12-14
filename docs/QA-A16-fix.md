# QA-A16 修复定点复验（只读）

复验目录：`/home/user/work/qa3/gedit`；基线 master 最新提交 `503e2a6`。未改 README/ROADMAP，未合并分支；复验后 `git status` 干净。

| 复验项 | 结论 | 证据 |
|---|---|---|
| D-A16-1 深色活动标签 / 搜索选中行 / 错误横幅浅色残留 | **通过** | 截图：`shots/dark-tabs-fixed.png`、`shots/dark-error-banner.png`；像素：`logs/pixels.txt`。活动标签底色采样 `#202020` / RGB(32,32,32)，不是旧问题色 RGB(232,232,232)；采样框内浅色像素仅位于文字字形区域（x 349–442），底色为深色表面。搜索选中行 `#2c2c2c` / RGB(44,44,44)，未选中行 `#1a1a1a` / RGB(26,26,26)。错误横幅区域无全通道 >220 的近白底；`#e8` 类浅色未作为背景残留。源码：`tabs.go:143` 活动标签使用 `rowSelected(t)`；`app.go:1737` 错误横幅使用 `semDangerTint(t)`；`theme_semantic.go` 统一语义色。 |
| D-A16-2 反链四种写法识别与同来源去重 | **通过** | GUI 截图：`shots/gui-backlinks-md.png`（README 三写法只出现 1 行）、`shots/gui-backlinks-xml.png`（`子目录/相关文档.xml` 相对路径 cite 出现 1 行）、`shots/gui-backlinks-forms.png`（H1 标题、front matter 别名、库内路径各有独立来源行，README 合并写法仍只 1 行）。CLI：`logs/backlinks-go-run.txt` 中 `backlinks 文档.xml` → `子目录/相关文档.xml`；`backlinks 写作功能.md` → `README.md`。隔离写法结果见 `logs/backlinks-forms.txt`：`写作功能.md` 共 4 行来源（`README.md`、`形式-别名.md`、`形式-标题.md`、`形式-路径.md`），`文档.xml` 仅 1 行 `子目录/相关文档.xml`。README 同一条来源内含 `[[写作功能样例]]`、`[[功能清单]]`、`[[写作功能.md]]` 三种写法，CLI/GUI 均未重复列出来源。 |
| 回归：gofmt / vet / build / test / race / smoke | **通过** | `logs/gate.txt`：`gofmt_rc=0`、`vet_rc=0`、`build_rc=0`、`test_rc=0`，21 个包全部 `ok`。`logs/smoke.txt`：`go test -race ./internal/...` 19 个包全部 `ok`；CLI `ls/cat/search/new/table`、DocxXML `AllBlocks` 往返通过，末尾“冒烟通过”。浅色截图：`shots/light-tabs.png`（标签切换）、`shots/light-search.png`（搜索选中行）、`shots/light-table.png`（数据表网格分隔线）。浅色选中行采样 `#ededed` / RGB(237,237,237)，未选中行 `#f5f5f5`；数据表表头、行分隔线和边框仍由 `semBorder(t)` / `t.SurfaceHover` 等主题色绘制，未见深色或硬编码浅色破坏。 |
| CLI 与 GUI 反链结果一致性 | **通过** | `go run ./cmd/gedit --library testdata/sample-library backlinks 文档.xml` 输出：`子目录/相关文档.xml: … [[文档.xml]] [[DocxXML 示例文档]]`；GUI XML 反链面板显示同一来源（标题“相关文档”）。`go run ... backlinks 写作功能.md` 输出：`README.md: … H1 标题 [[写作功能样例]]、别名 [[功能清单]]、库内相对路径 [[写作功能.md]] …`；GUI Markdown 反链面板显示同一来源（README 标题“样例库说明”），上下文摘录一致。GUI 行标签显示源文档标题，CLI 显示库内 rel，二者指向同一来源。 |

补充核对：`internal/library/library.go` 读取 Markdown H1 / DocxXML `<title>` 与 front matter alias；`internal/links/links.go` 依次匹配标题、别名、库内 rel/文件名；`internal/docxml/docxml.go` 的 `DocLinks(src, sourceRel)` 与 `ResolveLinkRel` 将 `../文档.xml` 解析为库内 rel；`cmd/gedit/output.go` 的 XML 反链文本已传入源文档 rel。
