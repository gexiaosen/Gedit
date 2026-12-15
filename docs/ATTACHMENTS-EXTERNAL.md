# 未使用附件清理 · 库外单文件窗口

两项 Quiet 缺口在 Gedit 0.2.1 的补齐说明。扫描、预览、移动、撤销的纯逻辑在
`internal/attachclean`，GUI 面板在 `attachclean_ui.go`，库外窗口在 `external.go` /
`external_app.go`，CLI 在 `cmd/gedit/attachments.go`。

## 一、未使用附件清理

### 扫描范围

- 附件实际存放在**文档旁的 `.assets/` 目录**（粘贴图片、拖入附件、DocxXML 附件
  都复制到这里，URL 形如 `.assets/xxx.png`）；资源扩展名识别图片、PDF、音视频。
- 隐藏目录（`.gedit`、`.trash`、`.git`、`node_modules`、`vendor`、`dist`、
  `build`、`target`）与文档本体（`.md` / `.markdown` / `.xml` / `.csv` /
  `.excalidraw`）不作为附件候选。

### 引用识别

反向扫描全部 Markdown / DocxXML 文档，识别：

- Markdown 图片 `![alt](path)` 与链接 `[text](path)`；
- HTML `<img src>` 与 markup 中的 `src` / `href` / `path` 属性（含 DocxXML
  `<image>` / `<attachment>` 的 `path`）；
- 相对路径按**文档所在目录**解析，识别 URL 百分号编码、`./`、反斜杠；
- 路径含 `..`、绝对路径越出库根、符号链接逃逸一律拒绝，不计为引用；
- 围栏代码块与 HTML 注释内出现的路径**不计为引用**（宁可多报为疑似未使用，
  也不误删）；basename 出现在文档正文即视为已引用，保守保留。

### 安全流程

1. **预览**：列出候选的相对路径、大小、修改时间、引用它的文档、总计释放空间。
2. 确认后才移动：附件进入 `<库>/.gedit/trash/attachments-<时间戳>/`，保持原有
   目录布局；同目录写 `manifest.json`（原相对路径、大小、SHA-256、修改时间）。
3. 移动前通过 `safety.Store.Snapshot` 把 manifest 写入库快照，清理本身可追溯。
4. **撤销**：面板「撤销本次清理 / 撤销上次清理」，或 CLI `gedit attachments undo`；
   文件按 manifest 移回原处；目标已存在则拒绝覆盖，绝不直接删除用户内容。

### CLI

```
gedit attachments unused [--json]            # 预览未引用附件
gedit attachments clean [--apply] [--dry-run] # 默认预览；--apply 移入回收站
gedit attachments undo [回收站名称]            # 撤销最近一次（或指定）清理
gedit attachments list                        # 历史清理记录
```

## 二、库外单文件窗口

打开不属于任何库的单个 `.md` / `.markdown` / `.xml`。

### 入口

- 命令行：`gedit <路径>`、`gedit --open <路径>`，或测试钩子 `GEDIT_OPEN_FILE`；
- UI：菜单「工具 → 打开外部文件…」、把库外文档拖进窗口、单文件窗口内的
  「打开文件…」对话框。

### 形态与约束

- 没有库树、多库切换、库搜索、标签页与会话恢复；侧栏换成**大纲 + 文档属性**，
  顶栏显示文件名与所在目录；
- 保存直接写回原文件：`safety.WriteFileAtomic` 原子写；写入前旧内容备份到
  文档旁 `.gedit-backup/`（目录不可写时退回用户缓存目录 `gedit/external-backup`），
  每份备份保留最新 20 份；
- **不参与库锁**，不与库窗口共享任何状态；
- 关闭时有未保存改动会提示：保存并退出 / 放弃改动 / 取消；
- 「另存到库内」：选择库根、目标子目录、文件名；冲突时提示是否覆盖；保存后可
  选择在新的库窗口中打开。

### 已知限制

- 另存入库内时，引用的附件不会随文档一起复制；
- 单文件窗口不提供数据表视图、看板等库级操作；
- 文件名 basename 匹配是保守策略：大小写不敏感规则在大小写敏感文件系统上可能
  把不同大小写的同名文件视为已引用；清理始终走回收站 + manifest，可撤销。
