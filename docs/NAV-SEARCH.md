# 导航与搜索元信息（子页面 / 目录 / 最近浏览 / 逐行命中）

本文记录 0.2.1 之后补齐的 Quiet 缺口：文档层级子页面、文档内目录（TOC）、
跨库最近浏览、搜索结果逐行元信息。设计沿用 Gedit 既有约定：UI 在 `package main`
组装，可复用的纯 Go 逻辑下沉到 `internal/`，CLI 与 GUI 共用同一套抽取与匹配代码。

## 1. 子页面（Child pages）

- 约定：子页面是**反向链接**当前文档的库内文档——`[[wiki 链接]]` 或 DocxXML 文档
  链接指向当前页面。复用 `internal/links` 的 `Incoming` 计算，与大纲面板的
  「反向链接」页签永远是同一集合，不另建一套链接解析。
- 阅读视图在文档末尾渲染「子页面」区块：标题 + 相对路径，点击在当前窗口打开。
  无子页面时不渲染。
- 侧栏中，当前文档若有子页面，节点带折叠箭头；点击懒加载展开，子页面缩进一行。
  展开后子页面的常规文件系统行隐藏，避免同一文档在列表里出现两次。子页面集合
  就是已算好的反链列表，展开不额外读盘。
- 设置开关：偏好 `childPages`（默认开）。命令面板 → 「子页面列表」切换，落盘到
   `<库>/.gedit/settings.json`。关闭后区块与侧栏展开都隐藏，链接本身保留。

## 2. 文档内目录（TOC）

- 识别位置（单独一行）：Markdown `[TOC]`、`<!-- toc -->`；DocxXML `<toc/>` 元素
  （转换后对应 `<!-- gedit:toc 目录块 -->` 标记）。没有标记时不自动插入目录。
- 标题抽取复用 `internal/outline`（`Markdown` / `DocxXML`），与大纲面板、CLI
  `outline` 命令同一套逻辑；目录按层级缩进，点击跳到对应标题（复用大纲面板的
  `jumpToOutline`）。
- 纯阅读视图（Markdown / DocxXML 转 Markdown）在标记位置替换为目录块；结构化
  富文本阅读视图无法承载内嵌目录块，降级为一条纯文本提示，引导打开大纲面板，
  不崩溃、不丢弃标记来源。
- 限制：多个目录标记只替换第一个；目录条目在源码只读视图定位，阅读视图下点击
  会切到源码滚动到对应行；当前视口标题高亮未实现（大纲面板本身也未做）。

## 3. 最近浏览（Recent）

- 记录最近打开的 20 条，按「库根 + 相对路径」去重，最新在前；跨库持久化到编辑器
  配置目录下的 `recent.json`（`$XDG_CONFIG_HOME/gedit/recent.json`，回退
  `~/.gedit/recent.json`），写入走 `internal/safety` 原子写。
- 每条字段：`id`（库根|相对路径）、`title`、`library`（库根绝对路径）、`path`
  （库内相对路径）、`openedAt`（RFC3339）。
- 入口：命令面板 → 「最近浏览」。列表项显示标题、所在库、相对路径、相对时间
  （刚刚 / N 分钟前 / N 小时前 / N 天前 / 日期）；文档已不存在时置灰并标注
  「已不存在」。同库条目直接打开；跨库条目先切换库，启动完成后打开记住的相对路径。
- CLI：

  ```
  gedit recent [--json]
  ```

  `--json` 输出数组，字段 `id / title / library / path / openedAt`；无 JSON 时输出
  `标题	库名 · 相对路径 · 相对时间`。退出码沿用既有约定：0 成功，1 业务失败，
  2 用法错误，错误写 stderr。

## 4. 搜索逐行元信息

- 新增 `internal/search` 增量类型（不改既有 `Match` 语义）：
  - `LineHit`：0 基行号、行起止字节偏移、行片段、该行全部命中 `Offset` 列表；
  - `GroupByLine(text, hits)` 按行分组、同行多命中合并、行片段截断到 160 字符；
  - `Marked(LineHit, text)` 把命中片段包成 `[[命中词]]`，供不支持富文本高亮的
    列表与 CLI 使用；GUI 也可以直接消费返回的字节偏移。
- GUI 搜索结果：每条文档显示首命中行片段、命中总数（`N 处`）；超过 3 行命中时
  折叠为「还有 N 处」。
- CLI：

  ```
  gedit search <关键词> [--regex] [--pinyin] [--lines] [--json]
  ```

  `--lines` 输出：标题、文件名、相对路径、命中行号（1 基）、命中行片段与字节
  偏移、`marked` 高亮片段、命中总数、可见行数与 `more` 折叠数；纯文本模式逐行
  打印 `行N: 片段` 与 `还有 N 处`。不带 `--lines` 时输出与旧版一致。

### 性能基准

`BenchmarkGroupByLine50k`（`internal/search/bench_lines_test.go`）：50,000 篇合成
文档，每篇 13 行、1 行命中，词法匹配 + 逐行分组。环境：Linux amd64，Intel Xeon
6759P-C ×4，Go 1.27.5，`-benchmem -benchtime=30x`：

- 缓存索引路径（与 GUI 一致，每篇文档一个 `search.Index`，输入框反复敲击不重建）：
  **335.6 ms/op**，299.8 MB/op，2,601,666 allocs/op（50,000 篇全库一轮）。
- 冷索引重建路径（每篇新建 Index，等价首次输入）：约 **924.7 ms/op**，
  774.0 MB/op，2,700,015 allocs/op。

真实库的命中文档远少于全库；正文文本与索引在 GUI 中按文件大小 / 修改时间缓存
（既有 `searchDocs` 机制），单库 5 万文件量级下首帧之后的增量搜索不重读正文。

## 5. 环境钩子

| 变量 | 作用 |
| --- | --- |
| `GEDIT_RECENT_FILE` | 覆盖最近浏览清单文件路径（测试与脚本隔离用） |
| `GEDIT_LIBRARY` / `GEDIT_OPEN` | 既有：指定库根 / 启动打开文档 |
| `GEDIT_OUTLINE` | 既有：启动打开大纲面板 |
| `GEDIT_WRITE_SHOTS=1` | 既有：保存界面验收截图到 `testdata/screenshots/` |

## 6. 测试与验收截图

- 单元/CLI 测试：`internal/recent` 去重、上限、落盘往返、相对时间；
  `internal/search` 按行分组、同行合并、偏移有效性、长行截断、`[[ ]]` 高亮；
  CLI `recent --json` 字段与空列表、`search --lines --json` 行号/偏移/总数/折叠数；
  GUI 子页面反链、TOC 标记识别、侧栏展开、最近条目置灰。
- 截图（`GEDIT_WRITE_SHOTS=1 go test . -run TestNavSearchScreenshots`）：
  - `testdata/screenshots/toc-childpages.png`：Markdown `[TOC]` 目录块 + 文档末尾
    子页面区块。
  - `testdata/screenshots/recent-palette.png`：最近浏览面板，标题 / 库 / 相对路径 /
    相对时间。
  - `testdata/screenshots/sidebar-children.png`：侧栏当前文档展开子页面行。

## 7. 明确未做（已知限制）

- 不解析子文档 frontmatter 里的 `parent` 声明；层级完全由反向链接推导。
- 目录锚点是源码行定位，不是 HTML 锚点；不做阅读视口当前标题高亮。
- 跨库最近条目在库根被移动 / 重命名后不会自动迁移，再次打开前按不存在置灰。
- 搜索结果未做行内富文本高亮，只给偏移与 `[[ ]]` 文本两种形式。
- 子页面 / 目录在源码编辑视图与数据表中不渲染。
- 未新增第三方 Go 依赖，未引入 Web 技术栈。
