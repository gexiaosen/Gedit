# 富块属性（B02 / B03 / B04 / B05）

本文说明 P1 级四项块能力的数据模型、DocxXML 映射、Markdown 承载格式与已知限制。代码侧的唯一契约在 `internal/richmeta`：转换层（`internal/docxml`）、渲染层（`internal/export`）与 CLI（`cmd/gedit`）都通过该包编解码，不各自约定字段。

- B02 Callout：类型 / 标题 / 折叠 / 颜色
- B03 代码块：caption / 自动换行 / 行号开关 / 命名块（label）/ 是否显示代码文本 / 原样输出；label 渲染为可定位锚点
- B04 表格：表标题（caption）/ 表头行开关 / 列宽 / 单元格底色 / 垂直对齐（合并单元格与列宽在 0.2.x 已落地，本次补齐其余四项）
- B05 图片：宽度（像素或百分比）/ 对齐（左 / 中 / 右 / 通栏）/ 图注 / 裁剪（四边比例）/ 远程图片开关

## 1. 诚实降级原则

GFM 本身承载不了这些属性。规则：

1. 能落到 GFM 原生语法的，先走原生语法（callout 的 GitBook 风格标题行、图片 Markdown title 承载图注）。
2. 落不进 GFM 的，统一写一块独占一行的 HTML 注释，格式：

   ```html
   <!-- gedit:<kind> <compact JSON> -->
   ```

   `<kind>` ∈ `callout`、`code`、`table`、`image`。
3. 不认识的注释、坏 JSON、未知 kind **原样保留**，解析器静默跳过而不删除；`StripMetadata` 只剥 Gedit 自己的注释，其它 HTML 注释与正文逐字节保留。
4. 未设置的属性不写出（`omitempty`）；需要区分「显式 false」与「未设置」的字段（表头行、远程图片）用三态指针（`*bool`）。
5. 渲染层把已知主题色名解析为 CSS hex 背景色，垂直对齐也写成 `vertical-align`；同时保留 `data-cell-bg` / `data-valign` 供主题后续覆盖。未知颜色名不伪造 CSS。

## 2. 数据模型（`internal/richmeta`）

### Callout（B02）

| 字段 | JSON | 类型 | 取值 |
| --- | --- | --- | --- |
| 类型 | `type` | string | `note` / `info` / `tip` / `warning` / `danger` / `quote`；非法值回退默认 |
| 标题 | `title` | string | 可空；自由文本经 `SanitizeFreeText` 折叠空白与 `--` |
| 折叠 | `collapsed` | bool | 是否默认折叠 |
| 颜色 | `color` | string | 空 = 跟随类型预设色；否则主题色名或 hex |

### Code（B03）

| 字段 | JSON | 类型 | 说明 |
| --- | --- | --- | --- |
| 标题 | `caption` | string | 代码块上方标题 |
| 引用名 | `label` | string | 便于文档内引用的命名块；渲染时清洗成安全的 `code-<slug>` 锚点 id 与 `data-label` |
| 自动换行 | `wrap` | bool | 长行是否换行 |
| 行号 | `lines` | bool | 是否显示行号栏 |
| 是否显示代码 | `showCode` | `*bool` | 三态：`nil` 跟随源；显式 `false` 不写代码正文（标题 / 锚点保留） |
| 原样输出 | `raw` | bool | 渲染时逐字输出，不转义、不走行号栏 |

### Table（B04）

| 字段 | JSON | 类型 | 说明 |
| --- | --- | --- | --- |
| 表标题 | `caption` | string | 渲染为 `<caption>` |
| 表头行 | `header` | `*bool` | `nil` = 跟随源（首行按表头）；显式 `false` = 无表头 |
| 列宽 | `cols` | []string | 与源一致的像素或百分比字符串 |
| 单元格元数据 | `cells` | map | key 为 `row,col`（`CellKey`），值含 `bg` / `valign` / `rowSpan` / `colSpan` |

`valign` ∈ `top` / `middle` / `bottom`；`bg` 为主题色名。

### Image（B05）

| 字段 | JSON | 类型 | 说明 |
| --- | --- | --- | --- |
| 宽度 | `width` | string | 像素（`120`）或百分比（`50%`） |
| 对齐 | `align` | string | `left` / `center` / `right` / `full`；`wide`/`justify` 归并到 `full` |
| 图注 | `caption` | string | Markdown 侧同时写入图片 title |
| 裁剪 | `crop` | []float64 | `[left, top, right, bottom]` 四边保留比例，clamp 到 `[0,1]`，全零丢弃 |
| 远程覆盖 | `remote` | `*bool` | 覆盖全局 `remoteImages` 偏好；`nil` = 跟随偏好 |

## 3. DocxXML 映射

| 块 | 元素 | 属性 |
| --- | --- | --- |
| Callout | `<callout>` | `type`、`title`、`collapsed`（`true`/`false`）、`color`；其余既有属性（emoji 等）不变 |
| 代码块 | `<pre>` | `caption`、`label`、`wrap`、`line-numbers`、`show-code`、`raw`；既有 `lang` 不变；`label` 经 `LabelAnchor` 清洗为 HTML 锚点 |
| 表格 | `<table>` | `caption`；`<thead>` 存在或 `<th>` 出现即视为有表头；`<col width>` 列宽；`<td>/<th>` 上的 `background-color`、`valign`；合并沿用既有 `rowspan` / `colspan` |
| 图片 | `<img>` | `width`、`align`、`caption`、`crop`（逗号分隔四个比例）、`remote`（`true`/`false`）；既有 `path` 不变 |

写回规则：空值属性不重新出；源里有、模型不认识的属性由 `Extra.Attrs` / `BlockMeta.Attrs` / `PreMeta.Attrs` 原样保留顺序（`Order`），往返不丢。

## 4. Markdown 承载格式

### Callout

注释与 GitBook 风格标题行同时写出，折叠用 `-` 标记：

```html
<!-- gedit:callout {"type":"warning","title":"注意事项","collapsed":true,"color":"red"} -->
> [!WARNING]- 注意事项
> 正文……
```

无任何属性时不写注释，标题行回退 `[!NOTE]`。

### Code

注释紧贴围栏之前；围栏信息行保留语言，caption / label / wrap / lines / showCode / raw 走注释：

````html
<!-- gedit:code {"caption":"启动脚本","label":"startup","wrap":true,"lines":true,"showCode":true,"raw":false} -->
```go
func main() {}
```
````

`showCode=false` 时导出只输出标题与锚点容器、不写代码正文；`raw=true` 时围栏正文逐字进入导出，不做 HTML 转义与行号栏处理。

### Table

注释紧贴表格之前；单元格元数据坐标为 `行,列`：

```html
<!-- gedit:table {"caption":"项目清单","header":true,"cols":["120","160"],"cells":{"0,0":{"bg":"light-red","valign":"middle"},"0,1":{"valign":"middle"}}} -->
| 名称 | 状态 |
| --- | --- |
| 预算 | 进行中 |
```

无表头时 `"header":false`；注释缺失时渲染层按「首行为表头」处理。

### Image

图注走 Markdown title，其余走注释：

```html
<!-- gedit:image {"width":"50%","align":"center","crop":[0.1,0,0.05,0],"remote":false} -->
![架构示意](.assets/demo.png "架构示意")
```

### 纯 GFM 导出

`gedit cat` 默认保留上述注释（元数据不丢）；`gedit cat --plain` 用 `StripMetadata` 剥掉 Gedit 注释，输出纯 GFM，其它 HTML 注释保留。

## 5. 设置项与 CLI

- `internal/prefs` Settings 的全部 json tag 都已注册进 `cmd/gedit` 的 `prefRegistry`：`gedit prefs get <key>`、`gedit prefs set <key> <value>` 可读写，`gedit prefs --json` 全量导出；注册表与 Settings 字段经 `TestPrefsRegistryParity` 双向反射比对，防止以后再漏键。
- `remoteImages`（JSON `remoteImages`，默认 `true`，与 Quiet `remote_images` 对齐）是其中之一。

## 6. GUI 入口

| 块 | 入口 |
| --- | --- |
| Callout | 插入菜单六种类型；富块工具栏「Callout 属性」弹出层：标题、类型按钮、折叠开关、颜色 |
| Code | 富块工具栏「代码属性」弹出层：caption、label、自动换行、行号、显示代码（三态：默认 / 开 / 关）、原样输出开关 |
| Table | DocxXML `TableModel` 提供结构化 setter；Markdown 表格选中后打开同一「表格属性」弹出层，可改表标题、表头三态、列宽、当前单元格底色与垂直对齐，属性写回 `gedit:table` 注释，GFM 表格本体保持不变 |
| Image | 图片属性弹出层：宽度、对齐（含通栏）、图注、上下左右裁剪比例、远程图片覆盖（默认跟随全局 / 始终加载 / 不加载）；远程图片被关闭时显示占位块，选中占位块后可在弹出层执行「本次加载」或改为「始终加载」 |

## 7. 已知限制（如实）

- B03 / B02 的标题编辑走属性弹出层，不是块内行内编辑。
- 表头开关只重命名 `td` / `th` 并修正单元格坐标，不重排 XML 源里的 `<thead>` / `<tbody>` 分区包装。
- 「本次加载」只在当前会话生效，不落盘；持久化的加载策略仍需在块属性里选择「始终加载」或「不加载」。
- 占位块是 richtext 附件绘制对象，本身没有独立点击命中；选中占位块后，通过图片属性弹出层的「本次加载」按钮触发会话内加载。
- Markdown 表格弹出层按光标所在单元格记录底色与对齐；合并单元格的跨列 / 跨行元数据仍沿用既有 DocxXML 表格模型，不在 Markdown 表格工具栏里编辑。
- `label` 锚点只在 HTML 导出 / 阅读视图可定位；结构化编辑器内不提供「跳到命名块」的导航命令。
- `raw=true` 跳过 HTML 转义与行号栏，仅用于已经是 HTML / 预格式化文本的块；源码里的 `<` `>` 会按原样进入导出。
