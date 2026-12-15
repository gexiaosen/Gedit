# 思源导入 · MCP Server · 备份说明

本文覆盖本次补齐的三块能力：思源笔记导入（I03）、对外 MCP server 与 Claude/Codex
插件骨架（X06/X09）、Git 镜像备份（Z04）。CJK 字体标注与下载（A04）一并记录在末尾。

## 1. 思源笔记导入

### 工作空间识别

`internal/importer.DetectSiyuan` 识别同时存在 `conf/` 与 `data/` 目录的目录；
`data/` 下的 `.sy` 文件是 JSON 块树。导入命令：

```
gedit import siyuan <工作空间> --dest <库> [--dry-run|--apply] [--json]
```

默认 dry-run，只统计预览不写盘；`--apply` 才复制文档、附件并生成报告。GUI
「导入」菜单新增「思源笔记…」，直接按 apply 执行。

### 真实工作空间格式（v0.2.2 起）

真实思源工作空间写出的 `.sy` 是**块数组**，首个元素是 `NodeDocument`，字段为 PascalCase
（`Type` / `Children` / `Data` / `Properties` / `HeadingLevel` / `ListData`）。这条路径由
`internal/importer/siyuan_real.go` 单独处理，与上面小写字段的兼容读取并存：

| 真实块类型 | Markdown 输出 |
| --- | --- |
| `NodeDocument` | 展开 `Children`，`Properties.title` 作为标题 |
| `NodeHeading` | 按 `HeadingLevel` 输出 `#`…`######` |
| `NodeParagraph` | 段落文本 |
| `NodeList` + `NodeListItem` | `ListData.Typ == "o"` 出有序列表，否则无序；嵌套按层级缩进 |
| `NodeCodeBlock` | 围栏代码块，语言取 `Properties.language` |
| `NodeBlockquote` | 每行 `> ` |
| `NodeTable` / `NodeTableRow` / `NodeTableCell` | GFM 表格，首行作表头，单元格内多块拼一行 |
| `NodeMathBlock` | `$$ … $$` |
| `NodeImage` / `NodeAttachment` | `![title](src)` / `[title](src)` |
| `NodeThematicBreak` | `---` |
| `NodeHTMLBlock` | 原样保留 |
| `NodeSuperBlock` / `NodeVideoBlock` 等 | 展开子块 / 降级为链接 |
| `NodeAttributeView`（数据库） | 不导入正文，仅记入报告的「未识别块类型」 |

导入时的命名规则：文档文件名由 14 位块 ID 改用 `Properties.title`（非 ID 形态的文件名保持
原样）；`data/<笔记本ID>/…` 的第一段在 `conf/conf.json` 能查到笔记本名时换成笔记
本名。内联块引用 `((id "锚文本"))` 保留锚文本、丢掉 ID。

已验证：用真实形态的工作空间（`conf/conf.json` + `data/<笔记本ID>/<文档ID>.sy`）跑
`--apply`，产出 `<库>/工作笔记/<标题>.md`，标题层级、有序/嵌套列表、代码块、GFM 表格、
引用、公式、图片链接均按上表还原。

### 块树 → Markdown 规则（兼容读取）

| .sy 块类型 | Markdown 输出 |
| --- | --- |
| `heading`（level 1–6 / subtype） | `#`…`######` 标题 |
| `paragraph` | 段落文本 |
| `list` / `listitem` / `ordered` | `- ` 或 `1. ` 列表 |
| 任务项（`checked` 字段） | `- [x]` / `- [ ]` |
| `quote` / `blockquote` | 每行加 `> ` 引用前缀 |
| `code` / `codeblock` | 围栏代码块，保留 `lang` |
| `table`（`rows` / `cells`） | GFM 表格，首行作表头 |
| `image`（`src` / `href`） | `![alt](目标 .assets 路径)` |
| `blockref` | 降级为文本链接 `[文本](siyuan://blocks/<id>)` |

- 文档标题取 `.sy` 的 `title`，否则根块文本，再否则文件名。
- 目录层级保留为目标库内的文件夹结构；`.sy` 改写为 `.md`。
- `assets/` 下的附件复制到目标库 `.assets/`，Markdown 中的 `assets/xxx.png`
  改指向新位置；重名自动改名（`pic 2.png`），不覆盖既有附件。
- 块 ID、自定义属性被丢弃；未识别块类型记录到报告的 `unsupportedBlocks`，
  不中断整体导入。
- 坏 JSON 的 `.sy` 记入 `failed`（相对路径 + 错误信息），其余文档继续导入。

### 报告

`--apply` 完成后在目标库 `.gedit/siyuan-import-<时间戳>.md` 生成报告：
文档数、附件数、跳过项、失败项与错误、未识别块类型。dry-run 不写报告。

### 已知限制

- 嵌套列表的子项以缩进文本占位，不还原复杂折叠层级。
- 数学公式、图表（流程图）、Kbd、标注块、PDF 注释等专用块不在转换范围；
  其文本内容尽量保留，结构降级为普通段落。
- 思源内部双链（块引用、文档引用）只保留文本与 `siyuan://` 链接，不转成
  Gedit 的 `[[wikilink]]`。
- 附件按 `assets/` 目录段识别；散落在其它目录的图片会被计入跳过项。

## 2. 对外 MCP Server

```
gedit mcp serve [--library <库>]
```

在 stdio 上运行 JSON-RPC 2.0 MCP server，帧格式复用 `internal/mcp` 的
`Content-Length` 编解码与 4 MiB 上限。每个请求在独立 goroutine 处理并按 id
路由回写；写 stdout 全程串行，避免并发帧头尾交错。

### 工具表

工具集复用 `internal/agent` 的动作；写操作默认 dry-run，只有调用参数显式
`apply: true` 才落盘，并走 `safety.Snapshot` 快照 + 原子写；所有路径经
`safeRel` 校验，逃逸库根会被拒绝。

| 工具 | 参数 | 是否写盘 | 安全边界 |
| --- | --- | --- | --- |
| `read-doc` | `path` | 否 | 只读；路径必须在库内 |
| `search-library` | `query` | 否 | 只读；搜索表达式走现有查询限制 |
| `replace-text` | `path`, `old`, `new`, `apply?` | 默认否；`apply:true` 是 | 先计划差异；落盘前快照旧字节，原子写 |
| `new-doc` | `path`, `title?`, `body?`, `apply?` | 默认否；`apply:true` 是 | 已存在拒绝覆盖；路径防 `..` 与绝对路径 |
| `insert-block` | `path`, `text`, `apply?` | 默认否；`apply:true` 是 | 追加到文档末尾；快照 + 原子写 |
| `organize-tags` | `path`, `apply?` | 默认否；`apply:true` 是 | 只整理 front matter 标签；快照 + 原子写 |

- 协议方法：`initialize`、`notifications/initialized`、`tools/list`、
  `tools/call`、`resources/list`（库内文档列表）、`prompts/list`（空）。
- `tools/call` 结果含 `content` 文本块、`isError`、`dryRun` 与涉及文件；
  工具返回内容一律按不可信文本展示。
- 未知方法返回 JSON-RPC `-32601`；未知工具返回 `-32602`。

### 插件骨架

```
gedit plugin install claude [--config .mcp.json] [--print]
gedit plugin install codex [--write]
```

- **Claude Code**：生成/合并 `.mcp.json` 的 `mcpServers.gedit` 条目
  （`command` 为 gedit 绝对路径，`args` 为 `["mcp","serve","--library",<库>]`）；
  合并时保留其它服务器；`--print` 只打印不写文件。
- **Codex**：打印 `~/.codex/config.toml` 的 `[mcp_servers.gedit]` 片段与
  `AGENTS.md` 建议块；默认只打印，`--write` 才落盘。
- 两种配置都提示：重启 Claude Code / Codex 后 Gedit 工具才会出现。

## 3. 备份：增量镜像与 Git 快照

```
gedit backup mirror <目标目录> [--apply|--dry-run] [--include-meta] [--prune] [--force]
gedit backup git --init | --commit | --status
```

### 镜像（mirror）

- 清单文件 `<目标>/.gedit-mirror.json`：每文件记录 `rel`、`size`、`mtime`、
  `sha256`。增量复制：内容哈希与大小一致且目标哈希未被篡改时跳过；变化文件
  才重新复制。
- 默认跳过 `.gedit/versions`、`.gedit/trash`、`.trash`、`.writing`；
  `--include-meta` 一并复制。`.git` 与清单文件本身永远不进镜像。
- 源库已删除的文件，目标默认保留（计入 `orphans`）；`--prune` 才删除目标
  对应文件。
- 保护规则：目标目录不得在源库内部；非空且无清单的目录视为非镜像，
  拒绝覆盖，除非 `--force`。默认 dry-run，`--apply` 才写盘与清单。

### Git 快照（git）

- `--init`：在库根 `git init` 并写入/合并 `.gitignore`，排除上述元数据目录。
- `--commit`：`git add -A` 后提交，message 默认 `snapshot <RFC3339 时间>`；
  工作区干净时不产生提交。
- `--status`：`git status --porcelain` 汇报未提交变更。
- 系统没有 `git` 时明确报错，并建议改用 `gedit backup mirror` 纯复制镜像。

### 远程推送（Z04）

- `gedit backup git remote add <名称> <URL>`：记录远程（`<库>/.gedit/git-backup.json`），
  并在 git 可用时同步 `git remote add` / `set-url`。
- `gedit backup git push [--remote origin] [--branch main] [--dry-run]`：显式推送
  本地快照分支。**推送不会自动发生**，快照提交与推送是两件事；只有显式
  `push`（或 GUI 备份按钮）才会执行 `git push -u <remote> <branch>`。
- `gedit backup git status`：在未提交变更之外，汇报已配置远程与领先/落后
  （`git rev-list --left-right --count`）。
- 推送失败时 CLI 保留并打印 git 原始错误尾部（最后 10 行），不吞错；没有
  git 二进制时仍报错并建议改用 `backup mirror`。

## 4. CJK 字体（A04）

- `fontstore.IsCJK` 按名字白名单标注中日韩字形覆盖：Noto Sans/Serif SC/CJK、
  Source Han、PingFang、Hiragino、Microsoft YaHei、WenQuanYi、Sarasa、LXGW、
  Songti、SimSun/SimHei 等。
- `gedit font list` 列出 curated 字体并标注 `CJK=yes/no`；中文环境下面板对
  非 CJK 字体提示「可能缺中日韩字形」，并提供「下载中文字体」按钮。
- `gedit font download noto-sans-sc | noto-serif-sc` 走标准库 `net/http`：
  校验 HTTP 200 与 OTF/TrueType/WOFF2 文件头；写入用户字体目录
  （macOS `~/Library/Fonts`，Linux `~/.local/share/fonts/gedit`），已存在跳过；
  目标目录可用环境变量 `GEDIT_FONT_DIR` 覆盖。失败区分网络、权限、校验三类。
  字体字节不打包进二进制。
