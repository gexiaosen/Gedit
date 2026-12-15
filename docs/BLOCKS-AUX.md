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
| B09 | 倒计时 | `<countdown timing="date" date="2026-12-18" time="10:00" color="#FF8800">…</countdown>`；时长模式 `duration` / `start-time` | 附件块每次绘制按注入时钟重算剩余时间，按剩余粒度自适应刷新（>1 天每小时、1 天内每分钟、不足 1 小时每秒，结束后停止调度，不做高频轮询）；块颜色走 `color` 属性，命名色 + 自定义 hex 与 B13 同一套归一化；导出仍为静态纯文本倒计时行 | BlockMeta 附件，属性经 `specialAttrs` 白名单往返 |
| B10 | 提醒 | `<time expire-time="2026-12-16 09:00" is-whole-day="true" should-notify="true">…</time>` | 阅读视图为 `📅 标题`；导出退化为引用行 `> 📅 …` | BlockMeta 附件；打开文档时与运行期间每 60 秒节流扫描各检查一次，会话内同一目标只提醒一次；`should-notify=false` 只留状态栏标记、不发通知 |
| B11 | 按钮 | `<button action="open-doc:<rel> | open-url:<url> | command:<palette-id>" src="https://…" background-color="…">文案</button>` | 阅读视图 / 导出为 `[文案](目标)` 链接 | BlockMeta 附件；动作经 `ButtonAction` 分派为库内文档 / 外部 URL / 命令面板动作；未知动作置灰并在状态栏明示，不静默失败；颜色提供命名色选择 chips |
| B12 | 内嵌数据表 | `<datatable src="项目清单.csv" caption="…"><p>CSV 行</p>…</datatable>` | ` ```datatable ` 围栏：首行可选 `src: <库内相对路径>`，其余为内联 CSV | 围栏内单元格就地编辑、行增删：CSV / SQLite 源经 `internal/datatable` Store 原子写回（含快照与后端持久化），无 `src:` 的内联 CSV 写回围栏正文；越界、公式列 / 只读源、换行值等非法输入拒绝并提示 |
| B13 | 行内颜色 / 高亮 | `<span text-color="red" background-color="light-yellow">…</span>`；自定义色 `text-color="#2563eb"` | Markdown 内联 HTML：`<span style="color:#rrggbb">…</span>`、`<mark>…</mark>`；同时挂在 run 颜色标签上供读回 | run 属性 `Color` / `Background` + 颜色标签；编辑器内提供 hex 输入入口，`NormalizeColor` 补 `#`、展开 `#abc`、归一为小写 `#rrggbb`，非法输入拒绝并提示 |
| B14 | 脚注引用 / 定义 | 阅读视图内联 `[^id]` 渲染为上标 `<sup class="footnote-ref" id="fnref-…">`，定义行 `[^id]: body` 渲染 `<p id="fn-id" class="footnote-def">`；点击 ref 跳到定义段 | Markdown 原生脚注文本；定义缺失时引用降级为不可点、`Defined=false`，不丢弃 | 结构化编辑器内 ref 仍是普通 run（richtext 无上标属性） |
| B17 | 有序列表编号 | `<ol numbering="seq" start="3">` / `<ol numbering="seq_auto">` | Markdown 有序列表 + 注释 `<!-- gedit:ol numbering="seq_auto" start="3" -->` | 结构化编辑器保留列表标记；富块工具栏「列表编号」弹层：续号 / 新列表重置 1 / 起始值 `start=N`，写回 XML 或注释 |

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
- `ButtonAction(action, src)` → `ActionInternalDoc` / `ActionExternalURL` / `ActionCommand` /
  `ActionInvalid`：`open-doc:<rel>` 走库内文档，`open-url:<url>` 走外部链接，
  `command:<palette-id>` 对照命令面板 `cmd:` ID 校验后由命令面板动作执行；空 action 回退
  旧 `ButtonTarget`；其余为非法并带 reason，UI 置灰、状态栏明示。
- `NormalizeColor(input) (string, bool)`：命名色原样保留；hex 补 `#`、`#abc` 展开 `#aabbcc`、
  大写归一小写 `#rrggbb`；非法输入返回 `("", false)`，不写回 run。
- `ParseFootnotes(src)` → `Footnotes{ Refs, Defs }`：`FootnoteID` 校验引用 / 定义标识，
  `Defined(id)` 判断定义是否存在；缺定义的引用仍保留在 Refs 且 `Defined=false`（降级而非丢弃）。
- `OLCommentFormat` / `OLCommentParse`、`PatchOLMarkdown` / `PatchOLXML`：弹层改动写回
  Markdown 的 `gedit:ol` 注释，或改写 DocxXML 首个 `<ol>` 的 `numbering` / `start`。
- `ReminderDue(attrs, now)`、`ReminderTime`、`ReminderWholeDay`、`ReminderShouldNotify`：
  解析失败或缺目标时返回「未到期」，不 panic；全天提醒从目标日 00:00 起算。
- `CountdownStatus(n, now)`：返回剩余整天数、是否已过期、是否可用；时钟可注入
  （`docxml.SetNow`），测试不依赖真实墙钟。`CountdownRemaining(attrs, now)` 返回剩余
  展示文本、自适应刷新间隔与是否可用；`CountdownColor(attrs)` 返回归一化块颜色或空串。
- `DataBlock{ Src, Caption, Header, Rows }`：`ParseDataBlockText` 解析围栏正文，
  `ParseDataBlockNode` 解析 DocxXML 节点；CSV 解析复用 `internal/datatable.ParseCSV`，
  不新写表引擎。围栏内编辑走 `EditDataCell`（越界 / 换行值拒绝）、`AppendDataRow` /
  `RemoveDataRow`、`EncodeInlineCSV` 与 `PatchDataBlockFence`（回填第 N 个围栏正文，保留
  原有 `src:` 行）。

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
- 内嵌数据表围栏支持单元格就地编辑与行增删，写回 CSV / SQLite 源或内联围栏正文；
  列管理（增删列、字段类型、公式列配置）仍在完整数据表视图。
- 提醒通知优先走桌面通知；当前环境不支持或发送失败时退化为应用内状态栏提示，
  失败不 panic。后台扫描只覆盖当前已加载 / 活动文档，未打开的标签页不扫描；扫描
  节流 60 秒，不做高频轮询；会话内同一文档同一目标只提醒一次。
- 自定义 hex 颜色随 run 标签往返；命名色映射见 `internal/docxml/colors.go`。
  Markdown 导出的 `<span style>` / `<mark>` 回读到结构化编辑器时，以 DocxXML 的
  `text-color` / `background-color` 属性为准。
- 脚注上标仅在 HTML 导出 / 阅读视图生效；结构化编辑器（richtext）没有上标属性，
  ref 只是普通 run。只实现 ref → def 跳转，def → ref 反向跳转未接线（当前仅把 caret
  移到定义段定位）；不做文末脚注聚合。
- B17 在 Markdown 结构化保存路径可能丢失未跟踪的 `gedit:ol` 注释；DocxXML 富文本
  往返会把 ol 编号归一为列表标记（见下条）。
- `seq` / `seq_auto` 表达式在 DocxXML 源码路径完整保留；经过纯富文本往返时，起始
  编号会被规范为列表标记本身，表达式由 Markdown 注释承载。
- B11 `command:` 分派只覆盖命令面板的 `cmd:` 动作；`block:` 插入类项不在动作分派内。
- 分隔线在结构化编辑器中不插入（源码保留），列入 `/` 菜单但给出状态栏提示。

## 测试

- `internal/docxml/aux_test.go`：时钟注入倒计时（时间推进后剩余文本变化、刷新粒度分桶、
  结束后停止调度、颜色往返）、提醒到期 / 全天 / 坏数据、按钮目标分类、数据表解析与围栏
  内编辑（越界 / 换行值拒绝、行增删、CSV 往返、围栏正文回填）、seq 固定起始、seq_auto
  续号与插入重算、跨列表段落重置、颜色 hex 往返、辅助块 Markdown 导出。
- `blocks_aux_test.go`：自动前缀识别、插入清单与命令面板同源且无重复、围栏钩子注册、
  未知插入类型不 panic。
- 0.3.0 第二轮收口测试：`internal/richmeta/blocks_close_test.go`、
  `internal/docxml/blocks_close_test.go`、`internal/export/blocks_close_test.go`、
  `internal/i18n/locales_parity_test.go`、`cmd/gedit/prefs03_test.go`、主包
  `blocks_close_test.go`（提醒去重 / 通知关闭 / 未知命令 / 非法 hex / 脚注跳转）；
  截图证据在 `blocks_close_screenshot_test.go`，仅 `GEDIT_WRITE_SHOTS=1` 时写
  `testdata/screenshots/`，默认 skip 不进门禁。
