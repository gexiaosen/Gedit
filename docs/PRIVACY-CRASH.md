# 隐私统计与崩溃报告（X10 / Z02）

两项能力都**默认关闭、默认只写本地**。开关 beside 库目录保存，不进入
文档内容，也不随备份镜像之外的渠道上报。

## 匿名功能统计（X10）

### 存储

- 开关文件：`<库>/.gedit/privacy.json`

  ```json
  { "enabled": false, "endpoint": "" }
  ```

- 本地队列：`<库>/.gedit/telemetry/queue.jsonl`，每行一条计数记录。
- 开关缺失、损坏或字段为空时，一律回退到**关闭、无端点**。

### 采集口径

只允许 `internal/telemetry` 白名单里枚举出来的功能使用计数，事件名在
代码里可枚举、可审计：

| 事件 | 含义 |
| --- | --- |
| `app.launch` | 应用启动次数 |
| `doc.open` | 打开文档次数 |
| `doc.create` | 新建文档次数 |
| `command.run` | 命令行命令执行次数 |
| `agent.action` | Agent 动作执行次数 |
| `backup.run` | 备份（镜像 / Git 快照）执行次数 |
| `comment.add` | 新增评论次数 |
| `guide.import` | 开始指南导入次数 |
| `update.check` | 更新检查次数 |

每条记录只包含时间、事件名、计数与应用版本；**不采集**文档正文、
文件路径、文档标题、作者、标签、机器标识或网络地址。白名单之外的
事件会被 `Record` 拒绝（`ErrBlockedEvent`），不会落队。

### 发送语义

- `enabled = false`：不记录、不排队、不发送。
- `enabled = true` 且 `endpoint` 为空：事件仍计入本地队列，**绝不发送**；
  状态输出与 GUI 说明会明示「未配置上报端点，仅保存在本机库内」。
- `enabled = true` 且 `endpoint` 非空：`Flush` 把队列作为一个 JSON 批
  量 POST 到端点；发送成功才清空队列，失败保留队列等待下次重试。
- 传输层可注入：生产用默认 `*http.Client`，测试用 fake sender 或
  httptest，不走真实网络。

### CLI

```bash
gedit privacy status [--json]
gedit privacy set enabled <true|false>
gedit privacy set endpoint <URL>
```

## 崩溃报告（Z02）

### 存储与开关

- 开关文件：`<库>/.gedit/crash.json`

  ```json
  { "enabled": false, "endpoint": "" }
  ```

- 报告目录：`<库>/.gedit/crash/`，每个崩溃一个 `crash-<时间戳>-<pid>-<序号>.log`，
  文件体为 JSON（见下）。
- **无论开关与否，崩溃都会先落本地报告**；开关只控制是否上传。关闭、
  或开启但端点为空时，报告只留在本机。

### 报告格式

| 字段 | 说明 |
| --- | --- |
| `id` | 报告文件名（库内相对 `<crash>/` 目录） |
| `at` | UTC RFC3339 时间 |
| `version` | `appver.Version` |
| `os` / `arch` | 运行时 `GOOS` / `GOARCH` |
| `source` | `cli` 或 `gui` |
| `panic` | panic 字符串 |
| `stack` | 捕获时的调用栈文本 |

报告不附带文档内容、路径或标题。

### 全局 recover

- CLI 入口与 GUI 主循环都挂了 recover：捕获 panic → 写本地报告 →
  （开关开启且端点配置时）尝试上传，上传失败不删除本地报告 → 按原
  语义退出：CLI 退出码 1，GUI 提示一次后退出 1。
- 上传失败只记录错误，不覆盖、不删除本地报告。

### CLI

```bash
gedit crash list [--json]
gedit crash show <ID> [--json]
gedit crash clear --yes
gedit crash set enabled <true|false>
gedit crash set endpoint <URL>
GEDIT_CRASH_TEST=1 gedit crash test   # 仅测试用的 panic
```

`crash test` 在没有设置 `GEDIT_CRASH_TEST=1` 时拒绝触发，避免误操作生成
真实崩溃报告。

## 边界与已知限制

- 统计与崩溃上报都没有内置默认端点；出厂配置是纯本地。
- 队列/报告没有自动过期清理命令；`crash clear` 只清崩溃报告，统计队
  列在发送成功后自动清空。
- 上传失败的重试依赖下一次 `Flush` / 下一次崩溃，没有后台定时任务。
- 崩溃栈来自 `runtime.Stack`，不含变量快照或内存转储。
