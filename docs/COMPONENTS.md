# 组件库与组件画廊

路线图 28：把应用里散落在各界面的按钮、输入框、弹层与反馈控件收敛到一套可复用的薄封装，并在应用内提供一个可当设计检查表使用的画廊页。

## 1. 包位置与选型

组件位于 `internal/ui/components`（Go 包，不是单文件 `components.go`）：

- 范围约二十个控件，每个控件一个构造函数加一个选项结构体，另附冒烟测试与共享的主题 token。拆成按职责分组的文件后，构造函数可被发现，其他 `internal` 包复用控件时也不会反向依赖 `package main`。
- 组件是**薄封装**：构造函数组合 MyGo 原生控件或元素节点，不维护自己的渲染模型；返回 `ui.Element`，调用方仍可使用框架的流式修饰符与 `Clicked / Changed / Submitted` 轮询。
- 组件代码只通过语义角色取色，不写字面量 hex；深浅两套主题由 `Theme` 字段提供。

## 2. 组件清单与变体矩阵

### 2.1 按钮

| 构造函数 | 变体 | 状态 | 选项 | 何时用 |
| --- | --- | --- | --- | --- |
| `Button` | `Primary` 主操作；`Secondary` 默认；`Ghost` 低调；`Danger` 危险操作 | `StateDefault`、`StateHovered`、`StatePressed`、`StateDisabled`、`StateLoading`；另可 `Disabled`、`Loading` | `Label`、`Glyph`、`Icon`、`Tooltip`、`Variant`、`State` | 每个表面最多一个 Primary；Secondary 是无主操作时的默认按钮；Ghost 用于工具栏与卡片内的弱操作；Danger 用于删除等破坏性动作 |
| `IconButton` | 方形工具栏按钮，可 `Active` 高亮 | `Disabled` | `Glyph`、`Icon`、`Label`、`Tooltip`、`Active`、`Width`、`Height` | 后退 / 前进 / 更多 / 搜索开关等无文字图标按钮 |
| `IconTextButton` | 以 `Secondary` 为预设的图标加文字按钮 | 同 `Button` | 同 `ButtonOptions` | 工具栏或卡片里“图标 + 文字”的次要操作 |
| `ToolbarGroup` | 工具栏分组容器 | — | `fn` 子控件 | 把一组相关按钮收进行内 |
| `ToolbarSeparator` | 垂直 hairline 分隔线 | — | — | 分隔工具栏里的两个分组 |

按钮的加载态显示旋转指示器并附带文字，同时禁止点击；`StateHovered / StatePressed / StateDisabled / StateLoading` 是供画廊与截图冻结的静态状态，交互中的按钮由框架上报自己的悬停与按下。

### 2.2 输入与选择

| 构造函数 | 形态 | 选项 | 何时用 |
| --- | --- | --- | --- |
| `TextField` | 单行；`Multiline` 切换多行 | `Value`（指向调用方持有的稳定字符串）、`Label`、`Placeholder`、`Icon`、`Error`、`Description`、`ReadOnly`、`Disabled`、`Multiline`、`Width`、`Height`、`Grow` | 文本录入；`Error` 同时把边框描成危险色并在下方报错；`ReadOnly` 只读；多行用于描述、备注 |
| `SelectField` | 下拉单选 | `Selected`、`Options`、`Label`、`Error`、`Description`、`Disabled`、`Width` | 从一组互斥选项中选择一项 |
| `CheckboxField` | 复选框 | `Checked`、`Label`、`Description`、`Error`、`Disabled` | 可勾选的布尔项 |
| `SwitchField` | 开关 | `On`、`Label`、`Description`、`Disabled` | 即时切换的布尔状态 |

### 2.3 展示与反馈

| 构造函数 | 选项 | 何时用 |
| --- | --- | --- |
| `Card` | `Title`、`Detail`、`Children`、`Footer` | 带标题与次要信息的独立面板，底部可放操作按钮 |
| `ListItem` | `Title`、`Subtitle`、`Detail`、`Leading`、`Trailing`、`Selected` | 双行标题 + 副标题 + 右侧元信息与尾部操作的列表行 |
| `Chip` | `Text`、`Icon`、`Active` | 小号标签 pill，标记分类、状态或筛选条件；`Active` 取强调色 |
| `Badge` | `Text`、`Tone`（`BadgeNeutral` / `BadgeAccent` / `BadgeDanger`） | 紧凑的计数或状态 pill |
| `EmptyState` | `Title`、`Detail`、`ActionLabel`；返回 `EmptyStateView{Root, Action}` | 列表或面板暂无内容时的居中占位与引导操作 |
| `Skeleton` | `Width`、`Height`、`Radius` | 内容加载前的占位块，标明文本行位置与长度 |
| `Divider` | `Vertical`、`Margin` | 水平或垂直 hairline，分隔工具栏或列表分组 |
| `Kbd` | `keys` | 快捷键按键的视觉提示，等宽字体小 pill |

### 2.4 弹层与导航

| 构造函数 | 选项 | 何时用 |
| --- | --- | --- |
| `Popover` | `Anchor`（必须先构建）、`Open`、`Title`、`Content`、`Width` | 依附锚点的临时面板，承载补充信息与临时操作；组件只补共享面板外观，定位规则仍由框架 Popover 负责 |
| `Modal` | `Open`、`Title`、`CloseLabel`、`Content`、`Footer`、`Width` | 居中模态面板：标题行 + 内容区 + 底部操作行；框架 Modal 负责遮罩、焦点捕获与 Esc 关闭 |
| `SegmentedControl` | `Selected`、`Labels`、`Label`、`FillEqually` | 一组互斥视图的等宽分段切换 |
| `TabStrip` | `Selected`、`Labels`、`Label` | 文档风格的标签行，切换并列视图 |

## 3. 语义色用法

组件代码只问角色，不直接取 hex；角色与 `Theme` 字段的对应关系如下：

| 角色 | Theme 字段 | 用途 |
| --- | --- | --- |
| `Surface` | `Surface` | 按钮、卡片、输入框的主表面 |
| `SurfaceAlt` | `SurfacePressed` | 次级中性面：chip、代码块、骨架条、Kbd 底 |
| `Border` | `Border` | 控件与卡片的 hairline |
| `Text` | `Text` | 主文本 |
| `Muted` | `TextMuted` | 副标题、占位符、提示 |
| `Accent` | `Accent` | 主按钮、选中控件 |
| `OnAccent` | `AccentText` | 强调色上的文字 |
| `Danger` | `Danger` | 错误 / 危险前景 |
| `DangerTint` | `Danger.Alpha(0.12)` | 错误或警告的浅底，前景仍用 `Danger` |

新增表面、边框或文字强调时，优先在 `theme.go` 的角色 helper 里增加一项，而不是在组件里写颜色。

## 4. 间距与圆角（从现有代码归纳）

现有主题固定 `Radius = 8`、`Spacing = 4`，焦点环 `FocusRingWidth = 1`、`FocusRingOffset = 2`。组件统一走 `Space(n) = 4n` 的网格：

| 用途 | 取值 |
| --- | --- |
| 基础步距 | `Space(1) = 4` |
| 紧凑步距 | `Space(1.5) = 6` |
| 卡片 / 分组内边距 | `Space(2) = 8` |
| 输入框水平内边距 | `Space(2.5) = 10` |
| 按钮水平内边距 | `Space(3.5) = 14` |
| 按钮垂直内边距 | `Space(1.5) = 6` |
| 输入框垂直内边距 | `Space(1.5) = 6` |
| Chip 内边距 | 垂直 `Space(0.75) = 3`，水平 `Space(2) = 8` |
| Badge 内边距 | 垂直 `Space(0.5) = 2`，水平 `Space(1.75) = 7` |
| 列表行内边距 | 垂直 `Space(1) = 4`，水平 `Space(1.5) = 6` |
| 画廊分区块内边距 | `Space(4) = 16` |
| 圆角 | 主题 `Radius = 8`；pill 用 999 |

字号沿用现有界面观察到的档位：Badge 10.5、次级文字 11、控件正文 12、列表与空状态标题 13、画廊小节标题 14、模态标题 15、画廊标题 16。

## 5. 画廊页

- 入口：命令面板“组件画廊”，快捷键 `⌘⇧G`；Esc 或“关闭”退出。
- 一页展示全部组件与状态组合：每块有标题、说明、实时示例和一段构造调用代码片段；搜索框按组件名 / 关键词过滤；`浅色 / 深色` 分段控件即时切换主题。
- 截图：`screenshots/gallery/light-top.png`、`light-mid.png`、`dark-top.png`、`dark-mid.png`；迁移前后对照：`screenshots/gallery/migration/`。

## 6. 已迁移的现有界面

| 位置 | 迁移前 | 迁移后 | 对照截图 |
| --- | --- | --- | --- |
| 侧栏空状态（`app.go` 侧栏无文档分支） | 手写 `Column + 两行 muted Text` | `components.EmptyState` | `migration/empty-state-before-after.png` |
| 顶栏后退 / 前进图标按钮（`app.go` 文档头部分支） | 手写方形 `ui.Button` + Label / Tooltip / Disabled | `components.IconButton` | `migration/back-forward-before-after.png` |

两处迁移保持原有尺寸、内边距、颜色与禁用行为；对照截图左右分别为迁移前标记的原始写法与迁移后组件。

## 7. 边界与已知限制

- 未新增第三方依赖；组件只依赖 MyGo 与标准库。
- `Primary`、`Secondary` 复用框架按钮的三态表面；`Ghost`、`Danger` 的悬停 / 按下颜色在构建时取自主题表面，实时悬停换面尚未接入框架的 `faces` 机制，后续如需可在框架层暴露面设置。
- 现有代码里个别控件内边距并不完全一致；本次只在画廊里给出推荐用法，不重构业务界面。
- 组件不覆盖表格、富文本、数据表等专用控件，它们仍留在各自的 `internal` 包内。
