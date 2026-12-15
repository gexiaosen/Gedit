# 许可与品牌说明

本文件记录 Gedit 的代码许可、图标来源，以及与上游项目 Quiet 的名称和格式关系。
`mygo.json` 中的 `"license": "MIT"` 与本文件一致；README 中「兼容 Quiet 的文档库格式」
描述的是数据格式互操作，不构成代码许可、授权或隶属关系声明。

## 1. 代码许可

- Gedit 源代码以 MIT 许可发布（见 `mygo.json` 的 `license` 字段）。
- 第三方 Go 依赖各自适用其原始开源许可证；依赖清单见 `go.mod` / `go.sum`。
- MyGo（`github.com/egoist/mygo`）是构建与 UI 框架，按其自身许可证分发。

## 2. 图标来源

- 侧栏与工具栏的少量字形（文件夹、页面、箭头、回收站、表格、图钉）是
  `icons.go` 中手写的内联 SVG，路径为 Gedit 自绘，不打包任何图标字体或第三方图标库。
- `resources/icon.png`、`resources/icon-dev.png`、`resources/Gedit.icns` 为 Gedit
  应用图标，随本项目构建分发；若后续替换为第三方素材，需在本文件补充来源、作者与许可证。
- **不引入 Quiet 使用的 Nucleo 图标集**；仓库内不包含 Nucleo 的图标、字体或衍生文件。

## 3. 与 Quiet 的名称关系

- 「Quiet」是上游项目的名称与商标，归其相应权利人所有；Gedit（Bundle ID
  `com.eason.gedit`）是独立命名的产品，不主张与 Quiet 存在隶属、背书或授权关系。
- README 与 `docs/QUIET-GAP.md` 中出现的 “Quiet” 仅用于：说明文档库格式的兼容对象、
  记录功能对比基线版本，以及指向只读参考基线；不作为 Gedit 的产品名或包名。

## 4. 格式兼容与代码边界

- Gedit 对 DocxXML、Markdown 文档库目录布局、会话与快照等 on-disk 格式的实现是
  **独立重写（clean-room reimplementation）**：依据可见的目录约定与文档结构编写，
  不含 Quiet 仓库（Rust crate `quiet_md`）的源代码、资源文件、测试夹具或二进制。
- 格式兼容属于互操作性（interoperability）：Gedit 能够读写旧版工具产生的库，
  并不意味着复用了对方的版权表达；`docs/QUIET-GAP.md` 是功能缺口矩阵，不是代码引用清单。
- `gedit migrate` 只在本地库内做结构检查、备份与原子改写，不联网、不上传文档。

## 5. 发布前待办

- 正式对外发布前，复核应用图标与品牌名不与第三方商标冲突；如加入第三方素材，
  在此补充其许可证与来源链接。
- macOS 签名、公证所需的开发者身份与配置不在仓库内，由发布机器本地完成。
