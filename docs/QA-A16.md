# QA-A16 第二轮全量复验报告（Gedit）

- 验收时间：2026-12-14（Asia/Shanghai）
- 验收对象：`github.com/gexiaosen/gedit`，最新 master 克隆自 `/home/user/Doubao/chats/38460261161197826/gedit-eason`，工作副本 `/home/user/work/qa2/gedit`。
- 纪律：只读复验。未改业务代码、未改 README/ROADMAP、未合并分支；未向上游提交任何改动。复验后 `git status --short` 为空（测试运行曾重写 `testdata/screenshots/subdoc-card.png`，已恢复）。
- 运行库（可丢弃副本，均在 `/home/user/work/qa2/`）：`lib-main`（CLI 回归）、`lib-gui`（GUI 主验收）、`lib-other`（第二库）、`lib-hr`（干净 XML 结构化编辑）、`lib-dark`（深色模式）、`lib-trash`（回收站/版本历史）。
- 产物：本报告 `/home/user/work/qa2/QA-A16.md`；截图 `/home/user/work/qa2/shots/`；日志 `/home/user/work/qa2/logs/`；导出样例 `/home/user/work/qa2/export/`。
- 上一轮基线：`/home/user/work/qa/QA-BASELINE.md`，克隆内对照文档 `docs/QA-BASELINE-A14.md`、`docs/QUIET-GAP.md`。

## 0. 环境与取证口径

| 项 | 值 |
|---|---|
| 机器 | 云主机 Linux amd64，4 核，无 GPU |
| 显示 | Xvfb `:91`，1600×1000×24，openbox 3.6.1 |
| Go | go1.27.5 linux/amd64（`/usr/local/go`），`GOPROXY=https://goproxy.cn,direct` |
| GUI 构建 | `go tool mygo build -platform linux/amd64`，产物 `build/linux-amd64/gedit` |
| 交互 | xdotool（XTEST）、xclip、ImageMagick `import`、PIL 像素校验；无头无 IME |
| 截图说明 | `:91` 上另有系统 Chromium 窗口，root 截图会混入其它程序；因此与 A14 一致，先把 Gedit 真实窗口移到 `0,0`、缩放 `1600×1000`，再 `import -window <gedit>` 单窗口取证，未截取桌面。 |

结论口径：**通过**＝GUI/CLI/文件系统证据自洽；**部分**＝主链路由单测、CLI 或既有方法佐证，某一步未在无头 GUI 触发；**异常**＝与规格或预期不符；**阻断**＝无头环境无法到达。

## 1. 质量门

| # | 命令 | 退出码 | 结果 | 证据 |
|---|---|---:|---|---|
| 1 | `gofmt -l .` | 0 | 空列表（A14 基线的 10 个格式文件已清零） | `logs/gofmt.txt`（0 字节） |
| 2 | `go vet ./...` | 0 | 无告警 | `logs/vet.txt`（0 字节） |
| 3 | `go build ./...` | 0 | 全部包编译成功 | `logs/build.txt`（0 字节） |
| 4 | `go test ./... -count=1` | 0 | 21 个包全部 `ok`（根包、`cmd/gedit`、`internal/{comment,datatable,docinfo,docmove,docxml,export,importer,library,libraryroots,links,outline,pdfexport,pins,prefs,props,safety,search,session,trash}`） | `logs/test.txt` |
| 5 | `bash scripts/smoke.sh` | 0 | 样例库约束 → build → test → `go test -race ./internal/...` → CLI `ls/cat/search/new` → `table list/list --json/add-row` → DocxXML AllBlocks 往返，输出“冒烟通过” | `logs/smoke.txt` |
| 6 | `go tool mygo build -platform linux/amd64` | 0 | Linux GUI 二进制与打包产物生成 | `logs/build-gui.txt` |

### 定向单测（本轮新增/修复能力）

| 用例 | 结果 | 覆盖点 |
|---|---|---|
| `TestRichEditorUndoRevertsLastInput`（markdown/docx 两子用例） | PASS | 富文本输入可逐级撤销，文件操作撤销栈仍保留 |
| `TestRichPassthroughHRKeepsStructuredEditing` | PASS | hr 作为 passthrough 块保留，页面仍进入结构化编辑 |
| `TestDocLinkBacklinksOutgoingAndOpen` | PASS | doc-link  outgoing 解析、内部打开目标、反向链接识别 |
| `TestSaveTextInjectsDocxXMLCommentsAndStripsThem` | PASS | XML 保存注入 `<comments>`，全部删除后剥离 |
| `TestFlushCommentsMarkdownSidecarPersistsAndDeletes` | PASS | Markdown 评论写 `.gedit/comments` sidecar，删除后清理 |
| `TestDeleteAllThreadsRemovesSidecarFile` | PASS | 删完全部线程后 sidecar 文件不留残留 |
| `TestMutatorsKeepRowsAligned` / `TestAtomicWriteReadableByEncodingCSV` | PASS | 数据表行列对齐、原子写盘且 CSV 可读 |

日志：`logs/targeted-tests.txt`。

### 搜索性能复测（10 万字，4 核；`logs/bench.txt`）

| 基准 | ns/op | ms/op | B/op | allocs/op | 备注 |
|---|---:|---:|---:|---:|---|
| 子串 `文档` | 3,608,934 | 3.61 | 5,950,768 | 48 | A14 为 7.78ms / 101,381 allocs；分配与耗时均大幅下降，已低于 5ms |
| 正则 `\d{4}` | 2,480,653 | 2.48 | 171,029 | 1,348 | 达标 |
| 拼音首字母 `bj` | 6,863,331 | 6.86 | 8,264,864 | 26,729 | 仍略超 5ms；较 A14 9.57ms / 128,062 allocs 已下降 |
| 拼音全拼 `beijing` | 7,211,579 | 7.21 | 7,770,592 | 26,715 | 同上，轻度超标 |
| Snippet | 3,558,354 | 3.56 | 1,381,152 | 20 | 达标 |

## 2. 新增能力场景表

| # | 场景 | 证据 | 结论 | 级别 | 复现步骤 / 备注 |
|---|---|---|---|---|---|
| 1 | 多库切换：侧栏库选择器列出两个库，旧库仍在列表，切换后标题/路径正确 | 截图 `shots/01-multi-library.png`；roots 落盘 `xdg-config/gedit/library-roots.json`（`lib-other` 在前、`lib-main` 保留在后） | 通过 | — | 启动即由既有钩子 `GEDIT_QA_LIBRARY=<第二库绝对路径>`、`GEDIT_QA_ROOTS_OPEN=1` 到达选择器。截图左侧路径为 `/home/user/work/qa2/lib-other`，正文打开 `另一库笔记.md`；弹层列出当前 `lib-other`、旧库 `lib-main`、“打开文件夹…”、“置顶此库”。切换保存当前会话、取新库锁、释放旧库锁（`roots.go:91 switchLibrary`）。 |
| 2 | 置顶：侧栏顶部出现「置顶」分组并持久化 | 截图 `shots/02-pin.png`；`lib-gui/.gedit/pins.json` 内容 `{"pins":[{"rel":"写作功能.md","at":...}]}` | 通过 | — | 钩子 `GEDIT_QA_PIN=写作功能.md` 调用 `toggleDocPin`；侧栏置顶分组在目录树最上方，pin 记录原子写盘。 |
| 3 | 拖放移动：文档落到目标目录，标签/路径更新，文件确实移动 | 截图 `shots/03-move.png`；文件系统：旧路径 `lib-gui/北京笔记.md` 不存在，新路径 `lib-gui/子目录/北京笔记.md` 存在；状态栏“已移动到 子目录” | 通过 | — | 钩子 `GEDIT_QA_MOVE='北京笔记.md:子目录'` 走既有 `moveDocTo`（`dragmove.go:68`），冲突自动改名、pin 记录随路径更新、撤销栈压入重命名条目。指针拖拽本身未在无头环境模拟；移动结果由文件系统和侧栏路径双重核对。 |
| 4 | 数据表 CSV：网格渲染、字段类型、改一个单元格后 CSV 落盘正确、`table list` 正确 | 字段管理/网格 `shots/04-table-grid.png`；编辑后 `shots/05-table-after-edit.png`；CSV 落盘 `lib-gui/项目清单.csv` 首行首列为 `QA001`，负责人逗号仍加引号，数字/日期/勾选不变；CLI `logs/cli-table-version.txt` | 通过 | — | 钩子 `GEDIT_TABLE_FIELDS=1` 打开字段管理，`GEDIT_TABLE_EDIT=1` 选中 `(0,0)` 单元格。GUI 输入 `QA001` 回车提交；`table list` 识别 `文本/数字/日期/勾选` 类型，JSON 列与行对齐。CLI `table add-row` 由 smoke 覆盖。 |
| 5 | 评论：XML 保存出现 `<comments>`；Markdown 生成 `.gedit/comments` sidecar；删除后不留残留 | XML 评论面板 `shots/06-comment-xml.png`，落盘 `文档.xml` 末尾 `<comments><comment id=... whole="true"><reply ...>QA2 验收评论…</reply></comment></comments>`；Markdown sidecar `shots/07-comment-md.png`，`lib-gui/.gedit/comments/5370ff2….json`；删除残留由单测佐证 | 部分 | P2-备注 | XML：钩子 `GEDIT_COMMENTS=1` + `GEDIT_ADD_COMMENT=…`，`flushComments` 保存时经 `comment.InjectXML` 注入。Markdown：sidecar 按 rel 哈希命名，源码 MD 不被写入评论。删除线程的 GUI 按钮在 XTEST 下未稳定触发；“删空不留残留”由 `TestDeleteAllThreadsRemovesSidecarFile`、`TestFlushCommentsMarkdownSidecarPersistsAndDeletes`、`TestInjectReplacesExistingCommentsAndStripsWhenEmpty` 覆盖。 |
| 6 | DocxXML 子文档链接：卡片渲染；outgoing 识别 doc-link；反向链接识别 | 卡片 `shots/08-doclink-card.png`（cite 渲染为文件图标 + 标题 + 相对路径芯片）；outgoing 解析/内部打开由 `TestDocLinkBacklinksOutgoingAndOpen` 覆盖；CLI 反链证据 `logs/cli-title-backlink.txt` | 部分 | 见 D-A16-2 | 样例 `子目录/相关文档.xml` 的 `<cite type="doc" href="../文档.xml">` 在阅读区渲染为链接芯片。outgoing 列表在 `outline.go:199 outgoingLinks` 同时收集 `docxml.DocLinks` 与 `[[…]]`；点击内部打开由单测 `tt.Click("目标") → openPath == target.Path` 证明。无头 XTEST 下“引用/反向链接”分段页签未稳定切换（截图 `09/10/26` 仍停在大纲页），GUI 列表内容未直接取证。相对路径 doc-link 的反向链接存在识别缺口，见 §3 D-A16-2。 |
| 7 | 富文本撤销（A14 D-2 修复）：输入后 Ctrl+Z 撤掉刚输入内容 | 输入后 `shots/12-undo-after-input.png`（标题前出现 `xyz`）；Ctrl+Z 后 `shots/13-undo-after-ctrlz.png`（`xyz` 已消失，回到“北京笔记”）；单测 `TestRichEditorUndoRevertsLastInput` PASS | 通过 | — | 钩子 `GEDIT_RICH=1` 进入 Markdown 富文本编辑；ASCII 经 `xdotool type` 输入，`Ctrl+Z` 后缓冲区回退。撤销同时保留文件操作栈（`TestRequestUndoRichEditorKeepsFileOpStack`、`TestRequestUndoFallsBackToFileOp`）。 |
| 8 | 结构化编辑 hr 修复（A14 D-5）：干净样例进入结构化编辑，hr 保留 | 干净库 `lib-hr` 截图 `shots/15-hr-structured-clean.png`：头部“结构化编辑 · 已保存”，工具栏 Callout/图片属性/插入附件/文字颜色，正文为结构化段落/列表/任务/引用/代码块；文件第 26 行 `<hr/>` 保留；单测 `TestRichPassthroughHRKeepsStructuredEditing` PASS | 通过 | — | `internal/docxml/rich.go:48 passthroughBlocks` 含 `hr/sub-page-list/toc/math`：这些块原样保留为源码块，页面不回退源码编辑器。注：含 `<comments>` 的 `文档.xml` 会回退 XML 源码编辑（`shots/14-hr-structured.png`），这是 README I1-06“复杂块回退源码”的既定策略，不是 hr 回归。 |
| 9 | 导出：Markdown `.md`、HTML、PDF 三份产物可打开核对 | `/home/user/work/qa2/export/写作功能.md`（1228 B）、`README.html`（3608 B）、`写作功能.pdf`（363,914 B）、XML→MD `文档.md`；PDF 文本 `pdftotext` 可读且无 front matter 泄漏 | 通过 | — | MD 导出按往返设计**原样保留 front matter 块**，正文不重复渲染 YAML；HTML/PDF 渲染前剥离 front matter（`internal/export/export.go:59`，单测 `TestRenderHTMLStripsFrontMatterAndUsesTitle`）。核对：HTML 不含 `aliases/冒烟样例/tags:`；PDF 文本无 front matter 字段；XML→MD 把 hr 导出为末尾 `---`。PDF 由钩子 `GEDIT_PDF_OUT=<路径>` 走真实导出路径落盘，未等待无头原生保存对话框。 |
| 10 | 多窗口/标签：两个文档开两个标签、切换、关闭正常 | 标签栏 `shots/17-tabs.png`（写作功能、项目清单、文档、相关文档、北京笔记、README 会话标签）；增删标签 `TestTabsAddAndRemove`；会话恢复 `TestPinTabOrderAndRestore`、`internal/session` 轮次覆盖 | 部分 | P2-备注 | 钩子 `GEDIT_OPEN=README.md`、`GEDIT_OPEN2=写作功能.md` 打开两个标签，第二个成为活动标签。标签切换/关闭按钮在 XTEST 下未稳定触发（`shots/18-tabs-after-switch.png` 活动未变）；增删、固定排序、会话持久化由单测覆盖。 |
| 11 | 深色模式 + 字号/行高/页宽在新界面（评论面板、数据表网格、置顶分组、库选择器）无看不清文字或白底残留 | 评论面板 `shots/19-dark-comments.png`；数据表网格 + 字段管理 `shots/20-dark-table.png`；置顶分组 + 库选择器 `shots/21-dark-pin.png` | 部分 | 见 D-A16-1 | 设置写在 `lib-dark/.gedit/settings.json`：`theme=dark, fontSize=17, lineHeight=1.8, pageWidth=720`。评论面板、表格网格、字段弹层、置顶分组、库选择器均为深色底 + 浅色文字，无整体白底；字号/行高/页宽由 `prefs.Load` 载入并写入 markdown/richtext 主题与页宽（`appearance.go:161-164,222,229`），未做像素级字号测量。**残留问题：活动标签底色仍为浅色硬编码**，见 §3 D-A16-1。 |
| 12a | 回收站回归 | GUI `shots/22-trash.png`：1 项 README.md，原始路径/删除时间/恢复/彻底删除/清空回收站齐备；CLI 链路 `logs/cli-write.txt`：`rm` → `trash list` → `trash restore` → 文件回库 → `trash purge --all` | 通过 | — | 恢复到原目录、父目录不存在补建、重名自动改名由 `TestTrashRestoreAndPurge`、`TestTrashRestoreFolderCollisionAndEmpty` 覆盖。 |
| 12b | 版本历史回归 | CLI `logs/cli-table-version.txt`：种子快照 `#0 2026-12-14T20:56:40+08:00 1229`，JSON `items[0].index=0/size=1229`；保存前快照、旧内容保留、恢复由 `TestVersionSnapshotKeepsOldAndRestores` 覆盖 | 部分 | P2-备注 | 历史模态头部按钮在 XTEST 下未稳定打开（`shots/24-version-modal.png` 误触导出菜单）；快照布局、保留 20 份、内容不变不写、崩溃临时文件清理由 `internal/safety` 单测覆盖。 |
| 12c | CLI 全命令回归 | `ls/cat/new/search/outline/backlinks/tags/props/mv/rm/trash/export/version/table` 均有输出；日志 `logs/cli-readonly.txt`、`cli-write.txt`、`cli-more.txt`、`cli-export.txt`、`cli-table-version.txt`、`cli-title-backlink.txt` | 通过 | — | 搜索：中文子串命中；非法正则退出码 1 并提示 `invalid regular expression "["`；拼音 `bj/beijing` 命中。`export --format html|md --out <file>`；`version list/restore --index N`；`table list/add-row`。 |
| 12d | smoke 与竞态回归 | `logs/smoke.txt` 退出 0，含 `go test -race ./internal/...` 与 DocxXML AllBlocks 往返 | 通过 | — | 见 §1 质量门 #5。 |

## 3. 必须修（P0 / P1 候选）

本轮未确认 P0：未观察到数据丢失、库损坏、可稳定复现的崩溃或 XML/CSV 写坏。下列两项建议本批修复；严重级别按“是否阻断日常主路径”复核后可定 P1/P2。

### D-A16-1　深色模式活动标签仍用浅色硬编码底色，出现白底残留

- 现象：深色设置下，活动标签底色为浅灰（像素采样 RGB≈`(232,232,232)`，而同屏侧边栏/正文背景为 RGB≈`(26–32,26–32,26–32)`），与深色面板不一致。截图 `shots/21-dark-pin.png` 标签栏第二块浅色标签。
- 级别：建议 P1（任务验收口径明确要求深色新界面“没有白底残留”；功能可用，属可见外观缺陷）。
- 根因猜测：活动标签背景绕过主题，硬编码浅色。
- 涉及文件：`tabs.go:143`（`bg = ui.Hex("#e9e9e7")`，仅活动态覆盖；非活动态透明）；主题可取 `t.Surface` / `t.SurfaceHover`（浅深两套主题均已提供，见 `app.go:1271-1273`、`appearance.go:169,203`）。
- 修复方向：活动标签背景改用主题表面色（如 `t.Surface` 或 `t.SurfaceHover`），文字色保持 `t.Text`；不要在 tabs 层写死 `#e9e9e7`。

### D-A16-2　doc-link 反向链接不解析源文档相对路径，且标题匹配仍只认文件名/aliases

- 现象：样例 `子目录/相关文档.xml` 用 `<cite type="doc" href="../文档.xml">DocxXML 示例文档</cite>` 指向 `文档.xml`；打开 `文档.xml` 看反向链接为空（CLI `logs/cli-title-backlink.txt`：`backlinks 文档.xml` 无输出）。另：`[[写作功能样例]]`（目标 Markdown H1 标题）也不命中，只有 `[[功能清单]]`/`[[Beijing]]` 这类 alias 或文件名/路径命中。
- 级别：建议 P1 候选（outgoing 与点击打开正常；反向链接导航在相对路径/标题写法下缺失。若规格只承诺文件名+alias 匹配，可降 P2）。
- 根因猜测：
  1. 反向链接匹配不把 href 相对源文档目录解析成库内相对路径；合成引用仍是 `[[../文档.xml]]`，而比较项只有目标的 `Title/Rel/Name/Aliases`。
  2. `File.Title` 取“文件名去扩展名”，未读取 Markdown H1、front matter `title` 或 DocxXML `<title>`；因此标题型链接无法命中。
  3. CLI 反链扫描纯文本，未走 `docxml.ReferencedText` 的合成引用；GUI 走了合成引用，但仍受前两点限制。
- 涉及文件：`internal/links/links.go:33-52 Match`、`internal/links/links.go:66-95 Incoming`；`internal/library/library.go:121 Title`；`internal/docxml/docxml.go:134 DocLinks`、`docxml.go:724 附近 ReferencedText`；`outline.go:165 findBacklinks`；CLI 文本来源在 `cmd/gedit/cli_v2.go:101-115`。
- 修复方向：反链匹配时把 doc-link href 按源文档目录解析为库 rel 再比较；`File.Title` 补充 H1 / front matter title / XML `<title>` 解析（解析失败再回退文件名）；CLI 反链与 GUI 使用同一套含合成引用的文本来源。

## 4. 其它 P2 与遗留备注

| 编号 | 问题 | 证据 / 位置 | 备注 |
|---|---|---|---|
| D-A16-3 | 拼音检索 10 万字 6.86ms（首字母）/ 7.21ms（全拼），仍略超 5ms 阈值；allocs/op 26.7k | `logs/bench.txt`；`internal/search/search.go:22,51` | 较 A14 9.57/9.31ms、128k allocs 已明显下降；HanRun 近线性（250→2000 字 28.5µs→236.7µs）。 |
| D-A16-4 | XTEST 下头部按钮、大纲/反链/引用分段页签、标签切换/关闭、评论删除/解决按钮点击未稳定触发 | 截图 `09/10/18/24/26` 与 A14 D-6 一致 | 未在真实桌面会话复核；不判定为产品功能缺陷。按钮对应行为由既有单测或 CLI/文件系统路径佐证。 |
| D-A16-5 | `searchDocs` 文本/索引缓存仍未见互斥保护 | `search.go:41-64` | 当前 mygo UI 单 goroutine 模型下未观察到竞争；后续若引入后台搜索/索引并发，需补 `sync.Mutex` 或 RWMutex。 |
| D-A16-6 | `<comments>` 复杂块使 DocxXML 结构化编辑回退源码 | `shots/14-hr-structured.png`；`internal/docxml/rich.go:66 ToRichText` | 与 README I1-06 复杂块回退策略一致；若希望评论块也结构化保留，需把 `comments` 纳入 passthrough 或结构化模型。 |
| D-A16-7 | 版本历史模态、评论删除、标签关闭的指针链路未在无头 GUI 验收 | 见场景 5/10/12b | 恢复/删除/清理逻辑由 `internal/safety`、`internal/comment`、`tabs.go` 单测覆盖；建议有桌面会话时补一轮按钮级回归。 |

### A14 遗留问题本轮复核

| A14 编号 | 本轮现状 |
|---|---|
| D-2 富文本 Ctrl+Z 未撤销输入 | **已修复**（场景 7 + 单测） |
| D-5 hr / 未知块导致无法进入结构化编辑 | **hr 已修复**（场景 8）；comments 等复杂块仍按策略回退源码（D-A16-6） |
| D-1 反链不按 H1 标题 / aliases 命中 | **aliases 已修复**；H1 标题与 XML `<title>`、相对路径 doc-link 仍未命中（D-A16-2） |
| D-3 前进/后退异常 | 无头未复测指针链路；`internal/session` 历史导航与 A14 历史单测通过，待真实桌面复核 |
| D-6 按钮点击不稳定 | 仍存在于 XTEST 环境（D-A16-4） |
| P2-4 崩溃残留 `.snap.writing` 不清理 | 已改善：`RecoverTemps` 清理旧临时文件，`TestRecoverTempsCleansWritingLeftovers` PASS |
| P2-5 锁仅按 pid 判活、pid 复用误判 | 已修复：`TestStaleLockDetectsPidReuse`、`TestAcquireTakesOverReusedPidLock` PASS |
| P2-6 CLI 剥 front matter | 已修复：搜索摘要与 HTML/PDF 不泄漏 YAML |
| P2-7 CLI 拼音 / 正则接入 | 已修复：CLI `--pinyin`、`--regex` 命中与非法正则提示均验证 |
| P2-9 子串搜索大量分配 | 已修复：allocs/op 101,381 → 48，B/op 7.96MB → 5.95MB |
| P2-10 Snippet 重复折叠 | 本轮未专项复核；Snippet 基准 20 allocs/op，与 A14 持平 |

## 5. 结论：这个版本能不能给老板日常用

**有条件能日常用。**

- 可以放心的部分：质量门全绿（gofmt/vet/build/test/smoke/竞态），多库、置顶、移动、CSV 编辑落盘、评论 sidecar/XML 注入、doc-link 卡片与 outgoing、富文本撤销、hr 结构化保留、MD/HTML/PDF 导出、标签与会话恢复、回收站、版本快照主链路均有 GUI、CLI、文件系统或单测证据；未发现 P0 级数据丢失、崩溃或写坏文件。
- 建议本批先修两项再作日常主力：**深色活动标签白底（D-A16-1）**和 **doc-link 相对路径/标题反链识别（D-A16-2）**。前者影响深色模式观感，后者影响笔记间反向导航；两者根因和涉及文件已在 §3 列明。
- 若当前主要用浅色模式、且接受反链按文件名/alias 匹配，这个版本已经可以承担日常笔记与写作；深色模式建议等 D-A16-1 修复后再长期使用。指针按钮级链路（历史模态、评论删除、标签关闭、前进后退）仍需一台真实桌面会话补测，无头 XTEST 结果不作为这些按钮不可用的依据。
