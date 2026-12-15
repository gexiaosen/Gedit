# 导航 / 侧栏 / 搜索 / 子文档 / 属性面板 / 评论（0.3.0）

本文档记录 0.3.0 在导航与面板侧补齐的六块能力：数据模型、迁移策略、拖拽与撤销语义、
搜索筛选字段、子文档关系与命名约定、范围评论存储格式，以及已知兼容边界。

## 1. 多顶层文件夹并排（F02）

### 模型

- 侧栏由「当前活动库单根」扩展为「多个已挂载顶层文件夹」。每个顶层文件夹是一个
  独立的本地目录，各自走现有 `internal/library` 扫描逻辑（文件夹、Markdown、DocxXML、
  表格、HTML 等分类不变）。
- 挂载记录保存在编辑器级配置 `libraryroots`（与最近库/收藏同一份 JSON，不另起配置）：
  - `path`：目录绝对路径；
  - `name`：显示名（可清空，回退到目录基名）；
  - `pinned`：收藏标记，沿用旧有语义。
- 活动根仍然独占编辑会话、文档偏好（`internal/prefs`）、置顶、撤销、评论 sidecar 等
  单根状态。其他已挂载根在侧栏需要时才扫描一次，结果缓存在内存（`rootScans`），本次
  会话内不主动重扫。
- 侧栏行（`treeRow` / `treeNode`）携带 `root` / `rootPath`；点击非活动根下的文档时，
  先切换到该根，再通过既有的 `pendingOpenRel` 打开目标文档。

### 增删改名与排序

- 添加：库选择弹窗中的「打开文件夹」，或代码层 `mountRoot(path, name)`；已存在的根
  保留其收藏标记、显示名与位置，不重复追加。
- 移除：`unmountRoot` 只解除挂载记录，不删除磁盘文件；活动根不允许从弹窗移除。
- 重命名：`renameRoot` 只改显示名，路径与文档内容不变。
- 排序：`moveRoot(from, to)` 调整顺序并持久化；弹窗内提供上移/下移按钮。收藏根在重载
  后仍排在非收藏根之前（旧有行为），同组内拖拽顺序保持稳定。

### 迁移

旧的单库配置读入后天然就是「一个已挂载根」：`Mount` 只是把已有条目规范化，缺少显示名、
收藏等字段时按默认值补齐，不破坏既有数据。测试：
`internal/libraryroots/roots_multi_test.go::TestLegacySingleLibraryLoadsAsOneMountedRoot`。

### 边界

- 置顶（pin）目前仍按活动库分别记录；跨库置顶顺序按挂载根的存储顺序稳定排列，不在
  两个库之间混排。
- 非活动根的新增/重命名/删除不会触发其缓存重扫；需要刷新时切换到该根即可。
- 本能力不包含任何网络或云同步（I7 不在本期范围）。

## 2. 拖拽笔记到文件夹（F05）

- 悬停展开：拖入文件夹行后悬停 500 ms（`dropExpandDelay`）自动展开该文件夹；指针离开或
  展开完成后重置计时器。
- 移动：落到文件夹上时调用 `internal/docmove` 解析目标，磁盘上真实移动，随后重扫并保持
  打开关系更新。
- 跨顶层文件夹移动：文档可从根 A 拖到根 B 下的文件夹。源与目标分别用各自的 root 解析
  路径（`docmove.ResolveAcross`）；移动优先原子 `rename`，跨文件系统时回退「拷贝 + 大小与
  SHA-256 校验 + 删除原文件」（`docmove.MoveCross` / `MoveFolderCross`）。撤销把文档搬回
  原库；评论 sidecar 随文档一起搬到目标库（`comment.Relocate`），置顶记录在两边库分别更新
  （`pins.MoveRel`），撤销时一并还原。
- 文件夹拖放：侧栏文件夹行本身可拖动，落到另一个文件夹下完成整树移动；同名文件夹冲突
  拒绝并提示，拖入自身子树拒绝。
- 文档树节点拖放：侧栏树节点与搜索结果行都可作为拖拽源；拖动载荷记录所属 root，目标
  高亮同时匹配相对路径与所属库。
- 撤销：成功移动压入撤销栈（`safety.KindRename`，带双方 root / rel / sidecar 标记），
  状态栏出现「撤销移动」按钮；`⌘Z` 走既有文件操作撤销路径，跨根移动由
  `undoMoveCross` 还原文件、sidecar 与置顶。
- 非法目标高亮：目标逃出库根、目标目录只读（临时目录探测失败）、同名冲突或自身子树时，
  行用拒绝底色高亮，松手不移动并在状态栏报错。拖到文档行上沿用既有拒绝行为。
- 失败回滚：rename 或校验失败时不产生半移动文件；源文件保持原位。测试：
  `nav_panels_test.go::TestF05MoveUndoAndFailedMoveRollback`、
  `nav_close_test.go::TestF05CrossRootMoveUndoSidecarAndPins`（跨根移动 + 撤销 + sidecar 与
  置顶跟随）、`TestF05CrossRootReadOnlyTargetLeavesSource`（只读目标失败且源不动）、
  `TestF05FolderMoveConflictAndDescendantRejected`（文件夹移动、同名冲突与子树拒绝）。

## 3. 搜索结果元信息与筛选（E05）

### 结果行字段

每行结果在标题、片段、命中数之外显示：

- 标签 chips：取 Markdown front matter `tags`（DocxXML/其他类型为空）；
- 所属文件夹：相对库根的父目录，根目录文档为空；
- 改动时间：相对时间（复用 `internal/recent.RelativeTime`）。

### 筛选条

侧栏搜索结果上方提供：标签（逗号分隔，需同时命中）、文件夹（相对路径精确匹配）、
时间范围（任意 / 今天 / 7 天 / 30 天）。筛选与查询文本匹配互不影响：先按筛选选择文档
集合，再在集合内跑既有的标题/正文/拼音/正则匹配。

### CLI

`gedit search` 新增：

- `--tag`：标签，多个用逗号分隔（与逻辑）；
- `--folder`：按所在文件夹筛选；
- `--since`：`today` / `7` / `30` / `any`；
- `--json` 输出每行新增 `tags`、`folder`、`modifiedAt`（RFC3339）字段。

筛选规则在 `internal/library/filter.go`，GUI 与 CLI 共用；纯逻辑测试：
`internal/library/filter_test.go`，CLI 测试：`cmd/gedit/search_filters_test.go`。

## 4. 子文档（E08）

### 关系模型

父子关系是**链接关系**，不是目录父子关系：

- 子文档正文链接回父文档（`[[父标题]]`）；
- 父文档的子文档列表 = 指向父文档的入站 wiki 链接（既有 `findBacklinks` /
  `links.Incoming`），子文档在该列表中以标题 + 路径显示，点击打开。

### 命名约定

- 父文档 `父文档.md` 的子文档放在同级的同名文件夹 `父文档/` 下，例如
  `父文档/子文档.md`（Quiet 风格的 `父/子.md`）；
- 子文档扩展名跟随父文档（Markdown / DocxXML）；
- 重名时追加 ` 2`、` 3` 等序号（复用 `uniqueFile`），不覆盖已有子文档；
- 子文档初始内容：Markdown 为 `# 标题` + 指向父文档的链接；DocxXML 为对应 `<p>` 链接段。

### 删除 / 重命名父文档时的关系策略

- 关系只依赖 wiki 链接文本，文件夹布局只是阅读便利。删除父文档不会删除或移动子文档；
- 重命名父文档不会自动改写子文档里的入站链接（与既有 wiki 链接行为一致）：链接会降级
  为缺失链接（孤立引用），不会损坏子文档存储；重新链接即可恢复；
- 测试：`nav_panels_test.go::TestE08NewChildDocAndSurvival` 覆盖子文档创建、回链、
  父文档删除后子文档仍在磁盘且正文链接保留；`TestE08ChildCreateFailureLeavesNoPartialFile`
  覆盖目录创建失败时不留下半截子文档，父文档和既有文件不受影响。
- 创建子文档采用独占新建；目录或文件创建失败时只在状态栏报错，不推送可撤销条目，
  也不移动、覆盖任何已有文件。

## 5. 大纲面板位置 / 隐藏持久化（E10）

- 大纲面板支持显示/隐藏、左侧/右侧切换；状态写入活动库 `internal/prefs`：
  `outlineVisible`（bool，默认 true）、`outlineSide`（`left` / `right`，默认 right）；
- 启动或切换库后由 `applyPanePrefs` 恢复；切换走 `toggleOutlineVisible` /
  `toggleOutlineSide`，同一入口持久化；
- 两个键已注册到 `cmd/gedit/prefs.go` 键表，CLI 可读写：
  `gedit prefs set outlineVisible false`、`gedit prefs set outlineSide left`。

## 6. 属性面板区块开关（P10）

属性面板（文档属性弹窗）中五个区块可单独显隐并持久化到 `internal/prefs`：

| 区块 | prefs 键 | 对应位置 |
| --- | --- | --- |
| 宽度 | `panelWidth` | 外观面板页面宽度分段选择 |
| 阅读设置 | `panelReading` | 打字机 / 段落聚焦开关 |
| 引用 / backlinks | `panelBacklinks` | 大纲面板的引用标签页内容 |
| 大纲 | `panelOutline` | 大纲面板整体（与 `outlineVisible` 取交集） |
| 信息行 | `panelInfoRow` | 标题栏中的相对路径行 |

- 所有区块默认可见；隐藏只是不绘制对应控件，面板最小宽度与滚动保持不变；
- 五个键同样注册到 CLI prefs 键表；测试：`nav_panels_test.go::TestE10P10PrefsPersist`。

## 7. 块级评论与表情回应补齐（R01）

### 范围评论（range comment）

锚点在既有 `Anchor` 上扩展四个可选字段，沿用 sidecar / `<comments>` 结构，不另起一套：

| 字段 | JSON | XML 属性 | 含义 |
| --- | --- | --- | --- |
| `StartBlock` | `startBlock` | `start-block` | 起始块索引 |
| `EndBlock` | `endBlock` | `end-block` | 结束块索引（单块等于起始块） |
| `StartOffset` | `startOffset` | `start-offset` | 起始块内字符偏移 |
| `EndOffset` | `endOffset` | `end-offset` | 结束块内字符偏移 |

既有 `blockIndex` / `blockTag` / `rangeStart` / `rangeEnd` / `quoteHash` 保持不变；旧锚点
缺省范围字段时按单块锚点解释，兼容已保存的评论。

### 三级回退一致性

范围评论与全文/块锚点走同一套 `Resolve`：

1. **Hit**：起止块与偏移仍在，且拼接出的区间文本哈希等于 `quoteHash`；
2. **Relocated**：块漂移后，按引文在块中重新定位（既有子串/归一化匹配）；
3. **Orphan**：引文在文档中找不到，标记孤立，徽章与面板按既有孤立态展示。

多块区间文本 = 起始块偏移后缀 + 中间块全文 + 结束块偏移前缀；偏移越界或起止倒置视为
无效，落到 Relocated/Orphan，不会错配到错误文本。

### 闭环动作

线程操作区新增两个动作：

- **转待办**：把引文折叠为单行任务行（Markdown `- [ ] 引文`，DocxXML 对应 `<p>` 任务
  段）追加到当前文档，并把线程标记为已解决；
- **转内容**：把引文作为普通段落追加到当前文档，并标记已解决。

文档写入走既有原子写路径；评论随已解决状态一并持久化。

### 徽章汇总

- 徽章计数只统计未解决线程（Open + Orphan），已解决线程不计入；
- 回应计数按线程 / 回复分别由既有 `CountReactions` 汇总，表情 picker 与计数不变；
- 已解决态、回应数在线程行内显示，徽章 tooltip 仍汇总 Open / Solved / Orphan。

### 存储格式示例

```xml
<comments>
  <comment id="c1" quote="第一段 … 第二段" start-block="0" end-block="1"
           start-offset="3" end-offset="12" quote-hash="…" solved="false">
    <reply id="r1" by="eason" at="1734278400" note="x">需要确认措辞</reply>
    <reaction emoji="👍" who="eason"/>
  </comment>
</comments>
```

JSON sidecar 对应字段为 `anchor.startBlock` / `endBlock` / `startOffset` / `endOffset`。

## 已知限制

- 多顶层文件夹：置顶仍按活动库分别记录；非活动根会话内不自动重扫；不做网络/云同步；
  旧配件（外部脚本、CLI 单库命令）仍以当前活动根为准。
- 子文档命名：以父文件基名作为文件夹名，文件名中的非法文件名字符会被清洗；父文档
  改名不回写子文档链接，关系降级为孤立引用而非自动迁移。
- 范围评论的偏移按块内字符（rune）计算；富文本编辑中的复杂行内格式回退后以引文子串
  定位为准。
