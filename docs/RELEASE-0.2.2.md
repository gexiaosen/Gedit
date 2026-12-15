# Gedit 0.2.2

0.2.1 之后的补齐版：模板与偏好 CLI、评论 CLI、文件夹视图、HTML 只读、自启动、自定义 CSS、CJK 字体、对外 MCP server 与插件骨架、思源真实 `.sy` 导入、Git 镜像备份、GFM 表格降级、拼写与 Vim 补齐。

- 版本 `0.2.2`，模块 `github.com/gexiaosen/gedit`，许可 GPL-3.0
- 提交基线：master `4166b21` 起的这一批；本说明只记录交付口径，不重复跑 Go 门禁

## 更新描述（可直接用作发版说明）

- 模板保存与 `template list|save|new`；编辑行为开关与 `prefs` CLI；正文缩放
- 评论 CLI，与 GUI 共用评论存储与块锚点
- 文件夹卡片/列表视图与排序；`.html` 只读打开
- 登录自启动（darwin/linux）；自定义 CSS 主题（`:root` 子集）；CJK 字体标注与下载
- 对外 MCP server（6 个工具，写操作默认 dry-run）与 Claude/Codex 插件骨架
- 思源真实 `.sy` 工作空间导入；本地镜像与 Git 快照备份
- GFM 表格转数据表、数据表列宽自适应；拼写与 Vim 命令补齐

## 新增能力

### 1. 模板

- GUI：属性/导出菜单「存为模板」弹窗（冲突覆盖或另存副本）；命令面板 `cmd:template`。
- CLI：`gedit template list|save|new`（占位符替换、DocxXML 自动转 Markdown、`--json`、退出码 0/1/2）；模板目录 `<库>/.gedit/templates/<name>.md`。文档 `docs/TEMPLATES.md`。

### 2. 编辑行为开关与正文缩放

- GUI：外观面板「编辑」分组；CLI `gedit prefs get|set|--json`。键：autoSaveMs（300/700/1500/3000）、smartPunctuation、tabWidth（2/4/8）、softWrap、pastePlainText、autoPair、codeWrapIndent；自动保存延迟读偏好。
- 正文缩放：`⌘=` / `⌘-` / `⌘0`（Linux Ctrl 同位），0.8–1.6 步进 0.1，持久化 bodyZoom，2 秒提示浮层；与 FontSize/PageWidth 正交。文档 `docs/EDITING-OPTIONS.md`。

### 3. 评论 CLI

- CLI：`gedit comment list|add|reply|resolve|reopen|delete|react`，`--state open|resolved|all`、`--json`；delete 无 `--yes` 只预览并退出码 1；未知表情退出码 1；非法参数退出码 2。
- 与 GUI 共用 sidecar/`<comments>` 存储与 Hit/Relocated/Orphan 三级块锚点。文档 `docs/COMMENTS-CLI.md`。

### 4. 文件夹视图

- GUI：侧栏文件夹进入文件夹页，卡片/列表两种布局，按名称/修改时间/大小/标签排序（升降序）；虚拟化只渲染可视区。文档 `docs/VIEWS-AUTOSTART-CSS.md` §1。

### 5. `.html` 只读

- GUI：HTML Kind 阅读视图、查看源码、禁编辑提示条；标题取 `<title>`，显示「HTML 只读」；库搜索纳入 HTML 正文。
- CLI：`cat` / `export` 走 HTML 去标签提取。文档 `docs/VIEWS-AUTOSTART-CSS.md` §2。

### 6. 登录自启动

- GUI：启动项开关；darwin 写 `~/Library/LaunchAgents/com.eason.gedit.plist`，linux 写 `~/.config/autostart/gedit.desktop`，路径可环境变量覆盖、幂等；启动对账，`GEDIT_NO_AUTOSTART` 跳过；其它平台开关置灰。文档 `docs/VIEWS-AUTOSTART-CSS.md` §3。

### 7. 自定义 CSS 主题

- 文件：`<库>/.gedit/themes/*.css`；CLI `gedit theme list|apply|path`；只解析 `:root` 自定义属性并映射现有 token（含 `--code-bg` / `--mono-font` / `--body-scale` 有限映射）；格式错误回落基础主题并状态栏提示；不引入 Web 渲染。文档 `docs/VIEWS-AUTOSTART-CSS.md` §4。

### 8. CJK 字体

- GUI：字体列表加 CJK 标注（家族名白名单判定）；CLI `gedit font download noto-sans-sc|noto-serif-sc`，net/http + 字体魔数校验装到用户字体目录；测试用 httptest 不联网；字体字节不随包分发。

### 9. 思源工作空间导入

- GUI：导入菜单「思源笔记…」；CLI `gedit import siyuan <工作空间> --dest <库> [--dry-run|--apply] [--json]`，需 `conf/` + `data/` 目录。
- v0.2.2 起支持真实 `.sy` 形态（块数组 + NodeDocument 根 + PascalCase 字段），文档名取 Properties.title，`data/<笔记本ID>/` 按 `conf/conf.json` 换名，附件落 `.assets/`，报告写 `.gedit/siyuan-import-<ts>.md`。文档 `docs/SIYUAN-MCP-BACKUP.md` §1。

### 10. MCP server 与插件骨架

- CLI：`gedit mcp serve`，6 个工具 read-doc / search-library / replace-text / new-doc / insert-block / organize-tags；写操作默认 dry-run、`apply:true` 才落盘（Snapshot + 原子写 + safeRel）；支持 resources/list、prompts/list（空）；stdio 同时支持换行分隔 JSON（Claude Code / Codex 真实用法）与 Content-Length 帧（自家客户端），写帧串行加锁。
- CLI：`gedit plugin install claude|codex [--print|--write]` 生成 `.mcp.json` / `[mcp_servers.gedit]` TOML 片段 + AGENTS.md 建议块。文档 `docs/SIYUAN-MCP-BACKUP.md` §2。

### 11. Git 镜像备份

- CLI：`gedit backup mirror <目标> [--apply]`（sha256 + 大小 + mtime 清单、增量、`--prune`、`--force`，默认忽略 `.gedit/versions`、`.gedit/trash`、`.trash`、`.writing`）；`gedit backup git --init|--commit|--status`（无 git 时报错并建议用 mirror）。文档 `docs/SIYUAN-MCP-BACKUP.md` §3。

### 12. GFM 表格降级、拼写与 Vim 补齐

- GFM 表格：Markdown 表格菜单「合并单元格（转数据表）」导出同目录 `.csv` + 插入 `<!-- 已转为数据表 … -->` 注释、可撤销；「列宽…」保留可见并走状态栏提示；数据表新增「列宽自适应」；DocxXML 合并/拆分/列宽四项按 `xmlTableReady()` 置灰。文档 `docs/TABLES-GFM.md`。
- 拼写：大写变体不再整体跳过、相邻重复字母折叠、编辑距离 1、专名抑制、建议排序；词表移除误入的 teh/dogg；Go/API/SQL/XML/TODO/well-known/e-mail/Alice/Xywzq/café/naïve/abc123/UTF8 等假阳性回归通过。
- Vim：补 dw de db d$ d0 d^ dG dgg d} d{、yw ye yb y$ y0、cw ce cb、diw daw ciw caw、di( da( ci( ca(、di" da" ci" ca"、di' da'、di{ da{ ci{ ca{、`>>` `<<` `~` `J`、Ctrl-d / Ctrl-u；命令表见 `docs/EDITING.md` 末尾。

## 修掉的缺陷（QA-A18 记录项）

| 编号 | 问题 | 本轮处置 | 证据 |
|---|---|---|---|
| P2 | 日历默认仅显示当月，非当月记录不可见 | 数据月优先为默认视图，上月/下月/今天按钮、当天高亮、空月提示；跨月记录可见 | `datatable_view.go`；截图 `calendar-2026-11.png`、`calendar-2027-01.png` |
| P3 | 评论表情条右缘裁切，窄面板表情不可点 | 8 个表情固定顺序、带计数与已选态、Wrap 换行，240px 窄面板全部可点 | `comments.go`；截图 `comment-reactions-240.png` |
| G5 | 10 万行内存口径：README「常驻堆 14 MiB」与进程 RSS 混口径 | 口径更正：Go 堆载入后 ~15 MiB、带排序缓存 ~21 MiB（`internal/datatable/memory_test.go`）；GUI 进程 RSS 高水位约 680–700 MiB（QA-A18 G5：VmRSS 692,836 kB / VmHWM 697,164 kB，含 mygo 运行时/GPU/字体/帧缓冲，不属于 Go 堆口径）；窗口基准 BenchmarkWindow100k 5952 B/op、61 allocs/op 无回归 | `internal/datatable/memory_test.go`、`docs/QA-A18.md`、`docs/bench-20261215-135114.txt` |
| G2 | i18n 字面量残留：评论徽章、分屏/编辑/属性按钮、CLI 子命令帮助等中文标签未走 i18n | 随本轮一并处理，四语言文案已核对；本说明不罗列具体词条名与截图路径 | `docs/I18N.md` |

## 工程与发布

- 三平台构建脚本 `scripts/build-all.sh`：linux/amd64 + arm64 出 binary/deb/rpm/tar.gz，darwin/universal 出 `.app`（不签名、不 dmg），windows/amd64 出 Gedit.exe（跳过 NSIS）；每个 build 目录拷 LICENSE 与 `docs/LICENSE-NOTES.md`。
- CI：`.github/workflows/ci.yml` 新增 windows job（vet/build/test）与 fuzz 矩阵 job（5 个目标各 10 s）；`.github/workflows/release.yml` 新增 windows job（mygo 出 installer + zip + LICENSE）。
- 许可：口径为 GPL-3.0；第三方依赖许可、词表 caveat 与随包分发清单见 `docs/LICENSE-NOTES.md`。
- 基准报告 `docs/bench-20261215-135114.txt`：BenchmarkLoad100k 34.5 ms / 46.7 MB、BenchmarkWindow100k 4.6 µs、BenchmarkMemoryFilterSort100k 215 ms、BenchmarkSQLitePushdownFilterSort100k 133.5 ms、BenchmarkScan10k 136.7 ms；5 个 fuzz 目标各 10 s 全过。
- `gedit migrate --apply` 无待迁移时打印「无需迁移，未写盘。」。

## 已知限制

- 模板不保留 front matter。
- 富文本无逐键钩子，smartPunctuation / tabWidth / softWrap / autoPair / codeWrapIndent 仅在 Markdown/XML 源码编辑器生效，面板已标注。
- HTML 只读视图不渲染 CSS / 脚本 / 图片。
- 自定义 CSS 只认 `:root` 自定义属性，不支持选择器与完整 CSS 渲染。
- 自启动仅 darwin/linux，其它平台开关置灰。
- MCP 只有 6 个工具，写操作默认 dry-run，需 `apply:true` 才落盘。
- 思源导入：专用块降级为文本，数据库块（NodeAttributeView）不导入，只记入导入报告。
- 拼写词表无频率权重；中文分词与语法检查未做。
- Vim 未支持数字重复、`.` 重复、y 文本对象与寄存器。
- 明确不做：画板、LaTeX/Mermaid 渲染、分栏、无障碍专项、多人协作；同步（I7）与移动端/Web（I8）暂缓。

## 升级说明

- 0.2.1 → 0.2.2 无破坏性变更，无需迁移数据；`gedit migrate --apply` 无待迁移时直接跳过并提示「无需迁移，未写盘。」。
- 配置与偏好沿用既有 `<库>/.gedit/settings.json`；新增偏好键（autoSaveMs、smartPunctuation、tabWidth、softWrap、pastePlainText、autoPair、codeWrapIndent、bodyZoom、folderLayout、folderSort、folderSortDesc）缺省时回落到默认值。
