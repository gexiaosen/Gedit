# Gedit 0.2.1

0.2.0 之后的补齐版：窗口形态、表格与特殊块、数据表 v2/v3、SQLite 后端、主题字体、评论锚点、拼写与 Vim、MCP 与 Agent、组件库、导航与搜索、附件清理、多语言。

## 更新描述（可直接用作发版说明）

- 分屏、多窗口、快速笔记与托盘入口
- DocxXML 表格合并单元格与列宽，倒计时/按钮/提醒块
- 数据表多视图（表格/看板/日历/表单）、公式列、关联列；10 万行虚拟化，XLSX 导入导出，`.base` 只读视图
- 数据表可切 SQLite 后端，滤镜与排序下推 SQL，Markdown 内嵌查询块
- 四套主题与字体选择，代码高亮随主题
- 评论锚定到块与字符区间，原文改动后自动重定位或标记失效；表情回应
- 拼写检查与 Vim 键位
- MCP 客户端与本地 Agent 面板（dry-run 预览）
- 子页面列表、文档内目录块、跨库最近浏览、搜索逐行命中
- 未使用附件清理（可撤销）、库外单文件窗口
- 多语言：简体中文 / English / 日本語 / العربية（RTL）

## 版本与许可

- 版本 `0.2.1`，模块 `github.com/gexiaosen/gedit`，许可 GPL-3.0
- 依赖：仅标准库 + MyGo + 纯 Go SQLite 驱动（`modernc.org/sqlite`，无 cgo）

## 构建

```
export GOPROXY=https://goproxy.cn,direct
go tool mygo build -platform linux/amd64
go tool mygo build -platform darwin/universal
```

- Linux 产物在 `build/linux-amd64/`：可执行文件、`.deb`、`.rpm`、`.tar.gz`、`install.sh`、`PKGBUILD`
- macOS 需在 Mac 上构建与签名：`scripts/release.sh` 末尾给出签名与公证提示
- CLI 单独构建：`go build -o gedit ./cmd/gedit`

## 验证记录

| 门禁 | 结果 |
|---|---|
| `gofmt -l .` | 空 |
| `go vet ./...` | 通过 |
| `go build ./...` | 通过 |
| `go test ./... -count=1` | 全部通过（485 个用例） |
| `go test -race ./... -count=1` | 通过 |
| `bash scripts/smoke.sh` | `==> 冒烟通过` |
| `GOOS=darwin GOARCH=arm64\|amd64 CGO_ENABLED=0 go build ./...` | 通过 |
| `go tool mygo build -platform linux/amd64` | 成功，二进制 20.0 MB，deb/rpm/tar.gz 齐备 |

## 已知限制

- 分组视图、看板/日历/表单仍走全量渲染，虚拟化只覆盖扁平表
- XLSX 不写共享字符串表与样式，多 sheet 只读第一个；公式只读缓存值
- SQLite 的 `GROUP BY` 未下推，公式列与关联列的 SQL 条件只覆盖文本键
- DocxXML 暂不支持内嵌 `query` 块（Markdown 支持）
- 富文本编辑视图无法承载内嵌目录块，降级为提示；子页面仅由反链推导，不读 front matter parent
- 托盘依赖系统托盘后端，缺失时降级为应用内入口
- 明确不做：画板、LaTeX/Mermaid 渲染、分栏、无障碍专项、多人协作；同步与移动端/Web 暂缓