# A14 规格：I2 收尾 + I3 开工

基线：a13（I2 中段）。本轮只推进桌面本地闭环，**I7 同步、I8 移动端/Web 不动**。

## 1. 范围

| 包 | 覆盖 | 类型 |
|---|---|---|
| docxml | 全块逐字节往返 fixture（`all-blocks.xml`），新增块纳入写回 | 核心 |
| search | 全库搜索支持正则与拼音（全拼/首字母），错误可解释 | 核心 |
| safety | 文档版本快照与保留策略、库单实例锁、崩溃临时文件恢复、文件操作撤销 | 核心 |
| session | 标签固定、会话恢复、前进/后退导航历史 | 核心 |
| export | Markdown→独立 HTML、导入文件夹为库 | 核心 |
| props | front matter 属性（tags/aliases/icon/cover）、模板新建 | 核心 |
| cli | `quiet` CLI v1：ls / cat / new / search | 新命令 |

UI 集成：标签栏固定与恢复、后退/前进、搜索正则与拼音开关、保存即快照、启动单实例锁与恢复提示、文件操作撤销（⌘Z）、导入/导出菜单、标题下属性行、模板新建、表格行列操作、图片灯箱、专注模式。

## 2. 目录与所有权

- 状态目录：库根下 `.gedit/`
  - `.gedit/versions/<相对路径哈希>/<unixnano>.md|xml`：快照
  - `.gedit/lock`：单实例锁
  - `.gedit/session.json`：标签会话
  - `.gedit/templates/*.md`：模板
  - `.gedit/undo.json`：文件操作撤销日志（跨进程可选，内存优先）
- `.gedit` 以点开头，`library.Scan` 会跳过，不会出现在侧栏。
- 每个工作包只写自己的目录/文件；**不修改 app.go、main.go、README、ROADMAP**（集成阶段统一处理）。

## 3. 包契约

### internal/docxml
- 新增 `testdata/all-blocks.xml`（canonical 输出，逐字节稳定）。
- `TestAllBlocksByteRoundTrip`：`Parse(fixture)` → 富文本 → `FromRichText` → 与 fixture 逐字节相等。
- 现有 `FromRichText` 不支持块（table/img/whiteboard/comments）保持源码编辑路径，不强行纳入。
- 可新增 `hr` 等已支持但未测的块；若扩展支持集，必须同步 fixture 与测试。

### internal/search
```go
type Options struct { Regex, Pinyin bool }
type Match struct { Start, End int; Text string }
func Compile(query string, opt Options) (*Matcher, error)
func (m *Matcher) Match(text string) []Match
func Snippet(text string, m Match, width int) string
```
- 默认忽略大小写、多词同时满足（沿用现有语义）；`Regex` 时整串为一个表达式，编译错误返回 error。
- `Pinyin`：中文命中全拼与首字母（`bj`→北京，`beijing`→北京），英文/数字照常。
- 依赖 `github.com/mozillazg/go-pinyin`；只有本包改 go.mod/go.sum。

### internal/safety
```go
type Store struct { Root string }               // Root 为库根
func (s Store) Snapshot(rel string, data []byte, retain int) (string, error)
func (s Store) Versions(rel string) ([]Version, error)
func (s Store) Read(v Version) ([]byte, error)
type Lock struct{ Path string }
func Acquire(root string, pid int, now time.Time) (*Lock, error) // 已持锁返回 ErrLocked
func (l *Lock) Release() error
func RecoverTemps(root string, olderThan time.Duration, now time.Time) ([]string, error)
type Undo struct{ Entries []UndoEntry }         // 文件操作撤销（内存）
func (u *Undo) Push(e UndoEntry); func (u *Undo) Pop() (UndoEntry, bool)
```
- 快照保留最近 `retain` 份（默认 20），按 unixnano 命名，写入原子。
- 锁：`O_CREATE|O_EXCL`，内容 `pid time`；`Acquire` 遇到陈旧锁（pid 不存在或超过 24h）自动接管。
- `RecoverTemps` 清理并返回 `.<name>.tmp-*` 残留。
- 撤销项覆盖 rename/delete/restore/create，`Undo()` 由 app 执行具体动作。

### internal/session
```go
type Tab struct { Path string; Pinned bool }
type State struct { Tabs []Tab; Active string }
func Save(root string, st State) error
func Load(root string) (State, error)        // 缺失返回零值
type History struct{ ... }
func (h *History) Visit(path string)
func (h *History) Back() (string, bool)
func (h *History) Forward() (string, bool)
func (h *History) Current() string
```
- 固定标签排在前且保持相对顺序；`Active` 必须是打开过的路径。
- 历史在访问同一路径时不重复入栈；`Back` 后 `Forward` 可回。

### internal/export
```go
func MarkdownToHTML(src, title string) string          // 独立、内联 CSS、无外部依赖
func ExportHTML(root, rel, out string) error
type ImportReport struct { Files []string; Skipped []string }
func ImportMarkdown(srcRoot, dstRoot string) (ImportReport, error)
```
- HTML 支持标题/段落/列表/任务/引用/代码/表格/链接/图片；相对图片路径原样保留。
- 导入保留目录结构，跳过隐藏目录，冲突自动改名 `名称 2.md`。

### internal/props
```go
type Props struct { Tags, Aliases []string; Icon, Cover string }
func Parse(src string) Props
func SetTags(src string, tags []string) string        // 保留其余 front matter 原样
func Templates(root string) ([]string, error)
func NewFromTemplate(root, name, title string, now time.Time) (string, error)
```
- 模板占位：`{{title}}`、`{{date}}`（`2006-01-02`）。

### cmd/gedit
- `quiet ls [--all]`、`quiet cat <rel>`、`quiet new <rel> [--title T]`、`quiet search <q> [--regex] [--pinyin]`。
- `cat` 对 `.md` 原样输出，对 `.xml` 输出 `docxml.ToMarkdown` 的 Markdown。
- 退出码：0 成功，1 用法错误，2 未找到。

## 4. 验收

1. `go build ./...`、`go test ./...`、`go test -race ./...` 全绿。
2. `go vet ./...` 无新增告警。
3. docxml fixture 逐字节往返；fuzz 200 次随机块序列仍可往返或明确拒绝。
4. 搜索：正则错误提示；拼音首字母/全拼/英文混合命中。
5. 安全：快照保留条数正确；双进程锁只有一个成功；陈旧锁接管；崩溃残留可清理。
6. UI：标签固定/恢复/历史、搜索开关、撤销、导入导出、属性行、表格行列、灯箱、专注模式可用。
7. 交付：`Quiet-Go-0.1.0-a14-macos-universal.zip` + `gedit-0.1.0-a14-source.tar.gz`。

## 5. 明确不做（本轮）

画板、LaTeX/Mermaid、分栏、无障碍、同步 I7、移动端/Web I8、数据表 I5、评论、多人协作。
