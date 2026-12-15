# 应用内更新（Z01）

Gedit 的更新检查是**用户显式触发**的：没有后台轮询，没有自动下载，
也不会自动替换运行中的二进制。客户端只在你运行 `gedit update check`
（或 GUI 工具菜单里的「检查更新」）时读取清单；清单地址可以是 URL、
本地文件，或通过 `GEDIT_UPDATE_MANIFEST` 环境变量提供。

## 清单（Manifest）格式

清单是一个 JSON 文档，顶层字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `channel` | string | 渠道，如 `stable`、`beta`，仅展示与记录，不做过滤 |
| `version` | string | 最新版本，`MAJOR.MINOR.PATCH`，可带 `-prerelease` 后缀，支持前导 `v` |
| `minOs` | string | 最低系统要求的自由文本；清单版本高于当前系统时，GUI 禁用下载按钮并说明原因，CLI `update download` 拒绝执行 |
| `notes` | string | 更新日志（纯文本或 Markdown 片段） |
| `assets` | array | 可下载构建资产，见下表 |

`assets[]` 字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `platform` | string | 目标系统：`darwin` / `linux` / `windows`，大小写不敏感匹配 `GOOS` |
| `arch` | string | 目标架构：`amd64` / `arm64` 等，匹配 `GOARCH` |
| `url` | string | 资产地址。HTTP(S) 由客户端下载；生成脚本里默认只写文件名，CDN 前缀由发布侧补 |
| `size` | int | 字节数；大于 0 时下载后校验实际大小 |
| `sha256` | string | 资产字节的 SHA-256 十六进制；非空时必须匹配，否则拒绝使用 |
| `signature` | string | 可选：ed25519 签名的 base64；**字段存在即必须验签通过** |

示例：

```json
{
  "channel": "stable",
  "version": "0.4.0",
  "minOs": "macOS 12",
  "notes": "修复若干问题；新增备份远程推送与更新检查。",
  "assets": [
    {
      "platform": "darwin",
      "arch": "arm64",
      "url": "gedit-darwin-arm64.zip",
      "size": 14820000,
      "sha256": "9f2c…（64 十六进制）",
      "signature": " base64-ed25519-signature "
    },
    {
      "platform": "darwin",
      "arch": "amd64",
      "url": "gedit-darwin-amd64.zip",
      "size": 15100000,
      "sha256": "71aa…",
      "signature": " base64-ed25519-signature "
    }
  ]
}
```

## 客户端行为

- `gedit update check [--manifest <URL|文件>] [--json]`
  拉取清单 → semver 比较 `version` 与 `appver.Version` → 输出是否有新版、
  渠道、更新日志和匹配本平台的资产。
- `gedit update notes [--manifest ...]` 只输出最新版本更新日志。
- `gedit update download [--apply] [--dir 目录] [--manifest ...]`
  1. 下载匹配资产到临时目录；
  2. 校验 `size`（清单 > 0 时）与 `sha256`；
  3. 若 `signature` 存在，用 ed25519 公钥验签（见下）；
  4. 默认只留在临时目录；`--apply` 才复制到更新目录（默认
     `$XDG_CACHE_HOME/gedit/update` 或系统缓存目录）。
- **不会替换运行中的二进制**：若解析后的目标路径等于当前可执行文件，
  客户端拒绝写入并返回 `ErrWouldReplaceRunningBinary`。安装替换由用户在
  应用外完成。
- GUI 更新面板在「有可用更新」且系统满足 `minOs` 时提供「下载」按钮，
  复用与 CLI `update download` 同一条校验路径（大小 → SHA-256 → ed25519
  验签），面板显示下载结果（临时路径、大小、SHA-256）或失败原因；
  **校验和 / 验签失败在写入资产之前返回，临时目录与目标目录都不落盘**。
- `minOs` 拦截：版本号从清单与当前系统版本文本中提取数字元组比较；两侧
  任一版本不可解析时按「未知、不拦截」处理，避免误禁更新。当前系统版本由
  `update.OSVersionSource` 提供，测试可注入 fake。

### 版本比较

`internal/update` 内置小型 semver 比较：先比较 major/minor/patch 数值，
再比较预发布标识；正式版高于同元组的任意预发布版。无法解析的版本号
退化为词法比较，不会让检查崩溃。

### 签名与密钥来源

- 签名方案：ed25519 直接对资产字节签名（`crypto/ed25519`），签名以
  base64 标准编码写入 `signature` 字段。
- 验签公钥编译在客户端常量 `update.BuiltinPublicKeyB64`；本地或发布调试
  可用环境变量 `GEDIT_UPDATE_PUBKEY`（base64 32 字节公钥）覆盖。
- **清单提供了 `signature` 但没有可用公钥时，下载直接报错**；不提供
  `signature` 字段时跳过验签并在报告里标注 `signatureSkipped`。
- 发布侧签名种子通过 `GEDIT_UPDATE_SIGN_KEY`（base64 32 字节种子）传给
  `scripts/make-update-manifest.sh`，签名动作由 `cmd/gedit-update-sign`
  完成。种子只保存在发布流水线，不进仓库。

## 生成清单

```bash
GEDIT_UPDATE_SIGN_KEY=<base64-seed> \
scripts/make-update-manifest.sh \
  --build-dir build/0.3.0 --version 0.3.0 --channel stable \
  --notes "更新日志" --out build/0.3.0/manifest.json --min-os "macOS 12"
```

脚本扫描构建目录顶层文件，按文件名 `<name>-<os>-<arch>[.ext]` 识别
平台/架构，记录大小与 SHA-256；设置了 `GEDIT_UPDATE_SIGN_KEY` 时逐资产
签名，否则 `signature` 留空。

## 安全边界与已知限制

- 没有真实更新服务器时，`check` 返回结构化状态 `no-source` 或
  `unreachable`，GUI/CLI 给出明确提示，不弹错误对话框、不重试联网。
- `minOs` 只做版本元组比较，不校验具体发行版 / 架构兼容性；当前系统版本
  不可解析时不拦截（保守放行）。
- 资产 URL 支持 HTTP(S) 与本地文件路径；脚本产物里的 URL 是文件名，
  需要发布侧补 CDN 前缀。
- 验签覆盖资产字节；清单本身的完整性依赖传输渠道（HTTPS 或本地文件
  权限），客户端不对清单签名做二次校验。
- 下载不做断点续传；资产大小以清单 `size` 为准。
