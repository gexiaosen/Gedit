# Gedit

Gedit 是一个本地 Markdown 与 DocxXML 编辑器，用 Go + MyGo 写成，兼容 Quiet 的文档库格式。当前是 0.1.0 版：**打开文件夹，左侧按磁盘上的真实目录展示文件夹与文档，可新建 Markdown/文件夹、重命名、移到库内回收站；Markdown 所见即所得编辑与源码无损编辑，DocxXML 结构化阅读、常见块富文本编辑、复杂块源码编辑与校验写回；标签页可固定并恢复会话、可前进后退；全库正文搜索支持正则与拼音；文档保存前留版本快照、可查看与恢复，文件操作可撤销；可导入 Markdown 文件夹、导出独立 HTML；另有 `gedit` 命令行**。UI 是浅色中性风格：侧栏平铺在窗口底色上，正文是一张不带圆角的白色纸面。

## 当前状态

- `I0-01` 工程地基 + 文件库扫描
- `I0-02` 文档模型：Markdown 使用 MyGo 的 CommonMark/GFM 解析与渲染
- `I0-03` Markdown 阅读：标题、列表、任务、引用、代码、表格、图片、链接
- `I1-04` Markdown 所见即所得编辑：富文本输入、中文 IME、撤销、700ms 自动保存、原子写；Front matter 原样保留，代码块语言写回时恢复
- `I1-05` DocxXML 结构化阅读：标题、段落、标题层级、列表、待办、引用、Callout、代码、表格、图片、链接；可切回源码；未知块不丢失
- `I1-06` DocxXML 编辑：常见块（标题、段落、列表、待办、引用、代码）使用富文本结构化编辑；表格、图片、画板、评论等复杂块回退到源码编辑。源码编辑有 XML 高亮、行号、自动保存、保存前校验；XML 不合法时拒绝写盘，原文件保持不变；写回使用原子替换
- `I1-07` Markdown 源码模式：只读查看与直接编辑原文，不做富文本规范化；HTML、特殊缩进、复杂嵌套等富文本模型不承载的语法可无损保存
- `I1-08` DocxXML 全块往返（a14）：`all-blocks.xml` 逐字节往返，随机块序列幂等 fuzz；表格、图片、`hr`、未知块作为源码块按原位置原样写回
- `I2-08` 真实目录侧栏（a7）：文件夹按磁盘层级嵌套、点击展开/折叠；打开文档时自动展开它所在的路径；搜索时只保留含匹配文档的分支并自动展开；空文件夹也显示
- `I2-09` 富文本查找/替换（a6）：Markdown 富文本与 DocxXML 结构化编辑内 `⌘F`/`Ctrl+F`，输入即定位，上一个/下一个，替换保留字符格式；源码模式仍使用编辑器自带查找
- `I2-10` 文件操作（a8）：新建 Markdown（自动打开并进入编辑）与文件夹；重命名文件/文件夹（保留文件扩展名，重名不覆盖）；删除确认后移到库内 `.trash`，不直接永久删除；行尾 `⋯` 菜单和侧栏 `＋` 菜单
- `I2-11` 回收站（a9）：侧栏底部入口；列出文档与文件夹、原始位置和删除时间；恢复到原目录（原位置被占用时自动改名，父目录不存在时补建）；永久删除单项或清空回收站；删除时把原始路径写进 `.trash/index.json`，旧版无索引的条目仍可列出并恢复到库根目录
- `I2-12` 全库正文搜索（a10/a14）：搜索框输入即切换到全库结果，匹配文档标题、相对路径和正文，忽略大小写、多词同时满足；Markdown 搜索正文（排除 front matter），DocxXML 搜索文本节点；结果显示标题与上下文摘要，回车打开首条；a14 起可切换正则（`.*`）与拼音（`拼`，全拼与首字母），正则错误在侧栏提示
- `I2-13` 大纲与反向链接（a11）：文档头“大纲”开关可收起右侧面板；大纲按标题层级缩进，Markdown 跳过代码块和 front matter，DocxXML 识别 h1–h6；阅读时点击标题打开源码定位，富文本编辑时滚动到对应段落；反向链接扫描库内 `[[标题]]`、`[[路径]]` 和 `[[标题|别名]]`，在面板底部列出并可直接打开来源文档
- `I2-14` 图片/附件（a13/a14）：加载文档相对路径、绝对路径和 `file://` 的 PNG/JPEG/GIF/WebP/BMP/SVG；超过 640×320 的缩放显示；富文本编辑可 `Ctrl/⌘+V` 粘贴图片、拖入图片，文件复制到 `.assets/`；a14 文档头“图片”按钮打开查看器（大图 + 缩略图切换）。远程图片不加载
- `I2-15` 基础表格（a13/a14）：富文本工具条“插入表格”追加 3 列 Markdown 表，Tab 在最后一格加行；a14“表格…”菜单支持插入/删除行与列，保留列对齐。GFM 无合并单元格与列宽，随数据表另做
- `I2-16` 标签页（a13/a14）：打开多个文档时出现标签栏，点击切换、× 关闭；关闭当前标签会先保存；a14 支持固定（固定在前）、重启恢复上次标签与会话、文档头 `←`/`→` 前进后退
- `I3-17` 数据安全（a14）：保存前把旧内容存入 `.gedit/versions/`（只在内容变化时写，保留 20 份）；文档头“历史”可查看与恢复，恢复前先快照当前内容；库单实例锁（同一库不能开两个窗口）；启动清理崩溃残留的临时文件；`⌘Z`/`Ctrl+Z` 在非编辑状态撤销最近一次新建/重命名/删除/恢复
- `I3-18` 文内正则（a14）：查找栏 `.*` 切换正则，支持选中匹配与替换（`$1` 等展开），非法表达式提示不崩溃
- `I3-19` 导入/导出（a14）：顶部“导入”选择文件夹，保留目录结构、跳过隐藏目录、重名自动改名；文档头“导出 HTML”或行菜单导出独立 HTML（内联 CSS，无外部依赖）
- `I3-20` 属性与模板（a14）：解析 front matter 的 `tags`/`aliases`/`icon`/`cover`，文档头显示标签；`＋` 菜单“模板新建”使用 `.gedit/templates/*.md`，支持 `{{title}}`、`{{date}}`
- `I3-21` 专注模式（a14）：文档头“专注”隐藏侧栏、大纲与标签栏，`Esc` 退出
- `I3-22` CLI v1（a14）：`gedit ls | cat | new | search`，`--library` 或 `GEDIT_LIBRARY` 指定库
- `.excalidraw` 显示为“不支持”，不渲染、不写入

## 运行

```sh
go test ./...
go tool mygo dev
```

开发时可用环境变量指定库：

```sh
GEDIT_LIBRARY="$HOME/Documents/Quiet.md" go tool mygo dev
```

也可以把文件夹作为第一个参数，或在窗口里点“打开文件夹”。

样例库与冒烟：

```sh
go tool mygo dev testdata/sample-library
bash scripts/smoke.sh          # 构建、全量测试、竞态、CLI 与往返检查
```

命令行：

```sh
go run ./cmd/gedit --library testdata/sample-library ls
go run ./cmd/gedit --library testdata/sample-library cat 文档.xml
go run ./cmd/gedit --library testdata/sample-library search 北京
go run ./cmd/gedit --library testdata/sample-library search '\d{4}' --regex
go run ./cmd/gedit --library testdata/sample-library new 笔记/新页 --title 新页
```

## 打包

```sh
go tool mygo build -platform linux/amd64
go tool mygo build -platform darwin/universal -skip-dmg
```

macOS 的签名与磁盘映像需要 macOS；Linux 交叉编译得到未签名的 `.app`，在 Mac 上再做 ad-hoc 签名即可本地验证。

## 路线图

见 [docs/ROADMAP.md](docs/ROADMAP.md)，a14 的范围与包契约见 [docs/A14-SPEC.md](docs/A14-SPEC.md)。最近的取舍：不做画板、LaTeX/Mermaid、分栏、无障碍专项；同步（I7）、移动端/Web（I8）按计划暂缓，保留为待办。
