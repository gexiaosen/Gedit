# 辅助块与行内样式（B08–B13、B17）

目标版本：0.3.0　分支：`feat/blocks-aux`

本文档记录本批次补齐的辅助块（sub-page-list、countdown、reminder、button、
embedded data table）、行内文字色 / 高亮底色，以及有序列表自动编号（seq / seq_auto）
的数据结构、Markdown 承载方式与已知限制。脚注（B14）与 Markdown 自动排版 / `/`
插入菜单（B16）的定性结论见 [MARKDOWN-INPUT.md](MARKDOWN-INPUT.md)。

## 块清单

| 编号 | 块 | DocxXML 元素 | Markdown 承载 | 结构化编辑器中的形态 |
| --- | --- | --- | --- | --- |
| B08 | 子页面列表 | `<sub-page-list title="…"/>` | 阅读视图与导出统一为 ` ```sub-page-list ` 空围栏；Markdown 导出退化为注释 `<!-- gedit:sub-page-list 子页面列表 -->` | BlockMeta 附件，标签「子页面列表」 |
| B09 | 倒计时 | `<countdown timing="date" date="2026-12-18" time="10:00">…</countdown>`；时长模式 `duration` / `start-time` | 阅读视图输出剩余时间文本；导出为纯文本倒计时行，不挂实时定时器 | BlockMeta 附件，属性经 `specialAttrs` 白名单往返 |
| B10 | 提醒 | `<time expire-time="2026-12-16 09:00" is-whole-day="true" should-notify="true">…</time>` | 阅读视图为 `📅 标题`；导出退化为引用行 `> 📅 …` | BlockMeta 附件；到期评估在打开文档时进行，会话内只提醒一次 |
| B11 | 按钮 | `<button src="https://…" background-color="…">文案</button>` | 阅读视图 / 导出为 `[文案](目标)` 链接 | BlockMeta 附件；目标经 `ButtonTarget` 分类为 external / internal / invalid |
| B12 | 内嵌数据表 | `<datatable src="项目清单.csv" caption="…"><p>CSV 行</p>…</datatable>` | ` ```datatable ` 围栏：首行可选 `src: <库内相对路径>`，其余为内联 CSV | BlockMeta 附件；只读表格视图，可点开完整数据表 |
| B13 | 行内颜色 / 高亮 | `<span text-color="red" background-color="light-yellow">…</span>`；自定义色 `text-color="#2563eb"` | Markdown 内联 HTML：`<span style="color:#rrggbb">…</span>`、`<mark>…</mark>`；同时挂在 run 颜色标签上供读回 | run 属性 `Color` / `Background` + 颜色标签 |
| B17 | 有序列表编号 | `<ol numbering="seq" start="3">` / `<ol numbering="seq_auto">` | Markdown 有序列表 + 注释 `<!-- gedit:ol numbering="seq_auto" start="3" -->` | 结构化编辑器保留列表标记；编号表达式随 DocxXML 源码往返 |

## 数据结构（`internal/docxml`）

- `BlockMeta`（`internal/docxml/blocks.go`）：附件携带 `Kind`、`Attrs`、`Order`、`Text`，
  写回时按源属性顺序重建元素；未设置的属性不会再次出现。
- `ListNumbering{ Mode, Start }`（`internal/docxml/aux.go`）：`Mode` 为 `""`、`"seq"`、
  `"seq_auto"`。`Numbers(count, prevLast, prevActive)` 返回每项显示编号：
  - `seq`：从 `Start`（缺省 1）递增；
  - `seq_auto`：上一列表处于活动状态时从 `prevLast+1` 续号，否则从 1 开始；
  - 列表之间插入新项后，整列从头重算，邻居编号保持连续；段落等非列表块会清除
    `prevActive`，跨列表自动重置。
- `ButtonTarget(src)` → `external` / `internal` / `invalid`：`http(s)/mailto/tel/ftp`
  为外部；无 scheme 的库内相对路径为内部；空、含空白、未知 scheme（如 `javascript:`）
  为非法。
- `ReminderDue(attrs, now)`、`ReminderTime`、`ReminderWholeDay`、`ReminderShouldNotify`：
  解析失败或缺目标时返回「未到期」，不 panic；全天提醒从目标日 00:00 起算。
- `CountdownStatus(n, now)`：返回剩余整天数、是否已过期、是否可用；时钟可注入
  （`docxml.SetNow`），测试不依赖真实墙钟。
- `DataBlock{ Src, Caption, Header, Rows }`：`ParseDataBlockText` 解析围栏正文，
  `ParseDataBlockNode` 解析 DocxXML 节点；CSV 解析复用 `internal/datatable.ParseCSV`，
  不新写表引擎。

## Markdown 承载约定

1. 围栏语言与现有 `query` 块一致：阅读视图经 `markdown.Options.Code` 钩子按语言渲染；
   导出 / 复制走 `internal/docxml` 的 Markdown 写出。
2. 无法被 GFM 原生表达的属性落在 HTML 注释里，注释格式：
   - 子页面列表：`<!-- gedit:sub-page-list 子页面列表 -->`
   - 有序列表编号：`<!-- gedit:ol numbering="seq_auto" start="3" -->`
3. `gedit cat` 默认输出仍是合法 GFM：围栏、注释、`<mark>`、`<span style=...>` 都在
   GFM 允许范围内；非法目标链接不会出现在可点击地址里。
4. 结构化编辑器不认识的块整体作为源码保留（`RawBlock`），逐字节写回，不丢属性。

## 已知限制

- 子页面列表的子项在查看时按当前库目录解析，不把目录关系固化进文档；文档被移动
  后列表随位置变化。
- 内嵌数据表支持库内 `.csv` / 数据表引用与内联 CSV；完整编辑仍在数据表视图，围栏
  视图只读。
- 提醒通知优先走桌面通知；当前环境不支持或发送失败时退化为应用内状态栏提示，
  失败不 panic。提醒只在本次会话内、同一文档同一目标触发一次。
- 自定义 hex 颜色随 run 标签往返；命名色映射见 `internal/docxml/colors.go`。
  Markdown 导出的 `<span style>` / `<mark>` 回读到结构化编辑器时，以 DocxXML 的
  `text-color` / `background-color` 属性为准。
- `seq` / `seq_auto` 表达式在 DocxXML 源码路径完整保留；经过纯富文本往返时，起始
  编号会被规范为列表标记本身，表达式由 Markdown 注释承载。
- 分隔线在结构化编辑器中不插入（源码保留），列入 `/` 菜单但给出状态栏提示。

## 测试

- `internal/docxml/aux_test.go`：时钟注入倒计时、提醒到期 / 全天 / 坏数据、按钮目标
  分类、数据表解析、seq 固定起始、seq_auto 续号与插入重算、跨列表段落重置、颜色
  hex 往返、辅助块 Markdown 导出。
- `blocks_aux_test.go`：自动前缀识别、插入清单与命令面板同源且无重复、围栏钩子注册、
  未知插入类型不 panic。
