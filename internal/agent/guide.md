# 开始指南

欢迎使用 Gedit 0.3.0。这份文档介绍库内写作、链接、标签、评论、命令行、Agent/MCP、备份与更新；你可以直接编辑它。

## 文档与目录

- 库根目录下的 `.md` 与 `.xml` 文档都会出现在侧边栏；子目录用于分组。
- 新建文档：`gedit new 笔记/想法 --title 想法`，或在 GUI 中新建。
- 文档标题优先取 front matter 的 `title`，否则取第一个一级标题。

## 双向链接、标签与块

- 用 `[[文档标题]]` 或 `[[路径/文档.md|别名]]` 链接到其他文档；链接未解析时会在体检报告里标为坏链。
- front matter 示例：

  ```yaml
  ---
  tags: [写作, 计划]
  aliases: [别名]
  ---
  ```

- 文档由块组成：`gedit blocks <文档>` 列出标题、段落、列表、表格等块；`gedit outline` 查看大纲。

## 评论

- 选中文本可以锚定评论；整页评论不引用具体段落。
- 评论与文档同库保存：Markdown 存在 `.gedit/comments` sidecar，DocxXML 存在文档内 comments 块。
- 命令行：`gedit comment add|reply|resolve|react|delete`。

## 命令行（CLI）

- 只读：`ls`、`cat`、`search`、`outline`、`recent`、`backlinks`、`tags`、`props`、`blocks`、`links`、`info`、`check`。
- 写入默认 dry-run，加 `--apply` 才落盘：`insert`、`replace`、`delete`、`move`、`set`、`rename`、`duplicate`、`pin`、`mkdir`、`format`、`replace-text`。
- 版本与回收站：`gedit version list|restore`，`gedit trash list|restore`。
- 更多命令见 `docs/CLI-0.3.md`。

## Agent 与 MCP

- 内置 Agent 动作先出 dry-run 计划，确认后才原子写入并记录历史。
- `gedit agent tools` 列出可用动作，`gedit agent history` 回看执行记录。
- `gedit mcp status` 查看 MCP 服务器、工具、资源与提示词状态。

## 备份

- 镜像备份：`gedit backup mirror <目标目录> --apply`，按 sha256 + 大小 + mtime 增量复制。
- Git 快照：`gedit backup git --init`、`--commit`、`--status` 在库根提交本地快照。
- 远程推送是显式动作：`gedit backup git push --remote origin --branch main`；不会自动推送，未配置远程时 `backup mirror` 是替代方案。
- 每次写入前自动留存快照；删除默认进入回收站，可在保留期内恢复。

## 更新、隐私与崩溃报告

- 更新检查只在你主动触发时运行：`gedit update check`、`gedit update notes`、`gedit update download [--apply]`；清单地址可通过参数或环境变量指定。
- 匿名统计默认关闭：`gedit privacy status` 查看；开启后只统计功能使用次数，不含文档内容、路径或标题。
- 崩溃报告默认只写本地：`.gedit/crash/`；开启上报并配置端点后才会上传。

## 帮助与反馈

- 开始指南可随时通过 GUI 工具菜单或 `gedit guide import` 重新导入；已存在时不会覆盖。
- 体检命令 `gedit check` 会汇总坏链、孤立文档与待处理项。
