# Quiet v0.2.12 功能清单 vs Gedit 现状：逐项缺口矩阵

- 基线：Quiet 仓库 `67c844c`，`quiet_md` v0.2.12（`Cargo.toml:5`）；Gedit 仓库 `module github.com/gexiaosen/gedit`（0.1.0, a14）。
- 口径：只读分析，未修改两个仓库任何文件。证据均为真实存在的 `文件:行`；无法在源码中确认的标「未确认」并在备注说明。
- 路径约定：Quiet 证据相对 `quiet-src-67c844c1/`；Gedit 证据相对 `gedit-eason/`。
- 现状：**已有** = 两侧功能对齐；**部分** = 有骨架但缺明确子项（表内写清缺什么）；**进行中** = 代码正在做、尚未完成，不计入已有；**缺失** = Gedit 无对应实现；**未确认** = Quiet 侧行为或 Gedit 侧实现未在源码中找到证据；**不做 / 暂缓** = 路线图已决定，不计入缺口。
- 优先级：P0 日常使用主路径；P1 近期闭环；P2 中下一批；P3 后置/外观/工程。工作量：S ≤ 0.5 人日，M 1–2 人日，L 3+ 人日，XL 独立批次。
- 统计（a14 时点，不含不做/暂缓 16 项）：已有 22、部分 18、缺失 68、未确认 6；P0 8、P1 19、P2 46、P3 41。
- 统计（a17，master `32545a6`；不含不做/暂缓 16 项）：已有 49（含 Gedit 反向额外 2）、部分 44、进行中 2、缺失 16、未确认 3；另有不做 10、暂缓 6，合计 130，与 `quiet-gap.tsv` 行数一致。机器可读版本见 `quiet-gap.tsv`。
- 统计（0.2.2，master `4166b21` 批次，历史快照；不含不做/暂缓 16 项）：已有 58（含 Gedit 反向额外 2）、部分 47、进行中 2、缺失 4、未确认 3；另有不做 10、暂缓 6，合计 130，与 `quiet-gap.tsv` 行数一致。机器可读版本见 `quiet-gap.tsv`。
- 统计（0.3.0，master `1cd0600` 重核，当前口径；不含不做/暂缓 16 项）：已有 86（含 Gedit 反向额外 2）、部分 28、进行中 0、缺失 0、未确认 0；另有不做 10、暂缓 6，合计 130，与 `quiet-gap.tsv` 行数一致。明细与迁移表见 §17。
- §2–§12 对照表中的状态列、§13–§16 的统计数字与可补清单均为 0.2.2 历史口径，已被 §17 的 0.3.0 结论取代；如与 §17 或 `quiet-gap.tsv` 冲突，以 §17 与 tsv 为准。

## 0. 明确不做 / 暂缓（只标注，不计缺口）

| 项 | Quiet 出处 | 路线图依据 | Gedit 现状 |
|---|---|---|---|
| 画板视图/形状/箭头/便签/图层/导出 SVG·PNG/万形状性能 | `crates/core/src/board/`、`src/board/` | D01–D09 | 无 |
| 文档内嵌画板 block | `crates/core/src/model.rs:838`、`crates/core/src/docxml.rs:409` | B13 | 回退源码 |
| 独立 `.excalidraw` 文件查看/编辑 | `crates/core/src/whiteboard.rs:1` | F18 | `internal/library/library.go:140` 显示「不支持」 |
| CLI 画板命令 | `crates/cli/src/boards.rs:1`、`crates/cli/src/lib.rs:425` | H06 | 无 |
| 分栏 Grid/Column | `crates/core/src/model.rs:829`、`crates/core/src/docxml.rs:535` | B10 不做 | 无 |
| LaTeX 公式 | `crates/core/src/model.rs:69`、`src/editor/math.rs:1` | B11 不做 | 无 |
| Mermaid 图表 | `crates/core/src/board/mermaid.rs:1`、`src/mermaid.rs:1` | B12 不做 | 无 |
| 无障碍专项（屏幕阅读器/ARIA/键盘全覆盖） | — | J09 不做 | 基础键盘操作保留 |
| 多人实时协作 / CRDT | Quiet 现有无此功能 | R06 不做 | 无 |
| 同步 v1 账号/配对/文件图片同步/状态页 | `crates/core/src/remote/`、`src/cloud/` | I7 暂缓 | 无 |
| 同步 v2 E2EE/恢复码/冲突三方合并/占位文件 | `crates/core/src/remote/engine.rs`、`src/cloud/ui/conflict.rs` | I7 暂缓 | 无 |
| 同步 v3 自托管/大库迁移/文件夹加密/同步 CLI | `crates/core/src/remote/cloud/`、`crates/cli/src/sync.rs:1` | I7 暂缓 | 无 |
| iPad / iPadOS | `packaging/ios/`、`docs/mobile/` | I8 暂缓 | 无 |
| iPhone / Android | `packaging/android/`、`src/phone.rs:1`、`src/android.rs:1` | I8 暂缓 | 无 |
| Web / wasm / Web clipper | `crates/web-parts/`、`src/web.rs:1`、`src/web_panel.rs:1` | I8 暂缓 | 无 |

## 1. 库与侧栏

| 功能 | Quiet 行为摘要 | Gedit 现状 | 证据（Q / G） | 优先级 | 补齐建议（包/文件，工作量） |
|---|---|---|---|---|---|
| 真实文件夹扫描与磁盘目录树 | 扫描库根，按磁盘层级列文件夹与文档 | 已有 | Q `crates/core/src/store.rs:1478`；G `internal/library/library.go:55,136,149` | P0 | 保持 |
| 多顶层文件夹并排（原地添加外部文件夹） | 多个顶层文件夹并列，外部文件夹原地加入 | 缺失 | Q `crates/core/src/top_folders.rs:45`、`src/local_folders.rs:17`；G `app.go:1247`（单根打开对话框）、`library.go:55` | P2 | `internal/library` 支持多根登记 + 侧栏分组；M |
| 文件夹页卡片叠/列表视图、按列排序 | 文件夹页把子文件夹显示成卡片叠，列表可按列排序 | 缺失 | Q `src/folder_page.rs:1`、`src/folder_card.rs:1`、`src/folder_table.rs:27`；G `tree.go:52`（纯树侧栏） | P3 | 后置；L |
| 文档置顶（侧栏顶部、跨顶层文件夹保持顺序） | 置顶文档固定在侧栏顶部， fractional-index 保序 | 缺失 | Q `crates/core/src/pins.rs:25`、`src/sidebar.rs:323`；G `app.go:135,247`（pinned 是标签固定，非文档置顶） | P2 | 置顶元数据 + 侧栏置顶分组；M |
| 拖拽笔记到文件夹（悬停展开）、文件夹/页面移动与撤销 | 拖笔记到文件夹悬停展开；页面/文件夹可移动，可撤销 | 部分 | Q `src/sidebar_drag.rs:1`、`src/sidebar_drop.rs:1`；G `files.go:216,276`（有重命名/路径移动，无拖放与「移动到文件夹」菜单） | P2 | 侧栏拖放 + 移动菜单；L |
| 最近浏览文档（最近 20 条） | 搜索 dialog 列最近浏览 20 篇 | 缺失 | Q `src/search.rs:20`；G `internal/session/session.go:81`（仅会话标签） | P2 | 最近记录持久化 + 侧栏/搜索行；M |
| 未使用图片/附件扫描与确认清理 | 统计文档引用，找出无引用图片/文件，确认后移出 | 缺失 | Q `crates/core/src/asset_users.rs:13`、`crates/cli/src/lib.rs:370`；G 无引用扫描代码 | P2 | 引用计数 + 清理确认 UI；M |
| 库外本地 Markdown 文件原地打开编辑 | 单独打开的 MD 文件在自己窗口原地编辑 | 未确认 | Q `src/local_files.rs:1`、README.zh-CN.md「单独打开的 Markdown 文件在自己的窗口里原地编辑」；G `files.go:160`（仅库内路径） | P3 | Quiet 窗口行为未确认；Gedit 库外打开后置；S |
| `.html` 页面只读打开 | `.html` 作为只读页面打开，不写回 | 缺失 | Q `crates/core/src/html_page.rs:1`、`store.rs:147`；G `library.go:136`（仅 md/markdown/xml/excalidraw） | P3 | 只读渲染；S |
| 隐藏目录与依赖目录忽略 | 跳过 `.git`/`node_modules`/依赖目录与 `.assets` | 已有 | Q `store.rs:1478`；G `library.go:149` | P0 | 保持 |

## 2. 块与行内

| 功能 | Quiet 行为摘要 | Gedit 现状 | 证据（Q / G） | 优先级 | 补齐建议（包/文件，工作量） |
|---|---|---|---|---|---|
| 标题/段落/列表/待办/引用结构化富文本编辑 | 常见块在富文本模型内编辑并写回 | 已有 | Q `model.rs:787,789,790`；G `internal/docxml/rich.go:305,312` | P0 | 保持 |
| Callout 结构化编辑（类型/标题/折叠/颜色） | Callout 带 md 类型、折叠符号、标题、配色，结构化编辑 | 部分 | Q `model.rs:799,809`、`docxml.rs:519`；G `rich.go:312`（默认 false 回退源码）、`rich.go:305`（白名单无 callout） | P1 | Callout 纳入结构化编辑与属性写回；M |
| 代码块：标题 caption/换行/行号开关/命名代码块 | Code 带 lang/caption/wrap/show_code/raw/lines；命名与换行属性落盘 | 部分 | Q `model.rs:797`、`settings.rs:315,317`、`store.rs:107`；G `rich.go:322`（pre 仅允许 lang 属性） | P2 | 代码块属性读写与 UI；M |
| 表格合并单元格/列宽/单元格底色/垂直对齐/表头行/表标题 | Table 有 col_widths/header_rows/header_col/caption；TableCell 有 colspan/rowspan/bg/valign | 部分 | Q `model.rs:424,435,1377`；G `tableops.go:181`、`app.go:1978,1989`（合并/列宽/底色仅源码保留，`rich.go:312` 表格回退源码） | P1 | 结构化表格编辑（合并/列宽/样式）；L |
| 图片裁剪/宽度比例/对齐/图注/远程图片开关 | Image 有 crop/share/width/height/caption；设置图片宽度、对齐、远程图开关 | 部分 | Q `model.rs:817,825`、`settings.rs:306,308,135`、`src/editor/image.rs:1`；G `media.go:80,120,128`、`app.go:2234`（裁剪/比例/对齐/图注/远程图缺） | P1 | 图片属性面板；M |
| 附件/文件块（非图片文件嵌入） | File 块嵌入视频或任意文件（`<source>`/`<figure>`） | 缺失 | Q `model.rs:71,835`、`src/editor/file.rs:1`、`docxml.rs:311`；G `media.go` 仅图片正则（`app.go:2320`） | P1 | 附件块模型 + 插入/拖拽/列表；M |
| 文档封面 cover（属性与封面块渲染） | front matter / 文档封面渲染为页面封面 | 部分 | Q `docxml.rs:100`、`src/editor/cover.rs:1`；G `props.go:20,45`（解析未渲染）、`app.go:2193`（仅标签行） | P1 | 封面渲染 + 选择入口；S/M |
| 子页面列表块 sub-page-list | 块自动列出本文档的子页面 | 缺失 | Q `docxml.rs:464`、`model.rs:831`、`src/editor/subpages.rs:1`；G `rich.go:312`（未知块回退源码，无渲染） | P2 | 块渲染 + 子文档数据源；M |
| 倒计时块 Countdown | 倒计时附加块，带目标时间与展示样式 | 缺失 | Q `model.rs:833`、`docxml.rs:465`、`src/editor/countdown.rs:1`；G `rich.go:312`（回退源码） | P2 | 后置；M |
| 提醒 Reminder（行内日期/全天/通知） | 行内提醒对象，带日期、全天、是否通知 | 缺失 | Q `model.rs:73`、`meta.rs:194`、`src/editor/reminder.rs:1`；G 无 | P2 | 后置；M |
| 按钮 Button（行内动作/颜色/链接） | 行内按钮对象，带标签、动作、颜色、src | 缺失 | Q `model.rs:72`、`src/editor/button.rs:1`、`docxml.rs:318`；G 无 | P2 | 后置；S/M |
| 内嵌数据表块 DataTable | 文档内嵌 `<datatable src=…/>` 视图 | 缺失 | Q `docxml.rs:420`、`model.rs:841`；G `go.mod` 无 sqlite、internal 无 table 包 | P3 | 随数据表 I5 批次；XL |
| 行内文本颜色/背景高亮色 | Marks 带 text_color/bg_color，预设与自定义色 | 部分 | Q `model.rs:45,48`、`settings.rs:332`；G `rich.go:397`（仅 b/em/i/u/del/s/code/a/br，颜色不支持） | P2 | 行内颜色 run 读写；M |
| 脚注 Footnote | 行内脚注对象 | 未确认 | Q `model.rs:77`；G `rich.go:397`（白名单无 footnote） | P3 | 未确认 Quiet 编辑路径；按需补；S |
| 文档提及链接 DocLink/@ 引用与别名解析 | 提及另一篇笔记即链接；别名参与解析 | 部分 | Q `model.rs:74`、`src/editor/link.rs:1`、`core/props.rs:231`；G `outline.go:205`（仅标题/相对路径/文件名，别名不参与）、`outline.go:226` | P1 | 别名匹配 + 提及选择器；S |
| Markdown 输入自动排版（#/-/[]/> 触发）与 `/` 插入菜单 | 敲 `#`/`-`/`[]`/`>` 自动排版；`/` 打开插入目录 | 未确认 | Q `settings.rs:320,274`、`src/editor/catalogue.rs:1`、`src/editor/menus.rs:1`；G 自动触发与 slash 菜单未见证据（富文本输入存在，README I1-04） | P2 | 先核实 MyGo 编辑器行为再补；M |
| 有序列表自动编号（seq/seq_auto） | 有序项带序号与自动编号开关 | 部分 | Q `model.rs:789`、`src/editor/numbering.rs:1`；G `rich.go:312`（基础列表编辑，自动编号未见） | P3 | 后置；S |
| 未知 HTML/原始块无损保存与源码写回 | Raw 块保留原标签与 XML，逐字节往返 | 已有 | Q `model.rs:843`；G `rich.go:138`、`app.go:1528`、README I1-07 | P0 | 保持 |

## 3. 搜索与导航

| 功能 | Quiet 行为摘要 | Gedit 现状 | 证据（Q / G） | 优先级 | 补齐建议（包/文件，工作量） |
|---|---|---|---|---|---|
| 文内查找/替换/正则/上一个下一个/替换保留格式 | 编辑器内查找栏，正则可切换，替换保留字符格式 | 已有 | Q `src/editor/find.rs:1`、`core/find.rs:15,93`；G `app.go:1877,1903`、`internal/search/search.go:86` | P0 | 保持 |
| 全库搜索：标题+路径+正文、多词、忽略大小写、摘要 | 搜索 dialog 匹配标题/路径/正文，两行摘要 | 已有 | Q `src/search.rs:1`、`core/across.rs:1`；G `search.go:133`、`library.go:160` | P0 | 保持 |
| 全库正则搜索 | 搜索可切正则，错误可解释 | 已有 | Q `settings.rs:233`、`core/find.rs:15`；G `app.go:1337`、`search.go:199`、`search.go:86` | P1 | 保持 |
| 全库拼音搜索 | Quiet 侧未确认有拼音搜索（`natural.rs` 仅排序用拼音） | 已有（反向，Gedit 额外） | Q `crates/core/src/natural.rs:1`；G `internal/search/search.go:171`、`app.go:1344`、`search.go:204` | P2 | Gedit 已有；不构成对 Quiet 缺口；保持 |
| 搜索结果标签/所属文件夹/改动时间展示与标签筛选 | 结果行显示标签、所在文件夹、改动时间；标签可筛选 | 缺失 | Q `src/search.rs:38`；G `search.go:250`（仅标题+摘要） | P2 | 结果元信息展示；S/M |
| 大纲 TOC（层级缩进、点击定位、滚动跟随） | 右侧大纲按层级缩进，点击定位、滚动跟随 | 已有 | Q `src/editor/toc.rs:19`、`settings.rs:182,185`；G `outline.go:35,76,124,160`、`app.go:80,1462` | P1 | 保持 |
| 反向链接列表 | 面板列引用本文档的来源文档 | 部分 | Q `src/editor/links.rs:93,73`；G `outline.go:226,297`（仅反向，无子文档/本文引用） | P1 | 配合下两项补齐三页签 |
| 子文档（children）面板与「新建子文档」 | 子文档页签列子页面；可在文档下新建子文档 | 缺失 | Q `core/subdocs.rs:1`、`links.rs:73`、`src/editor/subpages.rs:1`；G `tree.go:52`（纯磁盘树，无子文档概念） | P1 | 子文档模型 + 面板 + 新建入口；L |
| 本文引用（outgoing refs）列表 | 面板第三页签列本文档引用出去的链接 | 缺失 | Q `links.rs:75,182`；G 无 | P2 | 面板第三页签；S |
| 大纲面板左右位置/隐藏开关持久化 | 大纲可隐藏、可左右换边，偏好持久化 | 部分 | Q `settings.rs:182,185`；G `app.go:80`（outlineOpen 内存态，无持久化/左右位置） | P3 | 偏好持久化；S |

## 4. 属性、模板、标签

| 功能 | Quiet 行为摘要 | Gedit 现状 | 证据（Q / G） | 优先级 | 补齐建议（包/文件，工作量） |
|---|---|---|---|---|---|
| tags 解析与文档头展示 | front matter tags 解析并显示在文档头 | 已有 | Q `core/props.rs:228`；G `props.go:25`、`app.go:2193` | P1 | 保持 |
| aliases 解析 | 别名解析，用于链接匹配与展示 | 部分 | Q `core/props.rs:231`；G `props.go:18,40`（未展示/未参与链接） | P2 | 展示 + 链接匹配；S |
| icon 属性解析与渲染/选择 | 文档图标解析、渲染与选择 | 部分 | Q `docxml.rs:99`、`src/editor/cover.rs:1`；G `props.go:19`（解析未渲染） | P2 | 文档头图标渲染与选择；S |
| cover 属性渲染 | 封面属性渲染为页面封面 | 部分 | Q `docxml.rs:100`；G `props.go:20,45` | P2 | 见 §2 封面行；S/M |
| 标签编辑写回（SetTags）UI 入口 | 属性面板可编辑标签并写回 front matter | 部分 | Q `src/editor/props.rs:1`；G `props.go:54`（后端已有）、`app.go/files.go` 无调用入口 | P2 | 属性编辑 UI；M |
| 模板列表/模板新建 | `.gedit/templates` 列模板，新建时填充占位符 | 已有 | Q `core/template.rs:61`、`src/templates.rs:13`；G `props.go:95,121`、`files.go:451` | P1 | 保持 |
| 模板占位符 {{time}}/{{weekday}}/格式串/中文别名 | 支持 date/time/格式/weekday/title 及中文 `{{日期}}` 等 | 部分 | Q `core/template.rs:6`；G `props.go:134,135`（仅 {{title}}/{{date}}） | P2 | 扩充占位符；S |
| 保存当前文档为模板 | 把当前文档存为库模板 | 缺失 | Q `crates/cli/src/lib.rs:459`、`src/templates.rs:13`；G 无 | P2 | 菜单 + 写 `.gedit/templates`；S |
| 文档信息/字数统计/阅读时间 | 文档信息面板显示字数等统计 | 缺失 | Q `src/docinfo.rs:1`、`core/doc_stats.rs:1`、`settings.rs:299`、`lib.rs:336`；G 无统计展示 | P2 | 头部/侧栏统计；S |
| 文档属性面板（宽度/阅读/引用/大纲/信息行开关） | 文档级属性与显示开关集中面板 | 缺失 | Q `src/editor/props.rs:1`、`settings.rs:303`、`lib.rs:341`；G 无属性面板 | P3 | 后置；M |

## 5. 历史、回收站与数据安全

| 功能 | Quiet 行为摘要 | Gedit 现状 | 证据（Q / G） | 优先级 | 补齐建议（包/文件，工作量） |
|---|---|---|---|---|---|
| 版本快照（内容变化才写、保留份数、恢复前快照） | 保存留快照，内容不变不写；恢复前先快照当前 | 已有 | Q `core/versions.rs:11,16,288`；G `safety/versions.go:81,129,166`、`versions_test.go:51`、`app.go:931` | P0 | 保持 |
| 快照保留上限可配（默认 20/最多 30）、最小间隔、库预算 | 默认 20、上限 30、最小间隔 300s、库预算 200MB | 部分 | Q `versions.rs:11,12,14,16`；G `versions.go` retain 固定 20，无间隔/预算/上限配置 | P2 | 策略配置；S |
| 版本命名标签/单版本删除/从版本另存副本 | 快照可命名、可删除、可从快照另存新文档 | 缺失 | Q `versions.rs:30,42`、`lib.rs:311,313`、`session.rs:1296`；G `app.go:1014,1017`（仅查看/恢复） | P2 | 版本元数据 + UI；M |
| 回收站保留天数（1–30 可配，自动彻底删除） | 删除项在回收站保留 N 天后自动彻底删除 | 缺失 | Q `src/trash.rs:2,23,127`、`lib.rs:332`；G `trash.go:152,194,212`（手动清理，无 retention） | P2 | 保留天数 + 定时清理；M |
| 文件操作撤销（新建/重命名/删除/恢复/移动） | 文件级操作可撤销，跨步骤回退 | 已有 | Q `core/history_ops.rs:1`；G `safety/undo.go:34`、`undo.go(root):17`、`files.go:411` | P1 | 保持 |
| 单实例锁/陈旧锁接管 | 同一库单实例；陈旧锁自动接管 | 已有 | Q `src/single_instance.rs:1`；G `safety/lock.go:38,125` | P1 | 保持 |
| 崩溃残留临时文件清理/恢复 | 启动清理崩溃残留临时文件 | 已有 | Q `core/drop_later.rs:1`（对应实现未确认）；G `safety/temps.go:21` | P1 | Quiet 侧未确认；Gedit 已有；保持 |
| 原子写盘/写前 XML 校验/失败不覆盖原文件 | 临时文件 + 原子替换；XML 非法拒绝写盘 | 已有 | Q `store.rs:564`；G `app.go:1041,1055,759`、README I1-06 | P0 | 保持 |
| 导入含 LaTeX/Mermaid/分栏内容源码原样保留 | 不渲染的内容按普通文本/代码原样保留 | 已有 | Q `model.rs:843`（Raw 原样保留）；G `rich.go:138`、README 行30、ROADMAP §0 | P2 | 保持 |

## 6. 导入、导出、打印

| 功能 | Quiet 行为摘要 | Gedit 现状 | 证据（Q / G） | 优先级 | 补齐建议（包/文件，工作量） |
|---|---|---|---|---|---|
| 导入 Markdown 文件夹（保留结构/跳过隐藏/重名改名） | 选 MD 文件夹导入，保留目录结构，重名自动改名 | 已有 | Q `src/import_sources.rs:19`；G `export.go:116,144,150,171` | P1 | 保持 |
| 导入 Obsidian 库（[[双链]]保留） | 识别 Obsidian vault，保留双链与元数据 | 缺失 | Q `import_sources.rs:14,17`；G `export.go:116`（仅通用 MD 目录） | P2 | Obsidian 元数据/链接迁移；M |
| 导入思源笔记工作空间（数据库→数据表） | 思源工作空间/笔记本/.sy.zip 导入，数据库转数据表 | 缺失 | Q `import_sources.rs:17`、`core/siyuan/mod.rs:1`；G 无 | P3 | 随数据表批次；L |
| 导入 Typora 目录 | 识别 Typora 的 Markdown 目录 | 缺失 | Q `import_sources.rs:17`；G `export.go:116`（通用 MD 目录覆盖部分） | P2 | 后置；S |
| 导入 Logseq / iA Writer | README 列名；代码 enum 未单列，按 Markdown 文件夹处理 | 未确认 | Q README.zh-CN.md「带上旧笔记」、`import_sources.rs:14`；G `export.go:116` | P3 | 未确认；按 MD 目录导入即可覆盖；S |
| 导出 Markdown | 文档导出为 `.md`（CLI 可导出 FILE.md） | 缺失 | Q `lib.rs:362`、README 导出 Markdown；G `export.go:58,73`（仅 HTML） | P1 | 正文写回，`.xml` 走 `docxml.ToMarkdown`；S |
| 导出 PDF | 离线 WebView 排版后导出 PDF | 缺失 | Q `src/printing.rs:1,14`；G 无 | P2 | 打印/PDF 管线；L |
| 打印 | 系统打印面板打印当前文档 | 缺失 | Q `printing.rs:17`；G 无 | P2 | 随 PDF 管线；M |
| 导出独立 HTML | Quiet `.html` 只读；HTML 导出未确认 | 已有（反向，Gedit 额外） | Q `core/html_page.rs:1`；G `export.go:58,73`、`app.go:1306` | P2 | Gedit 已有；不构成对 Quiet 缺口；保持 |
| 从飞书/网页粘贴保留结构（DocxXML/HTML 富文本粘贴） | 粘贴保留 DocxXML/HTML 结构与格式 | 未确认 | Q `core/paste.rs:1`、`clip_html.rs:1`、`src/clipboard.rs:1`；G `media.go:102`（仅图片粘贴，结构粘贴未见证据） | P2 | 先核实 MyGo 剪贴板路径；M |

## 7. 评论

| 功能 | Quiet 行为摘要 | Gedit 现状 | 证据（Q / G） | 优先级 | 补齐建议（包/文件，工作量） |
|---|---|---|---|---|---|
| 块/范围/全文评论：添加/回复/编辑/表情回应/解决/重开/删除 | 评论锚定块或选区，支持回复、回应、解决状态 | 缺失 | Q `core/comments.rs:21`、`src/editor/comments.rs:39`；G 代码库无 comment 符号（grep 零命中） | P2 | 评论锚点模型 + 编辑器 UI；L |
| 评论面板与状态筛选（未解决/已解决/全部） | 评论页签按状态筛选列出 | 缺失 | Q `src/comments_page.rs:37`、`lib.rs:273`；G 无 | P2 | 随评论；M |
| 评论 CLI（comment/comments 增删改查/解决） | 命令行增删改查评论与解决状态 | 缺失 | Q `crates/cli/src/comments.rs:1`、`lib.rs:277`；G `cmd/gedit` 无 | P3 | 随评论批次；S |

## 8. 数据表（路线图 I5，P3，非排除项）

| 功能 | Quiet 行为摘要 | Gedit 现状 | 证据（Q / G） | 优先级 | 补齐建议（包/文件，工作量） |
|---|---|---|---|---|---|
| SQLite 数据表 + 字段类型（文本/单选/日期/数字/公式/查找引用/关联/笔记列） | SQLite 存储，多字段类型，笔记列每格是真实笔记 | 缺失 | Q `core/table/sqlite.rs:43`、`src/table/fields.rs:9`、`core/table/query.rs:1`；G `go.mod` 无 sqlite、internal 无 table 包 | P3 | I5 批次；XL |
| 表格视图/单元格编辑/文档内嵌数据表 | 网格视图与单元格编辑，文档内嵌数据表块 | 缺失 | Q `src/table/grid.rs:1`、`src/table/mod.rs:32`；G 无 | P3 | I5；L |
| 视图：筛选/排序/分组；看板/日历/甘特/表单 | 多视图与二次整理 | 缺失 | Q `core/table/query.rs:1`、`src/table/panels.rs:1`；G 无 | P3 | I5 v2；XL |
| 10 万行性能/CSV·xlsx 导入导出/Obsidian Base 文件夹数据源 | 大数据量性能、交换格式、文件夹数据源 | 缺失 | Q `store.rs:193`、`lib.rs:384,456`；G 无 | P3 | I5 v3；XL |
| 数据表 CLI（schema/记录 CRUD/字段/视图/导入） | 命令行管理数据表与记录 | 缺失 | Q `crates/cli/src/tables.rs:1`、`table_schema.rs:1`、`lib.rs:394`；G `cmd/gedit` 无 table | P3 | 随数据表；M |

## 9. 窗口、外设与 OS 集成

| 功能 | Quiet 行为摘要 | Gedit 现状 | 证据（Q / G） | 优先级 | 补齐建议（包/文件，工作量） |
|---|---|---|---|---|---|
| 标签页：打开/切换/关闭/固定/会话恢复/前进后退 | 标签固定在前，重启恢复，导航历史前后 | 已有 | Q `src/tabs.rs:1`；G `session.go:81,118,147,165,175`、`tabs.go:13,37,65,77` | P1 | 保持 |
| 分屏（右/下分屏，同窗口多面板） | 同窗口可向右/向下拆分面板 | 缺失 | Q `tabs.rs:691`、`app.rs:2913,2914`；G `app.go:1462`（Split 仅正文/大纲，无文档分屏） | P2 | 分屏模型；L |
| 多窗口/库外单文件独立窗口 | 可多窗口；库外 MD 文件独立窗口原地编辑 | 缺失 | Q `app.rs:1`、`local_files.rs:1`；G `lock.go:38`（单实例锁）、无新窗口命令 | P2 | 窗口管理；L |
| 快速笔记（全局快捷键小窗；指定文件夹/命名模板/拖入清空） | 全局快捷键弹出小笔记，可指定目录、命名模板、拖入清空 | 缺失 | Q `quick_note.rs:9`、`settings.rs:138,254,260,267`、`autostart.rs:1`；G 无 | P2 | 全局快捷键 + 小窗；M |
| 托盘/关闭到托盘 | 关闭可收托盘，托盘提示 | 缺失 | Q `src/tray.rs:35`、`settings.rs:156`；G 无 | P3 | 后置；S |
| 文件关联/URL scheme 打开 | 文档与 URL scheme 关联打开 | 缺失 | Q `core/app_url.rs:1`、`src/url_session.rs:1`；G 无 | P3 | 打包关联；S |
| 系统启动项 | 快速笔记/应用登录项 | 缺失 | Q `src/autostart.rs:1`；G 无 | P3 | 后置；S |

## 10. 外观、字体、Emoji、国际化

| 功能 | Quiet 行为摘要 | Gedit 现状 | 证据（Q / G） | 优先级 | 补齐建议（包/文件，工作量） |
|---|---|---|---|---|---|
| 多主题（Craft/飞书/Notion/Obsidian）+ 浅色推算深色 | 四套风格，各有由浅色推算的深色 | 缺失 | Q `themes.rs:72,1148`、`settings.rs:126,150`；G `app.go:185`（quietTheme 固定，无切换） | P3 | 主题包 + 设置；M |
| 自定义 CSS 主题 | 可写 CSS 自定义主题 | 缺失 | Q `themes.rs:752`、`docs/THEMES.md`；G 无 | P3 | 后置；S |
| 界面/文档/代码字体选择、收藏与近期字体 | 三类字体可选，收藏与近期记录 | 缺失 | Q `settings.rs:204,207,211,244`、`fonts.rs:15`、`font_classes.rs:1`；G 无字体设置 | P3 | 字体菜单；M |
| 按需下载文档 CJK 字体 | 首次需要时下载 CJK 文档字体 | 缺失 | Q `font_downloads.rs:1`、`Cargo.toml` embed-xiaolai；G 无 | P3 | 后置；S |
| Emoji 风格/Emoji 选择器 | Emoji 风格可选，插入有选择器 | 缺失 | Q `settings.rs:179`、`core/emoji.rs:1`、`src/editor/emoji.rs:1`、`emoji_picker.rs:60`；G 无 | P3 | 后置；M |
| 界面多语言（9 语言） | 英/简中/繁中/日/韩/西/法/阿/土 | 缺失 | Q `settings.rs:133`、`src/l10n.rs:1`、`src/l10n/ar.rs:1`；G 中文硬编码、无 l10n 包 | P3 | 词条抽取 + 切换；L |
| 阿拉伯语 RTL/Bidi 排版 | 阿文正确连写、从右往左排 | 缺失 | Q `src/editor/bidi.rs:1`、`l10n/ar.rs:1`；G 无 | P3 | 随 i18n；M |
| 基础组件库/画廊 | 按钮/输入/弹层等基础组件与画廊 | 缺失 | Q `src/gallery/`、`gallery/pages.rs:13`；G 无 | P3 | 后置；L |

## 11. CLI、Agent 与脚本

| 功能 | Quiet 行为摘要 | Gedit 现状 | 证据（Q / G） | 优先级 | 补齐建议（包/文件，工作量） |
|---|---|---|---|---|---|
| CLI ls / cat / new / search | 四个基础读写命令 | 已有 | Q `lib.rs:266,294,461,267`；G `cmd/gedit/main.go:44`、`commands.go:169,214,272,333` | P2 | 保持 |
| CLI 只读扩展：blocks/links/outline/path/info/check | 块列表、链接、大纲、路径、文档信息、完整性检查 | 缺失 | Q `lib.rs:296,298,269,299,336,300`；G `commands.go` 仅四命令 | P2 | 只读子命令；M |
| CLI 写入扩展：insert/replace/delete/move/set/rename/mv/duplicate/pin/unpin/mkdir | 块级与文档级写入命令，一次提交 | 缺失 | Q `lib.rs:467,468,469,470,471,472,473,511,502,466`；G 无写命令 | P2 | 写命令 + 校验与原子提交；M |
| CLI 评论/历史版本/回收站/属性/格式转换/替换文本/间距整理 | 对应桌面功能的命令行通道 | 缺失 | Q `lib.rs:277,305,318,319,339,346,354,352`；G 无 | P2 | 随对应功能落地；M |
| CLI 导出/资产清理/模板保存/指南导入 | 导出、清理无引用资产、存模板、导指南 | 缺失 | Q `lib.rs:362,368,459,379`；G 无 | P3 | 后置；S |
| MCP server | `quiet mcp` 起 MCP 服务供 Agent 接入 | 缺失 | Q `cli/mcp.rs:16`、`lib.rs:545`；G 无 | P3 | Agent 批次；M |
| Agent 脚本 `quiet run`（QuickJS + prelude，会话提交） | QuickJS 脚本走同一会话 API，失败不提交 | 缺失 | Q `cli/js.rs:1`、`prelude.js`、`cli/panel/`；G 无 | P3 | 后置；M |
| 应用内 Agent 面板（侧栏连 Codex/Claude，带位置引用） | 应用内侧栏 Agent，选中内容带位置引用 | 缺失 | Q `agent_panel.rs:18`、`agent_connect.rs:20`；G 无 | P3 | 后置；L |
| Claude Code / Codex 插件集成 | 插件把 Quiet 挂进 Agent 对话侧栏 | 缺失 | Q `integrations/claude/`、`integrations/codex/`、`skills/quiet-md/`；G 无 | P3 | 发布态；S |
| CLI/应用匿名统计开关 | 匿名计数与开关；Gedit 不采集 | 缺失（隐私默认，不构成数据缺口） | Q `usage.rs:26`、`cli/usage.rs:159`、`settings.rs:145`；G 无采集 | P3 | 保持（隐私默认） |

## 12. 应用周边与工程项

| 功能 | Quiet 行为摘要 | Gedit 现状 | 证据（Q / G） | 优先级 | 补齐建议（包/文件，工作量） |
|---|---|---|---|---|---|
| 应用内更新检查/下载安装/签名校验/更新日志 | 检查更新、应用内安装、签名校验、更新日志 | 缺失 | Q `update.rs:91`、`settings.rs:140,152`、`changelog.rs:1`、`releases.rs:1`；G 无更新管线 | P3 | 发布批次；L |
| 崩溃报告开关 | 崩溃报告采集与开关；Gedit 不采集 | 缺失（隐私默认，不构成数据缺口） | Q `crash.rs:27`、`settings.rs:148`；G 无采集 | P3 | 保持 |
| 开始指南导入 | 首次导入开始指南文档 | 缺失 | Q `guides.rs:1`、`core/guides.rs:1`、`guide_import.rs:1`、`shared-mock/`；G 无 | P3 | 后置；S |
| 本地镜像/Git 远程备份（git push） | 本地镜像与 Git 远程推送备份 | 未确认 | Q `core/mirror.rs:1`、`src/mirror_settings.rs:1`、`core/git_export.rs:1`、`core/git_push.rs:1`；G 无 | P3 | 未确认用户路径；后置；L |
| 性能/测试/fuzz/基准/三平台 CI/迁移/许可收尾 | fuzz、基准、CI、迁移、图标名称许可 | 部分 | Q `format_fuzz_tests.rs:1`、`editor/fuzz_tests.rs:1`；G `history_test.go`、`internal/docxml/roundtrip_test.go`、`internal/search/verify_a14_bench_test.go`；CI/打包/迁移/许可未做 | P3 | I9 批次；M |
| 拼写/语法检查（编辑器内波浪线、语言选择） | 拼写/语法检查与语言选择 | 缺失 | Q `settings.rs:289,291,294`、`core/spell.rs:1`、`src/spelling/`、`editor/proof.rs:1`；G 无 | P2 | 拼写引擎 + 词典；L |
| Vim 模式/Vim IME | Vim 编辑模式与 Vim IME 兼容 | 缺失 | Q `settings.rs:280,283`、`core/editor/vim.rs:10`；G 无 | P3 | 后置；M |
| 快捷键查看（⌘/）与自定义/清除 | 快捷键表查看，可改、可清除 | 缺失 | Q `shortcuts.rs:1`、`editor/keymap.rs:1`、`home_shortcuts.rs:1`；G 按键硬编码（`app.go:2019` 等），无查看/自定义 | P2 | 快捷键表 + 可改映射；M |
| 编辑器行为开关：自动配对/智能标点/CJK 间距/粘贴纯文本/退格回标题/代码换行缩进/自动计算 | 编辑器细节行为成组开关 | 缺失 | Q `settings.rs:322,324,240,329,236,315,317,326`；G 无对应开关 | P3 | 后置；M |
| 页宽/正文字号/行高/段距/标题字号设置 | 排版参数可调 | 缺失 | Q `settings.rs:229,215,219,222,226`；G `app.go:1509`（MaxWidth 800 固定），无字号/行高设置 | P2 | 排版设置；M |
| 打字机模式 | 输入行始终保持在视口居中 | 缺失 | Q `typewriter.rs:21`、`settings.rs:269`；G 无 | P2 | 滚动跟随；S |
| 段落聚焦 | 聚焦当前段落，其余淡出 | 缺失 | Q `settings.rs:271`、`focus.rs:20`；G 无 | P2 | 段落高亮；S |
| 正文放大缩放（只放大正文） | 显示菜单只放大正文字号 | 缺失 | Q `zoom.rs:12`；G 无 | P3 | 后置；S |
| 专注模式 | 隐藏侧栏、大纲与多余控件，Esc 退出 | 已有 | Q `focus.rs:20`；G `app.go:1159,1165,2230` | P1 | 保持 |

## 13. Top 15 缺口排序（指导本轮并行排期）

排序依据：主路径阻塞度 × 现有骨架 × 工作量；P0/P1 优先，同档按今夜可交付度排。

| # | 缺口 | 现状 | 优先级/工作量 | 一句话理由 |
|---:|---|---|---|---|
| 1 | B06 附件/文件块嵌入与渲染 | 缺失 | P1 / M | 非图片文件无法嵌入，日常资料归档主路径被挡。 |
| 2 | B05 图片裁剪/宽度比例/对齐/图注 | 部分 | P1 / M | 图片只能原图缩放，展示与排版不完整。 |
| 3 | B04 表格合并/列宽/底色结构化编辑 | 部分 | P1 / L | XML 复杂表只能源码改，不可日常维护。 |
| 4 | E08 子文档模型 + 子页面列表 + 新建子文档 | 缺失 | P1 / L | 文档层级组织与导航缺一半。 |
| 5 | B02 Callout 结构化编辑 | 部分 | P1 / M | 高频块回退源码，编辑链路断裂。 |
| 6 | I06 导出 Markdown | 缺失 | P1 / S | `.xml` 无法回流纯 Markdown，跨工具交换缺一环。 |
| 7 | P02+P03+P04 别名参与链接 + icon/cover 渲染 | 部分 | P1 / S-M | 属性只解析不呈现，双链与封面链路断。 |
| 8 | I02 导入 Obsidian/Typora 等旧库 | 缺失 | P2 / M | 迁移入口只有通用 MD 目录，双链与元数据丢失。 |
| 9 | I07+I08 导出 PDF / 打印 | 缺失 | P2 / L-M | 桌面闭环缺纸质与归档输出。 |
| 10 | Z10+Z11+Z12 排版设置 + 打字机 + 段落聚焦 | 缺失 | P2 / M-S | 写作模式缺核心三件。 |
| 11 | H03 版本标签/另存/删除 + H04 回收站保留天数 | 缺失 | P2 / M | 数据安全收尾缺可运维策略。 |
| 12 | X02+X03 CLI 只读/写入基础命令 | 缺失 | P2 / M | Agent 与脚本路径只有四命令，自动化不可用。 |
| 13 | R01+R02 评论模型与面板 | 缺失 | P2 / L | 文档标注协作能力完全缺失。 |
| 14 | W02 分屏 + W04 快速笔记 | 缺失 | P2 / L-M | 双文档对照与速记效率缺。 |
| 15 | Z06 拼写/语法检查 | 缺失 | P2 / L | 中英文校对缺基础能力。 |

## 14. 今夜可补（S / M，不含 L/XL 与暂缓项）

**S（≤0.5 人日）**

1. P07 模板占位符扩充（`{{time}}`/{{weekday}}/格式串/中文别名）— `internal/props/props.go` `NewFromTemplate`。
2. P02 别名参与 `[[链接]]` 匹配 — `outline.go` `linkMatches`（Props 解析已在）。
3. P03 icon 前端渲染（front matter icon → 文档头图标）— `app.go` 标题行。
4. P04/B07 cover 只读渲染 — `app.go` 标题行 + 媒体加载。
5. I06 导出 Markdown — `internal/export/export.go`；`.xml` 走 `docxml.ToMarkdown`。
6. P09 字数/信息统计 — `app.go` 头部或侧栏。
7. E09 本文引用 outgoing refs 列表 — `outline.go` 链接面板页签。
8. P08 保存当前文档为模板 — `files.go` 菜单 + 写 `.gedit/templates`。
9. H02 快照保留上限/最小间隔配置 — `internal/safety/versions.go`。
10. X02 CLI 只读扩展 outline/blocks/links/info/path — `cmd/gedit/commands.go`。
11. I04 Typora 目录导入复用 MD 导入 — `internal/export/export.go` `ImportMarkdown` 路径约定。
12. Z11 打字机模式 — `app.go` 滚动跟随 caret。
13. Z12 段落聚焦 — `app.go` 当前段落高亮。
14. Z08a 快捷键静态查看面板（自定义映射后置）— `app.go` 菜单/弹层。

**M（1–2 人日）**

15. B06 附件块基础：识别非图片附件、拖拽/插入复制到 `.assets`、列表展示（结构化编辑后置源码）— `media.go` / `docxml`。
16. B05 图片宽度/对齐/图注展示（裁剪后置）— `media.go` + 编辑器图片属性。
17. B02 Callout 纳入结构化编辑白名单 — `internal/docxml/rich.go`。
18. P05 标签编辑写回 UI（`SetTags` 后端已有）— `app.go` 属性行菜单。
19. H03 版本命名标签 + 从版本另存（单版本删除后置）— `safety/versions.go` + `app.go` 历史面板。
20. H04 回收站保留天数 + 启动/定时自动清理 — `trash.go` + `safety`。
21. X03 CLI 写入基础 insert/replace/rename/move/duplicate/pin/props set — `cmd/gedit`。
22. E06+F06 最近浏览列表 + 搜索结果标签/文件夹/时间 — session 记录 + `search.go` 行渲染。
23. I02 Obsidian 库导入（双链/元数据映射；思源随数据表后置）— `internal/export` 或新 importer。
24. B13 行内文本色/背景色 run 读写 — `internal/docxml/rich.go`。

**不在今夜清单**：图片裁剪、表格合并/列宽、分屏、多窗口、PDF/打印、评论、数据表、主题/字体/i18n、MCP/Agent 面板、同步、移动/Web（L、XL 或暂缓/不做）。

## 15. 附注

- **Quiet 亦未提供，不计缺口**：每日笔记（Quiet 源码无 daily note 功能；`daily` 命中仅为统计计数与同步清理）；文档星标/收藏（Quiet 仅有文档置顶 `core/pins.rs:25`，无星标概念；`star` 仅数据表评分字段 `src/gallery/pages.rs:13`）。
- **Gedit 反向已有、Quiet 侧未确认**：全库拼音搜索（`internal/search/search.go:171`；Quiet `natural.rs` 未见拼音搜索证据）；独立 HTML 导出（`internal/export/export.go:58`；Quiet `.html` 为只读）。
- **未确认项**：F08 库外文件独立窗口、B14 脚注编辑路径、B16 Markdown 自动触发与 `/` 菜单、I05 Logseq/iA Writer 专门导入、I10 富文本结构粘贴、H07 Quiet 崩溃临时恢复对应实现、Z04 镜像/Git 备份用户路径。以上需在对应批次开工前先核源码或跑冒烟确认。
- **证据限制**：Gedit 侧 UI 行为以 `app.go`/`files.go`/`media.go`/`outline.go`/`trash.go`/`tabs.go`/`tableops.go`/`search.go` 与 `internal/**` 为准；Quiet 侧行为以 `src/**`、`crates/core/src/**`、`crates/cli/src/**` 为准。未在上述路径命中的功能，未计入「已有」。

## a16 更新（Gedit 0.2.0）

上面 130 项矩阵是 a14 时点的快照。0.2.0 这一轮把其中影响日常主路径的部分补齐，逐项状态变化如下（未列出的行维持原结论）。

| 项 | a14 | 0.2.0 | 实现位置 |
|---|---|---|---|
| 多顶层文件夹 | 缺失 | 已完成（库切换器 + 最近库列表，非"并排多个根"） | `internal/libraryroots`、`roots.go` |
| 文档置顶 | 缺失 | 已完成 | `internal/pins`、`pins.go` |
| 拖拽笔记到文件夹 | 部分 | 已完成（文档 → 文件夹/库根；文件夹拖放未做） | `internal/docmove`、`dragmove.go` |
| 未使用附件扫描清理 | 缺失 | 仍未做 | — |
| 文件夹页卡片叠/排序 | 缺失 | 仍未做 | — |
| 图片属性（宽/对齐/图注/比例） | 部分 | 已完成 | `internal/docxml/blocks.go`、`richblocks.go` |
| 附件块（插入/打开/chip） | 缺失 | 已完成 | `internal/docxml/rich.go`、`richblocks.go` |
| Callout 结构化编辑 | 部分 | 已完成（emoji/底色/边框/文字色属性往返） | `internal/docxml/blocks.go` |
| 表格合并单元格/列宽 | 缺失 | 仍未做（GFM 限制，改走数据表） | — |
| 子文档/页面链接 | 缺失 | 已完成（`<cite type="doc">`/`<doc-link>`，卡片 + 内部打开 + 反链） | `doclinks.go`、`docxml.DocLinks` |
| 特殊块（脚注/目录/公式/子页面列表） | 缺失 | 部分（源码保留 + 导出降级，不渲染） | `internal/docxml` passthrough |
| 评论（回复/解决/面板） | 缺失 | 已完成（全文与选区引文，Markdown sidecar） | `internal/comment`、`comments.go` |
| 数据表 v1 | 缺失 | 部分（CSV 真源的网格/类型/排序筛选/CLI，无 SQLite） | `internal/datatable`、`datatable_view.go` |
| 导出 Markdown | 缺失 | 已完成（front matter 不进正文） | `internal/export` |
| PDF 导出与打印 | 缺失 | 已完成（chromium/weasyprint/pandoc 探测） | `internal/pdfexport`、`pdfprint.go` |
| Obsidian/Logseq/Typora 导入 | 部分 | 已完成（SiYuan 未支持） | `internal/importer` |
| 文档属性 icon/cover/别名 | 部分 | 已完成（编辑面板 + 头部展示） | `internal/props`、`docprops.go` |
| 模板占位符全集 | 部分 | 已完成（含中文别名与 `{{date:layout}}`） | `internal/props` |
| 字数/阅读时长 | 缺失 | 已完成 | `internal/docinfo` |
| 深色主题 + 字号/行高/页宽/打字机/段落聚焦 | 缺失 | 已完成（浅/深/跟随系统，其余主题未做） | `internal/prefs`、`theme_dark.go`、`theme_semantic.go` |
| CLI v2 全套命令 | 部分 | 已完成（含 `--json`、退出码、`table`） | `cmd/gedit` |
| 版本保留份数/命名/另存 | 部分 | 已完成（5–30 份、命名、另存、回收站 7/30 天） | `internal/safety`、`internal/trash`、`housekeeping.go` |
| 反向链接按标题/相对路径命中 | 部分 | 已完成（H1 / front matter title / XML `<title>` / 相对 doc-link） | `internal/links`、`internal/library` |
| 快速打开 / 命令面板 | 缺失 | 已完成（`⌘P` / `⌘K` / `⌘/`） | `palette.go` |
| 分屏、多窗口、快速笔记浮窗、托盘 | 缺失 | 仍未做 | — |
| 拼写检查、Vim 键位 | 缺失 | 仍未做 | — |
| i18n/RTL、字体包、多套主题 | 缺失 | 仍未做 | — |
| 同步、移动端、Web | 暂缓 | 仍暂缓 | — |
| 画板、LaTeX/Mermaid、分栏、无障碍专项 | 不做 | 不做（LaTeX 源码保留不渲染） | — |

量化：130 项中本轮把约 24 项从"缺失/部分"推到"已完成/部分完成"；按 a14 的 22/18/68/6 口径，现在大致是"已完成约 44、部分约 16、缺失约 42、未确认 6"，剩余缺失集中在数据表 v2/v3、窗口形态、外观与多语言、同步与移动端。

## a17 更新表（master `32545a6`）

本轮对照 master `32545a6` 逐项复核代码证据。下表「更新前」为 tsv 上一快照（a14 时点）状态；a16 更新表中 0.2.0 的叙事结论已并入本轮逐项证据。未列出的行状态维持上一快照结论，但 `quiet-gap.tsv` 的 evidence 列已按 master 复核。

**a17 统计**：已有 49（含 Gedit 反向额外 2）、部分 44、进行中 2、缺失 16、未确认 3；不做 10、暂缓 6；合计 130（与 tsv 行数一致）。

| 编号 | 名称 | 更新前 | a17 状态 | 证据 | 备注 |
|---|---|---|---|---|---|
| A01 | 多主题（Craft/飞书/Notion/Obsidian）+ 浅色推算深色 | 缺失 | 已有 | `theme_extra.go:themeLight;theme_extra.go:themeDark;theme_extra.go:themePaper;theme_extra.go:themeMidnight;theme_tokens.go;internal/prefs/prefs.go:329` | 主题包 + 设置；M；浅/深/纸张/午夜四套主题+跟随系统+代码高亮 token 随主题 |
| A03 | 界面/文档/代码字体选择、收藏与近期字体 | 缺失 | 部分 | `internal/prefs/prefs.go:UIFont;internal/prefs/prefs.go:BodyFont;internal/prefs/prefs.go:MonoFont;fonts.go` | 字体菜单；M；界面/正文/代码三类字体选择已有；字体收藏与近期字体未做 |
| A05 | Emoji 风格/Emoji 选择器 | 缺失 | 部分 | `internal/comment/comment.go:ToggleReaction;docprops.go:84` | 后置；M；评论表情回应与属性 emoji 已有；文档 Emoji 选择器与 Emoji 风格切换未做 |
| A06 | 界面多语言（9 语言） | 缺失 | 进行中 | `—` | 词条抽取 + 切换；L；无 l10n 包；i18n 代理正在进行中，未完成，不计入已有 |
| A07 | 阿拉伯语 RTL/Bidi 排版 | 缺失 | 进行中 | `—` | 随 i18n；M；无 bidi/RTL 排版代码；随 i18n 进行中 |
| A08 | 基础组件库/画廊 | 缺失 | 已有 | `internal/ui/components;gallery.go` | 后置；L；基础组件库+应用内画廊 |
| B06 | 附件/文件块（非图片文件嵌入） | 缺失 | 已有 | `internal/docxml/blocks.go:blockAttachmentParagraph;internal/docxml/blocks.go:supportedSource;media.go` | 附件块模型 + 插入/拖拽/列表；M；非图片 source/figure 附件块嵌入与 chip；视频预览未见 |
| B07 | 文档封面 cover（属性与封面块渲染） | 部分 | 已有 | `docprops.go:renderCover;internal/props/props.go:Cover` | 封面渲染 + 选择入口；S/M；封面解析+头部渲染+属性入口 |
| B08 | 子页面列表块 sub-page-list | 缺失 | 部分 | `nav.go:childFiles;nav.go:childPages;internal/docxml/docxml.go:writeSubPageList` | 块渲染 + 子文档数据源；M；文末子页面列表+侧栏懒展开已有；结构化 sub-page-list 块导出降级为注释，未作为可编辑块 |
| B09 | 倒计时块 Countdown | 缺失 | 部分 | `internal/docxml/special.go:20;internal/docxml/special.go:53;richblocks.go:specialProps` | 后置；M；块模型/属性往返/编辑弹层已有；面板内实时倒计时渲染与到期通知未确认 |
| B10 | 提醒 Reminder（行内日期/全天/通知） | 缺失 | 部分 | `internal/docxml/special.go:22;internal/docxml/special.go:57;richblocks.go` | 后置；M；<time> 提醒属性（到期/全天/通知标记）往返已有；系统通知触发未确认 |
| B11 | 按钮 Button（行内动作/颜色/链接） | 缺失 | 部分 | `internal/docxml/special.go:21;internal/docxml/special.go:55;richblocks.go:187` | 后置；S/M；按钮块与 src/颜色属性已有；action 动作执行未确认 |
| B12 | 内嵌数据表块 DataTable | 缺失 | 部分 | `queryblock.go:queryCodeHook;internal/datatable/RunQuery;internal/docxml/docxml.go:319` | 随数据表 I5 批次；XL；文档内 ```query 只读查询块已有；<datatable src> 内嵌活视图块未做（源码占位） |
| B15 | 文档提及链接 DocLink/@ 引用与别名解析 | 部分 | 已有 | `internal/links/links.go:Match;doclinks.go:insertDocLink` | 别名匹配 + 提及选择器；S；别名参与链接匹配，提及选择菜单已有 |
| E05 | 搜索结果标签/所属文件夹/改动时间展示与标签筛选 | 缺失 | 部分 | `internal/search/linematch.go:LineHit;search.go:Lines;search.go:Total;search.go:More` | 结果元信息展示；S/M；逐行命中行号/偏移/摘要与命中计数已有；结果标签、所属文件夹、改动时间展示与标签筛选未做 |
| E07 | 反向链接列表 | 部分 | 已有 | `internal/links/links.go:Incoming;outline.go:259` | 配合 E08/E09 补齐三页签；反向链接含标题/相对路径/别名命中 |
| E08 | 子文档（children）面板与“新建子文档” | 缺失 | 部分 | `nav.go:childFiles;nav.go:childPages;internal/prefs/prefs.go:ChildPages` | 子文档模型 + 面板 + 新建入口；L；入链推导子页面+文末列表+侧栏懒展开已有；显式子文档模型与「新建子文档」入口未做 |
| E09 | 本文引用（outgoing refs）列表 | 缺失 | 已有 | `outline.go:outgoingLinks;outline.go:outgoingList` | 面板第三页签；S；本文引用第三页签已有 |
| F02 | 多顶层文件夹并排（原地添加外部文件夹） | 缺失 | 部分 | `internal/libraryroots/libraryroots.go:Root;roots.go` | internal/library 支持多根登记与侧栏分组；M；库切换器+最近库/置顶库列表已有；单库内多顶层文件夹并排、外部文件夹原地挂载未做 |
| F04 | 文档置顶（侧栏顶部、跨顶层文件夹保持顺序） | 缺失 | 已有 | `internal/pins/pins.go;pins.go` | 元数据 pins + 侧栏置顶分组；M |
| F06 | 最近浏览文档（最近 20 条） | 缺失 | 已有 | `internal/recent/recent.go:Cap(20)` | 最近记录持久化 + 侧栏/搜索行；M；跨库最近浏览 20 条持久化 |
| F07 | 未使用图片/附件扫描与确认清理 | 缺失 | 已有 | `internal/attachclean/attachclean.go;internal/attachclean/refs.go;cmd/gedit/attachments.go` | 引用计数 + 清理确认 UI；M；回收站+manifest+撤销 |
| F08 | 库外本地 Markdown 文件原地打开编辑 | 未确认 | 已有 | `external.go:newExtDoc;external.go:saveToLibrary;external_app.go:openExternalWindow` | Quiet 窗口行为未确认；Gedit 库外打开后置；S；库外 md/markdown/xml 单文件窗口原地编辑，可另存到库内 |
| H03 | 版本命名标签/单版本删除/从版本另存副本 | 缺失 | 部分 | `internal/safety/versions.go:SetName;app.go:1409;app.go:1414` | 版本元数据 + UI；M；快照命名+从版本另存已有；单版本删除未做 |
| H04 | 回收站保留天数（1-30 可配，自动彻底删除） | 缺失 | 部分 | `internal/prefs/prefs.go:TrashRetentionDays;internal/trash/trash.go:PurgeExpired;housekeeping.go:30` | 保留天数 + 定时清理；M；保留天数(0/7/30)+到期自动清理已有；1–30 任意天数配置未做 |
| I02 | 导入 Obsidian 库（[[双链]]保留） | 缺失 | 已有 | `internal/importer/importer.go:Detect;internal/importer/importer.go:SourceObsidian` | Obsidian 元数据/链接迁移；M；Obsidian 库识别与双链/元数据迁移 |
| I04 | 导入 Typora 目录 | 缺失 | 已有 | `internal/importer/importer.go:SourceTypora` | 后置；S |
| I05 | 导入 Logseq/iA Writer | 未确认 | 部分 | `internal/importer/importer.go:SourceLogseq;internal/importer/importer.go:SourceGeneric` | 未确认；按 MD 目录导入即可覆盖；S；Logseq 识别已有；iA Writer 专门约定未单列，由通用 Markdown 目录导入覆盖 |
| I06 | 导出 Markdown | 缺失 | 已有 | `internal/export/export.go;cmd/gedit/cli_v2.go:cmdExport` | 正文写回，.xml 经 docxml.ToMarkdown；S；导出 Markdown（front matter 不进正文） |
| I07 | 导出 PDF | 缺失 | 已有 | `internal/pdfexport/pdfexport.go;pdfprint.go` | 打印/PDF 管线；L |
| I08 | 打印 | 缺失 | 已有 | `pdfprint.go:printDocument` | 随 PDF 管线；M；HTML 转交系统应用打印；非原生打印面板 |
| P02 | aliases 解析 | 部分 | 已有 | `internal/links/links.go:41;docprops.go:46;docprops.go:84` | 展示 + 链接匹配；S；别名解析、头部展示并参与链接匹配 |
| P03 | icon 属性解析与渲染/选择 | 部分 | 已有 | `docprops.go:129;internal/props/props.go:Icon` | 文档头图标渲染与选择；S；图标解析、头部渲染与属性入口 |
| P04 | cover 属性渲染 | 部分 | 已有 | `docprops.go:renderCover` | 见 B07；S/M |
| P05 | 标签编辑写回（SetTags）UI 入口 | 部分 | 已有 | `docprops.go:45;internal/props/props.go:SetTags` | 属性编辑 UI；M；属性面板写回 tags |
| P07 | 模板占位符 {{time}}/{{weekday}}/格式串/中文别名 | 部分 | 已有 | `internal/props/props.go:RenderTemplate` | 扩充占位符；S；{{title}}/{{date}}/{{time}}/{{datetime}}/{{weekday}}/{{date:layout}} 及中文别名 |
| P09 | 文档信息/字数统计/阅读时间 | 缺失 | 已有 | `internal/docinfo/docinfo.go` | 头部/侧栏统计；S；字数/阅读时长 |
| P10 | 文档属性面板（宽度/阅读/引用/大纲/信息行开关） | 缺失 | 部分 | `docprops.go:propsModal` | 后置；M；标签/别名/图标/封面编辑已有；宽度/阅读/引用/大纲/信息行等文档级显示开关集中面板未做 |
| R01 | 块/范围/全文评论：添加/回复/编辑/表情回应/解决/重开/删除 | 缺失 | 部分 | `internal/comment/comment.go:Thread;internal/comment/comment.go:Reply;internal/comment/comment.go:ToggleReaction;internal/comment/comment.go:Resolve;comments.go:617;comments.go:671;comments.go:691` | 评论锚点模型 + 编辑器 UI；L；添加/回复/表情回应/解决/重开/删除已有；原评论编辑未见 |
| R02 | 评论面板与状态筛选（未解决/已解决/全部） | 缺失 | 已有 | `comments.go:590` | 随评论；M；未解决/已解决/全部筛选 |
| T01 | SQLite 数据表 + 字段类型（文本/单选/日期/数字/公式/查找引用/关联/笔记列） | 缺失 | 部分 | `internal/datatable/store_sqlite.go;internal/datatable/migrate.go;internal/datatable/datatable.go:FieldType` | I5 批次；XL；SQLite 后端+迁移/回退+筛选排序下推已有；字段覆盖文本/数字/日期/勾选/单选/公式/关联；笔记列、查找引用字段未做 |
| T02 | 表格视图/单元格编辑/文档内嵌数据表 | 缺失 | 部分 | `datatable_view.go;queryblock.go` | I5；L；网格视图与单元格编辑已有；文档内嵌数据表活视图块未做，仅有只读 query 查询块 |
| T03 | 视图：筛选/排序/分组；看板/日历/甘特/表单 | 缺失 | 部分 | `internal/datatable/view.go:ViewTable;internal/datatable/view.go:ViewBoard;internal/datatable/view.go:ViewCalendar;internal/datatable/view.go:ViewForm;datatable_view.go:dtBoard;datatable_view.go:dtCalendar;datatable_view.go:dtForm` | I5 v2；XL；表格/看板/日历/表单+分组+逐列筛选+多列排序已有；甘特视图未做 |
| T04 | 10 万行性能/CSV/xlsx 导入导出/Obsidian Base 文件夹数据源 | 缺失 | 已有 | `internal/datatable/xlsx.go;internal/datatable/folder.go;internal/datatable/base.go;internal/datatable/prepare.go;internal/datatable/perf_test.go` | I5 v3；XL；10 万行虚拟化、XLSX 导入导出、Obsidian .base 只读视图、文件夹数据源 |
| T05 | 数据表 CLI（schema/记录 CRUD/字段/视图/导入） | 缺失 | 部分 | `cmd/gedit/table.go` | 随数据表；M；记录增/视图/页面/导入导出/迁移/sql/query 已有；schema 字段 CRUD 与记录删除未做 |
| W02 | 分屏（右/下分屏，同窗口多面板） | 缺失 | 部分 | `windows.go:paneState;windows.go:splitOn;windows.go:splitVertical;windows.go:splitRatio` | 分屏模型；L；右/下分屏与比例已有；第二面板为只读查看，不可编辑 |
| W03 | 多窗口/库外单文件独立窗口 | 缺失 | 部分 | `windows.go:openNewWindow;external.go:extDoc;external.go:saveToLibrary` | 窗口管理；L；多窗口+库外单文件窗口已有；辅助窗口/第二栏为只读查看 |
| W04 | 快速笔记（全局快捷键小窗；指定文件夹/命名模板/拖入清空） | 缺失 | 部分 | `windows.go:toggleQuickNote;windows.go:openQuickNote;windows.go:submitQuickNote;windows.go:setupTrayAndShortcuts` | 全局快捷键 + 小窗；M；浮窗+全局快捷键（后端缺失时应用内降级）已有；固定写入收件箱，指定文件夹/命名模板未做 |
| W05 | 托盘/关闭到托盘 | 缺失 | 已有 | `windows.go:setupTrayAndShortcuts:602` | 后置；S；托盘菜单+快捷键；托盘/全局快捷键后端缺失时应用内降级 |
| W06 | 文件关联/URL scheme 打开 | 缺失 | 部分 | `internal/docxml/docxml.go:374;cmd/gedit/main.go:open` | 打包关联；S；内部 gedit-doc:// 链接与 CLI open 已有；系统文件类型关联/外部 URL scheme 注册未做 |
| X02 | CLI 只读扩展：blocks/links/outline/path/info/check | 缺失 | 部分 | `cmd/gedit/main.go:outline;cmd/gedit/main.go:backlinks;cmd/gedit/main.go:tags;cmd/gedit/main.go:props;cmd/gedit/main.go:recent` | 只读子命令；M；只读子命令已有；blocks 列表、文档 info、完整性 check 未做 |
| X03 | CLI 写入扩展：insert/replace/delete/move/set/rename/mv/duplicate/pin/unpin/mkdir | 缺失 | 部分 | `cmd/gedit/main.go:mv;cmd/gedit/main.go:rm;cmd/gedit/main.go:new;cmd/gedit/main.go:props;cmd/gedit/agent.go:run` | 写命令 + 校验与原子提交；M；写入命令+agent insert-block/replace-text 已有；duplicate/pin/unpin/mkdir 未做 |
| X04 | CLI 评论/历史版本/回收站/属性/格式转换/替换文本/间距整理 | 缺失 | 部分 | `cmd/gedit/main.go:trash;cmd/gedit/main.go:version;cmd/gedit/main.go:props;cmd/gedit/main.go:export;cmd/gedit/agent.go:run` | 随对应功能落地；M；历史/回收站/属性/格式转换/替换文本已有；评论 CLI、间距整理未做 |
| X05 | CLI 导出/资产清理/模板保存/指南导入 | 缺失 | 部分 | `cmd/gedit/main.go:export;cmd/gedit/attachments.go` | 后置；S；导出+无引用资产清理/撤销已有；保存模板、指南导入未做 |
| X06 | MCP server | 缺失 | 部分 | `internal/mcp/client.go;cmd/gedit/mcp.go` | Agent 批次；M；MCP stdio 客户端（list/call）已有；对外暴露的 MCP server 未做 |
| X07 | Agent 脚本 quiet run（QuickJS + prelude，会话提交） | 缺失 | 部分 | `internal/agent/agent.go;cmd/gedit/agent.go:run` | 后置；M；内置动作 dry-run/apply+原子写+版本快照+历史记账已有；无 QuickJS/prelude 自定义脚本 |
| X08 | 应用内 Agent 面板（侧栏连 Codex/Claude，带位置引用） | 缺失 | 部分 | `agentpanel.go;internal/agent/agent.go` | 后置；L；应用内 Agent 面板+内置动作+MCP 工具调用已有；未接 Codex/Claude 外部模型，选中内容位置引用未确认 |
| Z04 | 本地镜像/Git 远程备份（git push） | 未确认 | 缺失 | `—` | 未确认用户路径；后置；L；本轮核实：无本地镜像/Git 远程推送代码（原未确认项改为缺失） |
| Z06 | 拼写/语法检查（编辑器内波浪线、语言选择） | 缺失 | 部分 | `internal/spell/spell.go:AddUser;spell_vim.go;internal/prefs/prefs.go:SpellLang` | 拼写引擎 + 词典；L；英文拼写+建议+用户词典+语言开关(en/zh)已有；中文分词与语法检查未做 |
| Z07 | Vim 模式/Vim IME | 缺失 | 部分 | `internal/vim/vim.go:Normal;internal/vim/vim.go:Insert;internal/vim/vim.go:Visual;internal/vim/vim.go:cmdLine;internal/vim/vim.go:runCommand` | 后置；M；常用移动/插入/修改/撤销/搜索/:w :q 已有；Vim IME 兼容未做 |
| Z08 | 快捷键查看（⌘/）与自定义/清除 | 缺失 | 部分 | `palette.go:cmd:shortcuts` | 快捷键表 + 可改映射；M；快捷键一览(⌘/)已有；自定义映射与清除未做 |
| Z10 | 页宽/正文字号/行高/段距/标题字号设置 | 缺失 | 部分 | `appearance.go:pageWidth;appearance.go:FontSize;appearance.go:LineHeight` | 排版设置；M；页宽/正文字号/行高已有；段距、标题字号设置未做 |
| Z11 | 打字机模式 | 缺失 | 已有 | `appearance.go:applyTypewriter;internal/prefs/prefs.go:Typewriter` | 滚动跟随；S |
| Z12 | 段落聚焦 | 缺失 | 已有 | `appearance.go:ParagraphFocus;internal/prefs/prefs.go:ParagraphFocus` | 段落高亮；S |

状态未变但本轮细化口径的部分项：B02 Callout（颜色/emoji 往返，类型/标题/折叠未结构化）、B03 代码块属性、B04 表格合并/拆分/列宽与表头已有，底色/垂直对齐/表标题未做、B05 图片宽/对齐/图注/比例已有，裁剪/远程图未做、B13 预设命名色往返，自定义色未做、E10 大纲偏好未持久化、H02 保留份数与最小间隔可配，库预算未做。详见 tsv 建议列与 evidence 列。

## 16. 0.2.2 重核说明（master `4166b21` 批次，第三次重核）

本轮只改文档与缺口口径，未改 Go 代码；每条状态变更前均在仓库内 `grep`/`ls` 核实实现存在，找不到实现的条目不改状态。下表「更新前」为 tsv 的 a17 快照状态；未列出的行维持 a17 结论。

| 编号 | 名称 | 更新前 | 0.2.2 状态 | 证据 | 备注 |
|---|---|---|---|---|---|
| F03 | 文件夹页卡片叠/列表视图、按列排序 | 缺失 | 已有 | `folderview.go:folderModel`、`folderview.go:sortFolderFiles`、`docs/VIEWS-AUTOSTART-CSS.md` §1 | 卡片/列表两种布局，按名称/修改时间/大小/标签排序（升降序）；2000 文件模型构建 911 µs，虚拟化只渲染可视区 |
| F09 | `.html` 页面只读打开 | 缺失 | 已有 | `htmlview.go:htmlView`、`internal/htmltext/htmltext.go:Extract`、`internal/library/library.go:171`、`search.go:70`、`cmd/gedit/output.go:111` | HTML Kind 只读：去标签提取正文、`<title>` 取标题、查看源码与禁编辑提示条；库搜索与 CLI `cat`/`export` 纳入 HTML 正文 |
| P08 | 保存当前文档为模板 | 缺失 | 已有 | `internal/props/props.go:SaveTemplate`、`docprops.go:saveAsTemplate`、`cmd/gedit/template.go`、`docs/TEMPLATES.md` | GUI 存模板弹窗（冲突覆盖/另存副本）、命令面板 `cmd:template`、CLI `template save`；模板不保留 front matter |
| I03 | 导入思源笔记工作空间（数据库→数据表） | 缺失 | 部分 | `internal/importer/siyuan_real.go:convertSiyuanReal`、`cmd/gedit/import.go:siyuan`、`docs/SIYUAN-MCP-BACKUP.md` §1 | 真实 `.sy` 块数组 + `NodeDocument` 根 + PascalCase 字段导入已有；专用块降级文本、数据库块（NodeAttributeView）不导入只记报告；数据库→数据表未做 |
| R03 | 评论 CLI（增删改查/解决） | 缺失 | 已有 | `cmd/gedit/comment.go`、`internal/comment/comment.go`、`docs/COMMENTS-CLI.md` | `comment list\|add\|reply\|resolve\|reopen\|delete\|react`，`--state`、`--json`；与 GUI 共用 sidecar/`<comments>` 存储与三级块锚点 |
| X06 | MCP server | 部分 | 已有 | `internal/mcp/server.go:NewServer`、`internal/mcp/server.go:tools`、`cmd/gedit/mcp.go:serve`、`docs/SIYUAN-MCP-BACKUP.md` §2 | `gedit mcp serve`，6 个工具；写操作默认 dry-run、`apply:true` 才落盘；stdio 同时支持换行分隔 JSON 与 Content-Length 帧 |
| X09 | Claude Code / Codex 插件集成 | 缺失 | 已有 | `cmd/gedit/plugin.go`、`internal/mcp/plugin.go`、`docs/SIYUAN-MCP-BACKUP.md` §2 | `plugin install claude\|codex [--print\|--write]` 生成 `.mcp.json` / TOML 片段与 AGENTS.md 建议块 |
| Z04 | 本地镜像/Git 远程备份（git push） | 缺失 | 部分 | `internal/backup/backup.go:Mirror`、`internal/backup/backup.go:Git`、`cmd/gedit/backup.go`、`docs/SIYUAN-MCP-BACKUP.md` §3 | `backup mirror` 增量清单备份与 `backup git --init\|--commit\|--status` 本地快照已有；远程 git push 未做 |
| Z09 | 编辑器行为开关：自动配对/智能标点/粘贴纯文本/代码换行缩进等 | 缺失 | 部分 | `internal/prefs/prefs.go:AutoSaveMs` 等 7 个键、`cmd/gedit/prefs.go`、`docs/EDITING-OPTIONS.md` | autoSaveMs/smartPunctuation/tabWidth/softWrap/pastePlainText/autoPair/codeWrapIndent 已有；受 MyGo 无逐键钩子限制，部分开关仅源码编辑器生效；CJK 间距、退格回标题、自动计算未做 |
| Z13 | 正文放大缩放（只放大正文） | 缺失 | 已有 | `app.go:zoomBy`、`app.go:resetZoom`、`internal/prefs/prefs.go:BodyZoom`、`docs/EDITING-OPTIONS.md` | ⌘=/⌘-/⌘0（Linux Ctrl 同位），0.8–1.6 步进 0.1，持久化 bodyZoom，与字号/页宽正交 |
| A02 | 自定义 CSS 主题 | 缺失 | 部分 | `internal/ctheme/ctheme.go:Parse`、`theme_app.go`、`cmd/gedit/theme.go`、`docs/VIEWS-AUTOSTART-CSS.md` §4 | 仅 `:root` 自定义属性映射现有 token（含 `--code-bg`/`--mono-font`/`--body-scale` 有限映射）；不引入 Web 渲染，选择器与完整 CSS 渲染不做 |
| A04 | 按需下载文档 CJK 字体 | 缺失 | 已有 | `internal/fontstore/fontstore.go:IsCJK`、`internal/fontstore/fontstore.go:Download`、`cmd/gedit/font.go`、`docs/SIYUAN-MCP-BACKUP.md` §4 | 列表 CJK 标注 + `font download noto-sans-sc\|noto-serif-sc`（魔数校验、装用户字体目录、字节不随包分发）；仅两款 Noto CJK |
| W07 | 系统启动项 | 缺失 | 部分 | `internal/autostart/autostart.go:Enable`、`internal/autostart/autostart.go:Reconcile`、`main.go:57`、`docs/VIEWS-AUTOSTART-CSS.md` §3 | darwin/linux 登录项已有、幂等、启动对账；windows 等其它平台开关置灰；快速笔记专属自启配置未做 |
| Z05 | 性能/测试/fuzz/基准/三平台 CI/迁移/许可收尾 | 部分 | 已有 | `.github/workflows/ci.yml` windows + fuzz 矩阵、`.github/workflows/release.yml` windows、`scripts/build-all.sh`、`cmd/gedit/migrate.go:79`、`docs/LICENSE-NOTES.md`、`docs/bench-20261215-135114.txt` | 三平台构建与发布、5 目标 fuzz 矩阵、bench 报告、migrate 文案、GPL-3.0 许可口径与图标/名称说明已有 |
| B04 | 表格合并单元格/列宽/底色/对齐/表头/表标题 | 部分 | 部分 | `internal/datatable/autosize.go:SuggestColumnWidths`、`tablecsv.go:convertTableToDataTable`、`docs/TABLES-GFM.md` | GFM 表格可转数据表（导出 `.csv` + 注释、可撤销）、数据表列宽自适应已有；单元格底色、垂直对齐、表标题仍未做 |
| X04 | CLI 评论/历史版本/回收站/属性/格式转换/替换文本/间距整理 | 部分 | 部分 | `cmd/gedit/comment.go`（新增） | 评论 CLI 本轮补齐；间距整理仍未做，其余维持 a17 口径 |
| X05 | CLI 导出/资产清理/模板保存/指南导入 | 部分 | 部分 | `cmd/gedit/template.go:save`（新增） | 模板保存 CLI 本轮补齐；指南导入仍未做 |
| Z06 | 拼写/语法检查 | 部分 | 部分 | `internal/spell/spell.go`、`internal/spell/assets/words.txt.gz` | 大小写变体/重复字母折叠/编辑距离 1/专名抑制/建议排序补齐，假阳性回归通过；中文分词与语法检查未做 |
| Z07 | Vim 模式/Vim IME | 部分 | 部分 | `internal/vim/vim.go`、`docs/EDITING.md` | 文本对象、`dw/de/db/d}/d{`、`yw/ye/yb`、`cw/ce/cb`、`>> << ~ J`、Ctrl-d/u 补齐；数字重复、`.` 重复、y 文本对象、寄存器未做 |

### 本轮消掉的缺口

- 缺失转已有 7 项：F03 文件夹视图、F09 HTML 只读、P08 保存模板、R03 评论 CLI、X09 插件骨架、Z13 正文缩放、A04 CJK 字体下载。
- 缺失转部分 5 项：I03 思源导入、Z04 备份、Z09 编辑行为开关、A02 自定义 CSS、W07 自启动。
- 部分转已有 2 项：X06 对外 MCP server、Z05 工程与发布收尾。

### 剩余 4 项缺失及理由

| 编号 | 缺口 | 处置 | 理由 |
|---|---|---|---|
| X10 | CLI/应用匿名统计开关 | 保持缺失（隐私默认，不构成数据缺口） | Gedit 不采集任何匿名统计，与 Quiet 的 usage 计数口径不同；无计划加回采集 |
| Z01 | 应用内更新检查/下载安装/签名校验/更新日志 | 保持缺失（后置） | 暂无自动更新管线；当前由打包发布流程交付，更新检查与签名校验留到正式发布批次 |
| Z02 | 崩溃报告开关 | 保持缺失（隐私默认，不构成数据缺口） | 与 X10 同口径：不采集崩溃上报，崩溃现场留在本地日志 |
| Z03 | 开始指南导入 | 保持缺失（后置，S） | 首启引导文档非主路径；导入机制通用目录已覆盖，需要时可按 S 工作量补 |

### 未变更的边界

- 不做：画板（D01–D09/B13/F18/H06）、分栏 B10、LaTeX B11、Mermaid B12、无障碍专项 J09、多人协作 R06；导入含上述内容时源码原样保留、不渲染。
- 暂缓：I7 同步 v1/v2/v3（G01–G10、R04、R05）、I8 iPad/iPhone/Android/Web（I13–I17、C12），按路线图排在桌面本地闭环与发布质量稳定之后。
- 进行中 2 项：A06 界面多语言、A07 阿拉伯语 RTL/Bidi；本轮只清理已接入四语言内的字面量残留（评论徽章、分屏/编辑/属性按钮、CLI 帮助），其余语言与专项未做，状态仍记进行中。
- 未确认 3 项：B14 脚注编辑路径、B16 Markdown 自动触发与 `/` 菜单、I10 DocxXML/HTML 结构粘贴；需在对应批次开工前先核 Quiet 源码或跑冒烟确认。

## §17 0.3.0 重核（2026-12-15）

### 17.1 重核方法

- 基线：Gedit master `1cd0600`（0.3.0，`internal/appver/appver.go` 与 `mygo.json`）；Quiet 只读快照 `/home/user/quiet-src-67c844c1`（v0.2.12）。本轮只改 `docs/QUIET-GAP.md` 与 `docs/quiet-gap.tsv`，未执行 git 操作。
- 流程：tsv 中所有非「已有」行逐条在仓库内 `grep -n` 实地核对 `文件:行号`；`status` 取值仅限 `已有` / `部分` / `进行中` / `缺失` / `未确认` / `不做` / `暂缓` 及既有复合写法 `已有(反向,Gedit额外)`；`evidence_gedit` 与 `evidence` 列替换为 0.3.0 真实证据，`suggestion` 列记录保留缺口与取舍。
- 结构约束：tsv 保持 9 列、131 行（含表头，数据行 130），`id` / `domain` / `feature` 文案与列数不变；未增删行。
- 判定以仓库代码为准：0.3.0 交付清单仅作线索；清单与代码不一致处见 17.5。

### 17.2 状态迁移表（0.2.2 → 0.3.0）

| 编号 | 名称 | 0.2.2 | 0.3.0 | 0.3.0 依据（摘） |
|---|---|---|---|---|
| F02 | 多顶层文件夹并排 | 部分 | 已有 | `internal/libraryroots/roots_multi.go:13,40,54,71`；`tree.go:206` |
| B02 | Callout 结构化编辑 | 部分 | 已有 | `internal/docxml/blocks.go:271`；`richblocks.go:33,615` |
| B05 | 图片裁剪/宽度/对齐/图注/远程图 | 部分 | 已有 | `internal/richmeta/meta.go:87`；`richblocks.go:153,220`；`internal/prefs/prefs.go:237` |
| B08 | 子页面列表块 | 部分 | 已有 | `blocks_aux.go:59`；`nav.go:148` |
| B14 | 脚注 | 未确认 | 部分 | `internal/docxml/docxml.go:890`；无上标/跳转（见 17.5） |
| B16 | Markdown 自动排版与 `/` 插入菜单 | 未确认 | 部分 | `markdown_input.go:18,50,79`；`app.go:1185` |
| E05 | 搜索结果元信息与筛选 | 部分 | 已有 | `internal/library/filter.go:45,58,86`；CLI `--tag/--folder/--since` |
| E08 | 子文档面板与新建子文档 | 部分 | 已有 | `childpages_new.go:61`；`nav.go:130,148` |
| E10 | 大纲位置/隐藏持久化 | 部分 | 已有 | `pansync.go:11,16,24`；`internal/prefs/prefs.go:241,242` |
| P10 | 文档属性面板区块开关 | 部分 | 已有 | `internal/prefs/prefs.go:249-253`；`docprops.go:propsModal` |
| H03 | 版本命名/单删/另存副本 | 部分 | 已有 | `internal/safety/versions.go:464,206,227` |
| H04 | 回收站保留天数/dry-run/审计日志 | 部分 | 已有 | `internal/trash/trash.go:304,317,308`；`cmd/gedit/trash_policy.go:13` |
| I05 | 导入 Logseq / iA Writer | 部分 | 已有 | `internal/importer/importer.go:29,49,53` |
| I10 | HTML/DocxXML 结构粘贴 | 未确认 | 部分 | `internal/htmlpaste/htmlpaste.go:34,39`；损失清单见 17.4 |
| W02 | 可编辑分屏 | 部分 | 已有 | `windows.go:515,280`；第二面板可编辑、独立缓冲区、原子写回 |
| W03 | 多窗口与几何恢复 | 部分 | 已有 | `windows.go:328,335,346`；`internal/session` WindowRecord |
| W04 | 快速笔记目标文件夹/模板/清附件 | 部分 | 已有 | `internal/prefs/prefs.go:171-173`；`internal/inbox/note.go` |
| W07 | 系统启动项开关与对账 | 部分 | 已有 | `internal/autostart/autostart.go:202,266,114` |
| A02 | 自定义 CSS 主题配对加载 | 部分 | 已有 | `internal/ctheme/file.go:49,121,150`；仍仅 CSS 变量子集 |
| A03 | 字体收藏与近期 | 部分 | 已有 | `internal/fontprefs/fontprefs.go:20,26,15`（最近 8 个） |
| A06 | 界面多语言（9 语言） | 进行中 | 部分 | 4/9：`internal/i18n/i18n.go:40`；locales `zh-Hans/en/ja/ar` |
| A07 | 阿拉伯语 RTL/Bidi 排版 | 进行中 | 部分 | `internal/i18n/i18n.go:180,190`；`app.go:1953`、`external.go:251`、`windows.go:438` |
| X02 | CLI 只读扩展 | 部分 | 已有 | `cmd/gedit/main.go:130-138`；`outline --json` 块序号锚点 |
| X03 | CLI 写入扩展 | 部分 | 已有 | `cmd/gedit/main.go:141-159`；`cmd/gedit/mutate03.go:80` dry-run/`--apply` |
| X04 | CLI 评论/版本/回收站/属性/格式/替换/间距 | 部分 | 已有 | `comment03.go:16,74,111`；`extend03.go:25,142,231,255`；`version_admin.go` |
| X05 | CLI 导出/模板/指南导入 | 部分 | 已有 | `extend03.go:300,369,439`；PDF 依赖外部转换器 |
| X10 | 匿名统计开关 | 缺失 | 已有 | `internal/telemetry/telemetry.go:32,42,48`；默认关、9 类事件白名单、空 endpoint 不发送 |
| Z01 | 应用内更新 | 缺失 | 部分 | `internal/update/update.go:73,141,44`；公钥空/无服务器/无下载按钮等，见 17.4 |
| Z02 | 崩溃报告开关 | 缺失 | 已有 | `internal/crash/crash.go:133,187,191`；GUI 报告列表未做 |
| Z03 | 开始指南导入 | 缺失 | 已有 | `internal/agent/guide.go:28`；`extend03.go:439`；首启横幅未做 |
| Z04 | Git 远程备份 | 部分 | 已有 | `internal/backup/gitpush.go:86,39`；`backup git remote add/push/status` |
| Z06 | 拼写波浪线 | 部分 | 已有 | `spell.go:145,492`；`spell_vim.go:169,238`；中文分词/语法未做 |
| Z08 | 快捷键速查与自定义 | 部分 | 已有 | `internal/keymap/keymap.go:107,21`；无按键捕获 |
| Z10 | 页宽/字号/行高/段距/标题缩放 | 部分 | 已有 | `internal/prefs/prefs.go:267,268`；`appearance.go` |

状态维持不变、但证据与建议列按 0.3.0 代码重核细化的行：F05、B03、B04、B09、B10、B11、B12、B13、B17、H02、I03、R01、T01、T02、T03、T05、W06、A05、X07、X08、Z07、Z09。

### 17.3 新统计（总数仍为 130）

| 状态 | 项数 | 说明 |
|---|---:|---|
| 已有 | 86 | 含 `已有(反向,Gedit额外)` 2 项（E04 拼音搜索、I09 独立 HTML 导出） |
| 部分 | 28 | 骨架或子集已有，保留缺口见 17.4 |
| 进行中 | 0 | — |
| 缺失 | 0 | — |
| 未确认 | 0 | — |
| 不做 | 10 | 路线图决定，不计缺口 |
| 暂缓 | 6 | 同步 v1/v2/v3、iPad/iPhone/Android/Web |
| 合计 | 130 | 与 `quiet-gap.tsv` 131 行（含表头）一致 |

可比对项（剔除不做/暂缓 16 项）共 114：已有 86、部分 28。

### 17.4 真没做 / 只做了一半的清单（28 项部分）

下表只列真正没做完或只做了一半的项；「取舍」说明是刻意不做还是留待后续。

| 编号 | 差在哪（0.3.0 实测） | 取舍 / 为什么不做 |
|---|---|---|
| F05 | 拖拽不支持跨顶层文件夹（跨根要先切库）；撤销为单步 LIFO；文件夹/页面拖放未做 | 跨根移动涉及多库状态与权限，0.3.0 限定单库内移动；撤销沿用既有文件操作栈 |
| B03 | `show_code`、`raw`（md-raw）未纳入 PreMeta 白名单；`label` 不进 HTML 渲染 | Raw 块由 B18 逐字节兜底保留；命名仅随属性往返，不作为展示承诺 |
| B04 | 合并/拆分仅 DocxXML 表格模型可用（`xmlTableReady` 门控）；Markdown 往返不带 colspan/rowspan 元数据 | GFM 不表达合并单元格；复杂表走 DocxXML 模型或转数据表，不在 Markdown 注释里伪造跨列/跨行 |
| B09 | 面板内无实时跳动倒计时组件、无颜色选择 UI；导出为静态剩余时间文本行 | 0.3.0 只做属性往返与快照式剩余时间渲染；动态秒级组件后置 |
| B10 | 弹层只能改到期时间；全天/通知开关无独立 UI；后台到期不主动推送，会话内同一目标只提醒一次 | 通知依赖平台桌面通知能力，失败降级状态栏；后台调度未纳入本期 |
| B11 | `action` 动作只保留属性不执行；颜色无选择 UI；阅读视图/导出退化为链接 | 按钮动作触发与权限边界未定义；先对齐链接按钮，动作执行后置 |
| B12 | 内嵌数据表围栏块为只读视图，完整编辑在数据表视图；无跨块实时同步 | 围栏是引用/快照视图，避免嵌入表与主表双写冲突 |
| B13 | 编辑器内无自定义 hex 输入；hex 仅随源码、粘贴与 `<span style>`/`<mark>` 往返保留 | 工具栏提供预设命名色；自定义色输入留待颜色选择器扩展 |
| B14 | 上标显示与点击跳转未实现；文末脚注聚合未做 | 文末聚合 Quiet 也未做；上标/跳转属编辑器渲染与锚点工作，本期只保证引用/定义往返不丢 |
| B16 | 包裹型标记（`**粗**`、`` `代码` ``）实时配对转换、代码块骨架后的语言选择未做；富文本触发路径与 Quiet 不同 | MyGo 无逐键钩子，结构化编辑器经插入动作落块；前缀自动排版覆盖同一组输入意图 |
| B17 | 结构化编辑器无续号/新列表/改起始值菜单；纯富文本往返起始编号被规范化，表达式靠 Markdown 注释承载 | 编号表达式随 DocxXML 源码与 MD 注释往返；UI 菜单后置 |
| H02 | 背景维护类快照未纳入库预算淘汰；预算默认 0=不限（上限 200MB） | 预算淘汰只作用于文档版本快照；维护类快照的计入口径需先定义，避免误删撤销/恢复依据 |
| I03 | `relation` / `rollup` / `url` / `mSelect` 降级文本并写导入报告；非真实关联/查找引用字段 | 思源数据库结构与 Gedit 数据表模型不对齐；降级保内容不丢，类型重建留待字段层补齐 |
| I10 | 结构化路径不保留表格与图片；Markdown 出口丢颜色与下划线；DocxXML 出口不写颜色/对齐/callout/图片/hr；源码编辑器右键菜单粘贴仍纯文本（仅 ⌘V 走 HTML 路径）；上下标不专门处理 | 粘贴能力受 richtext 模型与各目标格式表达力限制；丢项进入 `Stats.Limitations` 明示，不伪造保留 |
| R01 | GUI 内联编辑评论未做（编辑仅 CLI `comment edit`）；CLI 未提供新建范围评论的参数 | 范围锚点与闭环动作已通；评论编辑 UI 与 CLI 范围建评随下一评论批次 |
| T01 | 笔记列、查找引用字段未做；`relation` 单元格按 `<csv>@<row>` 文本解析 | 字段模型覆盖文本/数字/日期/勾选/单选/多选/URL/公式/关联；笔记列与查找引用属后续字段批次 |
| T02 | 文档内嵌数据表块仍只读围栏视图，无活视图实时同步 | 内嵌块打开完整数据表视图编辑；只读引用避免双写 |
| T03 | 看板不支持拖拽改分组（卡片走「移动到…」下拉）；甘特条不支持拖拽改期 | 原生拖拽只支持列表行；看板分组与甘特排期改走确定性控件，后续再接拖拽 |
| T05 | 字段删除/改名、列删除未做；schema 字段 CRUD 不完整 | 记录 CRUD、列新增、视图、迁移与类型查询已有；列结构变更保护先于删除/改名 |
| W06 | 仅产出打包关联声明文件（desktop / Info.plist.fragment / reg.template），安装时不执行系统注册 | 系统注册属打包安装器职责；App 内不篡改 OS 关联 |
| A05 | `text` 风格仅插入短码，不能换渲染引擎；Emoji 分类/搜索/最近/插入已有 | 渲染引擎依赖平台字体与图片集，不内置第二套引擎 |
| A06 | 4/9 语言：缺繁中、韩、西、法、土；6 个新 prefs 键（`cjkSpacing`/`autoCalculate`/`paragraphGap`/`headingScale`/`emojiStyle`/`spellLangFrontMatter`）未注册进 CLI 键表 | 词条框架、回退与切换已通；缺语言随词条翻译批次；CLI 键表注册受并行约束顺延 |
| A07 | 仅语言级 RTL 根布局镜像；无行内 Bidi 段落方向、无 RTL 字符检测与 caret 几何修正 | 编辑器渲染层未暴露 Bidi 段落与字符偏移回调；当前只对齐布局方向，不做行内双向排版 |
| X07 | 无 QuickJS / JS 引擎与 prelude 自定义脚本；脚本走受限 CLI DSL（变量、逐行命令、禁递归 run） | 刻意不引入 JS 运行时；DSL 复用既有 CLI 分发、dry-run 与原子写语义 |
| X08 | 未接 Codex/Claude 外部模型；Agent 面板仅内置动作 + MCP 工具调用，位置引用经 `--context` JSON 传入 | 外部模型连接属 Agent 集成批次；本期闭合工具清单、历史与上下文传递 |
| Z01 | 内置公钥常量为空（发布前需填）；无真实更新服务器；GUI 只有检查按钮没有下载按钮；`minOs` 仅展示不拦截；不支持断点续传 | 更新管线框架与验签路径已就位；真实服务、签名密钥与下载安装留到正式发布批次 |
| Z07 | 宏 `q`/`@` 置灰未实现；`Ctrl-v` 块选择未做；寄存器、`.` 重复等未做 | Vim 常用移动/插入/修改/搜索/文本对象已覆盖；宏与块选择属高级编辑，后置 |
| Z09 | 富文本自动配对与退格回标题无独立开关；部分行为开关仅 Markdown/XML 源码编辑器生效；6 个新 prefs 键未进 CLI 键表 | 受 MyGo 无逐键钩子限制，开关按编辑器表面划分；源码编辑器与富文本行为差异在设置面板标注范围 |

### 17.5 与交付清单判定不一致的项（以代码为准）

- **B14 脚注**：清单口径称 Gedit 对齐 Quiet 的「引用+定义保留 / 上标 / 跳转」。代码核实：`internal/docxml/docxml.go:890` 只做 `[^id]` 与 `<footnote-ref>` 往返；仓库内无上标渲染与点击跳转实现，故记 `部分`（非 `已有`）。
- **B13 行内颜色**：清单列入交付。代码核实：`richblocks.go:517` 颜色按钮只给命名色与背景色、清除；自定义 hex 无编辑器输入入口，仅随源码/粘贴往返，故记 `部分`。
- **Z02 崩溃报告**：按清单记 `已有`，但代码核实 GUI 报告列表未做（默认关、本地日志、全局 recover、CLI `crash list/show/clear/set/test` 已有）；缺口已写入建议列。
- **A06 / A07**：清单允许 `部分` / `进行中` 二选一。代码核实 4/9 语言已可切换、RTL 根布局已生效，均记 `部分`，不再记 `进行中`。
- **Z06 拼写**：清单记 `已有`；代码核实波浪线（richtext WavyUnderline 与源码诊断下划线）、建议、用户词典、语言开关已有，中文分词与语法检查未做，维持 `已有` 并在建议列注明边界。
