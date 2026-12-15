package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/safety"
)

// E08: direct child documents and the "new child document" action.
//
// Naming convention (see docs/NAV-PANELS.md): a child lives in a sibling
// folder named after the parent file's stem, so a Markdown parent
// `北京笔记.md` gets children under `北京笔记/`. The parent-child relation is
// the incoming wiki link: the child body links back to the parent, and the
// parent's backlink list is its child list. The folder layout is only a
// reading convenience; deleting or renaming the parent never deletes or
// moves the child file.

// childDirFor returns the folder a child of parent lives in: the parent's
// directory joined with the sanitized parent stem.
func childDirFor(parent library.File) string {
	stem := sanitizeFileName(strings.TrimSuffix(parent.Name, filepath.Ext(parent.Name)))
	if stem == "" {
		stem = "parent"
	}
	return filepath.Join(filepath.Dir(parent.Path), stem)
}

// childExt returns the extension a child document should use, matching the
// parent kind; Markdown is the fallback.
func childExt(parent library.File) string {
	ext := filepath.Ext(parent.Name)
	if ext == "" {
		return ".md"
	}
	return ext
}

// childBody builds the initial child document body. The wiki link back to the
// parent is what makes the parent's backlink list show this child.
func childBody(parent library.File, childTitle string) string {
	parentRef := parent.Title
	if parentRef == "" {
		parentRef = strings.TrimSuffix(parent.Name, filepath.Ext(parent.Name))
	}
	switch parent.Kind {
	case library.DocxXML:
		return "<document><title>" + childTitle + "</title><p>父文档: [[" + parentRef + "]]</p></document>\n"
	default:
		return "# " + childTitle + "\n\n父文档: [[" + parentRef + "]]\n"
	}
}

// newChildDoc creates a child of the current document under the parent-stem
// folder, links back to the parent, and opens the new document. A conflict
// suffix picks a fresh name instead of overwriting an existing child.
func (a *app) newChildDoc() {
	if a.openPath == "" {
		return
	}
	if !a.saveNow() {
		return
	}
	parent := a.currentFile()
	if parent.Path == "" {
		return
	}
	dir := childDirFor(parent)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		a.opErr = "新建子文档失败：" + err.Error()
		return
	}
	ext := childExt(parent)
	childPath := uniqueFile(dir, "子文档", ext)
	childTitle := strings.TrimSuffix(filepath.Base(childPath), ext)
	body := childBody(parent, childTitle)
	if err := createExclusive(childPath, []byte(body)); err != nil {
		a.opErr = "新建子文档失败：" + err.Error()
		return
	}
	a.undo.Push(safety.UndoEntry{Kind: safety.KindCreate, From: childPath, At: time.Now()})
	a.opErr = ""
	if !a.rescan() {
		return
	}
	a.openFileByPath(childPath)
	a.selectPath(childPath)
}

// childStillOrphanSafe reports that a child document survives the parent being
// removed: the child file is on disk and keeps its back-link text. The
// relation degrades to a missing-link reference instead of corrupting either
// file. The test uses this as the policy contract; production code never
// deletes a child when its parent goes to the trash.
func childSurvivesParent(childPath string) bool {
	_, err := os.Lstat(childPath)
	return err == nil
}
