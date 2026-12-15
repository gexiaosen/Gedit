# Gedit CLI 0.3.0

版本目标：**0.3.0**。本版只补 CLI 与 `internal/agent` 层，不碰 GUI 渲染。命令与 GUI 共用同一套内部包（扫描、链接、大纲、快照、原子写、评论、导出、Agent 注册表）。

## 约定

- 全局参数（沿用 0.2.x）：`--library <库根目录>`、`--json`、`--lang <zh-Hans|en|ja|ar>`。
- 退出码：`0` 成功；`1` 业务错误（文档不存在、未命中、写盘失败、权限失败等）；`2` 参数错误（缺参数、非法参数、未知子命令、`--apply` 与 `--dry-run` 同时指定）。
- **写入语义**：`insert/replace/delete/move/set/rename/duplicate/pin/unpin/mkdir/props set|unset/normalize/replace-text` 默认 **dry-run**，只打印计划与行级 hunk；加 `--apply` 才落盘。落盘走既有 `safety.WriteFileAtomic` 原子写，并在文档已有内容时先留版本快照（上限 20 份）。`--dry-run` 可显式预览；`--apply` 与 `--dry-run` 互斥，同时给出退出码 2。
- `comment import` 默认只预览导入条数，`--apply` 才替换评论；其余评论子命令沿用 0.2.x 的直接写入与 `--yes` 确认约定。
- 路径安全：所有文档/目录参数必须留在库根目录内；绝对路径、`..` 段被拒绝（退出码 2 或 1，见各命令）。
- i18n：0.3.0 新增 21 个 key（20 条 `cli.help.*` + `ap.contextRef`），`zh-Hans / en / ja / ar` 各 629 key（基线 608），四语言键集与占位符一致。

## X02 只读命令

| 命令 | 说明 | 主要参数 |
| --- | --- | --- |
| `blocks <doc>` | 列出 CLI 块：序号、类型、标题、行号、字符偏移（正文内 rune 偏移，0 起）、锚点哈希 | `--json` |
| `links <doc>` | 出链 / 入链 / 坏链；每条出链带 `resolved` 与解析到的 `rel` | `--json` |
| `path <doc>` | 只打印绝对路径（等价 `open`，不打开 GUI） | `--json` |
| `info <doc>` | 字数、CJK/拉丁词、段落、块数、标签、别名、版本数、最后修改时间、字符数 | `--json` |
| `check [--fix]` | 体检：坏链、重复标题锚点、未引用附件、未闭合 front matter | `--fix`、`--json` |
| `outline <doc>` | 0.3.0 增强：`--json` 行带 `blockIndex`（对应 `blocks` 序号，找不到为 -1）与 `anchor` 哈希 | `--json` |

`check` 退出码：库内无问题 `0`；仍有问题 `1`；参数错误 `2`。`--fix` 只自动清理未引用附件（移入附件回收站，可 `attachments undo` 撤销）；坏链、重复锚点、front matter 问题需人工确认，`--fix` 后仍存在则退出码仍为 1。

`blocks` 的类型：`heading1`…`heading6`、`code`、`list`、`quote`、`paragraph`。锚点哈希是 FNV-1a 32 位、8 位十六进制，基于标题 slug + 类型；它是 CLI 本地标识，不是 GUI 块 id，也不是 wiki 链接锚点。

## X03 写入命令（默认 dry-run，`--apply` 落盘）

| 命令 | 说明 | 参数 |
| --- | --- | --- |
| `insert <doc> --at <序号|end> --text <文本> \| --file <文件>` | 在指定块前插入新块；`--at` 为 0 起块序号或 `end` | `--apply`、`--json` |
| `replace <doc> --old <旧> --new <新> [--all] [--regex]` | 文本替换；默认第一处，`--all` 全部；`--regex` 把 `--old` 当 Go 正则 | `--apply`、`--json` |
| `delete <doc> --block <序号>` | 删除 Markdown 指定块 | `--apply`、`--json` |
| `move <doc> --block <序号> --to <序号>` | 移动块到目标位置 | `--apply`、`--json` |
| `set <doc> --prop key=value` | 写 front matter 属性；空值删除该键；`tags`/`aliases` 按逗号拆分 | `--apply`、`--json` |
| `rename <doc> --title <新标题>` | 改标题行（front matter `title` 或首个标题；DocxXML 改 `<title>`），**不改文件名** | `--apply`、`--json` |
| `duplicate <doc> [--to <目标相对路径>]` | 复制为新副本；默认同目录 `<原名>-copy<n><后缀>`；不覆盖已存在目标 | `--apply`、`--json` |
| `pin <doc>` / `unpin <doc>` | 置顶 / 取消置顶，写 `.gedit` 置顶状态 | `--apply`、`--json` |
| `mkdir <目录路径>` | 库内创建目录（含父目录） | `--apply`、`--json` |

块操作（`insert/delete/move`）只支持 Markdown；DocxXML 返回业务错误（退出码 1）。`replace` 对 XML 源文本同样适用正则/字面替换。

## X04 评论 / 历史 / 回收站 / 属性 / 格式 / 替换 / 间距

### 评论

| 子命令 | 说明 |
| --- | --- |
| `comment edit <doc> <threadId> [--reply <replyId>] --body <新正文> [--author <作者>]` | 编辑本人回复；作者与当前操作作者不一致时退出码 1（权限失败）；记录 `edited` 时间 |
| `comment export <doc> --out <文件>` | 把线程导出为 JSON（与 `comment import` 同 schema） |
| `comment import <doc> --in <文件> [--apply]` | 导入 JSON 线程；默认预览条数，`--apply` 替换现有评论 |

既有 `list/add/reply/resolve/reopen/delete/react` 不变。

### 版本

| 子命令 | 说明 |
| --- | --- |
| `version list <doc>` | 0.3.0 起 `--json` 行带 `name`（命名标签，可能为空） |
| `version label <doc> --index <N> --name <标签>`（`--label` 别名） | 给快照序号 0（最新）起命名标签；元数据随快照旁的 `.name` sidecar 文件保存，不改快照字节 |
| `version named <doc>` | 只列出带命名标签的快照 |
| `version delete <doc> --index <N>` | 永久删除单个快照及其标签与 sidecar；文档本体与其他快照不动（无 dry-run，直接执行） |
| `version copy <doc> --index <N> [--to <库内相对路径>]` | 把某个快照写成库内新文档；不给 `--to` 时在源文档旁生成 `<名>-copy-<时间戳>.<ext>` |
| `version restore <doc> --index <N>` | 沿用 0.2.x |

> 快照命名标签与窗口/历史共用同一字段 `safety.Version.Name`（0.3.0 已统一读取同一份 sidecar，不另存一份）。

### 回收站

`trash list/restore/purge` 新增 `--older-than <时长>`，时长支持 `24h`、`7d`、`30m`（`d` = 24 小时）。`purge --older-than` 按时间批量彻底删除；`--all` 与 `--older-than` 互斥使用其一。`--json` 沿用全局参数。

### 属性

- `props set <doc> key=value`、`props unset <doc> key`：front matter 写入/删除；`tags`/`aliases` 逗号拆分；默认 dry-run，`--apply` 落盘。
- 既有 `props <doc>` 只读展示不变。

### 格式转换 / 正则替换 / 规范化

| 命令 | 说明 |
| --- | --- |
| `format <doc> --to markdown\|xml [--out <副本>]` | 跨格式转换，**另存副本**，不覆盖源文档。DocxXML → Markdown 支持；Markdown → DocxXML 在 CLI 无序列化路径，退出码 1 |
| `replace-text <doc> --old <正则> --new <文本> [--all]` | 正则替换 + 命中行预览；默认 dry-run，`--apply` 写入 |
| `normalize <doc>` | 整理段落间距、空行、列表缩进（Markdown，复用 `export.NormalizeMarkdown`）；默认 dry-run，`--apply` 写入 |

## X05 导出 / 资产 / 模板 / 指南

| 命令 | 说明 |
| --- | --- |
| `export <doc> --format html\|md\|pdf\|txt --out <文件>` | `html/md` 沿用 0.2.x；`txt` 导出纯文本；`pdf` 先渲染 HTML 再走 `internal/pdfexport` |
| `attachments clean` | 沿用；`--dry-run` 预览，`--apply` 清理 |
| `attachments undo [清理记录]` | 新增 `--dry-run`：只预览将恢复的附件数与记录名，不写盘 |
| `template from <doc> --name <模板名> [--overwrite]` | 把现有库文档存为模板；与 `template save` 同一存储 |
| `guide import [--rel <路径>] [--overwrite]` | 把内置开始指南导入为库内文档（默认 `开始指南.md`）；已存在默认不覆盖 |

### PDF 导出的 CLI 可行性

`pdf` 路径是：`export.RenderHTML` 生成 HTML → `pdfexport.Export` 按既有探测顺序调用本机转换器（`chromium` / `chromium-browser` / `google-chrome` / `google-chrome-stable`，macOS 应用包路径，其次 `weasyprint`、`pandoc`；可用 `GEDIT_PDF_ENGINE` 指定）。CLI 不依赖 GUI；但如果机器上没有任何转换器，命令退出码 1 并报转换器缺失。在无转换器的服务器上，请用 `--format html` 或 `txt`。

## X07 `gedit run`：受限 CLI DSL 脚本

> 这不是 QuickJS，不是 JavaScript，也不是 shell。Go 侧没有引入 JS 引擎依赖；脚本逐行调用 gedit 子命令，复用同一套 CLI 分发、dry-run、快照与原子写语义。

### 语法

```
# 注释行（# 开头；#! shebang 被拒绝）
$doc = Inbox.md            # 变量赋值；也可写成 set doc = Inbox.md
path $doc                  # 位置参数/旗标值里展开 $doc 或 ${doc}
info ${doc}
insert $doc --at end --text "新段落"
replace $doc --old 旧 --new 新 --regex --all --apply
```

- 令牌支持单引号、双引号；引号不闭合退出码 2。
- 未定义变量展开为空字符串。
- 一行 = 一个 gedit 子命令；不支持管道、重定向、命令替换、后台任务。
- 禁止递归调用 `run`。

### 开关与退出码

- `gedit run <脚本.md|.gedit|.txt>`：整体 dry-run；写命令即使行内不写 `--dry-run` 也只出计划。
- `gedit run <脚本> --apply`：把 `--apply` 推给未显式指定开关的写命令。行内显式 `--apply` / `--dry-run` 保留。
- 任何一步退出码非 0，脚本最终退出码 1；`--json` 输出每一步的行号、命令、退出码、dry-run 标记、stdout/stderr 摘要。

## X08 Agent 面板与 CLI 对齐

| 命令 | 说明 |
| --- | --- |
| `agent tools` | 列出内置动作清单，形状与 MCP `tools/list` 一致（id / label / description / readOnly / params）；注册表是唯一来源，CLI 与 MCP 不会漂移 |
| `agent history [--limit N]` | 回看执行历史；`--json` 输出 `LogEntry`（含 `context` 位置引用） |
| `agent run <动作> --args '<json>' [--context '<json>'] [--apply]` | `--context` 携带位置引用（当前文档 / 块序号 / 选区文本），进入计划与历史；`--apply` 与 `--dry-run` 互斥 |

内置动作注册表不变；动作清单与 `tools/list` 的一致性由 `agent tools` 测试与注册表枚举保证。GUI 面板新增一个“位置引用”输入框，把选区文本作为 `selection` 上下文带入计划；这是最小接线，不改动作实现。

## 实测输出（节选）

以下输出来自对 `testdata/sample-library` 的临时副本执行 CLI；时间戳与字节数随环境变化。

`gedit --lang zh-Hans blocks --help`：

```
用法: gedit blocks <文档>

列出文档块：序号 / 类型 / 标题 / 行号 / 字符偏移 / 锚点哈希。

选项:
  --json  以 JSON 输出
退出码: 0 成功；1 业务错误；2 参数错误
```

`gedit --lang en blocks --help`：

```
Usage: gedit blocks <doc>

List document blocks: index, type, title, line, character offset and anchor hash.

Flags:
  --json  Emit JSON
Exit codes: 0 ok; 1 business error; 2 usage error
```

`gedit --json outline 写作功能.md`（`blockIndex` / `anchor` 为 0.3.0 新增）：

```json
{"items":[{"index":0,"level":1,"line":6,"text":"写作功能样例","blockIndex":0,"anchor":"465d46d5"},{"index":1,"level":2,"line":10,"text":"二级标题","blockIndex":2,"anchor":"3d8a211b"},{"index":2,"level":3,"line":12,"text":"三级标题","blockIndex":3,"anchor":"03a14b51"}],"rel":"写作功能.md"}
```

`gedit --json info 北京笔记.md`：

```json
{"aliases":["Beijing","北京","搜索样例"],"blocks":4,"chars":139,"cjk":99,"kind":"Markdown","latin":1,"minutes":1,"modified":"2026-12-15T17:49:30+08:00","paragraphs":2,"rel":"北京笔记.md","size":459,"tags":["笔记","城市","搜索验收"],"title":"北京笔记","version_count":0,"words":100}
```

`gedit insert 北京笔记.md --at end --text 证据插入段`（默认 dry-run）：

```
计划: 在块 4 前插入 1 个 paragraph 块
  北京笔记.md  459 → 475 字节（未写入；加 --apply 执行）
      行 5: + 证据插入段
```

`gedit version named 北京笔记.md`：

```
#0	2026-12-15T17:49:39+08:00	基线快照	459
```

`gedit run 证据脚本.gedit`（CLI DSL，整体 dry-run；脚本内容：`set doc = 北京笔记.md` / `info $doc` / `insert $doc --at end --text "脚本插入段"`）：

```
行2 set doc: 执行（0，退出 0）
行3 info: 预览（0，退出 0）
  路径: 北京笔记.md
  标题: 北京笔记
行4 insert: 预览（0，退出 0）
  计划: 在块 5 前插入 1 个 paragraph 块
    北京笔记.md  475 → 492 字节（未写入；加 --apply 执行）
脚本完成。
```

`gedit agent tools`（与 MCP `tools/list` 同形状，注册表唯一来源）：

```
read-doc	只读	读文档
search-library	只读	搜索库
replace-text	写	替换文本
new-doc	写	新建文档
insert-block	写	插入块
organize-tags	写	整理标签
```

`gedit --json agent history`（空历史）：

```json
{"count":0,"items":[]}
```

`gedit info 不存在.md`（业务错误，退出码 1）：

```
Error: Not found: 不存在.md
[exit=1]
```

## 已知限制

- CLI 块模型是源文本的段落/标题/代码/列表/引用分段，不是 GUI 富文本块模型；跨模型的块 id 对齐不在本版范围。
- Markdown → DocxXML 转换 CLI 不支持（缺少富文本块序列化路径）；DocxXML 侧的块级 `insert/delete/move` 同样不支持。
- PDF 导出依赖本机转换器；无转换器的服务器请用 html/txt。
- 快照标签与窗口/历史线的字段协商见上文“版本”一节。
- `check` 的重复锚点基于标题 slug；别名锚点、显式 HTML `id` 暂不参与计算。
