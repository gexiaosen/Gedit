# Gedit

Gedit 是一个本地优先的 Markdown 与 DocxXML 笔记编辑器，用 Go + MyGo 写成，兼容 Quiet 的文档库格式。当前是 **0.3.0**（GPL-3.0）：同时打开多个本地文件夹并可并排挂载，文档可置顶、可在侧栏拖放移动；Markdown 所见即所得编辑与源码无损编辑，DocxXML 结构化阅读、常见块与富块属性的结构化编辑（Callout、代码块、表格、图片、附件、文字色与高亮）、复杂块源码编辑与逐字节写回；文档可加评论与范围评论；`.csv` / SQLite 数据表可网格编辑与多视图；子文档链接与特殊块不丢内容；导出 HTML / Markdown / PDF / 纯文本 / 打印，导入 Obsidian / Logseq / iA Writer / Typora / 思源笔记等来源；标签、别名、图标、封面、字数统计与模板占位符齐全；浅色/深色/跟随系统、字号、行高、段距、页宽、打字机、段落聚焦可调；全库搜索支持正则、拼音与标签/文件夹/时间筛选；版本快照、回收站、原子写与文件操作撤销；另有功能对齐 GUI 的 `gedit` 命令行。

UI 是浅色中性风格：侧栏平铺在窗口底色上，正文是一张不带圆角的白色纸面。

**0.3.0**：富块属性（Callout/代码块/表格/图片）、辅助块与行内样式、Markdown 自动排版与 `/` 插入面板；多顶层文件夹并排、拖拽移动与撤销、搜索筛选、子文档面板、范围评论；可编辑分屏、多窗口几何恢复、快速笔记配置、`gedit://` 链接、快照预算与版本管理；CLI 读写闭环、脚本 DSL、Agent 上下文、数据表 CLI；思源数据库转数据表、Logseq/iA Writer 导入、HTML 粘贴部分保留；数据表字段类型收口 SQLite 与甘特等五视图；快捷键自定义、排版预览、主题深色配对、字体收藏与 Emoji 选择器；匿名统计、崩溃报告、更新检查默认关闭或显式触发。

## 0.3.0 新增

| 领域 | 内容 | 文档链接 |
|---|---|---|
| 块级富文本 | Callout 六种类型 / 标题 / 折叠 / 颜色；代码块 caption / 自动换行 / 行号 / 显示代码三态 / 原样输出，命名块渲染为可定位锚点（`id` + `data-label`）；表格表标题 / 表头三态 / 列宽 / 单元格底色 / 垂直对齐（Markdown 经 `<!-- gedit:table ... -->` 注释承载）；图片宽度 / 对齐 / 图注 / 裁剪 / 远程图开关与占位加载 | `docs/BLOCKS-RICH.md` |
| 辅助块与行内样式 | 子页面列表、倒计时（按剩余时间自适应刷新 + 命名色 / 自定义 hex）、提醒（全天 / 通知开关）、按钮（`open-doc:` / `open-url:` / `command:` 动作分派 + 8 个命名底色）、内嵌数据表围栏（单元格就地编辑、行增删并原子写回 CSV/SQLite 源或内联 CSV，按源表修改时间重读）；行内文字色 / 高亮与自定义 `#rrggbb`；有序列表续号 / 重置 / 起始值弹层；脚注引用与定义保留、点击跳到定义段（不做文末聚合） | `docs/BLOCKS-AUX.md` |
| Markdown 输入 | 行首 `#` / `-` / `1.` / `>` / `[]` 前缀规范化；`**` / `*` / `` ` `` / `~~` 实时配对与解包（`⌘B` / `⌘I`，选区首尾空白留在标记外、嵌套保留），插入代码块后弹语言选择并写入围栏首行；行首 `/` 弹出可搜索插入面板，条目与命令面板同源 | `docs/MARKDOWN-INPUT.md` |
| 导航与面板 | 多个顶层文件夹挂载 / 卸载 / 改名 / 排序 / 切换；跨顶层文件夹拖拽（rename 失败回退拷贝 + 校验 + 删源）、文件夹本身可拖、文档树与搜索行可拖、撤销回迁、评论 sidecar 与置顶跟随；搜索结果标签 / 文件夹 / 时间筛选（GUI 筛选条 + CLI `--tag` / `--folder` / `--since`）；子文档面板与新建子文档；大纲左右 / 隐藏持久化；属性面板五区块开关；范围评论（起止锚点 / 解决态 / 转待办 / 转内容）与评论回复内联编辑 | `docs/NAV-PANELS.md` |
| 窗口与历史 | 可编辑多分屏；多窗口与窗口几何恢复；快速笔记目标文件夹 / 命名模板 / 清空附件；`gedit://doc/<rel>` 链接；启动项开关与对账；快照保留 / 间隔 / 统一库预算（背景维护类快照先淘汰，`.evictions.log` 记来源，面板给建议上限、超限状态栏一次性提示）；版本命名 / 单删 / 另存副本；回收站保留天数 | `docs/WINDOWS-HISTORY.md` |
| CLI 与 Agent | 只读 `blocks` / `links` / `path` / `info` / `check` / `outline --json`；写入 `insert` / `replace` / `delete` / `move` / `set` / `rename` / `duplicate` / `pin` / `unpin` / `mkdir`（默认 dry-run，`--apply` 落盘）；评论 `add` 范围锚点参数与 `edit` / `export` / `import`，版本 / 回收站 / 属性 / 格式命令；导出 `pdf` / `html` / `md` / `txt`；模板与开始指南导入；`gedit run` 受限 CLI DSL；`agent tools` / `history` / `run --context`；`datatable`、`privacy`、`update`、`crash` 子命令 | `docs/CLI-0.3.md`、`docs/COMMENTS-CLI.md` |
| 导入 | 思源 av 数据库转为数据表；Logseq、iA Writer 目录导入；HTML 富文本粘贴结构部分保留 | `docs/IMPORT-P3.md` |
| 数据表 | 字段类型收口 SQLite 并迁移旧库（含 note 笔记列）；单元格编辑与键盘导航；筛选 / 排序 / 分组；看板卡片拖列改分组、甘特条拖动改期；看板 / 日历 / 甘特 / 表单视图与视图配置持久化；数据表 CLI 字段增 / 删 / 改名 / 排序，删字段前检查视图引用；内嵌围栏按源表 mtime 重读 | `docs/DATATABLE.md` |
| 设置与外观 | 拼写波浪线总开关与检查语言；Vim 可视选择、宏 `q` / `@` / `@@` 回放、`Ctrl-v` 可视块、`.` 重复上一次 Normal 修改；快捷键速查 `⌘/` 与自定义 `.gedit/keymap.json`；编辑行为与新增偏好键全部注册 `gedit prefs`（注册表与字段反射双向校验）；页宽 / 字号 / 行高 / 段距 / 标题缩放与预览；CSS 主题深色配对；字体收藏 / 近期；Emoji 选择器与 native / text 风格切换 | `docs/SETTINGS-APPEARANCE.md` |
| 周边 | 匿名功能统计（默认关、白名单事件、`privacy.json`）；更新检查 / 下载 / 验签（GUI 下载按钮复用 CLI 大小 / SHA-256 / ed25519 校验路径，验签失败不落盘，`minOs` 真拦截；无后台轮询、不替换运行中二进制）；崩溃报告（默认关、`crash` 子命令）；开始指南导入；Git 备份远程推送 | `docs/UPDATE.md`、`docs/PRIVACY-CRASH.md` |

## 0.3.0 更新要点

- 块属性从源码编辑前移到结构化弹层：Callout / 代码 / 表格 / 图片的常用属性可在 GUI 直接改，Markdown 用 HTML 注释往返保留，不认识的注释与属性原样留存。
- 补齐子页面列表、倒计时（自适应实时刷新与颜色）、提醒（全天 / 通知）、按钮动作分派、内嵌数据表围栏（单元格就地编辑与行增删，写回 CSV/SQLite 源或内联 CSV）等辅助块；`**` / `*` / `` ` `` / `~~` 标记实时配对解包，代码块插入后可选语言；行内颜色 / 高亮支持自定义 hex，有序列表有续号 / 重置 / 起始值弹层；脚注引用与定义保留、可点击跳到定义段，但不做文末聚合。
- 多个本地文件夹可并排挂载；文档、文件夹、文档树与搜索结果行可拖拽移动并支持撤销，跨顶层文件夹移动失败回退拷贝 + 校验 + 删源，评论 sidecar 与置顶跟随；搜索可按标签、文件夹、时间筛选；子文档以 wiki 链接关系组织，可在面板新建。
- 分屏第二面板可编辑，多窗口位置尺寸重启恢复；快速笔记的目标、命名模板与附件清理可配；背景维护类快照纳入统一预算、先淘汰并记录来源，面板给建议上限、超限时状态栏一次性提示；文档可经 `gedit://doc/<rel>` 链接打开。
- CLI 形成读写闭环：写操作默认 dry-run 预览、`--apply` 才落盘；评论可按起止锚点建范围评论，内联编辑与 CLI 共用写路径；另有逐行调用子命令的脚本 DSL、Agent 位置上下文与数据表命令。
- 导入侧新增思源数据库转数据表、Logseq、iA Writer；HTML 粘贴只保留部分结构，缺失项如实记录在限制一节。
- 数据表字段类型收口 SQLite 并迁移旧库，旧值无法解析时原样保留；新增 note 笔记列与字段增删改名 / 排序 CLI，内嵌围栏按源表修改时间重读；看板卡片可拖列改分组，甘特条可拖动改期；表格 / 看板 / 日历 / 甘特 / 表单五视图的配置可持久化。
- 快捷键可查看与自定义，排版参数带实时预览；自定义主题支持深色配对文件，字体与 Emoji 有收藏 / 近期与 native / text 风格切换；Vim 补齐宏录制回放、可视块与重复修改。
- 匿名统计、崩溃上报与更新下载都默认关闭或显式触发，不采集文档正文、路径、标题、作者或机器标识；更新资产经大小 / SHA-256 / ed25519 验签，失败不落盘。
- 同步、移动端 / Web 与画板、LaTeX / Mermaid、分栏、无障碍专项、多人协作仍按既定边界不做或暂缓，见下节与路线图。

## 0.3.0 已知限制（如实记录）

- 表格：Markdown 表格工具栏不编辑合并单元格的跨行 / 跨列元数据，那部分仍走 DocxXML 表格模型；表头开关只重命名 `td` / `th`，不重排 `<thead>` / `<tbody>` 分区。
- 图片：「本次加载」远程图仅当前会话生效、不落盘；占位块需选中后经图片属性弹层加载，本身没有独立点击命中。
- 标题与代码块：B02 / B03 的标题编辑走属性弹出层，不是块内行内编辑。
- 导航与拖拽：文档与文件夹可跨顶层文件夹拖拽，撤销回迁，评论 sidecar 与置顶跟随文档；文件夹跨根移动不重映射子文档的 sidecar / 置顶；文件操作撤销为单步 LIFO，每次只还原最近一次操作；置顶仍按活动库分别记录。
- 搜索筛选：标签筛选是逗号分隔文本输入；文件夹按直接父目录匹配，不递归。
- 父子文档：关系由 wiki 链接推断，不是显式 ID；父文档改名不回写子文档链接，可能降级为孤立引用。
- URL 关联与快捷键：只产出文件关联声明，不执行系统注册；Linux 无 appindicator 时全局快捷键退化为命令面板 / 托盘入口。
- 导出：PDF 导出依赖本机外部转换器；无转换器的服务器请用 `html` / `txt`。
- 脚本：`gedit run` 是受限 CLI DSL，不是 JavaScript / QuickJS，不支持管道、重定向与命令替换。
- 粘贴：结构化路径不保留表格与图片；Markdown 出口丢颜色与下划线；源码编辑器右键粘贴仍是纯文本（结构保留走 `⌘V` 快捷键路径）。
- 数据表：看板卡片可拖列改分组、甘特条可拖动改期；残留：甘特不画依赖关系与进度；甘特 / 日历只到日粒度；围栏内只做单元格编辑与行增删，列增删仍在完整数据表视图；`relation` 仍是 `<csv>@<首列键值>` 弱引用，`rollup` / `lookup` 未做；`note` 笔记列不校验目标文档是否存在。
- 脚注：上标只在 HTML 导出 / 阅读视图生效（mygo richtext 无上标属性，结构化编辑器内 ref 仍是普通 run）；只做 ref → def 跳转，def → ref 反向跳转未做；不做文末聚合。
- 提醒：后台每 60 秒节流扫描到期并通知一次，只覆盖已加载 / 活动文档，未打开的标签页不扫；会话内同一目标只提醒一次。
- 按钮：`command:` 动作只分派命令面板的 `cmd:` 项，`block:` 插入类不在分派内；未知动作在弹层红字提示并置灰「执行动作」。
- 编辑与输入：Vim 宏 `q` / `@` / `@@`、`Ctrl-v` 可视块与 `.` 重复 Normal 修改已落地；块内 `I` / `A` 跨行镜像插入未做，`.` 不重复 Insert 模式输入文本；富文本自动配对 / 退格回标题无独立开关；Emoji native / text 切换只覆盖阅读视图 Markdown 渲染，源码 / 结构化编辑器无逐 run 回退，代码围栏内未豁免。
- 更新：无真实更新服务器；内置验签公钥常量为空、发布前需填；下载不支持断点续传；`minOs` 不可解析时保守放行不拦截。
- 多语言：仅 4 种界面语言（Quiet 为 9 种）；其余语言与 CLI 帮助本地化待补。
- 明确不做：画板 / 白板、LaTeX、Mermaid、分栏、无障碍专项、多人协作；网络同步（I7）与移动端 / Web / wasm（I8）暂缓。

## 0.2.2 新增

| 功能 | 入口（GUI/CLI） | 文档链接 |
|---|---|---|
| 模板保存与模板 CLI | GUI：属性/导出菜单「存为模板」弹窗、命令面板 `cmd:template`；CLI `gedit template list\|save\|new` | `docs/TEMPLATES.md` |
| 编辑行为开关 | GUI：外观面板「编辑」分组；CLI `gedit prefs get\|set\|--json` | `docs/EDITING-OPTIONS.md` |
| 正文缩放 | GUI：`⌘=` / `⌘-` / `⌘0`（Linux Ctrl 同位）；偏好 `bodyZoom` | `docs/EDITING-OPTIONS.md` |
| 评论 CLI | CLI `gedit comment list\|add\|reply\|resolve\|reopen\|delete\|react`（与 GUI 共用 sidecar/`<comments>` 存储） | `docs/COMMENTS-CLI.md` |
| 文件夹卡片/列表视图 | GUI：侧栏文件夹进入文件夹页，卡片/列表布局与排序列切换（升降序） | `docs/VIEWS-AUTOSTART-CSS.md` |
| `.html` 只读 | GUI：HTML 阅读视图 + 查看源码 + 禁编辑提示条；CLI `cat`/`export` 走 HTML 正文提取 | `docs/VIEWS-AUTOSTART-CSS.md` |
| 登录自启动 | GUI：启动项开关（darwin/linux；其它平台置灰） | `docs/VIEWS-AUTOSTART-CSS.md` |
| 自定义 CSS 主题 | GUI：`<库>/.gedit/themes/*.css`；CLI `gedit theme list\|apply\|path` | `docs/VIEWS-AUTOSTART-CSS.md` |
| CJK 字体标注与下载 | GUI：字体列表 CJK 标注；CLI `gedit font download noto-sans-sc\|noto-serif-sc` | `docs/SIYUAN-MCP-BACKUP.md` |
| MCP server 与插件骨架 | CLI `gedit mcp serve`；`gedit plugin install claude\|codex [--print\|--write]` | `docs/SIYUAN-MCP-BACKUP.md` |
| 思源工作空间导入 | GUI：导入菜单「思源笔记…」；CLI `gedit import siyuan <工作空间> --dest <库> [--dry-run\|--apply] [--json]` | `docs/SIYUAN-MCP-BACKUP.md` |
| Git 镜像备份 | CLI `gedit backup mirror <目标> [--apply]`；`gedit backup git --init\|--commit\|--status` | `docs/SIYUAN-MCP-BACKUP.md` |
| GFM 表格降级与列宽自适应 | GUI：表格菜单「合并单元格（转数据表）」导出 `.csv`；数据表「列宽自适应」 | `docs/TABLES-GFM.md` |
| 拼写与 Vim 补齐 | GUI：源码编辑器拼写建议排序与专名抑制；Vim 文本对象、`>> << ~ J`、Ctrl-d/u | `docs/EDITING.md` |

## 0.2.1 新增

| 领域 | 内容 |
|---|---|
| 窗口形态 | 窗口内分屏（左右/上下，比例 25–75，持久化）；多窗口打开同一库（库锁引用计数，最后一个窗口释放）；快速笔记窗口追加到 `收件箱.md`（带时间前缀）；托盘入口（缺少系统托盘后端时降级为应用内入口） |
| 表格与特殊块 | DocxXML 表格合并/拆分单元格（占用网格 + 合并记录还原被覆盖内容）、`<colgroup><col width>` 列宽；倒计时、按钮、`<time>` 提醒三类特殊块的结构化渲染与源码编辑 |
| 数据表 v2 | 一份 CSV 多视图（表格/看板/日历/表单），多列排序、逐列筛选、分组；看板分组提供「移动到…」下拉（0.3.0 起补卡片拖列改分组）；公式列（`round/if/contains/date`，出错显示 `#ERR`）；关联列（相对路径 + 首列值 chip）；CLI `table views` / `table view`；10 万行视图渲染 216 ms |
| 主题与字体 | 四套主题：浅色、深色、纸张（暖白）、午夜（深蓝）；14 类代码高亮 token 随主题切换；界面/正文/等宽字体可分开选择，探测系统已装字体并附 curated 名单 |
| 评论锚点与表情 | 评论锚定到块与字符区间，原文改动后先尝试按引文重定位，找不到则标记「原文已修改」而不丢评论；8 个固定表情按作者去重；文档头显示未解决/已解决/已失效徽章 |
| 拼写检查 | 内置约 2 万高频词（gzip 55 KB），跳过代码、URL、双链、驼峰、缩写与中文；波浪线标注 + 建议菜单 + 用户词典 |
| Vim 键位 | 源码编辑器 `hjkl w b e 0 $ gg G i I a A o O x dd yy p P u Ctrl-r v y d / ? n N :w :q :noh`，Normal 模式绕过输入法；状态栏显示 `-- NORMAL --` / `-- INSERT --` / `-- VISUAL --` |
| MCP 与 Agent 面板 | stdio MCP 客户端（`Content-Length` 帧、4 MiB 上限、30 s 超时、握手与 tools/resources/prompts）；内置 Agent 动作 read-doc / search-library / replace-text / new-doc / insert-block / organize-tags，dry-run 预览差异，应用走快照 + 原子写，写操作记账到 `agent-log.jsonl` |
| 导航与搜索 | 文档内 `[TOC]` / `<!-- toc -->` 渲染目录块，文末自动列出子页面（反链推导，可在侧栏懒展开）；跨库「最近浏览」20 条（`⌘K` 面板与 `gedit recent`）；全库搜索逐行命中元信息（行号、片段、同文件折叠）与 `gedit search --lines` |
| 组件库 | `internal/ui/components` 21 个基础控件（按钮/输入/弹层/反馈/导航）带变体矩阵与共享主题 token，`⌘⇧G` 打开应用内画廊逐项预览 |
| 数据表 v3 | 10 万行虚拟化（载入 67 ms、排序 42 ms、二次排序 12.5 ms、跳行取窗口 5 µs；Go 堆载入后 ~15 MiB、带排序缓存 ~21 MiB，实测 `internal/datatable/memory_test.go`；GUI 进程 RSS 高水位约 680–700 MiB，为 mygo 运行时/GPU/字体/帧缓冲开销，不属于 Go 堆口径，实测 `docs/QA-A18.md`）；XLSX 读写（标准库 zip+xml，含日期与布尔）；Obsidian `.base` 只读视图；文件夹数据源生成只读表；CLI `table page` / `export-csv` / `export-xlsx` / `import-xlsx` |
| 数据表 SQLite 后端 | 纯 Go SQLite 驱动随主程序一起链接（不依赖 cgo，macOS 双架构交叉编译通过，体积 +6 MB）；可按表切换 CSV / SQLite 后端，迁移与回退都先快照并留 `migrate-backup-<ts>/`；筛选与排序可下推到 SQL（10 万行筛选约 1.3× 于内存全扫，命中越少优势越大）；Markdown 内嵌 ` ```query ` 只读查询块；`table migrate-sqlite` / `sql` / `export-sqlite` / `query` |
| 附件与单文件窗口 | 「工具 → 清理未使用附件」扫描引用（跳过代码块、防 `../` 与符号链接逃逸），删除先进 `.gedit/trash/attachments-<ts>/` 并写 manifest（含 SHA256），可撤销；库外单个 `.md`/`.xml` 用独立单文件窗口打开（不参与库锁，侧栏只留大纲与属性），支持「另存到库内」；CLI `attachments unused|clean|undo|list` |
| 多语言 | 简体中文（默认）/ English / 日本語 / العربية 四套文案（414 个 key），缺翻译回落中文不泄漏 key；`--lang` 参数、设置面板语言项与 `LANG` 三种来源；阿拉伯语整窗 RTL 镜像（侧栏、按钮行、弹层对齐），代码块与 URL 强制 LTR，日期数字随语言格式化；说明见 `docs/I18N.md` |
| CLI | 新增 `mcp list|call`、`agent run`、`attachments unused|clean|undo|list`、`recent`、`search --lines`、`migrate --dry-run|--apply` |
| 工程 | GitHub Actions：ubuntu + macos-14 (arm64) + macos-13 (x86_64)，gofmt/vet/build/test/race/冒烟；tag 触发 linux deb/rpm/tar.gz 与 darwin 未签名包；5 个 fuzz 目标；`scripts/bench.sh` |

## 0.2.0 新增

| 领域 | 内容 |
|---|---|
| 库与导航 | 多库（侧栏库选择器、最近库列表、每库独立会话与单实例锁）；文档置顶分组；文档拖放到文件夹或库根移动（重名自动改名）；`⌘P` 快速打开、`⌘K` 命令面板、`⌘/` 快捷键表 |
| 富文本块 | Callout（emoji、底色、边框、文字色）结构化编辑；图片 width/align/caption/width-ratio 属性弹层；附件块插入与打开（`.assets`、chip 显示名/类型/大小）；行内文字颜色与高亮；`hr` 等块以源码块保留，页面仍可结构化编辑 |
| 子文档与特殊块 | `<cite type="doc">` / `<doc-link>` 子文档卡片，点击在应用内打开并在反向链接与导出中生效；脚注引用、目录块、公式、子页面列表按源码保留，导出降级不丢内容 |
| 评论 | 文档头「评论」打开右侧面板，按未解决/已解决/全部筛选；新建、回复、解决、重开、删除确认；DocxXML 写进 `<comments>` 块，Markdown 写进 `.gedit/comments/` sidecar；草稿自动保存 |
| 数据表 | `.csv` 识别为数据表，网格视图内联编辑、增删行列与字段、字段类型（文本/数字/日期/勾选/单选）、表头排序与全表筛选、源码切换；编辑 700ms 防抖写回 CSV（原子写 + 快照） |
| 导出与导入 | 导出独立 HTML、Markdown（front matter 不进正文，取其 title 作标题）、PDF（探测 chromium / weasyprint / pandoc，中文可诊断报错）、系统打印；导入 Obsidian / Logseq / Typora / 通用目录，保留层级、双链、front matter，附件归入 `.assets/`，重名改名不覆盖 |
| 文档属性 | 标签、别名、图标、封面编辑面板；文档信息（字数、段落、阅读时长、修改时间）；模板占位符 `{{title}} {{date}} {{time}} {{datetime}} {{weekday}} {{date:layout}}` 与中文别名；保存为模板 |
| 外观 | 浅色/深色/跟随系统、字号 13–20、行高 1.4–1.9、页宽 0/620/720/820、打字机模式、段落聚焦，设置存 `<库>/.gedit/settings.json` |
| 数据安全 | 版本快照保留数量 5–30、命名与另存、回收站保留 0/7/30 天自动清理；`.writing` 残留清理；锁文件校验进程启动时间，防 pid 复用误判 |
| CLI | `ls cat new search outline backlinks tags props mv rm trash list/restore/purge export version list/restore/open table list/add-row`，全局 `--json`、`--library/-L`、`GEDIT_LIBRARY`，退出码 0/1/2 |
| 稳定性 | 富文本 `⌘Z` 修正为撤销文档历史；别名参与反向链接匹配；全库子串搜索 10 万字约 3.3–4.0 ms、分配从 10 万降到 48 |

## 当前状态

- `I0-01` 工程地基 + 文件库扫描
- `I0-02` 文档模型：Markdown 使用 MyGo 的 CommonMark/GFM 解析与渲染
- `I0-03` Markdown 阅读：标题、列表、任务、引用、代码、表格、图片、链接
- `I1-04` Markdown 所见即所得编辑：富文本输入、中文 IME、撤销、700ms 自动保存、原子写；Front matter 原样保留，代码块语言写回时恢复
- `I1-05` DocxXML 结构化阅读：标题、段落、标题层级、列表、待办、引用、Callout、代码、表格、图片、链接、子文档卡片；可切回源码；未知块不丢失
- `I1-06` DocxXML 编辑：常见块（标题、段落、列表、待办、引用、代码）使用富文本结构化编辑；表格、画板、评论等复杂块回退到源码编辑。源码编辑有 XML 高亮、行号、自动保存、保存前校验；XML 不合法时拒绝写盘，原文件保持不变；写回使用原子替换
- `I1-07` Markdown 源码模式：只读查看与直接编辑原文，不做富文本规范化；HTML、特殊缩进、复杂嵌套等富文本模型不承载的语法可无损保存
- `I1-08` DocxXML 全块往返（a16）：`all-blocks.xml` 逐字节往返，随机块序列幂等 fuzz；表格、图片、`hr`、子文档链接、特殊块、未知块按原位置原样写回
- `I2-08` 真实目录侧栏（a16）：多库选择器与最近库列表；文件夹按磁盘层级嵌套、点击展开/折叠；置顶分组在顶部；文档可拖到文件夹或库根移动；搜索时只保留含匹配文档的分支并自动展开
- `I2-09` 富文本查找/替换（a6）：Markdown 富文本与 DocxXML 结构化编辑内 `⌘F`/`Ctrl+F`，输入即定位，上一个/下一个，替换保留字符格式；源码模式仍使用编辑器自带查找
- `I2-10` 文件操作（a16）：新建 Markdown（自动打开并进入编辑）与文件夹；重命名文件/文件夹（保留文件扩展名，重名不覆盖）；删除确认后移到库内 `.trash`；行尾 `⋯` 菜单与右键菜单提供新建/重命名/删除/置顶/导出
- `I2-11` 回收站（a16）：侧栏底部入口；列出文档与文件夹、原始位置和删除时间；恢复到原目录（原位置被占用时自动改名，父目录不存在时补建）；永久删除单项或清空回收站；可按 7/30 天保留期自动清理
- `I2-12` 全库正文搜索（a16）：搜索框输入即切换到全库结果，匹配标题、相对路径和正文，忽略大小写、多词同时满足；Markdown 搜索正文（排除 front matter），DocxXML 搜索文本节点与子文档引用；显示标题与上下文摘要，回车打开首条；可切换正则（`.*`）与拼音（`拼`），正则错误在侧栏提示
- `I2-13` 大纲与三页签（a16）：文档头“大纲”开关可收起右侧面板；大纲按标题层级缩进，点击定位；面板分「大纲 / 反向链接 / 引用」三页，反向链接认 `[[标题]]`、`[[路径]]`、`[[标题|别名]]` 与 front matter `aliases`，引用页列出本文指向的库内文档
- `I2-14` 图片/附件（a16）：加载文档相对路径、绝对路径和 `file://` 的 PNG/JPEG/GIF/WebP/BMP/SVG；超过 640×320 的缩放显示；富文本编辑可 `Ctrl/⌘+V` 粘贴图片、拖入图片，文件复制到 `.assets/`；文档头“图片”按钮打开查看器；附件块可插入并以 chip 打开；远程图片在 a16 口径下不加载，0.3.0 起可按全局偏好与块属性开关（含占位加载），限制见 `docs/BLOCKS-RICH.md`
- `I2-15` 基础表格（a14）：富文本工具条“插入表格”追加 3 列 Markdown 表，Tab 在最后一格加行；“表格…”菜单支持插入/删除行与列，保留列对齐。GFM 无合并单元格与列宽，交给数据表
- `I2-16` 标签页（a16）：打开多个文档时出现标签栏，点击切换、× 关闭；关闭当前标签会先保存；支持固定（固定在前）、重启恢复上次标签与会话、文档头 `←`/`→` 前进后退；每个库独立会话
- `I3-17` 数据安全（a16）：保存前把旧内容存入 `.gedit/versions/`（只在内容变化时写，保留份数 5–30 可设）；文档头“历史”可查看、命名、另存与恢复；库单实例锁校验进程启动时间；启动清理崩溃残留的 `.writing` 临时文件；`⌘Z`/`Ctrl+Z` 在编辑时撤销文档历史、非编辑状态撤销最近一次新建/重命名/删除/恢复
- `I3-18` 文内正则（a14）：查找栏 `.*` 切换正则，支持选中匹配与替换（`$1` 等展开），非法表达式提示不崩溃
- `I3-19` 导入/导出（a16）：导入 Obsidian / Logseq / Typora / 通用目录，保留目录结构与 front matter、跳过隐藏目录、重名自动改名、附件落 `.assets/` 并给统计；导出一律非破坏：独立 HTML、Markdown、PDF、系统打印
- `I3-20` 属性与模板（a16）：front matter 的 `tags`/`aliases`/`icon`/`cover` 有编辑面板，文档头显示标签与图标、正文顶部显示封面；`＋` 菜单“模板新建”使用 `.gedit/templates/*.md`，支持 `{{title}} {{date}} {{time}} {{datetime}} {{weekday}} {{date:layout}}` 与中文别名；当前文档可“保存为模板”
- `I3-21` 外观与专注（a16）：浅色/深色/跟随系统、字号、行高、页宽、打字机模式、段落聚焦；文档头“专注”隐藏侧栏、大纲与标签栏，`Esc` 退出
- `I3-22` 评论（a16）：文档头「评论」右侧面板，未解决/已解决/全部筛选，新建、回复、解决、重开、删除确认；DocxXML 存 `<comments>` 块，Markdown 存 `.gedit/comments/` sidecar，作者名取设置或 `USER`
- `I3-23` 数据表 v1（a16）：`.csv` 识别为数据表，网格内联编辑、增删行列与字段、类型（文本/数字/日期/勾选/单选）、排序与筛选、源码视图；元数据存 `.gedit/datatable/`，写回 CSV 原子替换并留快照
- `I3-24` CLI v2（a16）：`ls cat new search outline backlinks tags props mv rm trash export version table`，`--json`、`--library/-L`、`GEDIT_LIBRARY`，退出码 0/1/2
- `I4-25` 窗口形态（0.2.1）：窗口内分屏（左右/上下、比例 25–75、重启保留）；`⌘N` 多窗口共用同一库，库锁按窗口引用计数；`⌘⇧N` 快速笔记写入 `收件箱.md`；托盘入口，缺后端时降级为应用内入口
- `I4-26` DocxXML 表格合并与特殊块（0.2.1）：单元格合并/拆分与占用网格、列宽 `colgroup`；倒计时、按钮、`<time>` 提醒块结构化编辑；样例见 `testdata/sample-library/子目录/表格与特殊块.xml`
- `I4-27` 数据表 v2（0.2.1）：一份 CSV 多视图（表格/看板/日历/表单）、多列排序、逐列筛选、分组、公式列、关联列；看板以「移动到…」下拉改分组（0.3.0 起补卡片拖列）；CLI `table views` / `table view`
- `I4-28` 主题与字体（0.2.1）：浅色/深色/纸张/午夜四套主题，代码高亮 token 随之切换；界面、正文、等宽字体分别可选，说明见 `docs/THEMES-FONTS.md`
- `I4-29` 评论锚点与表情（0.2.1）：评论锚定块与字符区间，原文改动后按引文重定位，失败标「原文已修改」；8 个固定表情按作者去重；文档头未解决/已解决/已失效徽章
- `I4-30` 拼写与 Vim（0.2.1）：内置高频词库、波浪线、建议与用户词典；源码编辑器 Vim 常用移动/插入/修改/撤销/搜索/`:w :q` 命令，Normal 模式绕过输入法，说明见 `docs/EDITING.md`
- `I4-31` MCP 与 Agent（0.2.1）：本地 stdio MCP 客户端与内置 Agent 动作，dry-run 预览、快照落盘、操作记账；CLI `mcp list|call`、`agent run`
- `I4-32` 工程与发布（0.2.1）：CI 覆盖 ubuntu 与 macOS 双架构，tag 出 linux deb/rpm/tar.gz 与 darwin 未签名包；fuzz 目标 5 个；`gedit migrate` 从旧布局迁移
- `I4-33` 数据表 v3（0.2.1，口径按 0.2.2 复核）：扁平表虚拟化窗口（10 万行载入 67 ms、跳行取窗口 5 µs；Go 堆载入后 ~15 MiB、带排序缓存 ~21 MiB，实测 `internal/datatable/memory_test.go`；GUI 进程 RSS 高水位约 680–700 MiB，为 mygo 运行时/GPU/字体/帧缓冲开销，不属于 Go 堆口径，实测 `docs/QA-A18.md`），列值排序缓存；XLSX 导入导出用标准库 zip+xml 实现，日期按 numFmt 识别；Obsidian `.base` 只读视图；文件夹数据源生成只读表
- `I4-35` 数据表 SQLite 后端（0.2.1）：纯 Go SQLite 驱动默认链接，按表可在 CSV 与 SQLite 之间迁移/回退（先快照 + 备份目录），筛选排序可下推 SQL，Markdown 内嵌 ` ```query ` 只读查询块；CLI `table migrate-sqlite` / `sql` / `export-sqlite` / `query`，说明见 `docs/SQLITE-TABLES.md`
- `I4-36` 附件清理与库外单文件窗口（0.2.1）：未引用附件进回收站目录并写 manifest（含 SHA256）可撤销；库外 `.md`/`.xml` 以独立单文件窗口打开，不参与库锁，可另存到库内；CLI `attachments unused|clean|undo|list`，说明见 `docs/ATTACHMENTS-EXTERNAL.md`
- `I4-34` 组件库（0.2.1）：`internal/ui/components` 提供按钮、输入、弹层、反馈、导航五组共 21 个控件与共享 token，`⌘⇧G` 画廊页展示各状态，清单见 `docs/COMPONENTS.md`
- `I5-37` 模板与模板 CLI（0.2.2，已完成）：当前文档可存为库模板（冲突覆盖或另存副本），命令面板 `cmd:template` 与 CLI `template list|save|new`；模板目录 `<库>/.gedit/templates/<name>.md`；说明见 `docs/TEMPLATES.md`
- `I5-38` 编辑行为开关与正文缩放（0.2.2，已完成）：自动保存延迟、智能标点、Tab 宽、软换行、粘贴纯文本、自动配对、代码换行缩进走库偏好与 CLI `prefs get|set|--json`；正文缩放 `⌘=`/`⌘-`/`⌘0` 持久化 bodyZoom；说明见 `docs/EDITING-OPTIONS.md`
- `I5-39` 评论 CLI（0.2.2，已完成）：`comment list|add|reply|resolve|reopen|delete|react`，与 GUI 共用 sidecar/`<comments>` 存储与块锚点；说明见 `docs/COMMENTS-CLI.md`
- `I5-40` 文件夹视图与 HTML 只读（0.2.2，已完成）：文件夹页卡片/列表布局，按名称/修改时间/大小/标签排序；`.html`/`.htm` 只读打开、查看源码，库搜索与 CLI 纳入正文；说明见 `docs/VIEWS-AUTOSTART-CSS.md`
- `I5-41` 自启动、自定义 CSS 与 CJK 字体（0.2.2，已完成）：darwin/linux 登录项幂等注册与启动对账；`<库>/.gedit/themes/*.css` 仅 `:root` 自定义属性映射现有 token，CLI `theme list|apply|path`；字体列表 CJK 标注，`font download noto-sans-sc|noto-serif-sc`；说明见 `docs/VIEWS-AUTOSTART-CSS.md` 与 `docs/SIYUAN-MCP-BACKUP.md`
- `I5-42` MCP server、插件骨架与 Git 镜像备份（0.2.2，已完成）：`gedit mcp serve` 6 个工具（写操作默认 dry-run），`plugin install claude|codex` 生成配置片段；`backup mirror` 增量清单备份与 `backup git` 本地快照；说明见 `docs/SIYUAN-MCP-BACKUP.md`
- `I5-43` 思源真实 `.sy` 导入（0.2.2，已完成部分；0.3.0 补数据库导入）：`import siyuan <工作空间> --dest <库> [--dry-run|--apply] [--json]`，块数组 + `NodeDocument` 根 + PascalCase 字段；专用块降级文本；0.2.2 时数据库块（NodeAttributeView）不导入只记报告，0.3.0 起 av 数据库转为数据表，见下条 `0.3.0 · 导入与数据表`
- `I5-44` GFM 表格降级、拼写与 Vim 补齐（0.2.2，已完成）：GFM 表格可转数据表（导出 `.csv` + 注释、可撤销），数据表列宽自适应；拼写大小写变体/重复字母/专名抑制与建议排序补齐；Vim 文本对象与 `>> << ~ J`、Ctrl-d/u 补齐；说明见 `docs/TABLES-GFM.md`、`docs/EDITING.md`
- `0.3.0 · 富块属性（2026-12-15，已完成）`：Callout 类型 / 标题 / 折叠 / 颜色，代码块 caption / label / 换行 / 行号 / `showCode` 三态 / `raw` 原样输出，命名块在 HTML 产出可定位锚点（`id` + `data-label`），表格标题 / 表头三态 / 列宽 / 单元格底色 / 垂直对齐，图片宽度 / 对齐 / 图注 / 裁剪 / 远程开关；Markdown 经 `gedit:callout|code|table|image` HTML 注释往返，未知注释与坏 JSON 原样保留，说明见 `docs/BLOCKS-RICH.md`
- `0.3.0 · 辅助块与 Markdown 输入（2026-12-15，已完成）`：子页面列表 / 倒计时（自适应实时刷新与颜色）/ 提醒（全天 / 通知开关）/ 按钮（`open-doc:` / `open-url:` / `command:` 分派 + 命名底色）/ 内嵌数据表围栏（单元格就地编辑、行增删并写回 CSV/SQLite 源或内联 CSV，按源表 mtime 重读）、行内颜色 / 高亮与自定义 `#rrggbb`、列表续号 / 重置 / 起始值弹层、脚注 ref → def 点击跳转（无文末聚合）、包裹标记实时配对解包与代码块语言选择、行首前缀自动规范化、`/` 可搜索插入面板；说明见 `docs/BLOCKS-AUX.md`、`docs/MARKDOWN-INPUT.md`
- `0.3.0 · 导航与面板（2026-12-15，已完成）`：多顶层文件夹挂载 / 卸载 / 改名 / 排序，文档 / 文件夹 / 文档树 / 搜索结果行跨根拖拽，rename 失败回退拷贝 + 校验 + 删源，撤销回迁且评论 sidecar 与置顶跟随，标签 / 文件夹 / 时间筛选（GUI 与 CLI 共用规则），子文档面板与新建子文档，大纲位置 / 隐藏持久化，属性面板五区块开关，范围评论起止锚点与转待办 / 转内容，评论回复内联编辑（与 CLI 共用写路径、保留 edited 时间）；说明见 `docs/NAV-PANELS.md`
- `0.3.0 · 窗口与历史（2026-12-15，已完成）`：第二面板可编辑（独立缓冲区与撤销历史），多窗口共享库锁与几何记录恢复，快速笔记文件夹 / 模板 / 清空附件配置，`gedit://doc/<rel>` 链接解析，启动项对账与调试构建跳过，快照保留份数 / 最小间隔 / 统一库预算淘汰（背景维护类快照先淘汰、`.evictions.log` 记来源、面板给建议上限），版本命名 / 单删 / 另存副本，回收站保留天数与到期清理；说明见 `docs/WINDOWS-HISTORY.md`
- `0.3.0 · CLI 与 Agent（2026-12-15，已完成）`：只读 `blocks` / `links` / `path` / `info` / `check` / `outline --json`；写入命令默认 dry-run、`--apply` 落盘并先留快照；评论 `add` 起止块 / 偏移范围参数与 `edit` / `export` / `import`，版本 label / named / delete / copy，`trash policy`，`props set|unset`，`format` / `replace-text` / `normalize`；`export --format txt`，`template from`，`guide import`；`gedit run` 逐行 CLI DSL（非 JS）；`agent tools` / `history` / `run --context`；说明见 `docs/CLI-0.3.md`
- `0.3.0 · 导入与数据表（2026-12-15，已完成）`：思源 av 数据库转 SQLite 数据表（降级字段进报告），Logseq 属性行 / 任务标记 / 双链，iA Writer `.txt` 落地 `.md`，HTML 粘贴三条路径部分保留；字段类型 → SQLite 列亲和收口与旧库无损迁移（无法解析值原样 fallback），含 note 笔记列，单元格行内编辑与键盘导航，看板卡片拖列改分组、甘特条拖动改期，看板 / 日历 / 甘特 / 表单视图与视图配置持久化，`datatable` CLI 字段增 / 删 / 改名 / 排序（删字段前检查视图引用、`--force` 覆盖），内嵌围栏按源表 mtime 重读；说明见 `docs/IMPORT-P3.md`、`docs/DATATABLE.md`
- `0.3.0 · 设置与周边（2026-12-15，已完成）`：快捷键速查 `⌘/` 与 `.gedit/keymap.json` 自定义 / 清除 / 恢复默认，排版段距 / 标题缩放与实时预览，CSS 主题深色配对文件与段内 dark 段，字体收藏 / 近期，Emoji 选择器分类 / 搜索 / 近期与 native / text 风格切换；Vim 宏录制回放、`Ctrl-v` 可视块与 `.` 重复修改；0.3.0 新增偏好键全部注册 `gedit prefs` 并有注册表双向校验；匿名统计白名单事件与本地队列、崩溃本地报告与上传开关、GUI 下载更新按钮（复用 CLI 大小 / SHA-256 / ed25519 验签、失败不落盘、`minOs` 真拦截）、Git 备份远程推送；说明见 `docs/SETTINGS-APPEARANCE.md`、`docs/UPDATE.md`、`docs/PRIVACY-CRASH.md`
- `.excalidraw` 显示为“不支持”，不渲染、不写入

## 运行

```sh
go test ./...
go tool mygo dev
```

开发时可用环境变量指定库：

```sh
GEDIT_LIBRARY="$HOME/Documents/Quiet.md" go tool mygo dev
```

也可以把文件夹作为第一个参数，或在窗口里点“打开文件夹”。

样例库与冒烟：

```sh
go tool mygo dev testdata/sample-library
bash scripts/smoke.sh          # 构建、全量测试、竞态、CLI 与往返检查
```

命令行。0.3.0 新增命令组（只列命令名，参数见 `docs/CLI-0.3.md`）：

- 只读：`blocks`、`links`、`path`、`info`、`check`、`outline`（增强 `--json` 字段）
- 写入（默认 dry-run，`--apply` 落盘）：`insert`、`replace`、`delete`、`move`、`set`、`rename`、`duplicate`、`pin`、`unpin`、`mkdir`
- 评论 / 版本 / 回收站 / 属性 / 格式：`comment add|edit|export|import`、`version label|named|delete|copy`、`trash policy`、`props set|unset`、`format`、`replace-text`、`normalize`
- 导出与导入：`export --format txt`、`template from`、`guide import`
- 脚本与 Agent：`run`、`agent tools|history|run`
- 数据表与周边：`datatable`（含 `add-field` / `rename-field` / `delete-field` / `reorder-field`）、`privacy`、`update`、`crash`、`backup git remote|push`

示例：

```sh
go run ./cmd/gedit --library testdata/sample-library ls
go run ./cmd/gedit --library testdata/sample-library cat 文档.xml
go run ./cmd/gedit --library testdata/sample-library search 北京
go run ./cmd/gedit --library testdata/sample-library search '\d{4}' --regex
go run ./cmd/gedit --library testdata/sample-library new 笔记/新页 --title 新页
go run ./cmd/gedit --library testdata/sample-library outline 文档.xml
go run ./cmd/gedit --library testdata/sample-library backlinks 北京笔记.md
go run ./cmd/gedit --library testdata/sample-library tags
go run ./cmd/gedit --library testdata/sample-library props 写作功能.md
go run ./cmd/gedit --library testdata/sample-library mv 写作功能.md 写作.md
go run ./cmd/gedit --library testdata/sample-library trash list
go run ./cmd/gedit --library testdata/sample-library version list 写作功能.md
go run ./cmd/gedit --library testdata/sample-library export 写作功能.md --format md --out /tmp
go run ./cmd/gedit --library testdata/sample-library table list 项目清单.csv --json
```

## 打包

```sh
go tool mygo build -platform linux/amd64
go tool mygo build -platform darwin/universal -skip-dmg
```

`go tool mygo build -platform linux/amd64` 产出 `build/linux-amd64/` 下的可执行文件、`.deb`、`.rpm`、`.tar.gz` 与 `install.sh`。macOS 的签名与磁盘映像需要 macOS；Linux 交叉编译得到未签名的 `.app`，在 Mac 上再做签名即可。

## 路线图

见 [docs/ROADMAP.md](docs/ROADMAP.md)。Quiet 逐项对比见 [docs/QUIET-GAP.md](docs/QUIET-GAP.md)（口径与统计以该文件为准），验收记录见 [docs/QA-BASELINE-A14.md](docs/QA-BASELINE-A14.md) 与 [docs/VERIFY-A16.md](docs/VERIFY-A16.md)。最近的取舍：不做画板、LaTeX/Mermaid、分栏、无障碍专项；同步（I7）、移动端/Web（I8）按计划暂缓，保留为待办。

### 0.3.0 文档索引

- 块与输入：[`docs/BLOCKS-RICH.md`](docs/BLOCKS-RICH.md)（Callout / 代码块 / 表格 / 图片属性）、[`docs/BLOCKS-AUX.md`](docs/BLOCKS-AUX.md)（辅助块与行内样式）、[`docs/MARKDOWN-INPUT.md`](docs/MARKDOWN-INPUT.md)（自动排版、`/` 菜单、脚注）
- 导航与窗口：[`docs/NAV-PANELS.md`](docs/NAV-PANELS.md)、[`docs/WINDOWS-HISTORY.md`](docs/WINDOWS-HISTORY.md)
- CLI / 评论 / 导入 / 数据表：[`docs/CLI-0.3.md`](docs/CLI-0.3.md)、[`docs/COMMENTS-CLI.md`](docs/COMMENTS-CLI.md)、[`docs/IMPORT-P3.md`](docs/IMPORT-P3.md)、[`docs/DATATABLE.md`](docs/DATATABLE.md)
- 设置与周边：[`docs/SETTINGS-APPEARANCE.md`](docs/SETTINGS-APPEARANCE.md)、[`docs/UPDATE.md`](docs/UPDATE.md)、[`docs/PRIVACY-CRASH.md`](docs/PRIVACY-CRASH.md)