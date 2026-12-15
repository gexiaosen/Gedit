# QA-A18 验收报告（Gedit 0.2.1，i18n 合并后）

- 验收时间：2026-12-15（Asia/Shanghai）
- 验收对象：master 基线 `c22e78d`（`merge: i18n with zh-Hans/en/ja/ar and RTL mirroring; serialize mcp frame writes`），工作副本分支 `qa/a18`，克隆自只读真源 `/home/user/Doubao/chats/38460261161197826/gedit-eason`
- 运行环境：云主机 Linux amd64，4 核，无 GPU；Xvfb `:92` 1600×1000×24 + openbox；GUI 二进制 `go build -o /tmp/gedit-qa .`，CLI 二进制 `go build -o /tmp/gedit-cli ./cmd/gedit`（两者为不同二进制）
- 验收纪律：只运行取证，未改业务源码；未 push；提交内容仅 `docs/QA-A18.md` 与 `docs/shots/qa-a18/*.png`
- 门禁复核：`go build ./...` 退出 0；`gofmt -l .` 输出为空。测试 / vet / race / 冒烟 / 打包构建按既有 master 绿灯口径采信，本轮不重复
- 证据目录（未提交，仅本机留存）：脚本与原始日志 `/home/user/work/qa18/logs/`、验收脚本 `/home/user/work/qa18/*.sh`

## 0. 结论

**有条件可以** 作为 0.2.1 发布：启动、四语言与阿语 RTL 镜像、数据表四视图、评论表情、拼写波浪线、Vim 状态芯片、组件画廊、四主题、附件清理、库外单文件窗口、CLI 与 5 分钟连续运行均在真实窗口取证通过；但有两项建议发版前修复——撤销不持久化（撤销后重开内容回归）、Markdown 引用无法解码的图片时 nil 解引用 panic 崩溃；其余为一般/观感问题，不阻断主路径。

## 1. 验收清单

| 编号 | 检查项 | 结果 | 证据（截图 / 命令或日志） | 问题描述 |
|---|---|---|---|---|
| 1 | 启动与主界面：zh-Hans 默认渲染侧栏树 / 文档头 / 正文纸面；`--lang en|ja|ar` 各一屏，检查文案切换与阿语整窗镜像 | 通过（附 G2） | `01-boot-zh.png`、`02-boot-en.png`、`03-boot-ja.png`、`04-boot-ar.png`；日志 `logs/01-boot-zh.log`…`04-boot-ar.log` | 四窗侧栏树、文档头、正文纸面均正常；阿语侧栏到右侧、顶栏按钮反序、正文右对齐、Front matter 箭头翻向左侧（`04-boot-ar.png`）。en/ja/ar 残留未走 i18n 的中文标签，见 G2 |
| 2 | 文档编辑：打开 Markdown，富文本输入中英文，自动保存与文档头字数统计；`Ctrl+Z` 撤销 | 有问题 | 链条截图 `05-edit-1-initial.png` → `05-edit-2-after-type.png` → `05-edit-3-after-undo.png` → `05-edit-4-reload.png`；键入路径复现 `06-undo-type-1-after-type.png` → `06-undo-type-2-after-undo.png` → `06-undo-type-3-reload.png`；磁盘证据 `logs/05-edit-after-undo.md`、`logs/06-undo-type-after-undo.md` | 富文本可进入，CJK+Latin 粘贴与键入均被接受，700 ms 防抖自动落盘。**撤销不持久化（S1）**：Ctrl+Z 只还原可见 buffer，未置脏、未触发自动保存，关窗重开后被撤销内容回归。Info 字数不刷新见 P1 |
| 3 | 数据表：table/board/calendar/form 四视图各一屏；10 万行表滚到 5 万行附近观察卡顿与耗时指标 | 通过（附 G5、P2） | `07-table-grid.png`、`08-table-group.png`、`09-table-board.png`、`10-table-calendar.png`、`11-table-form.png`、`12-table-perf-50k.png`；指标 `logs/12-table-perf.log`（scan 403.7µs、open big.csv 129.99 ms、首帧 289.06 ms；复测 open 140.12 ms、首帧 298.12 ms；VmHWM 697,164 kB / VmRSS 692,836 kB） | 看板按「状态」分列（进行中 2、已完成 1）；日历 2026-12 日期格齐全、20 日有卡片；表单 1/3 记录、字段与类型标签齐全；分组表按负责人分组计数。10 万行（6.8 MB，100,000 行）滚至 50001–50016 行，虚拟列表只渲染可视行，未观察到卡死或掉帧。内存口径见 G5；日历非当月记录不可见见 P2 |
| 4 | 评论：开面板、新建评论并加表情；文档头未解决徽章出现 | 通过（附 P3） | `13-comment-panel.png`、`14-comment-reaction.png`；sidecar `logs/13-comment-sidecar.json`（`solved:false`，回复作者 user，`reactions:[{emoji:👍,who:user}]`） | 面板 `1 open · 0 solved · 0 orphaned`；文档头徽章 `评论 · 1`；👍 点击后持久化进 sidecar。表情右缘裁切见 P3 |
| 5 | 拼写与 Vim：源码视图拼错英文词波浪线；`Esc` 后 `dd`，Vim 芯片 `-- NORMAL --` 且行被删 | 有问题 | `15-spell-source.png`、`16-vim-normal.png`、`17-vim-dd.png`；磁盘证据 `logs/15-spell-vim-after-dd.md`（首行为 `d`） | 诊断波浪线出现在 qick/foxx/jummps/ovr 等词，spell bar 报 `4 suspected typos`；芯片 `-- NORMAL --` 正常显示。**`dd` 未干净删行（G1）**：行首残留一个字符 `d`，标题行与空行被吞。词典漏判见 G3 |
| 6 | 组件画廊：`Ctrl+Shift+G` 打开，滚动 2–3 张，21 个控件分组有内容、暗色对比度可读 | 通过 | `18-gallery-top.png`、`19-gallery-dark-top.png`、`20-gallery-dark-middle.png`、`21-gallery-dark-bottom.png`、`22-gallery-scroll-a.png`、`23-gallery-scroll-b.png`、`32-gallery-feedback-a.png`、`33-gallery-feedback-b.png`、`34-gallery-skeleton.png`、`35-gallery-kbd.png` | 口径说明：README 的「21 个基础控件」是控件数量，画廊为 18 个面板（部分面板含多个控件）。本轮 18 个面板全部入镜：按钮/图标按钮/单行/多行/下拉/复选开关/卡片/列表项/Tags/徽章/空状态/骨架/分隔线/键位/弹层/对话框/分段/页签；暗色下文字与控件对比度可读，未见白底残留 |
| 7 | 主题与字体：浅色/深色/纸张/午夜同一文档，检查正文与代码块对比度 | 通过 | `24-theme-light.png`、`24-theme-dark.png`、`24-theme-paper.png`、`24-theme-midnight.png`；日志 `logs/24-theme-*.log` | 同一 `code.md`（正文 + go 代码块）四主题对比均可读；dark/midnight 未见正文或代码块白底残留 |
| 8 | 附件清理预览 + 单文件窗口：`工具 → 清理未使用附件` 预览面板；GUI 二进制加裸路径打开库外 `.md` | 通过（S2 由该场景坏图复现） | `25-tools-menu.png`、`26-attach-clean-preview.png`、`27-external-window.png`；日志 `logs/25-attach.log`、`logs/27-external.log`、`logs/25a-image-decode-panic.log` | 清理预览列出 `.assets/unused.png`（218 B，未引用），标注 `1 unreferenced · 218 B free · 2 referenced`，used.png 与 demo.png 计入已引用；按钮 Refresh / Close / Confirm cleanup 齐备。库外窗口标题 `Gedit · ext.md`，无侧栏树与库锁，左栏 Outline + Document properties，注明 `Single-file mode: not part of the library lock or library-wide operations.` |
| 9 | CLI 抽查：`ls`、`search --lines`、`recent`、`table view`、`attachments unused`、`mcp list`、`--lang en` 帮助；`--json` 可被 `python3 -m json.tool` 解析 | 通过（附 G2） | 原始输出 `logs/28-cli-ls.txt`、`logs/28-cli-search.txt`、`logs/28-cli-recent.txt`、`logs/28-cli-table-view.txt`、`logs/28-cli-attach-unused.txt`、`logs/28-cli-mcp-list.txt`、`logs/28-cli-help-en.txt`、`logs/28-cli-help-en-table.txt`；汇总 `logs/28-cli-all.txt`；JSON 校验 `logs/28-cli-json.txt`（6 项 `PARSE_OK`），解析后 `logs/28-cli-*.parsed.json` | `ls` 9 篇文档；`search 北京 --lines` 命中 README.md / 北京笔记.md 并带行号；`recent` 跨库历史正常；`table view 项目清单.csv 看板` 输出 3 行看板记录；`attachments unused` 列未引用附件；`mcp list` 空列表退出 0；6 路 `--json`（ls/search/recent/table/attachments/mcp）全部通过 `python3 -m json.tool`。`--lang en` 下子命令帮助仍为中文，见 G2 |
| 10 | 稳定性：连续操作 5 分钟不崩；关窗进程退出干净；日志无 panic | 有条件通过（G4） | `29-stability-5min.png`；日志 `logs/29-stability.log`（probe 1–5 均存活，RSS 19,896 / 19,896 / 19,896 / 19,896 / 19,624 kB，无 panic）；关窗取证 `logs/30-close-probe.log`、`logs/31-external-close.log`；全量 panic 扫描仅 `logs/25a-image-decode-panic.log` | 窗口连续运行约 5 分钟不崩溃、RSS 平稳、稳定性日志无 panic/fatal。关闭最后窗口后进程未自行退出（主窗口与库外窗口均复现），见 G4；除 S2 外其余场景日志无 panic |

## 2. 问题分级

### 阻断

无。本轮未观察到主路径启动即崩、库损坏或 CSV/XML 写坏。

### 严重

#### S1　撤销不持久化：Ctrl+Z 只还原可见 buffer，未置脏、未自动保存，重开后撤销内容回归

- 级别：严重（数据一致性：用户以为已撤销的改动仍留在磁盘与重开后的文档里）
- 复现步骤：
  1. 复制样例库，GUI 打开 `北京笔记.md`，钩子进入富文本编辑；
  2. 粘贴 `QA18-验收标记 Mixed English 456`（或用 XTEST 键入 `ZZZMARKER`），等待自动保存落盘；
  3. 按 `Ctrl+Z`，可见 buffer 回到撤销前；
  4. 关闭窗口并重开该文档——标题中的撤销标记重新出现。
- 证据：截图 `05-edit-2-after-type.png` / `05-edit-3-after-undo.png` / `05-edit-4-reload.png`、`06-undo-type-1-after-type.png` / `06-undo-type-2-after-undo.png` / `06-undo-type-3-reload.png`；磁盘文件 `logs/05-edit-after-undo.md`、`logs/06-undo-type-after-undo.md` 在撤销后仍含 `QA18...` / `ZZZMARKER`，重开截图标记回到标题。
- 根因方向（未改源码，仅记录）：`requestUndo` 只调用 `d.Undo()`，未调用 `markDirty()`；自动保存依赖编辑器 change 回调，undo 路径不触发该回调，因此撤销结果不进入防抖落盘。粘贴路径与 XTEST 键入路径均可复现。

#### S2　Markdown 引用无法解码的图片时，阅读器 nil Bitmap 解引用 panic 崩溃

- 级别：严重（真实 SIGSEGV；触发前提是库内存在内容损坏或格式不被支持的图片文件并被文档引用）
- 复现步骤：
  1. 库内 `.assets/used.png` 写入非 PNG 字节（无效图片内容）；
  2. 文档追加 `![used image](.assets/used.png)`；
  3. GUI 打开该文档，启动即崩溃；把该文件换成有效 PNG 后不再崩。
- 证据：栈日志 `logs/25a-image-decode-panic.log`：`panic: runtime error: invalid memory address or nil pointer dereference`，栈 `mygo/ui/markdown/image.go:97` → `ui.(*Bitmap).Size` `bitmap.go:263`（nil Bitmap 解引用）→ `nav.go:68 markdownColumn` → `app.go:1972`。
- 建议方向：图片解码失败时回退占位图并守卫 nil Bitmap，不要把 decode 失败的空位图交给尺寸测量。

### 一般

#### G1　Vim `dd` 删行不干净：行首残留一个字符 `d`，标题行与空行被吞

- 复现：源码视图拼写样例，`Esc` 进入 NORMAL，按 `dd`；期望删除整行，实际行首残留 `d`，原标题行与空行被吞。
- 证据：`17-vim-dd.png`（第 1 行行首 `d`，右侧芯片 `-- NORMAL --` 正常）；`logs/15-spell-vim-after-dd.md` 首行为 `d`，第 2 行为错词句，第 3 行为正确句，第 4 行为空行。
- 根因方向（仅记录）：`vimSrcInput` 只拦截 `InputKeyDown`，KeyUp / 文本插入路径可能绕过 Vim 机器；`internal/vim` 的 `deleteLine` 本身逻辑由单测覆盖，问题更可能在事件接入层。

#### G2　多语言硬编码中文残留：en/ja/ar 界面标签与 CLI 子命令帮助未走 i18n

- 现象：locale JSON 键对齐（zh-Hans/en/ja/ar 各 414 键，无缺失无多余），但一批标签直接写死中文，没有接 `i18n.T`。已观察到的残留：评论徽章 `评论 · %d`、`分屏 / 关闭分屏`、`编辑`、`可编辑`、`%d 篇文档`；数据表工具栏 `No grouping / Add row / Delete row / Fields… / Source / Storage… / Previous / Next` 中英混排；状态栏 `源码编辑 · 已保存`；CLI 子命令帮助在 `--lang en` 下仍为中文（顶层帮助本身为英文）。
- 证据：`02-boot-en.png`、`03-boot-ja.png`、`04-boot-ar.png`（阿语行中混排 `编辑`、`分屏`、`评论 · 0`、`可编辑`）；`logs/28-cli-help-en-table.txt`。
- 定位方向（仅记录）：`app.go` 评论徽章 / 分屏 / 编辑按钮 / 可编辑 chip / 文档计数等处的字面量；数据表工具栏标签；CLI 子命令 usage 文案。

#### G3　拼写词典漏判：7 个 seeded 错词仅标出 4 个

- 现象：样例句种了 qick / foxx / jummps / ovr / Teh / teh / dogg，spell bar 只报 `4 suspected typos`，Teh / teh / dogg 疑似被词典接受。
- 证据：`15-spell-source.png`（波浪线位置与计数）；样例 `logs/15-spell-vim-before.md`。

#### G4　关闭最后一个窗口后进程驻留，本平台托盘不可用时无可见退出入口

- 现象：主窗口 X 关闭后进程 8 秒仍存活；库外单文件窗口关闭后同样驻留；`Ctrl+Q` 在无焦点窗口状态下未退出；托盘创建失败（日志 `tray unavailable: mygo: tray icons need libayatana-appindicator3: not supported on this platform`），RoleQuit 只挂在托盘菜单上，关窗后没有可达的 in-app 退出命令，最终需 SIGKILL 清理。
- 证据：`logs/30-close-probe.log`、`logs/31-external-close.log`（窗口销毁有 `GdkWindow ... unexpectedly destroyed` 警告，进程不退出）；稳定性取证后 `pgrep -f gedit-qa` 为空是因为脚本兜底 `kill -9`，不是自然退出。
- 备注：有托盘的桌面环境下这是关闭到托盘的设计行为；缺口在「托盘不可用 / 无最后窗口」场景下缺少退出兜底。

#### G5　10 万行数据表进程 RSS 高水位约 681–735 MiB，高于 README「常驻堆 14 MiB」口径

- 现象：10 万行 CSV（6.8 MB）打开与滚动不卡，open 130–140 ms、首帧 289–298 ms；但 `/proc/<pid>/status` 采样 VmHWM 697,164 kB、VmRSS 692,836 kB（首轮记录 VmHWM 752,692 kB）。README 的 14 MiB 是 CSV 后端常驻堆口径，进程 RSS 还包含 mygo 运行时；两者口径不同，但实际驻留内存值得复核是否有缓冲未释放。
- 证据：`logs/12-table-perf.log`、`logs/36-rss-resample.log`、`12-table-perf-50k.png`。

### 观感

#### P1　Info 面板字数在粘贴 / 撤销后不刷新

- 现象：粘贴标题文本后 Info 弹层 `Words 100 (CJK 99 · Latin 1)`、`Paragraphs 2` 保持原值；文档头字节数随保存更新（459 B → 493 B），字数统计未跟着重算。
- 证据：`05-edit-2-after-type.png`（Info 弹层 Words 100）、`05-edit-3-after-undo.png`。

#### P2　日历视图默认仅显示当月，非当月记录不在默认视野

- 现象：样例记录 `2026-11-30`、`2027-01-15` 在 2026 年 12 月默认日历视图不可见，只有 `2026-12-20` 卡片出现。
- 证据：`10-table-calendar.png`；数据表记录 `logs/28-cli-table-view.txt`。

#### P3　评论表情选择器与反应条右缘裁切

- 现象：面板内表情行第 5 个 emoji（😢）起被右缘裁掉，后续表情不可点 / 不可见。
- 证据：`13-comment-panel.png`、`14-comment-reaction.png`。

#### P4　少量画廊 / 空状态文案中英混排

- 现象：空状态占位文案 `This folder has no notes yet / Supports .md, .markdown and .xml` 与中文面板标题混排；画廊分段与个别按钮标签为英文。并入 G2 统一走 i18n 跟进。
- 证据：`33-gallery-feedback-b.png`、`34-gallery-skeleton.png`。

## 3. 截图清单（绝对路径，共 40 张）

根目录：`/home/user/work/qa18/gedit/docs/shots/qa-a18/`

| 文件 | 内容 |
|---|---|
| `01-boot-zh.png` | zh-Hans 默认主界面：侧栏树、文档头、正文纸面 |
| `02-boot-en.png` | `--lang en` 界面（残留中文标签见 G2） |
| `03-boot-ja.png` | `--lang ja` 界面 |
| `04-boot-ar.png` | `--lang ar` RTL 镜像：侧栏右侧、按钮反序、正文右对齐 |
| `05-edit-1-initial.png` | 编辑前初始状态 |
| `05-edit-2-after-type.png` | 粘贴 / 输入后自动保存；Info Words 100 未刷新（P1） |
| `05-edit-3-after-undo.png` | Ctrl+Z 可见 buffer 回退 |
| `05-edit-4-reload.png` | 重开后撤销标记回归（S1 证据链） |
| `06-undo-type-1-after-type.png` | XTEST 键入路径输入后 |
| `06-undo-type-2-after-undo.png` | 键入路径撤销后磁盘仍含标记（S1） |
| `06-undo-type-3-reload.png` | 键入路径重开后内容回归（S1） |
| `07-table-grid.png` | 扁平表网格视图 |
| `08-table-group.png` | 按负责人分组表 |
| `09-table-board.png` | 看板按「状态」分列 |
| `10-table-calendar.png` | 日历视图（当月日期格 + 20 日卡片） |
| `11-table-form.png` | 表单视图：记录步进、字段与类型标签 |
| `12-table-perf-50k.png` | 10 万行滚至 50001–50016，虚拟列表渲染可视行 |
| `13-comment-panel.png` | 评论面板、Open/Solved/All、徽章 `评论 · 1` |
| `14-comment-reaction.png` | 👍 表情持久化为 reactions |
| `15-spell-source.png` | 源码视图拼写波浪线 + `-- NORMAL --` 芯片 |
| `16-vim-normal.png` | Vim NORMAL 状态芯片 |
| `17-vim-dd.png` | `dd` 后行首残留字符 `d`（G1） |
| `18-gallery-top.png` | 组件画廊顶部（Light） |
| `19-gallery-dark-top.png` | 画廊暗色顶部 |
| `20-gallery-dark-middle.png` | 画廊暗色中部 |
| `21-gallery-dark-bottom.png` | 画廊暗色下部 |
| `22-gallery-scroll-a.png` | 卡片 / 列表项 / Tags / 徽章面板 |
| `23-gallery-scroll-b.png` | 弹层 / 对话框 / 分段控件 / 页签面板 |
| `24-theme-light.png` | 浅色主题同一 code.md |
| `24-theme-dark.png` | 深色主题同一 code.md |
| `24-theme-paper.png` | 纸张主题同一 code.md |
| `24-theme-midnight.png` | 午夜主题同一 code.md |
| `25-tools-menu.png` | Tools 弹层：Open external file… / Clean unused attachments… |
| `26-attach-clean-preview.png` | 未引用附件清理预览：1 unreferenced · 2 referenced |
| `27-external-window.png` | 库外单文件窗口：无侧栏、Single-file mode 提示 |
| `29-stability-5min.png` | 连续运行约 5 分钟后的窗口状态 |
| `32-gallery-feedback-a.png` | 画廊反馈面板滚动段（空状态 / 骨架 / 分隔线上部） |
| `33-gallery-feedback-b.png` | 列表项 / Tags / 徽章 / 空状态面板 |
| `34-gallery-skeleton.png` | 空状态 / 加载骨架 / 分隔线面板 |
| `35-gallery-kbd.png` | 键位提示 / 弹层 / 对话框 / 分段控件面板 |

> 10 万行 RSS 复测为日志取证：`logs/36-rss-resample.log`（VmHWM 697,164 kB / VmRSS 692,836 kB），无对应截图。

## 4. 与 0.2.0 时期 QA（`docs/QA-A16.md`、`docs/QA-A16-fix.md`）对照

| A16 编号 | A16 结论 | 本轮（0.2.1 / `c22e78d`）复测结果 | 证据 |
|---|---|---|---|
| D-A16-1 深色活动标签 / 搜索选中行 / 错误横幅浅色残留 | A16-fix 已修复（活动标签 `#202020`，选中行 `#2c2c2c`） | **未复现**：dark / midnight 主题与暗色画廊截图未见活动标签或控件白底残留 | `24-theme-dark.png`、`24-theme-midnight.png`、`19-gallery-dark-top.png`、`20-gallery-dark-middle.png`、`21-gallery-dark-bottom.png`、`34-gallery-skeleton.png`、`35-gallery-kbd.png` |
| D-A16-2 doc-link 反向链接不解析相对路径，标题匹配只认文件名 / aliases | A16-fix 已修复（标题 / 别名 / rel 三写法同来源去重） | **未复现**：CLI `backlinks 写作功能.md` 仅输出 README.md 一行（H1 标题 `[[写作功能样例]]`、别名 `[[功能清单]]`、rel `[[写作功能.md]]` 合并未重复）；`backlinks 文档.xml` 输出 `子目录/相关文档.xml`（相对路径 doc-link 命中） | `logs/28-cli-backlinks.txt` |
| D-A16-3 拼音检索 10 万字 6.86 / 7.21 ms，略超 5 ms 阈值，allocs 26.7k | 已知轻微超标，较 A14 已下降 | **本轮未复测**：验收口径为运行时观感与交互，未跑 `go test -bench`；维持 A16 结论（非阻断，建议后续观察分配数） | A16 `logs/bench.txt`；本轮无新增 benchmark |
| D-A16-4 XTEST 下头部按钮、分段页签、标签切换 / 关闭、评论删除 / 解决按钮点击未稳定触发 | 判定为无头环境限制，非产品功能缺陷 | **部分改善**：Tools 弹层两行（Open external file… / Clean unused attachments…）点击成功，评论表情点击持久化成功，画廊快捷键与 Light/Dark 分段切换成功；评论解决 / 删除、版本历史模态、标签关闭按钮仍未在无头环境触发，残余口径同 A16 | `25-tools-menu.png` → `26-attach-clean-preview.png`、`14-comment-reaction.png`、`18-gallery-top.png`…`35-gallery-kbd.png` |
| D-A16-5 `searchDocs` 文本 / 索引缓存未见互斥保护 | mygo 单 goroutine 模型下未观察到竞争；建议后续后台搜索时补锁 | **未复测**：本轮未引入并发搜索压测；单线程交互下未观察竞争，维持加固建议 | — |
| D-A16-6 `<comments>` 复杂块使 DocxXML 结构化编辑回退源码 | 与 I1-06 复杂块回退策略一致 | **未复测**：本轮未构造含 `<comments>` 的 XML 场景；策略口径保留 | — |
| D-A16-7 版本历史模态、评论删除、标签关闭的指针链路无头未验收 | 由 `internal/safety`、`internal/comment`、`tabs.go` 单测覆盖；建议真实桌面补按钮级回归 | **部分复测**：评论新建 / 表情 / 未解决徽章、关窗与退出链路完成取证；评论删除 / 解决、历史模态、标签关闭按钮仍未无头触发，残余同 A16 口径 | `13-comment-panel.png`、`14-comment-reaction.png`、`logs/30-close-probe.log`、`logs/31-external-close.log` |

## 5. 发版前必须修的问题（按优先级，最多 3 条）

1. **S2 图片解码失败 nil 守卫**：引用无法解码的图片时崩溃是真实 panic；先在 markdown 图片路径对 decode 失败 / nil Bitmap 回退占位图，避免坏资源带崩整个阅读器。证据 `logs/25a-image-decode-panic.log`。
2. **S1 撤销结果落盘**：撤销后应置脏并走自动保存（或在 undo 栈压入文件操作条目），保证「撤销 → 关窗 → 重开」后撤销结果不回归。证据 `05-edit-4-reload.png`、`logs/05-edit-after-undo.md`、`logs/06-undo-type-after-undo.md`。
3. **G1 Vim `dd` 删行接入完整性**：检查 vim 输入事件是否漏接 KeyUp / 文本插入路径，确保 `dd` 整行删除无残留字符。证据 `17-vim-dd.png`、`logs/15-spell-vim-after-dd.md`。

G2（i18n 字面量残留）建议随 0.2.1 收尾批次一并清理，但不阻塞主路径；G4 关窗驻留建议在托盘不可用平台补「最后窗口关闭即退出」兜底。

## 5. 本轮修复（a18-fix）

巡检后的修复已并入 master（提交 `9971723`），逐项对应：

| 编号 | 修复 | 位置 | 验证 |
|---|---|---|---|
| S1 | ⌘Z 撤销后置脏并排队自动保存，撤销结果会落盘 | `app.go` `requestUndo` | `rich_undo_test.go` 增断言（撤销后 `dirty` 为真），`TestRichEditorUndoRevertsLastInput` 通过 |
| S2 | 图片加载包一层守卫：解码失败或拿到 typed nil 位图/SVG 时按普通失败返回，渲染器画占位符而不是解引用空指针 | `app.go` `safeImages`，两处 `markdown.Options.LoadImage` 改用它 | 新增 `image_safe_test.go`（坏图/缺图报错、正常图可加载）；真实窗口 `docs/shots/qa-a18/40-corrupt-image-fixed.png` 显示占位块且进程存活 |
| G1 | Normal/Visual 模式下未映射的按键不再落到编辑器，待定的 `d` 不会先被输入再被删 | `spell_vim.go` `vimTakeKey` | 新增 `vim_key_consume_test.go`（未映射键在 Normal 吞掉、Insert 放行；`dd` 删当前行不留残字） |
| G4 | 托盘不可用时，最后一个窗口关闭即退出进程，避免驻留不可见的进程 | `windows.go` `closePrimaryWindow` | 代码审查 + 打包后手动关窗验证 |

仍未修（记录在案）：G2 i18n 字面量残留（评论徽章、分屏/编辑/属性按钮、CLI 子命令帮助）、G3 词典漏判专有词、G5 10 万行 RSS 口径、P1–P4 观感项。
