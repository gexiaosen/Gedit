package agent

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/gexiaosen/gedit/internal/safety"
)

// DefaultGuideRel is where ImportGuide places the built-in start guide when
// the caller does not name another relative path.
const DefaultGuideRel = "开始指南.md"

// guideLines is the built-in start guide imported as an ordinary library
// document. Plain Markdown with no template placeholders, so other features
// (the onboarding line Z03, the CLI guide import command) can reuse the same
// bytes without owning a copy.
var guideLines = []string{
	"# 开始指南",
	"",
	"欢迎使用 Gedit。这份文档介绍库内写作、链接、标签、评论与 Agent 的基本用法；你可以直接编辑它。",
	"",
	"## 文档与目录",
	"",
	"- 库根目录下的 .md 与 .xml 文档都会出现在侧边栏；子目录用于分组。",
	"- 新建文档：gedit new 笔记/想法 --title 想法，或在 GUI 中新建。",
	"- 文档标题优先取 front matter 的 title，否则取第一个一级标题。",
	"",
	"## 双向链接与标签",
	"",
	"- 用 [[文档标题]] 或 [[路径/文档.md|别名]] 链接到其他文档；链接未解析时会在体检报告里标为坏链。",
	"- front matter 示例：",
	"",
	"---",
	"tags: [写作, 计划]",
	"aliases: [别名]",
	"---",
	"",
	"## 评论",
	"",
	"- 选中文本可以锚定评论；整页评论不引用具体段落。",
	"- 评论与文档同库保存：Markdown 存在 .gedit/comments sidecar，DocxXML 存在文档内 comments 块。",
	"",
	"## Agent 与命令行",
	"",
	"- 内置 Agent 动作先出 dry-run 计划，确认后才原子写入并记录历史。",
	"- 命令行与 GUI 共用同一套内部包：gedit agent tools 列出可用动作，gedit agent history 回看执行记录。",
	"- 更多命令见 docs/CLI-0.3.md。",
	"",
	"## 版本与回收站",
	"",
	"- 每次写入前自动留存快照：gedit version list 文档，可 version restore 回退。",
	"- 删除默认进入回收站：gedit trash list、gedit trash restore 文档。",
}

// ImportGuide writes the built-in start guide into the library at rel. An
// existing document is left untouched unless overwrite is true. It returns
// the relative path written (or already present), whether it was created by
// this call, and any error. The write goes through the atomic writer; no
// version snapshot is taken for a brand-new guide document.
func ImportGuide(root, rel string, overwrite bool) (string, bool, error) {
	rel = strings.TrimSpace(rel)
	if rel == "" {
		rel = DefaultGuideRel
	}
	rel = filepath.ToSlash(strings.TrimPrefix(rel, "./"))
	if rel == "" || filepath.IsAbs(rel) || strings.Contains(rel, "..") {
		return "", false, errors.New("agent: 指南路径越出库根目录: " + rel)
	}
	if ext := filepath.Ext(rel); ext == "" {
		rel += ".md"
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	_, statErr := os.Stat(abs)
	exists := statErr == nil
	if exists && !overwrite {
		return rel, false, nil
	} else if statErr != nil && !os.IsNotExist(statErr) {
		return "", false, statErr
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", false, err
	}
	body := strings.Join(guideLines, "\n") + "\n"
	if err := safety.WriteFileAtomic(abs, []byte(body)); err != nil {
		return "", false, err
	}
	return rel, !exists || overwrite, nil
}
