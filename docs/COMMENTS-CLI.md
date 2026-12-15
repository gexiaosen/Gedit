# 评论命令行（`gedit comment`）

`comment` 子命令组读写与 GUI **完全同一份**评论数据，不引入第二套存储：

- DocxXML 页面：评论写在页面的 `<comments>` 块里（`internal/comment/xml.go`）。
- Markdown 笔记：评论写在 `.gedit/comments/<sha16>.json` sidecar（`internal/comment/sidecar.go`）。

CLI 与 GUI 创建的评论可以互相操作：评论 id、回复 id、引文锚点、反应列表在两种后端里格式一致。

## 命令

```
gedit comment list <文档> [--state open|resolved|all] [--json]
gedit comment add  <文档> --body "文本" [--author 名字] [--quote "原文"] [--block N]
gedit comment add  <文档> --body "文本" --start-block N --start-offset K --end-block M --end-offset L
gedit comment reply <文档> <评论id> --body "文本" [--author 名字]
gedit comment resolve <文档> <评论id>
gedit comment reopen  <文档> <评论id>
gedit comment delete <文档> <评论id> [--yes]
gedit comment react  <文档> <评论id> <emoji>
```

全局参数（与其他 CLI 命令一致）：`--library/-L`、`--json`、`--lang`；错误写 stderr，退出码 `0` 成功、`1` 业务失败、`2` 用法错误。

## 锚点与引文

- `--quote "原文"`：只给引文。保存时复用 GUI 同一套解析：先按块索引 + 引文 + `QuoteHash` 命中（Hit）；哈希漂移后按子串在其他块/区间重定位（Relocated）；找不到则标记为失效评论（Orphaned），保留为全文评论。
- `--block N`：直接给定块索引（从 0 开始），区间覆盖整块；同时给 `--quote` 时引文优先。
- 范围参数 `--start-block / --start-offset / --end-block / --end-offset`：跨块引用时使用；偏移按 rune 计数，块索引或偏移越界退出码 1，四个参数缺任意一个退出码 2。引文自动从起始块偏移处到结束块偏移处截取，并写入 `QuoteHash`。范围参数不能与 `--block` 同时使用。
- 两者都不给：全文评论（`whole`）。
- 块来自文档纯文本：Markdown 去掉 front matter 后按行，DocxXML 按 `PlainText` 行；与 GUI 源文本模式一致。

## 字段与 JSON

`--json` 输出（`list` / `add` / `reply` / `resolve` / `reopen`）：

```json
{
  "rel": "notes/plan.md",
  "kind": "markdown",
  "state": "open",
  "threads": [{
    "id": "c7AFR4SDJ77M4",
    "state": "open",
    "whole": false,
    "orphaned": false,
    "quote": "紫云英计划第一行",
    "anchor": {"blockIndex": 1, "blockTag": "line", "rangeStart": 0, "rangeEnd": 12, "quoteHash": "..."},
    "solved_by": "",
    "solved_at": 0,
    "created_at": 1797314544,
    "reply_count": 1,
    "reactions": [{"emoji": "👍", "who": "user"}],
    "replies": [
      {"id": "r9RAYS8A5JDEJ", "author": "张三", "at": 1797314544, "text": "先看这里", "reactions": []}
    ]
  }]
}
```

- `id`：线程 id，`c` 前缀；回复 id 为 `r` 前缀，后接 12 位 base36（`comment.NewID`）。
- `state`：`open` / `resolved`；`orphaned` 表示引文已找不到。
- `reply_count`：根回复之外的讨论回复数；`replies` 含根回复在内的完整列表。
- `reactions`：线程级反应；回复级反应在对应 `replies[].reactions` 里。

## 规则

- 作者：`--author` 优先；省略时取偏好里的作者名，再退到 `USER` 环境变量，最后 `我`（与 GUI `prefs.AuthorName()` 一致）。
- 表情：固定 8 个（👍 ❤️ 🎉 😀 😮 😢 😡 👀），`react` 再次点击同一表情即取消；未知表情退出码 1。
- 删除：不加 `--yes` 只打印将删除的评论（id、回复数、摘要）并退出码 `1`，线程保留；加 `--yes` 才真正删除。写盘走 `internal/safety` 原子写；XML 覆盖前先写版本快照。
- `--state` 过滤：`open`（默认）未解决、`resolved` 已解决、`all` 全部。

## 与 GUI 的互操作

- GUI 新建/回复/解决/重开/反应 → CLI `list` 可见，`reply` / `resolve` / `reopen` / `react` / `delete` 可操作。
- CLI 新建的线程与锚点，GUI 打开后按同一 `Resolve` 逻辑刷新命中/重定位/失效状态。
- Markdown sidecar 与 XML `<comments>` 块都可以被任一侧直接读写；不支持评论的文档类型退出码 1。
- GUI 内联编辑评论正文与 CLI `comment edit` 共用 `comment.Thread.EditReply` 写入路径：改写正文并写入 `Edited` 时间戳；非本人回复（actor 非空且作者不同）拒绝，空正文拒绝。
