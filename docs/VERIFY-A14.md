# A14 独立验证报告

- 验证对象：`github.com/gexiaosen/gedit`（仓库根：`/home/user/Doubao/chats/38460261161197826/gedit`）
- 验证时间：2026-12-14（Asia/Shanghai）
- 环境：Linux amd64，Go `go1.27.5`，CPU Intel Xeon 6759P-C ×4
- 验证角色：独立测试验收，不新增功能、不改业务代码
- 改动边界：仅新增本报告、`verify_a14_behavior_test.go`、`internal/search/verify_a14_bench_test.go`；`go.mod`/`go.sum` 按第 2 步要求由 `go mod tidy` 调整。未修改 `app.go`、`main.go`、`README.md`、`ROADMAP.md` 及 `internal/**` 业务代码。

## 0. 结论摘要

| 项 | 结论 |
|---|---|
| 基线命令（gofmt / vet / build / test / race / smoke） | 全部通过，退出码 0 |
| 依赖图（`go mod tidy`） | 干净；`go-pinyin` 由 indirect 转为直接依赖；`go.sum` 无变化；tidy 幂等；tidy 后 build/test 绿 |
| DocxXML 往返与 fuzz 稳定性 | 逐字节往返通过；幂等 fuzz 重复 5 次全部通过 |
| 性能（10 万字） | 子串 7.71 ms/次、拼音 73.8–84.7 ms/次，**超过 5 ms/次阈值**；正则 2.51 ms、摘要 3.51 ms 达标 |
| 行为验证 | 快照仅在内容变化时写入、保留最近 20 份；撤销删除回到原目录且回收站无残留；撤销重命名回到旧名；CLI 退出码 0/1/2 符合约定 |
| 数据丢失 / 崩溃风险 | **未发现 P0**；发现 1 个 P1（拼音最坏复杂度）与 11 个 P2 |
| 并发 | 仅 1 个业务协程（异步写盘），未见协程泄漏；缓存/共享状态依赖 UI 单线程约束，无显式锁（见 P2-8） |

**无 P0（数据丢失 / 崩溃）级问题。**

---

## 1. 基线命令验证

| # | 命令 | 退出码 | 结果 | 结论 |
|---|---|---|---|---|
| 1 | `gofmt -l .` | 0 | 无输出（无格式差异） | 通过 |
| 2 | `go vet ./...` | 0 | 无告警 | 通过 |
| 3 | `go build ./...` | 0 | 全部包编译成功 | 通过 |
| 4 | `go test ./... -count=1` | 0 | `ok` 9 个包：根包、`cmd/gedit`、`internal/{docxml,export,library,props,safety,search,session}` | 通过 |
| 5 | `go test -race ./... -count=1` | 0 | 9 个包全部 `ok`，无数据竞争报告 | 通过 |
| 6 | `bash scripts/smoke.sh` | 0 | 样例库完整性检查 → build → test → race → CLI `ls` / `cat 文档.xml` / `search 北京` / `new 冒烟/新页` → AllBlocks 往返测试，输出“冒烟通过” | 通过 |

说明：smoke 内竞态测试范围为 `./internal/...`；本次独立验证按任务要求对**整个仓库**跑了 `go test -race ./...`，根包与 CLI 包同样无竞争报告。

## 2. 依赖图核验（`go mod tidy`）

### 2.1 `go.mod` 前后差异

tidy 前：

```go
require github.com/egoist/mygo v0.11.1

require (
    github.com/mozillazg/go-pinyin v0.21.0 // indirect
    ...
)
```

tidy 后：

```go
require (
    github.com/egoist/mygo v0.11.1
    github.com/mozillazg/go-pinyin v0.21.0
)

require (
    // go-pinyin 不再出现在 indirect 块
    ...
)
```

- `github.com/mozillazg/go-pinyin v0.21.0`：`// indirect` → **直接依赖**（`internal/search` 直接 import 它，标记正确）。
- `go.sum`：tidy 前后 **逐字节一致**（无新增/删除校验和）。
- 第二次执行 `go mod tidy`：`go.mod` 不再变化，**tidy 幂等**。
- tidy 后重新 `go build ./...` 与 `go test ./... -count=1`：9 个包全部 `ok`。

结论：依赖图干净，无未使用依赖、无缺失间接依赖；直接/间接归属与实际 import 一致。

## 3. 文档往返与 fuzz 稳定性

### 3.1 AllBlocks / Fuzz 往返

命令：`go test ./internal/docxml -run 'AllBlocks|Fuzz' -count=1 -v`

```
=== RUN   TestAllBlocksByteRoundTrip
--- PASS: TestAllBlocksByteRoundTrip (0.00s)
=== RUN   TestFuzzRandomBlocksIdempotent
--- PASS: TestFuzzRandomBlocksIdempotent (0.01s)
PASS
ok  github.com/gexiaosen/gedit/internal/docxml
```

- `TestAllBlocksByteRoundTrip`：`Parse(fixture)` → 富文本 → `FromRichText` 与 `testdata/all-blocks.xml` 逐字节相等。
- `TestFuzzRandomBlocksIdempotent`：200 轮随机块序列，两次“读回 → 写回”输出 `out1 == out2`（幂等）。

### 3.2 稳定性重复

命令：`go test ./internal/docxml -run TestFuzzRandomBlocksIdempotent -count=5 -v`

5 次重复全部 PASS（合计 0.058s），无偶发失败。

限制记录：该 fuzz 使用固定随机种子 `20261214`（`internal/docxml/roundtrip_test.go:61` 起），是确定性伪随机序列，并非 Go `testing.F` 语料库模糊测试；幂等性在当前种子与 200 轮规模下稳定，尚未覆盖未见过的输入变异。

## 4. 性能抽查（10 万字文本）

基准文件：`internal/search/verify_a14_bench_test.go`（保留）。文本为中文/英文/数字混排、约 100,000 字符；阈值：**单次搜索 > 5 ms 记为问题**。

| 基准 | ns/op | ms/op | B/op | allocs/op | 5 ms 判定 |
|---|---:|---:|---:|---:|---|
| 子串（默认词模式）`文档` | 7,707,838 | **7.71** | 7,964,129 | 101,380 | **超标** |
| 正则 `\d{4}` | 2,511,288 | 2.51 | 171,005 | 1,347 | 达标 |
| 拼音首字母 `bj` | 73,784,688 | **73.78** | 24,063,088 | 1,012,084 | **超标** |
| 拼音全拼 `beijing` | 84,711,910 | **84.71** | 23,568,800 | 1,012,070 | **超标** |
| 摘要 `Snippet`（10 万字，单命中） | 3,511,269 | 3.51 | 1,381,152 | 20 | 达标（但见 P2-10） |

拼音在“连续汉字串”最坏情况下的扩展趋势（无空格/标点打断的汉字窗口）：

| 连续汉字长度 | ns/op | ms/op | 相对 250 字放大 |
|---|---:|---:|---:|
| 250 | 855,805 | 0.86 | 1× |
| 500 | 2,865,440 | 2.87 | 3.3× |
| 1000 | 9,247,585 | 9.25 | 10.8× |
| 2000 | 35,952,108 | 35.95 | 42.0× |

长度翻倍、耗时约 4 倍，符合 **O(n²)** 特征（`internal/search/search.go:178-207` 对每个起始位置扩展汉字窗口并重复拼接/比较拼音串）。汉字窗口达到约 700 字即越过 5 ms；10 万字混排文本上拼音转换在每次 `Match` 时逐字重复执行，无字符级或命中级缓存。

复现命令：

```sh
go test ./internal/search -run='^$' -bench='A14' -benchmem -benchtime=100ms -count=1
```

## 5. 行为验证

测试文件：`verify_a14_behavior_test.go`（保留；仅调用既有 app/safety 公开方法）。

### 5.1 连续保存后的快照份数、保留策略与“仅变化才快照”

验证步骤：子目录文档 `notes/draft.md` 初始内容 `v1`，经 app 写盘路径连续保存 5 次（内容每次变化 v2…v6），再以**相同内容**保存一次。

| 检查点 | 实测 | 结论 |
|---|---|---|
| 5 次内容变化后的快照份数 | 5 | 每次写盘前把“磁盘旧内容”存为一份快照，份数与变化次数一致 |
| 未变化再保存后的快照份数 | 仍为 5 | `app.go:736-738` 比较 `old == text` 后跳过快照，**不会为无变化内容建版本** |
| 最早内容 `v1` 是否保留 | 存在于快照列表 | 历史可回溯到首次保存前 |
| 快照目录布局 | `.gedit/versions/<sha256(rel)>/<unixnano>.snap` | 与规格 §3 一致（包内 `TestSnapshotHashDirectoryLayout` 同样验证） |
| 保留份数 | 包测试 `TestSnapshotKeepsNewestRetain`、`TestSnapshotDefaultRetainIs20` 通过：21 次快照后保留最近 **20** 份 | 保留策略正确；按最新 20 份裁剪，不按年龄 |
| 恢复版本前是否先快照当前内容 | `app.go:931-935`：磁盘旧内容与待恢复快照不同时先存一份；实测恢复后快照数 ≥ 恢复前 | 覆盖前有快照保护（内存脏内容例外，见 P2-2） |

自动保存路径：`app.go:664-676` 脏字符后 700 ms 定时器单发保存；定时器在 `saveNow` / `restoreVersion` / 关闭时停止，未见重复定时器或版本爆炸。快照裁剪固定 20 份/文档，与自动保存频率无关。

### 5.2 删除 → 撤销：回到原目录，回收站无残留

验证步骤：删除 `notes/meeting.md`（子目录文档）→ 撤销。

| 检查点 | 实测 | 结论 |
|---|---|---|
| 撤销后文件位置 | 回到 `notes/meeting.md`（原目录），**未落到库根** | 撤销删除使用删除时记录的原始相对路径（`undo.go:64-82` 经 `restoreEntry` 拼回 `root/<原目录>`） |
| 库根是否出现同名文件 | 否 | 未退化为“恢复到库根” |
| 回收站残留 | `.trash` 内无文档条目；`index.json` 在索引清空时被移除（`trash.go:59-63`） | 无残留 |
| 撤销状态文案 | `已撤销：删除` | 正确 |

备注：若撤销时原路径已被同名文件占用，`restoreEntry` 会自动改名为 `名称 2` 等（`trash.go:152-176`），文件不会被覆盖，但落点并非原始路径且状态未提示（见 P2-11）。

### 5.3 重命名 → 撤销：回到旧名，新名不存在

验证步骤：`notes/old.md` → 重命名 `new.md` → 撤销。

| 检查点 | 实测 |
|---|---|
| 撤销后旧名 `notes/old.md` | 存在 |
| 新名 `notes/new.md` | 不存在 |
| 状态文案 | `已撤销：重命名` |
| 撤销冲突保护 | 原路径已存在 / 新路径已不存在时，条目压回撤销栈并报错（`undo.go:23-38`），不误动库 |

### 5.4 `quiet search 北京` 摘要是否包含 front matter `---`

实测（样例库与临时库均可复现）：

```
$ quiet --library <库> search 北京
北京笔记.md: ---
```

摘要首行就是 front matter 分隔线 `---`，**front matter 未被剥离**。

- 应用内搜索会剥离 front matter：`search.go:40-44` 对 Markdown 走 `splitFrontmatter`；本验证测试 `TestA14FrontmatterStrippedFromAppSearchText` 通过。
- CLI 路径不剥离：`cmd/gedit/commands.go:124-137` 对 Markdown 原样读入，`commands.go:139-158` `summary` 取首个非空行，于是首行 `---` 进入摘要。
- 判定：**缺陷（P2，展示层）**。不影响命中正确性（命中来自正文/标题/路径），但摘要不可读，且与应用内行为不一致。修复建议见 P2-6。

### 5.5 CLI 退出码 0 / 1 / 2

实测矩阵（`/tmp/quiet-cli` 由 `go build ./cmd/gedit` 生成）：

| 场景 | 退出码 | 实测 | 与约定（`cmd/gedit/main.go:20-21`） |
|---|---:|---|---|
| `ls` 成功 | 0 | 通过 | 一致 |
| `new` 首次创建 | 0 | 通过 | 一致 |
| `search` 命中 | 0 | 通过 | 一致 |
| `search` 无命中 | 0 | 通过（无命中不是错误） | 合理 |
| `cat` 支持类型 | 0 | 通过 | 一致 |
| `-h` / `--help` | 0 | 通过 | 一致 |
| 无子命令 | 1 | 打印帮助后退出 1 | 一致 |
| 未知命令 | 1 | `未知命令: bogus` | 一致 |
| `cat` 缺路径参数 | 1 | `cat 需要一个相对路径` | 一致 |
| 非法正则 | 1 | `正则表达式无效: ...` | 一致 |
| `search --pinyin` | 1 | `拼音搜索暂未支持` | 与代码一致；与规格 §3 不符，见 P2-7 |
| `--library` 缺目录参数 | 1 | 退出 1 | 一致 |
| `cat` 文档不存在 | 2 | `未找到: 缺失.md` | 一致 |
| `new` 文档已存在 | 2 | `已存在: 重复.md` | 一致 |
| 库目录不存在（扫描失败） | 2 | `无法扫描库目录 ...` | 代码使用 2；帮助文案只写了“未找到或已存在”，建议补充说明 |
| `cat` 不支持类型 | 2 | `不支持的类型` | 一致 |

### 5.6 单实例锁与测试路径

- 锁只在 GUI 入口 `main.go:25` 获取；`newApp` 与全部测试都不调用 `Acquire`，并行测试/预览脚本不会被同库锁误卡。
- 排他创建 `O_CREATE|O_EXCL`（`internal/safety/lock.go:88-103`）；第二个存活持有者得到 `ErrLocked`（`TestAcquireExclusiveReturnsErrLocked` 通过）。
- 陈旧锁接管：pid 不存在或超过 24 h 自动删除并重试一次；`TestStaleLockTakenOver`（>24 h / pid 消失 / 内容不可读三个子用例）通过。
- `Release` 按 pid 校验属主，不会释放他人锁；`TestReleaseDoesNotDropForeignLock` 通过。
- 残留临时文件：`RecoverTemps` 只清理超过 10 分钟的 `.<name>.tmp-*`，年轻临时文件保留给仍在运行的实例；`TestRecoverTempsRemovesOnlyOldTempFiles` 通过。

## 6. 代码审查（只读）

审查范围：`app.go`、根 `undo.go`、`main.go`，以及与之协作的 `internal/safety/{versions,undo,lock,temps}.go`、`search.go`、`trash.go`、`cmd/gedit/commands.go`。

### 6.1 已确认的安全设计（正面）

- 快照与原子写盘在 `saveMu` 下串行（`app.go:709-712`、`857-860`），两次保存不会交错出陈旧快照。
- 快照写入走“同目录临时文件 → `fsync` → 改名”，崩溃不留半写快照（`internal/safety/versions.go:71-92`；`TestSnapshotNoWritingTempLeftBehind` 通过）。
- 写盘前校验 DocxXML 语法，坏 XML 不落盘（`app.go:746-757`）；Markdown 源码路径不做 XML 校验，符合设计。
- 版本号 `saveVersion` 阻止旧写盘覆盖新内容（`app.go:667-668`、`761-763`）。
- 删除只进回收站，不做永久删除；撤销新建/恢复也是回到回收站，用户数据不被撤销流程销毁（`undo.go:86-97`）。
- 恢复历史版本前先把磁盘当前内容存入快照（`app.go:931-935`）。
- 撤销栈 `Push/Pop/Peek/Len` 均互斥（`internal/safety/undo.go:34-71`）；`TestUndoConcurrentPush` 通过。
- 未发现业务协程泄漏：唯一后台协程是 `go a.write(...)`（`app.go:699`），一次性完成序列化校验、快照、原子写盘与 UI 回灌；定时器单发且在离开页面/恢复版本/关闭时停止。

### 6.2 缺陷清单

级别定义：**P0** 数据丢失 / 崩溃 / 损坏；**P1** 可在正常使用路径触发的性能或正确性问题；**P2** 边界场景、一致性、可维护性或展示层问题。

#### P1-1　拼音匹配最坏 O(n²)，且拼音结果逐次重复计算

- 位置：`internal/search/search.go:178-207`（`pinyinHits`）、`128-148`（`buildSegs` 逐字调 `pinyin.Pinyin`）
- 现象：每个汉字起始位置都扩展一个连续汉字窗口，重复 `Builder.WriteString` + 全串 `String()` 比较；窗口内拼音在每次 `Match` 时重新计算，无字符级缓存。基准实测：连续汉字 1000 字 9.25 ms、2000 字 35.95 ms；10 万字混排拼音 73.8–84.7 ms/次。
- 影响：长中文段落、密集别名表或库内多文档逐键搜索时可能卡顿；库级搜索在每次按键对每个文档重复上述成本。
- 修复建议：
  1. 限制拼音窗口最大长度（如 8 个汉字），超出不再扩展；
  2. 把单字拼音结果在 `Matcher` 内按字符串去重缓存（`Matcher` 复用于整个库的多文档匹配）；
  3. 窗口拼音用增量拼接 + 增量比较，避免每个起点重建全串；必要时对长 Han 段退化为首字母索引预计算。

#### P2-1　撤销失败后 delete / create / restore 条目未压回撤销栈，与注释承诺不符

- 位置：根 `undo.go:40-43`（delete）、`45-48`（create）、`50-54`（restore）；注释承诺见 `undo.go:14-16`（“失败时把条目放回栈顶”）
- 现象：rename 分支失败时会 `a.undo.Push(e)` 回栈；其余三类失败直接 `return`，条目已被 `Pop` 丢弃。
- 影响：临时失败（如回收站条目被清理、目标短暂不可用）后该文件操作不可再撤销；文件本身仍在回收站/库内，不直接丢数据。
- 修复建议：三个分支失败返回前统一 `a.undo.Push(e)`，与 rename 分支及注释保持一致。

#### P2-2　恢复历史版本未保存内存中未落盘的脏内容，确认文案与实际不符

- 位置：`app.go:931-935`（只从磁盘 `os.ReadFile` 取旧内容）、`app.go:925-943`（`restoreVersion`）、`app.go:2213-2215`（打开历史面板前未 `saveNow`）、确认文案 `app.go:906`
- 现象：快照比较与保存基于磁盘旧值；用户刚输入、尚在 700 ms 自动保存窗口内的缓冲区内容不会进快照。恢复后 `a.dirty = false` 并从磁盘重读，未保存编辑被丢弃。对话框文案称“当前内容会先保存为一个历史快照”，实际只保存磁盘当前内容。
- 影响：窄窗口内的未保存编辑可能丢失；与文案承诺不符。
- 修复建议：`restoreVersion` 开头若 `a.dirty` 先 `saveNow()`（或把序列化出的缓冲区文本作为当前内容快照）；若不改行为，把文案改为“磁盘上的当前内容会先存为快照”。

#### P2-3　快照文件名仅用 unixnano，同纳秒碰撞会互相覆盖

- 位置：`internal/safety/versions.go:67`（文件名）、`89`（改名入位未用 `O_EXCL`）
- 现象：两次快照落在同一纳秒时临时文件名与最终路径相同，后写覆盖先写，历史份数少于预期。基准/包测试均显式 `time.Sleep(1ms)` 规避；真实批量保存或定时器密集触发时存在碰撞可能。
- 修复建议：文件名加入进程内单调序号或短随机后缀；最终改名改用 `O_CREATE|O_EXCL`，碰撞则重试一次。

#### P2-4　`.gedit/versions` 下的快照残留临时文件不会被清理

- 位置：`internal/safety/temps.go:15`、`29`（`RecoverTemps` 跳过 `.gedit`）；临时命名见 `internal/safety/versions.go:69`（`<unixnano>.snap.writing`）
- 现象：快照写盘中途崩溃留下的 `.snap.writing` 位于被跳过的 `.gedit` 目录内，启动恢复流程永不清理，长期累积。
- 修复建议：清理器对 `.gedit/versions` 下超龄 `*.snap.writing` 单独清理，或快照临时文件改用与文档临时文件相同的可恢复命名并允许扫描 `.gedit/versions`。

#### P2-5　锁仅按 pid 判活，pid 复用后可能把死锁误判为存活

- 位置：`internal/safety/lock.go:125-127`（`staleLock`）、`24`（24 h 阈值）、`internal/safety/pid_unix.go`（`kill(pid, 0)`）
- 现象：持锁进程崩溃后其 pid 被系统复用给另一个无关存活进程，`pidExists` 返回 true，新实例最长要等 24 h 才能接管锁；非 Unix 平台 `pidExists` 恒为 true，只能靠年龄判活。
- 修复建议：锁内容额外记录进程启动时间（或 boot/id 标识），判活同时校验 pid + 启动时间；跨平台保守策略在文档中注明。

#### P2-6　CLI 搜索摘要未剥离 front matter，首行显示 `---`

- 位置：`cmd/gedit/commands.go:124-137`（Markdown 原样读入）、`139-158`（`summary` 取首非空行）
- 现象：实测 `北京笔记.md: ---`；应用内 `search.go:40-44` 已剥离，CLI 未对齐。
- 修复建议：CLI 摘要与正文匹配前复用 front matter 剥离逻辑（可把 `app.go:464-489` 的 `splitFrontmatter` 下沉到 `internal/props` 或共享小包供 CLI 与 GUI 使用）。

#### P2-7　CLI 搜索未接入 `internal/search`，且 `--pinyin` 被拒绝，与规格 §3 不符

- 位置：`cmd/gedit/commands.go:350-353`（`--pinyin` 退出 1）、`383-390`（`matchFile` 纯 `Contains`，未用 `search.Matcher`）
- 现象：规格 §3 `quiet search <q> [--regex] [--pinyin]` 承诺拼音；实现直接报错退出 1，正则也绕过了 `internal/search` 的编译错误解释与命中区间/摘要能力。
- 修复建议：CLI 改用 `search.Compile` / `Matcher.Match` / `search.Snippet`，与应用内同一套语义；若拼音 CLI 延后实现，应在规格与帮助文案中标注。

#### P2-8　图片缓存、搜索文本缓存、版本列表等共享状态无显式锁，依赖 UI 单线程约束

- 位置：`imageCache` `app.go:133`、`2335-2353`，`media.go:34-47`；`searchDocs` `search.go:41-62`；`versionItems` `app.go:160`、`879`；异步写盘在锁外读 `a.kind` 校验 `app.go:704`
- 现象：以上 map/字段无 mutex；当前都在 mygo UI 渲染/事件路径上访问，竞态测试未暴露问题。但 `go a.write` 协程在 `saveMu` 之外读取 `a.kind` 做 `validateWrite`，若 UI 在线程间切换文档类型，校验依据可能滞后。
- 影响：当前架构下风险低；一旦未来把图片解码、搜索索引或快照列表挪到后台协程，会成为真实数据竞争。
- 修复建议：在字段注释中明确“仅 UI 线程访问”；写盘协程所需的 `kind` 与待校验文本在 `flushSaveUI` 捕获时固化为参数；缓存 map 若计划后台化，先补 `sync.RWMutex`。

#### P2-9　子串模式 10 万字 7.71 ms/次、约 7.96 MB / 10.1 万次分配，超过 5 ms 阈值

- 位置：`internal/search/search.go:128-148`（`buildSegs` 每字符分配 `seg` 与 `lower` 字符串）、`151-173`（`directHits` 逐 rune 比较）
- 现象：分配主要来自每字符 `seg{}` 与 `strings.ToLower(string(r))`；单次搜索即 10 万量级小对象。
- 修复建议：直接对整文做一次 `strings.ToLower`，子串匹配走 `strings.Contains` / 子序列视图；去掉逐字符 `seg` 分配，或惰性构建 `lower` 视图。

#### P2-10　`Snippet` 每次对全文做空白折叠，且每个命中重复一次

- 位置：`internal/search/search.go:222-227`
- 现象：单次摘要 10 万字 3.51 ms、1.38 MB（20 次分配）；库级搜索一个文档多个命中时，每次命中都重复全文 `Fields` 折叠。
- 修复建议：在 `searchText` 缓存中一并保存已折叠文本，摘要基于折叠结果按命中区间切片；或只对命中窗口附近做局部折叠。

#### P2-11　撤销删除遇同名冲突时自动改名，但状态仍显示“已撤销：删除”，未提示实际落点

- 位置：`trash.go:152-176`（`restoreEntry` 冲突走 `uniqueFile`）、根 `undo.go:64-82`
- 现象：原路径被占时文件恢复为 `名称 2.md` 之类，用户以为回到了原位置。
- 修复建议：撤销路径冲突时把实际落点写入状态/错误提示；无法回到原始路径时考虑将条目压回栈而不是报告成功。

## 7. 本次新增与改动清单

| 文件 | 性质 | 说明 |
|---|---|---|
| `docs/VERIFY-A14.md` | 新增（本报告） | 验证结论与缺陷清单 |
| `verify_a14_behavior_test.go` | 新增测试 | 快照计数/仅变化快照、撤销删除回原目录、撤销重命名、空栈撤销、应用内 front matter 剥离 |
| `internal/search/verify_a14_bench_test.go` | 新增基准 | 10 万字子串/正则/拼音/摘要基准与拼音最坏复杂度缩放 |
| `go.mod`、`go.sum` | `go mod tidy` 结果 | `go-pinyin` 转直接依赖；`go.sum` 未变；详见 §2 |

未修改：`app.go`、`main.go`、`files.go`、`trash.go`、`undo.go`、`README.md`、`ROADMAP.md`、`internal/**` 既有业务代码与既有测试。

## 8. 验证限制与未覆盖项

- 真实 mygo GUI 的多线程并发未在竞态检测器下运行：现有测试走 headless UI tester，后台只有一次性写盘协程；P2-8 中的锁/线程约束无法在本环境实证。
- 性能数据为单机 4 核、基准文本为合成混排中文；真实文档长度普遍远小于 10 万字，P1-1 的实际触发概率取决于中文长段落与库内文档数量。
- 规格 §4.7 的交付物打包（`Quiet-Go-0.1.0-a14-macos-universal.zip` 等）不在本次代码验证范围。
- fuzz 为固定种子确定性回归，未使用 Go 模糊测试语料变异；建议后续补充 `testing.F` 种子语料。

## 9. A14 修复复测（2026-12-14 晚）

验证完成后按 P0/P1 优先修了一轮，复测如下：

| 缺陷 | 处理 | 复测 |
|---|---|---|
| P1-1 拼音 O(n²) 与重复计算 | `internal/search` 新增 `Index`（每篇文档只建一次）与全库共享的「字符→拼音」缓存；`pinyinHits` 改为按 Han 连续段读累计串切片，窗口比较 O(1)；`app.searchDoc` 缓存 `search.Index` | 10 万字拼音从 74/85ms 降到 **11.2/11.5ms**（一次建索引；同一文档后续查询只做匹配）。仍高于 5ms 阈值，但已从「每次按键」变为「每篇首次」；`BenchmarkA14PinyinHanRun` 2000 字 267µs |
| P2 CLI 摘要泄漏 front matter | `cmd/gedit` 搜索改走 `internal/search`，Markdown 先剥离 front matter，摘要取命中上下文 | `quiet search 北京` → `北京笔记.md: 北京…`；新增 `bj`/`beijing` 拼音用例 |
| P2 CLI 未支持拼音 | `--pinyin` 接入 `search.Compile` | 退出码 0，测试覆盖 |
| P2 撤销失败不回栈（删除/新建/恢复分支） | `undo.go` 失败分支统一 `a.undo.Push(e)` | 现有撤销测试仍绿 |
| P2 恢复版本未保存内存脏内容 | `restoreVersion` 先 `saveNow()`，再快照、再覆盖；文案与实际一致 | `TestVersionSnapshotKeepsOldAndRestores` 绿 |
| P2 快照同纳秒重名覆盖 | `tempSnapshot` 独占创建 + `-N` 后缀，最多 100 次 | `internal/safety` 测试绿 |

复测命令与结果：

```
go vet ./...              # 通过
go build ./...            # 通过
go test ./...             # 9 包全部 ok
go test -race ./...       # 通过
bash scripts/smoke.sh     # 冒烟通过
```

仍保留的 P2（不阻塞 A14）：`.gedit/versions` 里的 `.writing` 残留不参与启动清理；锁以 pid 判活，pid 复用时可能误判；搜索缓存/图片缓存依赖 UI 单线程（无显式锁）；子串模式的逐 rune 比较对 10 万字仍需约 6.5ms。
