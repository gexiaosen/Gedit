# Gedit A14 无头 GUI 验收基线（QA-BASELINE）

- 验收时间：2026-12-14（Asia/Shanghai）
- 验收对象：`github.com/gexiaosen/gedit`，克隆自 `/home/user/Doubao/chats/38460261161197826/gedit-eason`，工作副本在 `/home/user/work/qa/gedit`；**未改动上游业务代码，未提交任何改动**。
- 运行库（可丢弃副本）：`/home/user/work/qa/sample-library`（复制自 `testdata/sample-library`）。
- 截图目录：`/home/user/work/qa/shots/`（单窗口 1600×1000，`import -window <应用窗口>` 截取，不含桌面）。
- 日志目录：`/home/user/work/qa/logs/`。

## 1. 环境与版本

| 项 | 值 |
|---|---|
| 机器 | 云主机 Linux amd64，4 核，无 GPU |
| 系统 | Ubuntu 24（headless，Xvfb `:99`，1600×1000×24） |
| Go | go1.27.5 linux/amd64（`/usr/local/go`） |
| GUI 框架 | mygo v0.11.1（`mygo: native UI draws without the GPU` 属正常日志） |
| 构建 | `GOPROXY=https://goproxy.cn,direct go tool mygo build -platform linux/amd64`，产物 `build/linux-amd64/gedit` |
| 渲染 | 软件渲染；无 IME、无原生桌面会话 |
| 交互工具 | xdotool（XTEST）、xclip、ImageMagick `import`、PIL 截图校验 |

### 临时 QA 钩子（仅本克隆，未提交，非业务逻辑）

为在无头环境到达“按钮 / 原生对话框之后”的模态与面板状态，在本克隆 `main.go` 中按既有 `GEDIT_OPEN / GEDIT_EDIT / GEDIT_TRASH` 测试钩子的同款方式，新增了 `GEDIT_QA` 环境变量钩子（`versions / viewer / focus / trash / find / xmlsource / xmlsrcedit / xmlstruct / rich / findrich / newdoc / newfolder / todelete / restore / purgeall / export / import`）。
- 这些钩子只调用 app 既有公开/同包方法，不新增功能、不改写业务判定。
- 导入/导出对话框钩子在窗口就绪前会等待对话框回调，无头环境下不会返回（见 §4 阻断项 I-1/I-2），未用于成功截图。
- 与上游 diff：`main.go +79`（仅钩子与 `strings` import）；`gofmt -d` 中 import 分组差异为上游既有问题。

## 2. 质量门结果

| # | 命令 | 退出码 | 结果 | 结论 |
|---|---|---:|---|---|
| 1 | `gofmt -l .` | 0 | 列出 10 个文件：`app.go files.go main.go main_test.go media.go outline.go search.go tabs.go trash.go uix_test.go`（日志 `logs/gofmt-after.txt`） | ⚠ 格式门未清零（P2-Q1） |
| 2 | `go vet ./...` | 0 | 无告警 | 通过 |
| 3 | `go build ./...` | 0 | 全部包编译成功 | 通过 |
| 4 | `go test ./... -count=1` | 0 | 9 个包全部 `ok`（根包、`cmd/gedit`、`internal/{docxml,export,library,props,safety,search,session}`） | 通过 |
| 5 | `bash scripts/smoke.sh` | 0 | 样例库完整性 → build → test → `go test -race ./internal/...` → CLI `ls/cat/search/new` → DocxXML 往返，输出“冒烟通过”（日志 `logs/smoke.txt`） | 通过 |

补充：本次克隆复跑 `go build ./...`、`go vet ./...`、`go test ./... -count=1` 均绿（`logs/vet-after.txt`、`logs/test.txt`、`logs/bench.txt`）。

### 搜索性能复测（`internal/search`，10 万字合成文本，4 核）

| 基准 | 本次 ns/op | 本次 ms/op | B/op | allocs/op | 5 ms 阈值 |
|---|---:|---:|---:|---:|---|
| 子串 `文档` | 7,775,676 | 7.78 | 7,964,212 | 101,381 | 超标（与 VERIFY-A14 P2-9 一致） |
| 正则 `\d{4}` | 2,505,092 | 2.51 | 171,077 | 1,348 | 达标 |
| 拼音首字母 `bj` | 9,567,328 | 9.57 | 10,278,310 | 128,062 | 超标（较 VERIFY 的 73.78 ms 已大幅下降） |
| 拼音全拼 `beijing` | 9,312,810 | 9.31 | 9,784,032 | 128,048 | 超标（较 84.71 ms 已大幅下降） |
| 拼音 HanRun 250 / 500 / 1000 / 2000 字 | 37 / 75 / 142 / 288 µs | — | — | — | 已近线性，O(n²) 特征消失 |
| 摘要 Snippet | 3,934,466 | 3.93 | 1,381,152 | 20 | 达标（分配问题仍在，见 §5） |

CLI 复核（`go run ./cmd/gedit`，`testdata/sample-library`）：
- `search 北京`：摘要为首行正文，**不再泄漏 front matter `---`**；
- `search bj --pinyin`、`search beijing --pinyin`：命中，退出码 0；
- `search '\d{4}' --regex`：退出码 0；`search '[' --regex`：退出码 1，提示 `invalid regular expression "["`。

## 3. 场景验收表

结论口径：**通过**＝GUI 状态真实呈现且链路自洽；**部分**＝界面呈现但关键动作未经 GUI 触发，由单测/CLI/内部路径佐证；**异常**＝呈现与规格/预期不符；**阻断**＝无头环境无法到达。

| # | 场景 | 截图路径（`/home/user/work/qa/shots/`） | 结论 | 备注 |
|---|---|---|---|---|
| 1 | 侧栏树折叠 / 展开 | `02-sidebar-expanded.png`、`04-sidebar-collapse-back.png` | 通过 | 文件夹箭头展开子项（嵌套、表格），再折叠回原状态；空文件夹规则未单独造数据 |
| 2 | Markdown 阅读 | `03-markdown-read.png` | 通过 | 标题层级、行内样式、嵌套有序/无序列表、任务框、引用、代码块渲染正常 |
| 3 | Markdown 源码模式（只读） | `06-markdown-source.png` | 通过 | 行号、语法着色、front matter 原样保留；按钮切为“阅读” |
| 4 | 富文本编辑（输入 / 列表 / 标题 / 撤销） | `24b-rich-only.png`、`25-repro-click-editor.png`、`25b-editor-after-input.png`、`25c-after-undo.png` | 异常（部分） | 可进入富文本编辑器；ASCII 可输入并落位（`25b` 首段出现 `xyz`）；**Ctrl+Z 未撤销该输入**（`25c` 与 `25b` 一致，见 D-2）；中文经 IME 未验证（无头无 IME，仅剪贴板路径）；标题/列表在工具条上无显式按钮，依赖 Markdown 语义 |
| 5 | DocxXML 阅读 | `19-docxxml-read.png` | 通过 | h2、段落粗斜删/行内码/链接、列表、待办、引用、代码块渲染正常 |
| 6 | DocxXML 结构化编辑 | `20-docxxml-structured-edit.png`、`20b-docxxml-structured-edit.png` | 异常（未达） | 样例 `文档.xml` 未进入富文本结构化模型，回退源码编辑器；`xmlRich` 为空（见 D-5） |
| 7 | DocxXML / XML 源码编辑 | `20-docxxml-structured-edit.png` | 通过（路径上） | 可编辑 XML 编辑器、行号、校验提示“保存前校验 XML，无法解析时不会写入文件”；写回校验由单测覆盖 |
| 8 | 全库搜索 · 普通 | `15-search-substring-cn.png` | 通过 | 搜索框中文（剪贴板粘贴）即出结果，标题 + 相对路径 + 上下文摘要；回车打开首条未单独触发 |
| 9 | 全库搜索 · 正则 | `16-search-regex.png`、`17-search-regex-error.png`、`17b-search-regex-error.png` | 部分 | 侧栏 `.*` 开关在 XTEST 下未稳定触发（状态未翻转）；CLI `--regex` 与非法正则退出码/提示已复核通过；正则命中区间与摘要以 `internal/search` 单测为准 |
| 10 | 全库搜索 · 拼音 | `10-backlink-recheck.png`（侧栏结果布局同 §8） | 部分 | 同上开关点击问题；CLI `--pinyin` 首字母/全拼均命中；GUI 拼音结果渲染未直接截图 |
| 11 | 大纲面板 | `05-outline-panel.png`、`10-backlink-recheck.png` | 通过 | 标题层级缩进、跳过代码块/front matter；点击定位未单独触发 |
| 12 | 反向链接 | `10-backlink-recheck.png` | 部分（含缺陷） | 路径型 `[[写作功能]]` 命中并列出来源文档与上下文；**H1 标题型 `[[写作功能样例]]` 不命中**（见 D-1） |
| 13 | 标签页固定与切换 | `11-tab-pinned.png`、`12-tab-switch-backlink-order.png` | 通过 | 固定 `○→●`，固定标签排在前；点击标签切换；重启后标签与固定位由会话恢复（`08`→`11/12` 可观察） |
| 14 | 前进 / 后退 | `13-navigate-back.png`、`14-navigate-forward.png` | 异常（待桌面复核） | 后退后仍停留在当前文档；前进后出现本次会话未访问过的 README 标签页；无法排除 XTEST 命中偏差，见 D-3 |
| 15 | 回收站：删除 → 恢复 → 永久删除 | `29-trash-after-delete.png`、`30-trash-restore.png`、`31-trash-purged.png` | 部分（链路通过） | 删除后进回收站，条目保留原名/原始路径/删除时间；恢复后回到库内；彻底删除后回收站为空、文件与索引清除。恢复/彻底删除按钮未通过指针触发，走 app 既有方法路径；撤销删除回原目录由单测覆盖 |
| 16 | 版本历史（改内容 → 历史 → 恢复） | `23-version-history.png` | 部分 | 历史模态列出快照（时间、大小）、“查看 / 恢复 / 关闭”齐备；快照为按 `.gedit/versions/<sha256(rel)>/<nano>.snap` 预置；**恢复按钮未在 GUI 触发**，恢复前先快照当前内容由单测 `TestVersionSnapshotKeepsOldAndRestores` 覆盖 |
| 17 | 图片查看器 | `21-image-viewer.png` | 通过 | 遮罩浮层、主图（相对路径 `.assets/demo.png`）、缩略图切换位呈现；Esc/点击遮罩关闭未单独触发 |
| 18 | 表格插入与行列操作 | `32-table-editor-toolbar.png` | 部分 | 既有 Markdown 表格渲染为 3×3；工具条“粘贴图片 / 插入表格 / 表格…”呈现；插表、下插行、删行、右插列、删列未在 GUI 触发，`tableops_test.go` 覆盖 |
| 19 | 查找替换 | `26-find-bar.png`、`26b-find-replace-active.png` | 通过（替换执行部分） | `Ctrl+F` 打开查找栏：查找、正则开关、上一个/下一个、替换为、替换、关闭；输入即查找；替换写入未单独触发，`internal` 行为由单测覆盖 |
| 20 | 专注模式 | `22-focus-mode.png` | 通过 | 隐藏侧栏、大纲、标签栏，仅留正文与“退出专注”；`Esc` 退出未单独触发 |
| 21 | 导入文件夹 | — | 阻断（环境） | 走 mygo 原生文件夹选择对话框；无头无桌面会话，对话框后端不可用；QA 钩子在窗口就绪前等待对话框回调而挂起（未截图）。目录结构保留/跳过隐藏/重名改名由 `internal/export` 与单测覆盖 |
| 22 | 导出 HTML | — | 阻断（环境） | 同上，原生保存对话框不可用；`internal/export` 单测通过；独立 HTML 产物未在本次 GUI 落盘 |
| 23 | 新建文档 / 文件夹 | `27-new-doc-dialog.png`、`28-new-folder-dialog.png` | 部分（对话框通过） | 新建后进入重命名模态（文档/文件夹分别标题），侧栏出现未命名条目；命名落盘与重名保护未在 GUI 确认，`files.go` 单测覆盖 |
| 24 | 重命名 | `27-new-doc-dialog.png`（复用重命名模态） | 部分 | 重命名输入框、取消/重命名呈现；应用重命名、扩展名保留、重名不覆盖未在 GUI 触发，单测覆盖 |
| 25 | Front matter 展开 | `33-frontmatter-collapsed.png`、`33b-frontmatter-expanded.png` | 部分 | 折叠行“Front matter”呈现；展开动作由 Markdown 视图内部处理，XTEST 点击未翻转；front matter 原样保留由源码视图（#3）与单测佐证 |

**汇总**：25 个条目里，通过 11、部分 9、异常 3（#4、#6、#14）、阻断 2（#21、#22）。可在 GUI 直接核验的主路径未发现数据丢失或崩溃；阻断与部分项不代表功能缺陷，需在有桌面会话的环境补按钮级验收。

## 4. 缺陷清单

级别：**P0** 数据丢失 / 崩溃 / 损坏；**P1** 正常使用路径不可用；**P2** 边界、一致性、体验、可维护性或环境限制。

### P0
本次未确认 P0。未观察到数据丢失、库损坏或可稳定复现的崩溃；富文本编辑器交互后曾出现一次进程退出（无 panic 日志），复测未复现，未计入 P0（见 D-6 备注）。

### P1
本次未确认 P1。下列 D-5 介于 P1/P2 之间：若规格认为待办 / hr 属可结构化块，则样例主路径“DocxXML 结构化编辑”不可达，应升 P1；需产品/规格确认。

### P2

#### D-1　反向链接不按 H1 标题 / front matter aliases 命中，仅文件名与相对路径命中
- 位置：`outline.go:205-223`（`linkMatches`）、`internal/library/library.go:115`（`File.Title` 取文件名去扩展名）。
- 复现：库内 `反向链接验收.md` 写 `[[写作功能样例]]`（目标文档 H1 标题，文件名 `写作功能.md`）；打开 `写作功能.md`，右侧“反向链接”为空；改写为 `[[写作功能]]`（文件名/路径）后命中（截图 `10-backlink-recheck.png`）。
- 期望：`[[标题]]` 匹配文档标题（H1 或 front matter `title`）与 `aliases`；`[[标题|别名]]` 的别名也参与匹配。
- 实际：比较项只有 `title=文件名去扩展名`、`rel`、`name`；H1 文本与 front matter `aliases` 不参与。
- 影响：README/规格 I2-13 描述的“按标题反链”在常见写法下失效；路径链接仍可用。
- 截图：`10-backlink-recheck.png`。

#### D-2　富文本编辑器内 `Ctrl+Z` 未撤销刚输入的文本
- 位置：`app.go:1968-2035`（`markdownEditor` / richtext 编辑器），撤销栈 `a.undo` 仅服务新建 / 重命名 / 删除 / 恢复。
- 复现：进入 `北京笔记.md` 富文本编辑，正文输入 `xyz`（截图 `25b-editor-after-input.png`），按 `Ctrl+Z`（截图 `25c-after-undo.png`），文本仍在。
- 期望：编辑器内文本插入可逐级撤销；与 README “撤销”承诺一致。
- 实际：`Ctrl+Z` 未回退编辑器缓冲区改动；当前看不到编辑器内撤销历史状态。
- 截图：`25b-editor-after-input.png`、`25c-after-undo.png`。

#### D-3　前进 / 后退在本次无头会话中行为异常（待桌面复核）
- 位置：`app.go:290-316`（`navigateBack / navigateForward / navigate`）、`session.History`。
- 复现：依次打开 写作功能 → 反向链接验收 → 写作功能（标签切换）→ 北京笔记；点头部 `←`，当前文档未变（`13-navigate-back.png` 仍为北京笔记）；点 `→`，出现本次未访问过的 README 标签页（`14-navigate-forward.png`）。
- 期望：后退回到历史上一篇，前进回到被后退覆盖的下一篇，不新增标签页。
- 实际：与期望不符；但侧栏行、标签等 Row 点击可正常命中，头部按钮在 XTEST 下命中稳定性存疑（见 D-6），**需在真实桌面会话复现后定级**。
- 截图：`13-navigate-back.png`、`14-navigate-forward.png`。

#### D-5　DocxXML 样例未进入结构化编辑，富文本模型为空
- 位置：`app.go:598-615`（`buildRichXML` 设置 `xmlStructured`）、`app.go:1573-1604`（`docxRichEditor` 在 `xmlRich==nil` 时直接返回）。
- 复现：打开 `文档.xml`（含 title、h2、p、ul、checkbox、blockquote、pre、hr），进入编辑态；界面落到源码编辑器（`20-docxxml-structured-edit.png`），强制 `xmlStructured=true` 后仍因 `xmlRich==nil` 回退源码视图（`20b-docxxml-structured-edit.png`），状态 pill 与实际视图不一致。
- 期望：README 列出的常见块（标题、段落、列表、待办、引用、代码）走结构化富文本编辑；复杂块才回退源码。
- 实际：待办 `checkbox` 与 `hr` 是否触发回退、以及回退后状态文案应标注“源码编辑”，需规格核对。
- 截图：`20-docxxml-structured-edit.png`、`20b-docxxml-structured-edit.png`。

#### D-6　无头 XTEST 下头部 / 工具条 Button 点击未稳定触发；模态与面板状态多由 QA 钩子进入
- 现象：侧栏行、标签、抽屉等 Row/Box 点击可命中；头部“大纲 / 历史 / 导出 / 专注 / 图片 / 编辑 / 源码”、侧栏 `.*`、`拼`、`＋`、工具条按钮在本次 XTEST 会话中未能稳定确认触发（状态翻转无截图证据）。为到达模态/面板状态，使用了 §1 的临时 `GEDIT_QA` 钩子调用既有方法。
- 期望：真实桌面下所有按钮可点；本项主要是验收环境限制，但建议确认 mygo `Button.Clicked()` 在软件渲染 + 无 hover 事件合成时的命中路径。
- 备注：富文本编辑会话中曾观测一次进程退出，日志无 panic；复测（点击 → 粘贴 → 键入 → 撤销 → Ctrl+F）全程存活，未能复现。

#### D-Q1　`gofmt -l .` 列出 10 个源文件
- 位置：`app.go files.go main.go main_test.go media.go outline.go search.go tabs.go trash.go uix_test.go`（`logs/gofmt-after.txt`）。
- 期望：质量门 `gofmt -l .` 无输出；本次主要为 import 分组与格式细节，不影响构建/测试。
- 建议：CI 增加 `gofmt -l . | grep -q . && exit 1` 门禁。

## 5. VERIFY-A14 已知问题当前状态对照

| VERIFY-A14 编号 | 问题 | 当前状态（本次实测 / 代码核对） |
|---|---|---|
| P1-1 | 拼音匹配最坏 O(n²)，且拼音结果逐次重复计算 | **已缓解，残留轻度超标**：`internal/search` 已有共享 `Index` 与字符→拼音缓存；HanRun 250→2000 字 37→288 µs，近线性，O(n²) 消失。10 万字拼音 9.31 / 9.57 ms/op（阈值 5 ms），仍超标，但来源是每篇首次建索引而非每次按键重复计算 |
| P2-1 | 撤销失败后 delete / create / restore 条目未压回撤销栈 | **已修复**：`undo.go` 6 个分支失败均 `a.undo.Push(e)` |
| P2-2 | 恢复历史版本未保存内存脏内容，文案与实际不符 | **已修复**：`app.go:927-934` `restoreVersion` 先 `saveNow()`，失败则不恢复；文案与实际一致 |
| P2-3 | 快照文件名仅 unixnano，同纳秒碰撞覆盖 | **已修复**：`internal/safety/versions.go` 临时文件 `O_EXCL`，碰撞加 `-N` 后缀（最多 100 次） |
| P2-4 | `.gedit/versions` 下 `.snap.writing` 残留不参与启动清理 | **仍存在**：`internal/safety/temps.go:15` `recoverSkipDirs` 跳过 `.gedit`，快照写盘中途崩溃留下的 `.writing` 永不清理 |
| P2-5 | 锁仅按 pid 判活，pid 复用可能误判死锁为存活 | **仍存在**：`internal/safety/pid_unix.go` 仅 `kill(pid, 0)`；未记录启动时间 / boot id；非 Unix 恒为存活 |
| P2-6 | CLI 搜索摘要未剥离 front matter，首行 `---` | **已修复**：CLI 走 `internal/search`，Markdown 先剥 front matter；实测 `search 北京` 摘要为正文片段 |
| P2-7 | CLI 未接入 `internal/search`，`--pinyin` 被拒绝，正则绕过搜索语义 | **已修复**：`--pinyin` / `--regex` 接入 `search.Compile / Matcher`；非法正则退出 1 并给出解释，拼音退出码 0 |
| P2-8 | 图片缓存、搜索文本缓存、版本列表等共享状态无显式锁，依赖 UI 单线程 | **仍存在**：除 `saveMu` 外，`imageCache`、`searchDocs`、`versionItems` 等无 mutex；当前单线程风险低，后台化前需补锁或注释约束 |
| P2-9 | 子串模式 10 万字 7.71 ms / 7.96 MB / 10.1 万次分配 | **仍存在（实测 7.78 ms / 7.96 MB / 101,381 allocs）**：逐字符 `seg` 与 `ToLower` 分配未消除 |
| P2-10 | Snippet 每次对全文做空白折叠，每个命中重复一次 | **仍存在**：3.93 ms / 1.38 MB / 20 allocs；未在搜索文本缓存中保存已折叠文本 |
| P2-11 | 撤销删除遇同名冲突自动改名，但状态仍显示“已撤销：删除”，未提示实际落点 | **本次未复核**：冲突分支 `trash.go:152-176` `uniqueFile` 仍在；GUI 未构造同名冲突场景 |
| §9 复测残留 | `.writing` 清理、锁 pid 判活、缓存无锁、子串逐 rune 比较 | 与上表 P2-4 / P2-5 / P2-8 / P2-9 一致，均仍存在 |

## 6. 验收限制与未覆盖项

- 无头环境无 IME：中文输入只验证了剪贴板粘贴到搜索框；富文本编辑器内中文输入、中文 IME 组合未验证。
- 原生文件对话框（导入文件夹、导出 HTML）在无桌面会话不可用，对应 GUI 落盘链路未验收；相关内部逻辑由单测与 CLI 佐证。
- 模态按钮（恢复历史版本、恢复 / 彻底删除、替换、表格行列、重命名确认、新建模板）未通过指针触发；行为以 `verify_a14_behavior_test.go`、`tableops_test.go`、`internal/safety` 与 `internal/docxml` 单测为准。
- 真实 mygo GUI 多线程并发未在竞态检测器下运行（沿用 VERIFY-A14 §8 限制）。
- 未触碰 `/home/user/quiet-src-67c844c1`；本次构建、运行、截图均在 `/home/user/work/qa` 内。

## 7. 产物清单

| 路径 | 说明 |
|---|---|
| `/home/user/work/qa/QA-BASELINE.md` | 本报告 |
| `/home/user/work/qa/shots/` | 25 组场景截图（1600×1000 单窗口） |
| `/home/user/work/qa/logs/gofmt.txt`、`vet.txt`、`build.txt`、`test.txt`、`smoke.txt`、`bench.txt`、`gofmt-after.txt`、`vet-after.txt` | 质量门与性能原始日志 |
| `/home/user/work/qa/gedit` | 工作克隆（含未提交的 `main.go` QA 钩子，业务代码未改） |
| `/home/user/work/qa/sample-library` | 可丢弃运行库（验收过程产生的未命名文档 / 文件夹、快照、回收站状态均在此副本内） |
