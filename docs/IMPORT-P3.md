# 导入工作包 P3（I03 思源数据库、I05 Logseq / iA Writer、I10 富文本粘贴）

本文说明 P3 三项能力的行为、与 Quiet v0.2.12 的对齐结论、以及如实列出的限制。
Quiet 源码只读核对路径：`/home/user/quiet-src-67c844c1`（`crates/core/src/paste.rs`）。

## I03 思源（SiYuan）数据库 → Gedit 数据表

### 来源与落点

- 思源工作空间里，attribute-view 数据库定义不在 `.sy` 文档块树内，而在
  `storage/av/<avID>.json`（思源笔记本目录下，或工作空间根的 `storage/av`）。
  `.sy` 文档中的 `NodeAttributeView` 块通过属性 `AttributeViewID` 引用它。
- 导入时扫描这些 `av/*.json`，解析字段定义（`keyValues[].key.{id,name,type}`）
  与行条目（`keyValues[].values[]`，按 `blockID` 对齐），按视图
  （`views[].table.columns/fields`、`rowIds/itemIds`）确定列顺序与行顺序；
  视图隐藏列被跳过，视图未列出的行按主（block）列补齐。
- 每个数据库写成一张 Gedit 数据表：`internal/datatable` 的 SQLite 后端
  （行与列定义写入表级 SQLite 库，CSV 作为只读回退副本保留），列定义与
  选项写入 `.gedit/datatable/<sha16>.json`。结果可在 GUI 数据表视图打开，
  也能被 CLI `table list` / `ls` 列出。

### 字段类型映射

| 思源字段类型 | Gedit 列类型 | 说明 |
| --- | --- | --- |
| text / block / template / location | 文本 | block 单元格优先取内容，空内容回链导入文档标题 |
| number | 数字 | 空值按思源 `isNotEmpty` 规则留空；`formattedContent` 优先 |
| date / created / updated | 日期 | 时间戳格式化为 `YYYY-MM-DD` 或 `YYYY-MM-DD HH:MM`；区间带 ` → ` |
| checkbox | 复选框 | `☑` / `☐`，缺省为 `☐` |
| select | 单选 | 选项从单元格值收集去重 |
| mSelect | 单选（降级） | Gedit 无多选列：选项保留，多个取值以 `, ` 合并进一个单元格；报告列出 |
| relation | 文本（降级） | 关联指向另一张思源数据库，无法解析为 Gedit 文档关系；单元格保留文档标题文本；报告列出 |
| rollup / mAsset / url / 未知新类型 | 文本（降级） | 取值取内容或名称；报告列出 |

导入报告（Markdown 与 CLI JSON）新增：`dataTables`（相对路径、列数、行数、
后端）、`degradedFields`（降级的思源字段类型）、`missingAv`（被引用但定义
文件缺失的数据库 ID）。

### 入口

- GUI：现有「思源笔记…」导入菜单项，数据库随文档一并导入，无需额外操作。
- CLI：`gedit import siyuan <工作空间> --dest <库> [--dry-run|--apply]`。

### 限制

- 思源视图的分组、排序、筛选、看板/画廊布局不导入；Gedit 数据表视图定义
  另行保存。
- 货币、公式、进度条等思源列内的格式化信息不保留为列类型。
- 关联列无法解析为 Gedit `relation` 单元格（`文档.csv@行键`），降级为文本。
- 附件（mAsset）只保留名称/文本，不复制为库内附件。

## I05 Logseq 与 iA Writer 导入

与现有 Markdown 导入共用 `internal/importer` 的目录保留、附件归置 `.assets`、
冲突改名不覆盖等行为；只在文档内容与扩展名上做来源相关处理。

### Logseq（`pages/*.md`、`journals/*.md`）

- 文档顶部连续的 `property:: value` 行转为 YAML front matter（`---` 包裹）；
  第一条非属性行起即停止识别，正文内的同名行保持原样。
- `- TODO / DOING / NOW / WAITING / IN PROGRESS / LATER` → `- [ ]` 复选框，
  任务标记词保留；`- DONE / CANCELLED / CANCELED` → `- [x]`。
- `[[页面]]`、`[[页面|别名]]` 内部链接原样保留（与 Obsidian 双链同一约定：
  目标解析依赖库内文档路径，跨库重命名不自动跟随）。
- `((block-id "标注"))` 降级为标注文本；无标注的裸 `((block-id))` 移除。
- `- ` 层级列表原样保留为 Markdown 嵌套列表；`#tag` 保留。
- `logseq/` 配置目录记入 Skipped，不复制。

### iA Writer（`.txt` / `.md`）

- `.txt` 笔记落地为 `.md`（内容与 `#tag` 原样保留），目录结构保留。
- 未识别为 Obsidian / Logseq、且目录内存在 `.txt` 笔记的文件夹，自动按
  iA Writer 来源识别；也可在 GUI 菜单或 CLI 显式指定。

### 入口

- GUI：导入菜单新增「Logseq 目录」「iA Writer 目录」两项。
- CLI：
  - `gedit import logseq <目录> --dest <库>`
  - `gedit import iawriter <目录> --dest <库>`

### 限制

- Logseq 的白名单/黑名单查询、任务优先级 `#A`、页面嵌入块、引用块的反向
  链接不解析；块引用降级后不可再跳回原块。
- iA Writer 的文库元数据（自定义样式、模板）不导入。

## I10 富文本粘贴结构保留

### Quiet v0.2.12 实际保留了什么（只读核对证据）

入口 `html_to_blocks`：`crates/core/src/paste.rs:8`。按节点分发到块与行内标记，
结论与行号如下：

| 结构 | Quiet 行为 | 证据（`crates/core/src/paste.rs`） |
| --- | --- | --- |
| 标题 h1–h6 | 保留为标题块 | `paste.rs:564` |
| 无序列表 / 有序列表 / menu / li | 保留，含 Word 列表层级 | `paste.rs:583`、`paste.rs:585`、`paste.rs:587`；Word 层级 `paste.rs:303` |
| 引用块 blockquote | 保留 | `paste.rs:591` |
| 代码块 pre（代码） / 编辑器 div | 保留为代码块 | `paste.rs:601`、`paste.rs:606`、`paste.rs:619`、`paste.rs:628` |
| 表格 table | 保留为表格块 | `paste.rs:632`；表格构造 `paste.rs:1195` |
| 图片 img | 保留为图片块 | `paste.rs:556` |
| 分隔线 hr | 保留 | `paste.rs:560` |
| 加粗 b / strong | 保留 | `paste.rs:332` |
| 斜体 i / em / cite / dfn / var | 保留 | `paste.rs:333` |
| 下划线 u / ins | 保留 | `paste.rs:334` |
| 删除线 s / strike / del | 保留 | `paste.rs:335` |
| 行内代码 code / kbd / samp / tt | 保留 | `paste.rs:336` |
| 链接 a[href] | 保留，链接合法性校验 | `paste.rs:339` |
| 文字颜色 color | 保留（调色板或自定义色） | `paste.rs:363`、`paste.rs:364` |
| 高亮背景 background-color | 保留 | `paste.rs:368`、`paste.rs:369` |
| 上标 / 下标 sup / sub | 保留为括号包裹文本 | `paste.rs:548` |
| 软换行 br | 段内换行 | `paste.rs:543` |
| 对齐 text-align / align | 保留 | `paste.rs:316` |
| 高亮块 callout / markdown-alert | 保留为 callout 块 | `paste.rs:656`、`paste.rs:660` |
| 纯文本 Markdown 重新解析 | 剪贴板无 HTML 时按 Markdown 解析 | `paste.rs:87` |

Quiet **没有**做的：表格单元格内的复杂嵌套布局、外部图片自动下载入库、
SVG/公式、LaTeX/Mermaid 渲染（本包同样不做，见全局不做清单）。

### Gedit 实现的两条路径

- **结构化编辑器（richtext 文档）**：剪贴板存在 HTML 表示时，用
  `internal/htmlpaste` 解析进编辑器的 richtext 模型（标题层级、列表、引用、
  代码块、加粗 / 斜体 / 删除线 / 行内代码 / 链接 / 颜色由模型段落与行内属性
  承载）；无 HTML 时回退编辑器默认纯文本粘贴；开启「粘贴为纯文本」偏好时
  仍走原纯文本路径。
- **源码编辑器**：
  - Markdown 源码缓冲区：HTML 转 GFM（标题、嵌套列表、引用、代码块、表格、
    行内加粗 / 斜体 / 删除线 / 行内代码 / 链接、图片语法），`⌘V` 在光标处插入。
  - DocxXML 源码缓冲区：HTML 转 DocxXML 块片段（`h1–h6`、`p`、`ul/ol/li`、
    `blockquote`、`pre><code`、`table/thead/tbody/tr/th/td`，行内 `b/em/s/u/code/a`）。

### 与 Quiet 的差距（如实限制）

| 结构 | 结构化编辑器 | Markdown 源码 | XML 源码 |
| --- | --- | --- | --- |
| 标题 / 列表 / 引用 / 代码块 | 保留 | 保留 | 保留 |
| 加粗 / 斜体 / 删除线 / 行内代码 / 链接 | 保留 | 保留 | 保留 |
| 下划线 | 模型保留；XML 片段保留 `<u>` | 不保留（Markdown 无对应语法） | 保留 |
| 文字颜色 / 高亮 | 模型保留（解析 CSS `color`） | 不保留 | 不写入片段 |
| 表格 | **不保留**：单元格文本展开为段落，无表格块 | GFM 表格 | DocxXML 表格片段 |
| 图片 | 不写入结构化文档 | Markdown 图片语法（链接，不下载） | 不进入 XML 片段 |
| 分隔线 / 对齐 / callout | 不保留 | `---` 保留；对齐 / callout 不保留 | 不写入片段 |
| 上标 / 下标 | 不专门处理（降为普通文本） | 不保留 | 不保留 |

补充限制：

- 源码编辑器的菜单「粘贴」不经过快捷键拦截，仍为编辑器默认纯文本粘贴；
  结构保留走 `⌘V` 快捷键路径。
- XML 片段按块元素输出；光标不在块边界时，插入后可能需要手工整理标签。
- 剪贴板图片仍走现有图片粘贴路径，HTML 中的 `<img>` 不下载为库内附件。

## 不做项（与 P3 范围一致）

网络同步、移动端 / Web、LaTeX / Mermaid 渲染、多人协作，均不在本包内。
