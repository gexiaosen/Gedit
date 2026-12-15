# 窗口 / 外设 与 历史 / 安全：0.3.0 补齐说明

本文记录 0.3.0 在「分屏与多窗口」「快速笔记」「历史版本」「回收站」「启动项」
「URL 关联」上补齐到「已有」的模型、配置项、CLI 语义与磁盘约束。未列出的既有
行为（托盘、单实例库锁、`.trash/index.json`、DocxXML 历史快照等）保持 0.2.x 不变。

## 1. 分屏与多面板模型（W02）

- 一个窗口内最多两个面板：主面板 `main pane`，第二面板 `split pane`；方向由
  `splitVertical` 控制（左右 / 上下堆叠），比例 `splitRatio` 持久化到会话记录。
- 两个面板各自独立：独立文档、独立标签页、独立历史栈、独立滚动位置；关闭单侧
  只移除第二面板，不影响主面板。
- 第二面板不再是只读视图：表头提供「编辑 / 查看」切换。编辑态用独立缓冲区，
  不触碰主编辑器的撤销历史；「保存」经临时文件 + 原子 rename 写回文档，失败保留
  缓冲区并把错误显示在状态栏，磁盘文档不变。
- 面板切换、标签关闭、历史前进后退都作用于当前焦点面板。

## 2. 多窗口与库外单文件（W03）

- 次级窗口通过 `openNewWindowRecord` 创建，共享主窗口持有的库锁（`lockGuard`
  计数 +1 / -1），不重复 `Acquire`；最后一个窗口关闭才释放库锁。
- 「在新窗口打开」三个入口：文档右键菜单、命令面板 `newwindow`、快捷键
  `Cmd/Ctrl+N`。
- 窗口状态写入会话 `WindowRecord`：窗口 ID（保证原生 `StateKey` 跨重启稳定）、
  位置 `X/Y`、尺寸 `Width/Height`、分屏方向与比例；重启后按记录恢复。
- 库外单文件窗口不进入库锁范围（与 0.2.x 一致）。

## 3. 快速笔记配置项（W04）

| 偏好键 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `noteFolder` | 字符串（库内相对路径） | 空 | 单笔记文件所在子文件夹；空写入收件箱根目录 |
| `noteTemplate` | 字符串模板 | 空 | 空 = 追加到共享 `收件箱.md`；非空 = 每笔记一个文件 |
| `noteClearAttachments` | 布尔 | 关 | 提交后清空待发附件 |

模板占位符：`{date}`（YYYYMMDD）、`{time}`（HHMMSS）、`{seq}`（当日序号，4 位）、
`{title}`（标题，取自首行并清洗非法文件名字符）。模板产出的文件名不允许逃逸笔记
文件夹；碰撞自动加 ` 2`、` 3` 后缀，不覆盖已有笔记。

全局快捷键 `Cmd/Ctrl+Shift+N`：可注册时正常使用；不可注册时应用内 `globalShortcutOK`
置 false，快速笔记浮层明示降级，并给出命令面板 / 托盘菜单替代路径。

## 4. URL Scheme 与文件关联（W06）

链接格式：

```
gedit://doc/<库内相对路径>?library=<库 ID 或库路径>
```

- 解析在 `internal/appurl`：scheme 必须 `gedit`，host 为 `doc`（弱 shell 丢 host 时
  也接受 `gedit:///doc/<rel>`）；路径做 clean 并拒绝 `..` / 绝对路径 / 未转义遍历。
- 解析失败返回明确错误（`ErrBadScheme` / `ErrBadHost` / `ErrMissingDoc` /
  `ErrTraversal`），CLI 与 GUI 都不静默打开空窗口。
- `library` 参数在 GUI 启动前覆盖 `GEDIT_LIBRARY`；CLI `gedit open gedit://...`
  同样经解析后定位文档。

平台关联只生成声明文件，不执行任何系统级注册：

| 平台 | 文件 | 内容 |
| --- | --- | --- |
| Linux XDG | `packaging/associations/gedit.desktop.in` | `MimeType=text/markdown;text/plain;application/xml;text/xml`，URL scheme `gedit` |
| macOS | `packaging/associations/Info.plist.fragment.xml` | `CFBundleURLTypes`（scheme `gedit`）+ `CFBundleDocumentTypes`（md / xml） |
| Windows | `packaging/associations/gedit-url.reg.template` | `gedit` 协议 ProgID 与 `.md` / `.xml` 关联；`@GEDIT_EXEC@` 由打包步骤替换 |

## 5. 快照策略与库预算（H02）

| 偏好键 / CLI 键 | 类型 | 默认 | 范围 |
| --- | --- | --- | --- |
| `versionRetention` | 整数 | 20 | 5–30 |
| `versionMinIntervalSec` | 整数秒 | 0（不限制） | 0–3600 |
| `versionBudgetBytes` | 字节 | 0（不限） | 0–200 MiB |

- 最小间隔：距最新快照不足间隔秒数时跳过本次快照，返回既有快照路径，不写新文件。
- 库预算：写入并按文档保留份数裁剪后，统计库内全部快照与迁移备份目录总字节；超过预算时
  由同一个预算执行器（`Store.EnforceBudget`）淘汰，直到回到预算内。Agent 备份、附件清理、
  数据表迁移等背景维护快照与 `migrate-backup-*` 备份目录纳入同一预算；背景类优先级更低、
  先被淘汰，同组内最旧优先。每条淘汰记录追加到 `.gedit/versions/.evictions.log`
  （时间、`source=` 来源、来源文档、字节数、快照文件名）。
- 建议值与提示：预算默认 0 = 不限的语义保留；设置面板按库内文档体积给出建议上限（文档
  体积的 1/4，向上取整 MiB，下限 32 MiB、上限 200 MiB）。不限预算且快照体积超过建议值时，
  状态栏在本次启动内提示一次，不自动改配置。
- 时钟通过 `Policy.Now` 注入，测试确定性；写入走临时文件 + rename，崩溃不留半截
  快照。GUI 与 CLI 写路径都加载同一份偏好生成 `safety.Policy`。

## 6. 版本命名、单删与另存副本（H03）

- 标签：快照可命名（`SetName`，标签存 `<snap>.name` 旁车文件），GUI 版本面板与
  CLI `gedit version label <rel> --index N [--name 标签]` 共享；空名清除标签。
- 单删：`safety.Store.Delete(rel, version)` 只删除指定快照及其标签 / rel 旁车文件，
  文档与其他快照不动；路径逃逸版本目录会被拒绝。CLI：
  `gedit version delete <rel> --index N`；GUI 版本面板「删除」二次确认后执行。
- 另存副本：`safety.Store.CopyToLibrary(version, destRel)` 把快照字节写入库内新文档，
  目标已存在时自动唯一后缀；CLI：
  `gedit version copy <rel> --index N [--to 目标路径]`，省略 `--to` 时在源文档旁生成
  `-copy-<时间戳>` 副本。快照本身保持不可变。

## 7. 回收站保留策略（H04）

- 保留天数 `trashRetentionDays`：0 = 永久（手动清空），1–30 天可配；偏好经
  `Normalize` 归一化，越界回默认。
- 到期清理：`trash.Expired` / `DryRun` 只列出待删项、不动磁盘与索引；`PurgeExpired`
  真正删除并把每项写入 `.trash/purge.log`（清理时间、原始路径、删除时间、文件 / 目录
  标记），审计日志不被当作回收站条目列出。
- CLI：`gedit trash policy [--days 0..30]`。不带 `--days` 为只读：显示保留策略、待
  清理项与日志路径；带 `--days` 写回偏好并生效。

## 8. 启动项（W07）

- `internal/autostart`：darwin LaunchAgent、linux XDG desktop；偏好
  `autostart` 与磁盘注册双向同步——应用内开关写入偏好后 `Reconcile` 对齐注册，启动时
  对账并改写指向旧路径的残留条目。
- 卸载清理：`Manager.Uninstall()` 移除注册文件（darwin 先 `bootout` 卸载）；CLI
  `gedit autostart off` 同时清偏好与注册。
- 调试 / 预发布构建不注册启动项：`DebugBuild`（版本带 `-` 预发布后缀或
  `GEDIT_DEBUG_BUILD=1`）下 `Reconcile(true)` 跳过写盘；`GEDIT_NO_AUTOSTART=1` 同样跳过。

## 9. 配置与 CLI 一览

```
gedit prefs set versionBudgetBytes 8388608
gedit prefs set versionMinIntervalSec 60
gedit prefs set noteFolder 日记
gedit prefs set noteTemplate "{date}-{seq}-{title}.md"
gedit prefs set noteClearAttachments true

gedit version label 周报.md --index 1 --name 初稿
gedit version delete 周报.md --index 1
gedit version copy 周报.md --index 0 --to 归档/周报副本.md

gedit trash policy
gedit trash policy --days 30
gedit autostart status
gedit autostart off
```
