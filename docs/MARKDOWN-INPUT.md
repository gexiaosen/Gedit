# Markdown 输入体验与定性结论（B14、B16）

目标版本：0.3.0　分支：`feat/blocks-aux`

参考的 Quiet 源码为只读快照：`/home/user/quiet-src-67c844c1`（v0.2.12）。下文每条
定性结论都附 Quiet 源码 `文件:行号` 作为依据；Gedit 的实现位置一并标注。

## 1. 自动排版（源码编辑器，soft 规则）

在源码编辑器（Markdown / DocxXML 源码）行首输入以下标记加空格时，自动补全为规范
前缀；规则是 soft 的：只重写标记本身，不改动用户已经输入的后续内容，不在行中触发。

| 输入标记 | 规范化结果 | 说明 |
| --- | --- | --- |
| `#` … `######` | `# ` … `###### ` | 标题前缀 |
| `-`、`*` | `- ` | 无序列表前缀 |
| `[]`、`[ ]` | `- [ ] ` | 待办项前缀 |
| `1.` | `1. ` | 有序列表前缀 |
| `>` | `> ` | 引用前缀 |
| ` ``` ` | ` ``` ` 空行 ` ``` ` | 独立代码块骨架，光标停在两个围栏之间 |

- 实现：`markdown_input.go` 的 `FormatPrefix`（前缀纯函数，可单测）、`autoFenceCode`
  （围栏骨架钩子，`IsLoneFence` 判定行内是否只有围栏标记）与 `autoFormatSpace`
  （编辑器钩子，只在 caret 位于行首前缀之后时生效）。

### 1.1 包裹型标记配对（B16）

选中文字后按 `⌘B`（加粗 `**`）、`⌘I`（斜体 `*`），或直接用 `` ` ``（行内代码）、
`~~`（删除线）标记，选区在包裹与解包之间切换：

- 选区首尾的空白留在标记对之外；已被同一对标记包裹的选区解包，只剥外层一对；
- 内层已有的其他标记在嵌套包裹时保留不动；空选区在 caret 两侧插入标记对；
- 纯函数 `ApplyWrap(buf, anchor, caret, marker)` 返回新缓冲与内层选区，钩子
  `wrapSelection` 接在 `srcInput` 的 `⌘B` / `⌘I` 上。

### 1.2 围栏语言选择（B16）

第三反引号生成围栏骨架后弹出语言小列表：常用语言一键选择，也可自由输入；选中后写入
围栏第一行（已有 info 字符串被替换）。空、含空格或超长语言名拒绝。纯函数
`InsertFenceLanguage(buf, caret, lang)` 定位 caret 所在 / 上一行围栏并写入语言。

## 2. `/` 插入菜单

行首输入 `/` 弹出可搜索的命令面板，回车插入对应块。菜单条目与现有命令面板
（`palette.go`）复用同一份清单：`commandItems()` 在应用命令之外追加 `insertItems()`，
`insertCatalog()` 是唯一目录；面板模式 `paletteInsert` 列出的也是同一个
`insertItems()` 切片，不存在第二份块清单。

目录：Callout 提示块、倒计时、提醒、按钮、子页面列表、内嵌数据表、待办项、代码块、
图片、分隔线（分隔线仅源码保留，插入时给出状态栏提示）。

- 实现：`blocks_aux.go` 的 `insertCatalog` / `insertItems` / `runInsert`；触发钩子在
  `app.go` 的 `srcInput` 中调用 `slashAtLineStart`。
- 测试：`blocks_aux_test.go` 校验插入条目与面板命令一一对应、ID 不重复。

## 3. B14 脚注（Footnote）定性结论

### Quiet 源码核实

Quiet **实现了脚注引用与定义的保留、上标显示和点击跳转**，但**没有把文末注释聚合为
独立脚注区**：定义行始终作为普通段落就地保留，仅用 caption 样式区分。

证据（`文件:行号`，相对 `/home/user/quiet-src-67c844c1`）：

- 引用序列化与解析：`crates/core/src/docxml.rs:835` 输出 `<footnote-ref id="…"/>`；
  `crates/core/src/docxml.rs:883` 从 `id` 属性解析回引用。
- Markdown 读写：`crates/core/src/markdown.rs:2002` 引用写回 `[^id]`；
  `crates/core/src/markdown.rs:2475` 起的测试覆盖 `[^1]` 引用与 `[^1]: …` 定义行原样
  往返；`crates/core/src/markdown.rs:2479` 识别定义行；`crates/core/src/markdown.rs:2484`
  定义仍是独立块，未被收集进文末区域。
- 定义查找与跳转：`crates/core/src/editor/core.rs:1463` `footnote_at`、
  `crates/core/src/editor/core.rs:1468` `footnote_def`；`src/editor/button.rs:244` 点击引用、
  `src/editor/button.rs:272` `jump_to_footnote` 展开并跳到定义行。
- 定义行样式：`src/editor/render.rs:2349`、`src/editor/render.rs:2354` 仅把定义行设为
  caption 颜色与字号，没有文末脚注区组件。
- 词法：`crates/core/src/paste.rs:2778` `footnote_ref`、`crates/core/src/paste.rs:2786`
  `footnote_def`。

### Gedit 取舍

- 保留 `[^1]` 引用与 `[^1]: …` 定义行原样往返；DocxXML 映射保留
  `<footnote-ref id="…"/>`（`internal/docxml/docxml.go` 的 inline 脚注分支）。
- **不实现文末脚注区聚合渲染**：这一半 Quiet 也未做，Gedit 不假装实现；在缺口矩阵中
  定性为「与 Quiet 对齐：引用 / 定义保留 + DocxXML 映射，文末聚合未确认、暂不做」。

## 4. B16 Markdown 自动排版与 `/` 插入菜单定性结论

### Quiet 源码核实

Quiet **两者都有**：

- `/` 插入菜单：`src/editor/menus.rs:1` 静态菜单数据（条目 + 搜索关键词）；
  `src/editor/menus.rs:316` `filter_slash` 前缀 / 包含排序；`src/editor/button.rs:126`
  斜杠 /「+」菜单的类型子菜单；`src/editor/button.rs:391` 关闭时清空 `self.slash`；
  `src/editor/button.rs:664` `run_slash_button` 执行插入；`src/settings.rs:274`
  `insert_menu` 菜单样式偏好。
- Markdown 快捷输入：`src/settings.rs:320` `md_shortcuts`（`# `、`- `、`> `、` ``` `、
  `**x**` 等输入即转块 / 标记，默认开）；`crates/core/src/editor/core.rs:534`、
  `crates/core/src/editor/core.rs:546` Typing 默认开启；`core.rs:3806`、`core.rs:3811`
  触发 `markdown_block_trigger`；`core.rs:3846` 守卫（非选区、不在表格内等）；
  `src/editor/view.rs:2521` 空格输入钩子 `on_space_cjk`。

### Gedit 取舍

- 本次补齐等价能力：行首 soft 前缀自动补全 + `/` 可搜索插入面板；命令清单与命令面板
  同源。
- 差异：Quiet 在富文本输入时把前缀直接转成块；Gedit 结构化编辑器通过插入动作落块，
  源码编辑器保留 Markdown 前缀，因此行为路径不同但覆盖同一组输入意图。
- 包裹型标记配对与围栏语言选择本次已补齐（见 §1.1 / §1.2）；剩余差异：Quiet 在富文本
  输入时即时转块，Gedit 源码编辑器保留 Markdown 标记。

## 5. B17 编号表达式（补充）

Quiet 模型：`crates/core/src/model.rs:787` 标题 `seq_auto`、
`crates/core/src/model.rs:789` 有序列表 `Ordered { seq: Option<u32> }`；
`src/editor/numbering.rs:1` 编号菜单提供「继续之前的编号 / 开始新列表 / 修改编号值」。
Gedit 对应实现见 [BLOCKS-AUX.md](BLOCKS-AUX.md) 的 B17 与 `ListNumbering`。
