# 设置与外观（0.3.0）

本文档记录本分支收口的「应用周边 / 外观」设置：键名、默认值、作用范围、是否在
`gedit prefs` CLI 可见，以及快捷键映射、主题文件、字体收藏、Emoji 选择器的文件格式与能力边界。

作用范围约定：

- **源码**：Markdown / DocxXML 源码编辑器；
- **富文本**：富文本编辑器；
- **两者**：两个表面都生效；
- 作用范围由 `internal/typo.SwitchRange` 给出唯一来源，面板标签与本文档一致。

## 1. 设置项清单

| 键名 | 默认值 | 作用范围 | CLI 可见 | 说明 |
| --- | --- | --- | --- | --- |
| `smartPunctuation` | `false` | 源码 | 是 | 第二连字符转破折号、直引号转弯引号 |
| `softWrap` | 默认见 `prefs.Default()` | 源码 | 是 | 源码编辑器自动换行 |
| `autoPair` | 默认见 `prefs.Default()` | 两者 | 是 | 引号 / 括号自动配对；源码侧由开关控制，富文本侧由编辑器自身配对提供 |
| `codeWrapIndent` | 默认见 `prefs.Default()` | 源码 | 是 | 换行后延续缩进 |
| `pastePlainText` | `false` | 富文本 | 是 | 粘贴时去除富文本样式 |
| `cjkSpacing` | `false` | 源码 | 否 | 中英文 / 中文与数字之间自动补空格（见「已知限制」） |
| `autoCalculate` | `false` | 源码 | 否 | 行尾 `=` 触发算术求值，回车替换为 `表达式 = 结果` |
| `spellCheck` | `false` | 两者 | 是 | 错词波浪线与建议菜单总开关；关闭后不再标记 |
| `spellLang` | `en` | 两者 | 是 | 检查语言 `en` / `zh` |
| `spellLangFrontMatter` | `false` | 两者 | 否 | 优先取文档 front matter 的 `spellLang` / `lang` 覆盖 `spellLang` |
| `vimKeys` | `false` | 源码 | 是 | Vim 状态机开关 |
| `vimClipboard` | `false` | 源码 | 是 | Vim 寄存器使用系统剪贴板 |
| `fontSize` | 默认见 `prefs.Default()` | 两者 | 是 | 正文字号；BodyZoom 在其之上相乘 |
| `lineHeight` | 默认见 `prefs.Default()` | 两者 | 是 | 行高 |
| `pageWidth` | `0`（不限） | 两者 | 是 | 正文页宽（像素） |
| `bodyZoom` | `1.0` | 两者 | 是 | 整体缩放，与字号、段距、标题缩放正交：先算排版值，最后乘缩放 |
| `paragraphGap` | `0.55` | 两者 | 否 | 段落间距（主题间距单位），范围 `0.2–1.5`，步长 `0.05` |
| `headingScale` | `1.0` | 两者 | 否 | 六级标题字号相对倍率，范围 `0.8–1.4`，步长 `0.05`；在 BodyZoom 之前作用于标题 |
| `typewriter` | 默认见 `prefs.Default()` | 两者 | 是 | 打字机滚动 |
| `paragraphFocus` | 默认见 `prefs.Default()` | 两者 | 是 | 段落聚焦淡化 |
| `uiFont` | `""`（系统默认） | 界面 | 是 | 界面字体 |
| `bodyFont` | `""`（系统默认） | 两者 | 是 | 正文字体 |
| `monoFont` | `""`（系统默认） | 两者 | 是 | 等宽字体 / 代码字体 |
| `customTheme` | `""` | 两者 | 是 | 自定义主题文件名（不含 `.css`）；空为内置主题 |
| `highlightFollowTheme` | 默认见 `prefs.Default()` | 源码 | 是 | 代码高亮跟随深浅色主题 |
| `emojiStyle` | `native` | 两者 | 否 | Emoji 插入 / 渲染风格：`native` 平台字形，`text` 短码文本 |
| `theme` | 内置默认 | 两者 | 是 | 内置深浅色主题 |
| `language` | 系统语言 | 两者 | 是 | 界面语言 |

> CLI 列标注「否」的键：本分支未注册到 `cmd/gedit/prefs.go` 的键表（CLI 那条线由并行改动维护），
> 目前只通过设置面板与 `settings.json` 持久化；取值与范围仍由 `internal/prefs` 归一化。

## 2. 快捷键映射（Z08）

命令注册表位于 `internal/keymap`，命令面板与快捷键速查表共用同一份注册表：
注册表 ID、默认绑定、当前绑定一一对应；面板显示的键位与实际分发都从该注册表解析。

- 打开方式：`⌘/`（Linux `Ctrl+/`），面板支持按命令名 / ID 搜索。
- 每个命令可：改键、清除绑定、恢复默认；单条恢复或全部恢复。
- 改键冲突会在保存前提示被占用的命令；冲突绑定不会写入。
- 持久化文件：`<库>/.gedit/keymap.json`，原子写入（临时文件 + 重命名）。

### 文件格式

```json
{
  "bindings": {
    "quick":     { "mods": ["Cmd"], "key": "P" },
    "shortcuts": { "mods": ["Cmd"], "key": "Slash" },
    "gallery":   null
  }
}
```

- `mods`：`Cmd` / `Shift` / `Ctrl` / `Alt`，顺序不影响等价判断；
- `key`：单字母大写，或命名键 `Slash`、`Backslash`、`Space`、`Enter`、`Escape`、`Tab`、
  `Backspace`、`Delete`、`F2`、`Minus`、`Equal`、`Comma`、`Period`、`Semicolon`、`Quote`、
  `BracketLeft`、`BracketRight`、`Backquote`；
- 绑定值为 `null` 表示该命令被显式清除；缺条目则跟随默认绑定；
- 未识别的命令 ID、损坏的 JSON 都会被忽略并回退到默认绑定。

注册表命令：`quick`、`commands`、`shortcuts`、`find`、`save`、`newwindow`、
`quicknote`、`split`、`gallery`。

## 3. 自定义主题文件约定（A02）

主题目录：`<库>/.gedit/themes/`，文件名 `<name>.css`。

### 注释头元数据

文件顶部注释块中的 `Name` / `Author` / `Version` 作为面板显示名、作者与版本：

```css
/*
 * Name: Night Owl
 * Author: Eason
 * Version: 1.2.0
 */
:root { --bg: #1e1e2e; --text: #e4e4ef; }
```

- 显示名缺失时回退为文件名；
- 注释里的其他内容不参与变量解析。

### 深浅色两套变量

不实现 `@media` 跟随，改用两种约定，可同时使用：

1. 文件内 `[data-theme="dark"] { ... }` 段落：段内变量作为深色覆盖；
2. 配对文件 `<name>.dark.css`：整文件作为深色主题变量集。

加载顺序：浅色取 `<name>.css` 根变量；深色优先配对文件，其次文件内 dark 段落；
两者都缺则回退浅色变量。面板列出显示名 + 文件名、作者、版本与深色变体标记，
可选中预览、删除主题文件、打开主题目录。删除同时移除 `<name>.css` 与
`<name>.dark.css`；主题名经过路径越界校验。

## 4. 字体收藏与近期（A03）

持久化文件：`<库>/.gedit/fonts.json`，原子写入：

```json
{
  "favorites": ["Noto Sans SC", "JetBrains Mono"],
  "recent": ["Inter", "Source Han Sans SC"]
}
```

- 收藏列表去重；近期列表最近使用在前，上限 8 个；
- 家族名禁止路径分隔符、分号与空值，长度上限 80 字符；
- 面板选择器支持搜索过滤、收藏星标、近期快捷选择；
- CJK 标注沿用 `internal/fontstore`；选中家族在当前平台不可用时给出降级提示，
  不阻止选择，实际渲染回退系统默认字体。

## 5. Emoji 选择器与风格（A05）

- 选择器：分类浏览 + 关键字搜索 + 最近使用（上限 8 个，持久化在
  `<库>/.gedit/emoji.json`），点击插入到当前光标处；
- 风格：
  - `native`：插入平台 Emoji 字形；
  - `text`：插入短码（如 `:grinning:`）；阅读视图在渲染期把已知字形转换为
    `:shortcode:` 文本，文档字节不改，切换风格后已有文档的显示随之变化（`emoji.RenderText`
    纯函数，渲染期转换）；
- 内置数据集为常用子集，按 `smileys / people / animals / food / activities /
  travel / objects / symbols / hearts` 分类；搜索在名称、关键词、分类上匹配。

### 能力边界

MyGo 桌面层不提供切换 Emoji 字形渲染引擎的接口，因此 `text` 风格不是“换一套
Emoji 字体”，而是在渲染期退化为短码文本；系统是否以彩色字形渲染 `native` 仍取决于
平台字体。渲染期转换只覆盖阅读视图的 Markdown 渲染；源码 / 结构化编辑器内的既有字形
不做逐 run 回退（richtext 无逐 run 渲染回调），代码围栏内的 emoji 也不单独豁免。
搜索性能预算：内置数据集单次搜索平均 < 20ms（见 `internal/emoji` 基准与预算断言）。

## 6. 已知限制

- **Vim 宏**：`q` / `@` 保留为置灰按键，状态行提示「宏录制暂未支持」，不进入
  录制 / 回放状态；可视模式支持字符选择与行选择（`v` / `V`），块选择 `Ctrl-V`
  尚未实现。
- **CJK 间距在富文本**：富文本编辑器不暴露逐字符输入钩子，间距规则目前在源码
  编辑器按输入字符补空格；富文本侧未做 as-you-type 间距，`cjkSpacing` 作用范围标注为源码。
- **自动计算**：仅支持数字、`+ - * /`、括号与一元负号；不支持函数、百分号、
  小数以外的单位；除以零与不可解析输入保持原行不变。
- **源码波浪线颜色 / 悬停**：源码侧诊断以编辑器诊断通道呈现（严重级别 Error，
  红色下划线）；悬停卡片给出当前词建议，点击修正仍走 F2 / 建议菜单。
- **快捷键捕获**：改键通过文本输入 `Modifiers+Key` 校验写入；尚未做“按下下一个
  按键直接捕获”的交互。
