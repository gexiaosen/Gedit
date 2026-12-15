# Gedit 0.3.0

对齐 Quiet 能力的收口版：把 0.2.2 缺口矩阵里除「明确不做」「暂缓」以外的条目一次性推到「已有」——可比对的 114 项从「已有 58」推到「已有 104、部分 10」。块级富文本、辅助块、导航与面板、窗口与历史、CLI 与 Agent、导入、数据表、设置与外观、周边（统计/更新/崩溃/指南/备份）九条线一并落地。

- 版本 `0.3.0`，模块 `github.com/gexiaosen/gedit`，许可 GPL-3.0
- 起点 `74fb14c`（v0.2.2）；分三轮推进（主批 + 两次补口），相对 v0.2.2 合计 336 文件 / +31463 −725，新增 122 个 Go 文件、11 份 `docs/` 文档、65 张截图
- 48 个包、795 个 `Test*` 函数；门禁口径见文末「工程与发布」

## 更新描述（可直接用作发版说明）

- 块级富文本补齐：Callout（六类型/标题/折叠/颜色）、代码块 caption/换行/行号、表格表标题/表头/列宽/单元格底色/垂直对齐、图片宽度/对齐/图注/裁剪/远程图开关
- 新增辅助块：子页面列表、实时倒计时（可配颜色）、提醒（全天/通知开关）、按钮（可执行动作）、可编辑的内嵌数据表、行内文字色与自定义 hex、有序列表 seq/seq_auto 与编号菜单；补脚注上标与跳转
- Markdown 输入体验：行首 `#`/`-`/`1.`/`>`/`[]` 自动规范化、三反引号围栏骨架与语言选择、包裹标记实时配对、`/` 可搜索插入面板
- 导航与面板：多顶层文件夹并排、跨文件夹拖拽移动与撤销、搜索标签/文件夹/时间筛选、子文档面板、大纲位置持久化、属性面板区块开关、范围评论
- 窗口与历史：可编辑多分屏、多窗口几何恢复、快速笔记、`gedit://` URL scheme、快照预算、版本命名、回收站保留
- CLI 与 Agent：只读/写入/评论/版本/导出全量扩展，`gedit run` 受限 DSL，Agent 位置引用，数据表子命令
- 导入：思源 av 数据库转数据表、Logseq、iA Writer、HTML 富文本粘贴结构保留
- 数据表：字段类型收口（含笔记列）+ 旧库无损迁移、单元格编辑、筛选/排序/分组、看板（可拖拽改分组）/日历/甘特（可拖拽改期）/表单视图、字段 CRUD CLI
- 设置与外观：拼写波浪线、Vim 可视模式/搜索导航/宏与可视块、快捷键速查与自定义、排版设置与预览、CSS 深色配对、字体收藏/近期、Emoji 原生与短码双风格
- 周边：匿名统计（默认关）、更新检查/GUI 下载/验签/minOs 拦截、崩溃报告（默认关）、开始指南导入、Git 备份远程推送

## 一、块级富文本（B02 / B03 / B04 / B05）

- **B02 Callout**：六种类型、可选标题、可折叠、颜色；DocxXML 与 Markdown 双向往返。标题与类型在属性弹出层编辑，不做块内行内编辑。
- **B03 代码块**：caption、软换行、行号开关、`showCode`（跟随/显示/隐藏三态）、`raw`（原样输出），全部进入 HTML 预览与导出渲染；`label` 命名代码块在 HTML 里产出可定位锚点（`id` / `data-label`），能被引用与跳转。
- **B04 表格**：表标题、表头三态（无/首行/首列）、列宽、单元格底色、垂直对齐。Markdown 表格通过同一属性弹出层编辑，元数据写回 `<!-- gedit:table {...} -->`，表格本体仍是合法 GFM；底色与对齐在 HTML 渲染里产出真实 CSS。合并单元格的跨行跨列元数据仍只在 DocxXML 表格模型里维护，Markdown 工具栏不编辑它。
- **B05 图片**：宽度、对齐、图注、裁剪、远程图开关。远程图默认关闭时渲染为占位块，选中后可在图片属性弹层选「本次加载 / 始终加载 / 不加载」；「本次加载」仅当次会话有效，不落盘。

相关文档：`docs/BLOCKS-RICH.md`。截图：`testdata/screenshots/rich-p1-callout.png`、`rich-p1-code.png`、`rich-p1-table.png`、`rich-p1-image.png`。

## 二、辅助块与 Markdown 输入（B08–B14 / B16 / B17）

- **B08 子页面列表块**：按同目录兄弟文档解析，显示标题与相对路径，点击打开，空态给提示。
- **B09 倒计时**：目标日期/时间/可选标题，实时跳动（剩余 >24 小时按小时、>1 小时按分钟、否则按秒；到期或非法目标不排程，不做忙轮询），过期显示「已过去」；可配命名色或自定义 hex；时钟经 `docxml.SetNow` 注入以便测试。
- **B10 提醒**：截止时间、全天开关、通知开关（关通知只留状态栏标记）、清除；打开文档时评估，同文档同目标每会话只通知一次；后台每 60 秒节流扫描一次到期提醒，不必重开文档也能触发，通知不可用或发送失败降级为状态栏提示。
- **B11 按钮**：文案、链接（外部 URL 或库内路径）、8 个命名底色；`action` 真执行，支持 `open-doc:` / `open-url:` / `command:` 三种前缀，外部走系统打开、库内路径跳转、`command:` 走命令面板的 `cmd:` 动作；非法链接或未知动作在弹层红字提示并把「执行动作」置灰，不静默失败。
- **B12 内嵌数据表块**：围栏 ```` ```datatable ````，首行可选 `src:` 指定库内相对路径，其余内联 CSV；围栏内可直接改单元格、加行、删行——`src:` 源写回 CSV/SQLite（原子写 + 快照），内联 CSV 回填围栏正文；列增删仍在完整数据表视图里做。CSV 解析复用 `internal/datatable`。
- **B13 行内文字色与高亮**：15 个命名色 + 自定义 `#rrggbb` 输入框（非法值拒绝并提示）+ 高亮 8 个预设 + 清除；DocxXML 映射 run 的 `text-color` / `background-color`，Markdown 承载 `<span style>` / `<mark>`。
- **B14 脚注**：`[^1]` / `[^1]: …` 原样往返、DocxXML `<footnote-ref>` 往返；阅读与 HTML 视图里引用渲染为上标，点击跳到对应定义段，定义缺失时降级为不可点。定性结论是 Quiet 也只做到「引用 + 定义保留、上标、点击跳转」，没有文末脚注区聚合（定义行就地以 caption 样式显示），Gedit 对齐同一水平、**不做文末聚合**。Quiet 证据见 `docs/MARKDOWN-INPUT.md`。
- **B16 Markdown 自动排版与 `/` 插入菜单**：行首输入 `# `…`###### `、`- `、`1. `、`> `、`[] ` 自动规范化；第三个反引号把独行围栏补成代码块骨架并弹出语言选择（常用语言 + 自由输入）写进围栏首行；行首 `/` 弹出可搜索插入面板。包裹型标记（`**`、`*`、反引号、`~~`）支持实时配对与解包，`⌘B` / `⌘I` 同效，选区首尾空白留在标记之外、内层嵌套保留。规则是 soft 的：只重写行首标记与选区包裹，不动其他已输入内容，不在行中触发。插入清单与命令面板同源，只有一份数据。
- **B17 有序列表编号**：DocxXML `<ol numbering="seq|seq_auto" start="N">`，Markdown 经 `<!-- gedit:ol numbering="..." start="..." -->` 承载；GUI「列表编号」弹层给「续号（`seq_auto`）/ 新列表（重置为 1）/ 起始值 `start=N`」三个入口；覆盖固定起始、续号、中间插入后整列重算、跨列表段落重置。

相关文档：`docs/BLOCKS-AUX.md`、`docs/MARKDOWN-INPUT.md`。截图：`aux-sub-page-list.png`、`aux-datatable.png`、`aux-special-blocks.png`、`aux-slash-menu.png`。

## 三、导航与面板（F02 / F05 / E05 / E08 / E10 / P10 / R01）

- **F02 多顶层文件夹并排**：库选择弹层支持挂载外部文件夹、上移/下移、拖拽排序、改名、卸载；每个顶层文件夹在侧栏成为独立分区；点击非活动根即切换。旧单库配置自动作为唯一根加载。
- **F05 拖拽移动**：笔记行、文件夹行、文档树节点与搜索结果行都可拖；悬停 500ms 展开；非法/只读目标拒绝高亮；**支持跨顶层文件夹移动**（`rename` 失败回退为拷贝 + 大小/SHA-256 校验 + 删源），撤销能把文档搬回原库，评论 sidecar 与置顶记录跟着一起走；同名文件夹冲突与拖进自身子树被拒。移动后状态栏给「撤销移动」，焦点不在编辑器时 `⌘Z` 走文件操作撤销。撤销栈是 LIFO，每次撤销还原最近一次操作、可连续撤销。
- **E05 搜索元信息与筛选**：结果行显示标签、所属文件夹、相对改动时间；筛选条支持标签/文件夹/时间窗口组合（AND）。CLI `gedit search <kw> --tag --folder --since today|7|30|any --json`。标签是逗号分隔文本输入，文件夹按直接父目录匹配、不递归。
- **E08 子文档面板与新建子文档**：阅读视图末尾列出直接子文档，一键新建并打开。父子关系由 wiki 链接推断，不是显式父子 ID；父文档改名不会回写子文档链接。
- **E10 大纲位置与隐藏**：显示/隐藏、左/右持久化到库偏好，重启保持；CLI `gedit prefs set outlineVisible/outlineSide`。
- **P10 属性面板区块开关**：宽度、阅读设置、引用、大纲、信息行五项独立开关，逐项持久化并注册到 CLI。`panelOutline` 门控的是全局大纲面板，`panelWidth`/`panelReading` 门控外观面板对应区块。
- **R01 范围评论**：选中文本新建评论时记录起止块与字符偏移；解决态不计入未解决徽章；线程内可「转待办 / 转内容」；偏移按 rune 计算，块哈希命中优先、引文子串次之、否则标 Orphan。评论正文支持 GUI 内联编辑（与 CLI 共用同一写路径，保留 `edited` 时间戳，非本人编辑被拒）；CLI `comment add` 新增 `--start-block` / `--start-offset` / `--end-block` / `--end-offset` 直接建范围评论，非法偏移与块索引被拒。

相关文档：`docs/NAV-PANELS.md`。截图：`nav-roots-multi.png`、`nav-drag-undo.png`、`nav-search-filters.png`、`nav-child-panel.png`、`nav-outline-left.png`、`nav-panel-blocks.png`、`nav-comment-range.png`。

## 四、窗口与历史（W02 / W03 / W04 / W06 / W07 / H02 / H03 / H04）

- **W02 可编辑多分屏**：同窗口右分屏/下分屏，两个面板都可编辑。
- **W03 多窗口与几何恢复**：多窗口并存，窗口位置/尺寸/最大化状态在重启后恢复。
- **W04 快速笔记**：全局快捷键唤起小窗，可配目标文件夹、命名模板、是否清空附件。
- **W06 URL scheme**：`gedit://doc/<相对路径>` 打开库内文档；产出 `packaging/associations/` 下的 `.desktop` / `Info.plist.fragment.xml` / `.reg.template` 声明文件，不代用户执行系统注册。
- **W07 启动项**：开关 + 启动对账；无 appindicator 的 Linux 桌面全局快捷键注册失败时，改由命令面板/托盘入口触发并在界面明示。
- **H02 快照策略**：保留条数（默认 20 / 上限 30）、最小间隔、库预算；超预算淘汰并记 `.gedit/versions/.evictions.log`。背景维护类快照（Agent 备份、附件清理、数据表迁移、迁移备份目录）统一走同一个预算执行器，按来源排优先级先淘汰，日志里记 `source=`；设置面板给建议上限（32–200 MiB），库体积明显超建议值时状态栏提示一次，不自动改配置。
- **H03 版本操作**：版本命名标签、单版本删除、从版本另存副本。CLI `version label|named|delete|copy`。
- **H04 回收站保留**：1–30 天可配，到期自动彻底删除；`trash --older-than` 支持 dry-run，删除记 `.trash/purge.log`。

相关文档：`docs/WINDOWS-HISTORY.md`。截图：`screenshots/windows-history/01-h02…08-h04*.png`（8 张）。

## 五、CLI 与 Agent（X02 / X03 / X04 / X05 / X07 / X08）

- **X02 只读**：`blocks`、`links`、`path`、`info`、`check`；`outline --json` 带块序号锚点。
- **X03 写入**：`insert`、`replace`、`delete`、`move`、`set`、`rename`、`duplicate`、`pin`、`unpin`、`mkdir`。全部默认 dry-run，`--apply` 才落盘，落盘走原子写 + 快照。
- **X04 编辑周边**：`comment edit|export|import`、`version label|named`、`trash --older-than`、`props set|unset`、`format`、`replace-text`、`normalize`。
- **X05 导出与复用**：`export --format pdf|html|md|txt`、`template from`、`guide import`。PDF 依赖外部转换器，不在进程内排版。
- **X07 `gedit run`**：受限 CLI DSL，用于把一串命令写成脚本执行，**不是 JavaScript，无 QuickJS 或任何 JS 引擎依赖**。
- **X08 Agent**：`agent tools`、`agent history`、`agent run --context`，把选区/块的当前位置作为引用传给模型。

相关文档：`docs/CLI-0.3.md`、`docs/COMMENTS-CLI.md`。

## 六、导入（I03 / I05 / I10）

- **I03 思源数据库转数据表**：解析 `storage/av/*.json` 的字段定义与行条目，落成 `internal/datatable` 的数据表（SQLite 后端，CSV 回退）。text/number/date/checkbox/select 直接映射；mSelect/relation/rollup/url 等降级为文本并写入导入报告（`dataTables` / `degradedFields` / `missingAv`）。入口：GUI 思源导入菜单、`gedit import siyuan`。
- **I05 Logseq 与 iA Writer**：Logseq 处理 front matter、`TODO/DONE`、`[[双链]]` 保留、`((块引用))` 降级、层级列表、跳过 `logseq/` 配置；iA Writer 把 `.txt` 转 `.md` 并保留目录结构。入口：`import logseq` / `import iawriter` 与 GUI 菜单。
- **I10 HTML 富文本粘贴**：`internal/htmlpaste` 三个出口（结构化 / Markdown / DocxXML），`⌘V` 走 HTML 路径；源码编辑器右键菜单粘贴仍是纯文本。做的是通用 HTML 剪贴板解析，没有飞书/Lark 专有协议分支——从飞书复制过来的内容按普通 HTML 处理，能保留的结构受下面「已知限制」约束，与 Quiet 的逐项差距记在 `docs/IMPORT-P3.md`。

截图：`p3-import-siyuan-datatable.png`、`p3-import-logseq.png`、`p3-paste-rich-html.png`。

## 七、数据表（T01 / T02 / T03 / T05）

- **T01 类型收口**：10 类字段（含 0.3.0 新增的 note 笔记列）→ SQLite 亲和类型 / 值编码 / 空值语义的显式映射（`internal/datatable/storage.go`）；旧库走备份 + 事务重建的迁移，脏值原样保留，迁移幂等。
- **T02 表格视图**：单元格按类型给编辑器（文本、数字校验、日期、复选框、单选/多选、URL）；Tab / Shift-Tab / 方向键 / Enter 确认 / Esc 取消；增删行、改列名、加减列。内嵌数据表块可「打开完整数据表」后直接编辑；围栏按源表 CSV/SQLite 的 mtime 决定重读，改完数据表回到文档就能看到新数据，不必重开文档。
- **T03 多视图**：筛选（字段条件组合）、排序（多字段）、分组（可折叠）；看板、日历、甘特、表单四种视图，视图配置持久化在元数据 JSON 里。看板卡片可拖到另一列改分组（单选替换、多选追加去重、日期归一、拖到空列清空）；甘特条可拖动改期（整体平移保跨度、拖左右边缘改单侧、按天粒度、非法区间回弹不写回）。甘特条的依赖与进度展示未做。
- **T05 数据表 CLI**：`datatable list|show|rows|insert-row|update-cell|delete-row|add-col|add-field|rename-field|delete-field|reorder-field|set-view|migrate-schema|types`（`add-col` 与 `add-field`、`delete-field` 与 `delete-col` 同义），默认 dry-run、`--apply` 落盘、快照 + 原子写、`--json`。删字段前检查筛选/排序/分组/看板/日历/甘特等视图是否引用它，列出引用位置并拒绝，`--force` 才覆盖。

相关文档：`docs/DATATABLE.md`。截图：`p3-table-edit.png`、`p3-board.png`、`p3-calendar.png`、`p3-gantt.png`、`p3-form.png`。

## 八、设置与外观（Z06–Z10 / A02 / A03 / A05）

- **Z06 拼写波浪线**：编辑器内波浪线标注 + 语言选择 + front matter 开关。
- **Z07 Vim 体验**：可视模式 `v/V/gv`、搜索导航 `*` `#` `n` `N`、IME 切换友好处理；宏 `q{寄存器}` 录制 / `q` 停止 / `@{寄存器}` 与 `@@` 回放（寄存器 `a-z` 与 `"`）；`Ctrl-v` 可视块模式，块内 `d`/`c`/`y` 作用于矩形块；Normal 模式 `.` 重复上一次修改。块内 `I`/`A` 的跨行镜像插入与 `.` 重复 Insert 输入仍未做。
- **Z08 快捷键速查与自定义**：`⌘/` 打开速查面板；键位以文本描述符修改，落 `<库>/.gedit/keymap.json`。没有「按下一次键」的捕获式录入。
- **Z09 编辑行为开关收口**：范围标注、CJK 间距、源码编辑器自动计算等开关归位；0.3.0 新增的偏好键全部注册进 `gedit prefs get/set/--json`，并加了反射双向校验测试（Settings 字段 ↔ CLI 键表）防再漏。富文本侧的自动配对、退格回标题仍没有独立开关（沿用既有行为）。
- **Z10 排版设置**：页宽、正文字号、行高、段距、标题缩放，带实时预览。
- **A02 自定义 CSS 主题收口**：注释头元信息、深色两套变量、面板列表；查找顺序为配对 `name.dark.css` > inline `[data-theme="dark"]` > 浅色回退。
- **A03 字体**：搜索、收藏、近期（最近 8 个），落 `<库>/.gedit/fonts.json`。
- **A05 Emoji**：分类、搜索、最近、插入；`native` 风格显示字形、`text` 风格显示 `:shortcode:`，切换后阅读视图按渲染期转换，不改文档字节。

相关文档：`docs/SETTINGS-APPEARANCE.md`。截图：`z06-spell-marks.png`、`z07-vim-experience.png`、`z08-shortcuts.png`、`z09-behavior-switches.png`、`z10-typography-preview.png`、`a02-themes-list.png`、`a03-fonts-favorites.png`、`a05-emoji-picker.png`。

## 九、周边（X10 / Z01 / Z02 / Z03 / Z04）

- **X10 匿名统计**：默认关闭。独立 `<库>/.gedit/privacy.json`；事件白名单 9 类，非白名单事件直接拒绝入队；开关打开但 endpoint 为空时只写本地队列、绝不发包。CLI `privacy status|set`，GUI 在「隐私与更新」弹层。
- **Z01 更新管线**：清单 JSON schema、下载、大小校验、SHA-256、可选 ed25519 验签都是真实实现，测试覆盖校验和不符与签名不符；`scripts/make-update-manifest.sh` 生成清单，`cmd/gedit-update-sign` 供发布侧签名。GUI 在「有可用更新」时给「下载更新」按钮，复用 CLI 的下载 + 大小校验 + SHA-256 + ed25519 验签，校验或验签失败在写盘前返回、目标目录不落盘；`minOs` 真拦截，系统版本不满足时禁用下载并说明原因（系统版本源可注入，测试用 fake）。**内置公钥常量当前为空，发布包需填入；无真实更新服务器；不支持断点续传。**
- **Z02 崩溃报告**：默认关闭。报告落 `<库>/.gedit/crash/*.log`（版本/平台/OS/Arch/来源/panic/堆栈）；CLI 与 GUI 各挂全局 recover；`crash list|show|clear|set|test`。GUI 的报告列表未做。
- **Z03 开始指南导入**：CLI `guide import` 与 GUI 菜单共用 `agent.ImportGuide`，幂等、`--overwrite` 才重置；指南内容覆盖块、评论、CLI、MCP、备份、更新、隐私。库为空时的首启横幅未做。
- **Z04 Git 备份远程推送**：`backup git remote add` / `push [--remote --branch --dry-run]` / `status`；远程配置存 `<库>/.gedit/git-backup.json`；push 必须显式调用，快照提交不会自动推送；无 git 二进制时报错并建议改用 mirror；失败时保留 git 原始错误尾部。GUI 面板给「推送快照到远程」与领先/落后显示。

相关文档：`docs/PRIVACY-CRASH.md`、`docs/UPDATE.md`、`docs/SIYUAN-MCP-BACKUP.md`。截图：`x10-privacy.png`、`z01-update.png`、`z02-crash.png`、`z03-guide.png`、`z04-backup.png`。

## 工程与发布

- 每批交付的门禁固定 8 条并在合并后用 master 重跑：`gofmt -l .`（无输出）、`go vet ./...`、`go build ./...`、`go test ./... -count=1`（48 包全 ok）、`GOFLAGS=-p=1 go test -race ./... -count=1`（无 DATA RACE）、`GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build ./...`、`GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build ./...`、`bash scripts/smoke.sh`（`==> 冒烟通过`）。
- i18n 四语言（zh-Hans / en / ja / ar）键集一致，0.3.0 收口时各 857 键；键集与 `{{.占位符}}` 由 `internal/i18n/i18n_test.go` 与 `TestPrefsRegistryParity` 之类的一致性测试强制校验。
- 版本口径：`mygo.json` 与 `internal/appver/appver.go` 同步升到 `0.3.0`；MCP `ServerVersion` 改为引用 `appver.Version`，不再各处硬编码。
- 打包：`scripts/build-all.sh` 出 linux/amd64、linux/arm64、darwin/universal、windows/amd64 四套 GUI 产物；macOS 由发布者本机构建签名。
- **CLI 是独立二进制**：GUI 安装包不带 `gedit` 命令行，CLI 由 `go build ./cmd/gedit` 单独产出（`scripts/release.sh` 的做法）。0.3.0 随包另附 `gedit-cli-0.3.0-{linux-amd64,linux-arm64,darwin-arm64,darwin-amd64,windows-amd64}`，两者同名时请分目录放置或用别名（如 `gcli`）。
- 随包自检：`gedit-cli datatable types` 列出 10 类字段的 SQLite 亲和/存储/编码语义；`gedit-cli prefs get paragraphGap` 可读到 0.3.0 新增偏好键，说明 `prefs` 键表已与 `Settings` 对齐。

## 缺口收敛结果

缺口矩阵 130 项不变，0.2.2 → 0.3.0 的状态变化：

| 状态 | 0.2.2 | 0.3.0 | 变化 |
|---|---:|---:|---|
| 已有 | 58 | 104 | +46 |
| 部分 | 47 | 10 | −37 |
| 进行中 | 2 | 0 | −2 |
| 缺失 | 4 | 0 | −4 |
| 未确认 | 3 | 0 | −3 |
| 不做 | 10 | 10 | — |
| 暂缓 | 6 | 6 | — |

去掉「明确不做」10 项与「暂缓」6 项，可比对的 114 项里已有 104 项、部分 10 项。逐条状态与 `file:line` 证据见 `docs/quiet-gap.tsv` 与 `docs/QUIET-GAP.md` §17。

### 真没做的只剩这 10 项

| 编号 | 差在哪 | 为什么不做 / 取舍 |
|---|---|---|
| A06 | 界面语言 4/9：缺繁中、韩、西、法、土 | 缺的是词条翻译批次，框架/回退/切换持久化已通 |
| A07 | 只有语言级 RTL 根布局镜像，无行内 Bidi 段落方向与 caret 几何修正 | 编辑器渲染层没有暴露 Bidi 段落与字符偏移回调 |
| I03 | 思源 `relation` / `rollup` / `url` / `mSelect` 降级为文本并写进导入报告，不是真实关联/查找引用字段 | 思源数据库结构与数据表模型不对齐，先保内容不丢 |
| I10 | 粘贴只保留部分结构：结构化路径丢表格与图片，Markdown 出口丢颜色与下划线，DocxXML 出口不写颜色/对齐/callout/图片/hr，源码编辑器右键粘贴仍是纯文本 | 受 richtext 模型与各目标格式表达力限制；丢项在 `Stats.Limitations` 明示，不伪造保留 |
| T01 | note 笔记列已加；relation 仍是 `<csv>@<首列键值>` 弱引用，rollup/lookup 未做 | 查找引用与汇总属后续字段批次 |
| W06 | 只产出打包关联声明文件，安装时不执行系统注册 | 系统注册属安装器职责，App 内不篡改系统关联 |
| X07 | 没有 JS 引擎，脚本走受限 CLI DSL | 刻意不引入 JS 运行时，DSL 复用 CLI 的分发/dry-run/原子写语义 |
| X08 | 未接 Codex/Claude 外部模型，Agent 面板只有内置动作 + MCP 工具，位置引用经 `--context` 传入 | 外部模型连接属集成批次，本期闭合工具清单/历史/上下文 |
| Z07 | 宏、`Ctrl-v` 可视块、`.` 重复已有；块内 `I`/`A` 跨行镜像插入未落地，`.` 不重复 Insert 输入 | 需要 Buffer 段级编辑，属编辑器内核改造 |
| Z09 | 富文本自动配对与退格回标题无独立开关，部分开关只在源码编辑器生效 | 受 MyGo 无逐键钩子限制 |

## 已知限制

按条目归口，未做到的都在这里，不在正文里含糊：

- 块级：表格不编辑合并单元格的跨行跨列元数据（该部分仅 DocxXML 表格模型）；「本次加载」远程图仅当次会话有效、不落盘，占位块需选中后经属性弹层加载；Callout 与代码块的标题编辑走属性弹层，不是块内行内；表头开关只重命名 `td`/`th`，不重排 `<thead>/<tbody>` 分区。
- 导航：拖拽不支持跨顶层文件夹，撤销按 LIFO 每次还原一次操作（无批量撤销）；搜索标签是文本输入、文件夹按直接父目录匹配不递归；子文档关系由 wiki 链接推断，父文档改名不回写子文档链接；范围评论的偏移在复杂重排后不保证像素级还原。
- 窗口与历史：URL scheme 只产出关联声明文件，不执行系统注册；无 appindicator 的 Linux 上全局快捷键退化为命令面板/托盘；背景维护类快照不套库预算。
- CLI：`export --format pdf` 依赖外部转换器；`gedit run` 是受限 DSL，不是 JavaScript。
- 导入：I10 富文本粘贴只算部分——结构化路径不保留表格与图片，Markdown 出口丢颜色与下划线，DocxXML 出口不写颜色/对齐/callout/图片/hr，源码编辑器右键粘贴仍是纯文本。
- 数据表：看板不支持拖拽改分组；甘特条不支持拖拽改期/依赖/进度；单选/多选候选不强制；CSV 后端不做写入规范化。
- 设置与外观：Vim 块内 `I`/`A` 跨行镜像插入未落地、`.` 不重复 Insert 模式输入；快捷键无按键捕获录入；富文本侧自动配对与退格回标题仍无独立开关。
- Emoji：`text` 风格转换只覆盖阅读视图的 Markdown 渲染，源码编辑器与结构化 richtext 里已有字形没有逐 run 回退，代码围栏内未单独豁免。
- 拖拽：文件夹跨根移动不重映射其子文档的评论 sidecar 与置顶记录（与既有的文件夹改名行为一致）；单文档跨根移动是完整的。
- 数据表：内嵌围栏的列增删仍在完整数据表视图里做；甘特条不支持依赖与进度。
- 周边：更新管线无真实服务器、内置公钥待填、不支持断点续传；崩溃报告无 GUI 列表；指南导入无首启横幅；统计队列与崩溃报告无后台定时重试。
- 脚注：上标只在 HTML 导出与阅读视图生效（MyGo richtext 无上标属性，结构化编辑器内引用仍是普通 run）；只做 ref→def 跳转，def→ref 反向跳转未接线。
- 提醒：后台扫描只覆盖已加载/活动文档，未打开的标签页不扫；节流 60 秒。
- 按钮：`command:` 分派只覆盖命令面板的 `cmd:` 动作，`block:` 插入类不在分派内。
- 数据表：relation 仍是 `<csv>@<首列键值>` 弱引用，未升级为「目标表 id + 行 id」；rollup/lookup 未提供。
- 界面语言 4 种（zh-Hans / en / ja / ar），Quiet 为 9 种。
- 明确不做：画板/白板与 `.excalidraw`、LaTeX、Mermaid、分栏、无障碍专项、多人协作。
- 暂缓：I7 网络同步（v1/v2/v3）、I8 移动端（iPad/iPhone/Android）与 Web/wasm。

## 升级说明

- 0.2.2 → 0.3.0 无破坏性变更，Markdown 与 DocxXML 文件格式向后兼容：新增的块级元数据都写在 HTML 注释里，不认识注释的编辑器会忽略它们。
- 数据表首次打开会做一次 schema 迁移，自动备份原库后事务重建；`gedit datatable migrate-schema` 可手动触发。
- 新增偏好键缺省时回落默认值；大纲位置、属性面板区块开关、字体收藏、快捷键自定义分别在 `<库>/.gedit/` 下新建独立文件。
- 匿名统计与崩溃报告默认关闭，`privacy.json` 与 `.gedit/crash/` 只有显式开启后才产生内容。