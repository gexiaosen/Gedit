# Gedit 0.2.0 夜间冲刺工作约定

本文件是并行开发期间所有代理的共同约定。动手前先读完本文件。

## 1. 唯一源码与基线

- 唯一源头：`/home/user/Doubao/chats/38460261161197826/gedit-eason`
  （module `github.com/gexiaosen/gedit`，Bundle ID `com.eason.gedit`）。
- 同目录下 `gedit`、`quiet-go` 是历史备份，**不得**作为源码。
- Quiet 原仓库只读基线：`/home/user/quiet-src-67c844c1`（v0.2.12）。只读，禁止修改。
- 基线状态：`go build ./...`、`go test ./...`、`bash scripts/smoke.sh` 全绿（a14）。

## 2. 并行方式（必须遵守）

每个开发代理都在自己的目录里工作，不要直接改主仓库：

```sh
mkdir -p /home/user/work/<你的名字>
git clone /home/user/Doubao/chats/38460261161197826/gedit-eason /home/user/work/<你的名字>/gedit
cd /home/user/work/<你的名字>/gedit
git checkout -b feat/<工作包>
```

- 分支名、工作包名由子任务指定。
- 完成后：`git add -A && git commit -m "..."`，把**分支名 + 提交哈希 + 变更文件清单 + 一句话摘要**写进最终回复。
- 主代理负责在你的分支上合并、解决冲突、统一验收。**不要**自己合并到 master，也**不要** push。

## 3. 构建与测试环境

- 4 核 Linux，无 GPU；Go 1.27.5。
- 拉依赖必须带 `GOPROXY=https://goproxy.cn,direct`。
- 质量门（缺一不可）：

```sh
gofmt -l .            # 必须无输出
go vet ./...          # 必须无告警
go build ./...        # 必须通过
go test ./... -count=1
```

- 新增逻辑必须有单元测试；修 bug 要有回归测试。
- **不新增第三方依赖**。确实需要时先 `send_message` 问主代理。
- 竞态：`go test -race ./internal/...` 在 CI 里跑；改到并发代码时本地也要跑。

## 4. 代码风格

- 注释写英文；UI 文案写中文；标识符英文。
- 现有惯例：每个功能一个根目录 `.go` 文件（`tree.go`、`trash.go`、`outline.go`、`search.go`、`tabs.go`、`tableops.go`、`media.go`）；
  `app` 结构体的字段按功能分组、每组一段注释；领域逻辑放 `internal/<pkg>`，领域包不 import MyGo。
- UI 用 MyGo 声明式 API（`ui.Column/Row/Button/Text/Split/Popover/...`），参考 `app.go` 现有写法。
- 关键操作（写盘）必须原子写（`writeFileAtomic`）+ 先快照（`snapshotBeforeWrite`）。
- 文档保存路径不要绕过 `a.write`/`a.saveNow`。

## 5. 分工与文件归属

每个子任务会明确列出**你只能改哪些文件**。超出归属范围要改别处时，先 `send_message` 说明理由。

- 公共文件 `app.go` 冲突风险最高：改它之前先确认子任务允许，且尽量只加**新的**小段（新方法放各自的新文件，`app` 结构体字段追加在文件末尾的分组里）。
- `README.md`、`docs/ROADMAP.md` 由主代理统一改，子代理不要动。

## 6. GUI 验证配方（Linux 无头）

```sh
export GOPROXY=https://goproxy.cn,direct
go tool mygo build -platform linux/amd64        # 产物 build/linux-amd64/gedit

Xvfb :99 -screen 0 1600x1000x24 &
export DISPLAY=:99 XDG_RUNTIME_DIR=/tmp/xdg; mkdir -p /tmp/xdg
./build/linux-amd64/gedit testdata/sample-library &
sleep 6
import -window root /tmp/shot.png               # 整屏
xdotool search --name Gedit                     # 找窗口 id，然后 import -window <id>
xdotool key --window <id> ctrl+p                # 模拟按键
```

截图存到自己的工作目录，最终把**截图路径清单**写进回复，供主代理汇总。

## 7. 验收口径

- 功能完成 = 能用 + 有测试 + 不破坏既有测试 + GUI 里点到过（有截图）。
- 数据安全第一：任何写盘路径都不能让用户文档丢失或被截断。
- 遇到无法完成的点，不要硬造；在回复里写清"没做/为什么/建议"。