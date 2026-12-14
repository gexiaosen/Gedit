---
tags: [样例库, 验收, A14]
aliases: [Sample Library, 冒烟样例]
---

# 样例库说明

本目录是 Gedit A14 验收用的可重复样例库，由 `scripts/smoke.sh` 复制到临时目录后通过 CLI 与测试检查。请勿在此目录放置运行时状态：

- 不放 `.trash`（回收站）
- 不放 `.gedit/versions`（历史版本）
- 不放 `.gedit/lock`（库锁）
- 不放 `.gedit/session.json`（会话状态）

`.gedit/templates/` 下只放文档模板；`.assets/` 存放相对路径引用的图片。

## 反向链接验收

本文档分别用 H1 标题 `[[写作功能样例]]`、front matter 别名 `[[功能清单]]` 与库内相对路径 `[[写作功能.md]]` 指向 `写作功能.md`；`backlinks 写作功能.md` 应只列出本文档一次。

## 文件清单

| 相对路径 | 用途 |
| --- | --- |
| `写作功能.md` | Markdown 写作特性：标题、行内样式、列表、任务、引用、代码块、表格、相对图片、front matter |
| `北京笔记.md` | 含“北京”“文档”等中文词，便于子串 / 正则 / 拼音搜索验收 |
| `子目录/嵌套.md` | 嵌套目录中的文档，验收侧栏层级与递归扫描 |
| `子目录/表格.md` | 嵌套目录中的表格文档 |
| `文档.xml` | DocxXML 示例：title、h2、p、ul、checkbox、blockquote、pre、hr |
| `.assets/demo.png` | 64×64 纯色 PNG，供相对图片引用 |
| `.gedit/templates/周报.md` | 含 `{{title}}` 与 `{{date}}` 占位符的模板 |

## 验收入口

```bash
bash scripts/smoke.sh
```

保留临时库目录以便人工检查：

```bash
GEDIT_SMOKE_KEEP=1 bash scripts/smoke.sh
```
