package main

import (
	"errors"
	"log"
	"os"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/docmove"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/pins"
	"github.com/gexiaosen/gedit/internal/safety"
)

// dragDoc is the value a sidebar file row drags into the window. Folder
// rows and section headers do not drag; the destination resolves the document
// back through its absolute path.
type dragDoc struct {
	path string
	rel  string
}

// setupListDrag wires the list's row drag: file rows carry a dragDoc, folders
// and headers do not drag at all.
func (a *app) setupListDrag() {
	a.list.DragRows = func(rows []int) any {
		if len(rows) != 1 {
			return nil
		}
		r := a.rows[rows[0]]
		if r.header != "" || r.node == nil || r.node.dir {
			return nil
		}
		return dragDoc{path: r.node.file.Path, rel: r.node.file.Rel}
	}
	a.list.DragLabel = func(rows []int) string {
		if len(rows) != 1 {
			return ""
		}
		return a.rows[rows[0]].title()
	}
}

// dropFolderRow makes a folder row a drop target. A drag over it highlights
// the folder, expands it after a 500 ms hover, and marks illegal targets with
// the reject style; dropping moves the document into the folder.
func (a *app) dropFolderRow(row ui.Element, n *treeNode) {
	if v, ok := ui.Drop[dragDoc](row); ok {
		if a.dropReject {
			a.opErr = i18n.T("drag.reject")
			a.dropRel = ""
			a.dropReject = false
			return
		}
		a.moveDocTo(v, n.path, n.rel)
		return
	}
	if v, over := ui.DragOver[dragDoc](row); over {
		a.dropRel = n.rel
		a.dropReject = a.dropTargetIllegal(v, n)
		if a.hoverRel != n.rel {
			a.hoverRel = n.rel
			a.hoverSince = time.Now()
		} else if time.Since(a.hoverSince) >= dropExpandDelay && !a.expanded[n.rel] {
			a.toggleFolder(n.rel)
			a.hoverSince = time.Now()
		}
		return
	}
	if a.hoverRel == n.rel {
		a.hoverRel = ""
	}
	if a.dropRel == n.rel {
		a.dropRel = ""
		a.dropReject = false
	}
}

// dropExpandDelay is how long the pointer must rest on a folder before the
// sidebar expands it during a drag.
const dropExpandDelay = 500 * time.Millisecond

// dropTargetIllegal reports whether dropping v onto n is illegal: the target
// escapes the library root, the source and target are the same folder (a
// no-op the move already rejects), or the target directory is read-only.
func (a *app) dropTargetIllegal(v dragDoc, n *treeNode) bool {
	exists := func(p string) bool {
		_, err := os.Lstat(p)
		return err == nil
	}
	_, err := docmove.Resolve(a.root, v.path, n.path, exists)
	if err != nil && !errors.Is(err, docmove.ErrSameFolder) {
		return true
	}
	return !dirWritable(n.path)
}

// dirWritable reports whether a file can be created in dir. It probes with a
// temporary directory and removes the probe immediately, so a read-only or
// missing folder is rejected instead of failing mid-move.
func dirWritable(dir string) bool {
	d, err := os.MkdirTemp(dir, ".gedit-write-*")
	if err != nil {
		return false
	}
	_ = os.RemoveAll(d)
	return true
}

// canUndoMove reports whether the last reversible file operation is a move
// (rename), so the status-bar undo button can offer it explicitly.
func (a *app) canUndoMove() bool {
	e, ok := a.undo.Peek()
	return ok && e.Kind == safety.KindRename
}

// dropDocRow rejects a drop onto another document: documents are moved to
// folders, not onto notes.
func (a *app) dropDocRow(row ui.Element) {
	if _, ok := ui.Drop[dragDoc](row); ok {
		a.opErr = "不能把文档拖到另一篇文档上"
	}
}

// moveDocTo resolves a free destination inside dstDir, renaming on conflict,
// performs the move, updates the open document and the pin record, rebuilds
// the sidebar and reports the result in the status bar. The destination
// rules live in internal/docmove and are tested there without disk writes.
func (a *app) moveDocTo(v dragDoc, dstDir, dstRel string) {
	if !a.saveNow() {
		a.opErr = "当前文档尚未保存"
		return
	}
	exists := func(p string) bool {
		_, err := os.Lstat(p)
		return err == nil
	}
	res, err := docmove.Resolve(a.root, v.path, dstDir, exists)
	if err != nil {
		if errors.Is(err, docmove.ErrSameFolder) {
			a.status = "文档已经在这个文件夹里"
			return
		}
		a.opErr = "移动失败：" + err.Error()
		return
	}
	old := v.path
	if err := docmove.Move(old, res.Dest); err != nil {
		a.opErr = "移动失败：" + err.Error()
		return
	}
	newRel := relToRoot(a.root, res.Dest)
	if v.rel != newRel {
		if _, perr := pins.RenameRel(a.root, v.rel, newRel); perr != nil {
			log.Printf("pins rename: %v", perr)
		}
		if at, ok := a.docPins[v.rel]; ok {
			delete(a.docPins, v.rel)
			a.docPins[newRel] = at
		}
	}
	a.updateOpenAfterMove(old, res.Dest, false)
	a.undo.Push(safety.UndoEntry{Kind: safety.KindRename, From: old, To: res.Dest, At: time.Now()})
	a.expandFolder(parentRel(newRel))
	if !a.rescan() {
		return
	}
	a.selectPath(res.Dest)
	where := dstRel
	if where == "" {
		where = i18n.T("tr.rootName")
	}
	if res.Renamed {
		where = where + "（已自动改名）"
	}
	a.status = "已移动到 " + where
}
