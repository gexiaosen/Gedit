package main

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/comment"
	"github.com/gexiaosen/gedit/internal/docmove"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/pins"
	"github.com/gexiaosen/gedit/internal/safety"
)

// dragDoc is the value a sidebar file row drags into the window. The root
// field records which library the document lives in, so a drop onto a folder
// in another mounted root resolves both sides independently.
type dragDoc struct {
	path string
	rel  string
	root string
}

// dragFolder is the value a sidebar folder row drags. Folder drops move the
// whole directory tree to another folder; a name clash is rejected instead
// of renaming the folder.
type dragFolder struct {
	path string
	rel  string
	root string
}

// setupListDrag wires the list's row drag: file rows carry a dragDoc, folder
// rows carry a dragFolder, and headers do not drag at all.
func (a *app) setupListDrag() {
	a.list.DragRows = func(rows []int) any {
		if len(rows) != 1 {
			return nil
		}
		r := a.rows[rows[0]]
		if r.header != "" || r.node == nil {
			return nil
		}
		if r.node.dir {
			return dragFolder{path: r.node.path, rel: r.node.rel, root: r.node.root}
		}
		return dragDoc{path: r.node.file.Path, rel: r.node.file.Rel, root: r.node.root}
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
// the reject style; dropping moves the document or folder into it.
func (a *app) dropFolderRow(row ui.Element, n *treeNode) {
	if v, ok := ui.Drop[dragDoc](row); ok {
		if a.dropReject {
			a.rejectDrop()
			return
		}
		a.moveDocTo(v, n.path, n.rel)
		return
	}
	if v, ok := ui.Drop[dragFolder](row); ok {
		if a.dropReject {
			a.rejectDrop()
			return
		}
		a.moveFolderTo(v, n.path, n.rel)
		return
	}
	if v, over := ui.DragOver[dragDoc](row); over {
		a.markDropTarget(n, !a.docTargetIllegal(v, n))
		return
	}
	if v, over := ui.DragOver[dragFolder](row); over {
		a.markDropTarget(n, !a.folderTargetIllegal(v, n))
		return
	}
	if a.dropRel == n.rel && sameRootPath(a.dropRoot, n.root) {
		a.dropRel = ""
		a.dropRoot = ""
		a.dropReject = false
	}
}

// rejectDrop clears the drag feedback after an illegal drop and surfaces the
// stored rejection message.
func (a *app) rejectDrop() {
	a.opErr = i18n.T("drag.reject")
	a.dropRel = ""
	a.dropRoot = ""
	a.dropReject = false
}

// markDropTarget records the folder under the pointer and whether it accepts
// the current drag; the row draws the hover or reject background from it.
func (a *app) markDropTarget(n *treeNode, ok bool) {
	a.dropRel = n.rel
	a.dropRoot = n.root
	a.dropReject = !ok
	if a.hoverRel != n.rel {
		a.hoverRel = n.rel
		a.hoverSince = time.Now()
	} else if time.Since(a.hoverSince) >= dropExpandDelay && !a.expanded[n.rel] {
		a.toggleFolder(n.rel)
		a.hoverSince = time.Now()
	}
}

// dropExpandDelay is how long the pointer must rest on a folder before the
// sidebar expands it during a drag.
const dropExpandDelay = 500 * time.Millisecond

// docTargetIllegal reports whether dropping v onto n is illegal: the target
// escapes its library root, the source and target are the same folder, or the
// target directory is read-only. Source and target roots are resolved
// separately so a cross-root drop is not rejected as foreign.
func (a *app) docTargetIllegal(v dragDoc, n *treeNode) bool {
	exists := func(p string) bool {
		_, err := os.Lstat(p)
		return err == nil
	}
	srcRoot := firstRoot(v.root, a.rootForPath(v.path))
	dstRoot := firstRoot(n.root, a.rootForPath(n.path))
	_, err := docmove.ResolveAcross(srcRoot, dstRoot, v.path, n.path, exists)
	if err != nil && !errors.Is(err, docmove.ErrSameFolder) {
		return true
	}
	return !dirWritable(n.path)
}

// folderTargetIllegal reports whether a folder drop onto n is illegal:
// outside a root, into the folder's own subtree, or onto a read-only folder.
// A same-name clash is only finalized on drop, so it does not reject hover.
func (a *app) folderTargetIllegal(v dragFolder, n *treeNode) bool {
	srcRoot := firstRoot(v.root, a.rootForPath(v.path))
	dstRoot := firstRoot(n.root, a.rootForPath(n.path))
	_, err := docmove.ResolveFolder(srcRoot, dstRoot, v.path, n.path)
	if err != nil && !errors.Is(err, docmove.ErrConflict) {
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
	if _, ok := ui.Drop[dragFolder](row); ok {
		a.opErr = "不能把文件夹拖到一篇文档上"
	}
}

// rootForPath resolves the mounted library root that owns an absolute path,
// falling back to the active root when no mounted root contains it.
func (a *app) rootForPath(p string) string {
	p = filepath.Clean(p)
	for _, r := range a.rootsList.Roots {
		root := filepath.Clean(r.Path)
		rel, err := filepath.Rel(root, p)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, "../") {
			return root
		}
	}
	return a.root
}

// dropMatches reports whether n is the folder the current drag feedback is
// pinned to, matching both the relative path and the owning root.
func (a *app) dropMatches(n *treeNode) bool {
	if a.dropRel == "" || a.dropRel != n.rel {
		return false
	}
	return a.dropRoot == "" || sameRootPath(a.dropRoot, n.root)
}

func firstRoot(candidates ...string) string {
	for _, c := range candidates {
		if clean := filepath.Clean(strings.TrimSpace(c)); clean != "" && clean != "." {
			return clean
		}
	}
	return ""
}

// invalidateRootScan drops the cached sidebar scan of a non-active root after
// a move touched it; the active root keeps its own rescan path.
func (a *app) invalidateRootScan(root string) {
	if a.rootScans != nil {
		delete(a.rootScans, filepath.Clean(root))
	}
}

// refreshAfterMove rescans the active root when the move touched it, and
// otherwise rebuilds the sidebar rows so the cached other-root tree refreshes.
func (a *app) refreshAfterMove(roots ...string) {
	touchedActive := false
	for _, r := range roots {
		if sameRootPath(r, a.root) {
			touchedActive = true
		}
		a.invalidateRootScan(r)
	}
	if touchedActive {
		a.rescan()
	} else {
		a.rebuildRows()
	}
}

// moveDocTo resolves a free destination in the target root, moves the document
// with cross-root-safe semantics, relocates the comment sidecar and pin
// record, pushes a reversible undo entry, rebuilds the sidebar and reports
// the result in the status bar.
func (a *app) moveDocTo(v dragDoc, dstDir, dstRel string) {
	if !a.saveNow() {
		a.opErr = "当前文档尚未保存"
		return
	}
	exists := func(p string) bool {
		_, err := os.Lstat(p)
		return err == nil
	}
	srcRoot := firstRoot(v.root, a.rootForPath(v.path))
	dstRoot := firstRoot(a.rootForPath(dstDir), a.root)
	res, err := docmove.ResolveAcross(srcRoot, dstRoot, v.path, dstDir, exists)
	if err != nil {
		if errors.Is(err, docmove.ErrSameFolder) {
			a.status = "文档已经在这个文件夹里"
			return
		}
		a.opErr = "移动失败：" + err.Error()
		return
	}
	oldRel := v.rel
	if oldRel == "" {
		oldRel = relToRoot(srcRoot, v.path)
	}
	newRel := relToRoot(dstRoot, res.Dest)
	old := v.path
	a.opErr = ""
	if err := docmove.MoveCross(old, res.Dest); err != nil {
		a.opErr = "移动失败：" + err.Error()
		return
	}
	sidecarMoved, _ := comment.Relocate(srcRoot, oldRel, dstRoot, newRel)
	pinned, perr := pins.MoveRel(srcRoot, oldRel, dstRoot, newRel)
	if perr != nil {
		log.Printf("pins move across roots: %v", perr)
	}
	if _, ok := a.docPins[oldRel]; ok {
		delete(a.docPins, oldRel)
		if pinned {
			a.docPins[newRel] = time.Now()
		}
	}
	a.moveOpenAfter(old, res.Dest, false)
	a.undo.Push(safety.UndoEntry{
		Kind:     safety.KindRename,
		From:     old,
		To:       res.Dest,
		FromRoot: srcRoot,
		ToRoot:   dstRoot,
		FromRel:  oldRel,
		ToRel:    newRel,
		Sidecar:  sidecarMoved,
		At:       time.Now(),
	})
	a.refreshAfterMove(srcRoot, dstRoot)
	a.expandFolder(parentRel(newRel))
	if !sameRootPath(dstRoot, a.root) {
		// The destination is in another mounted root; its cached scan was
		// dropped above, but the active rows still need the refreshed tree.
		a.rebuildRows()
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

// moveFolderTo moves a folder tree into another folder, rejecting a same-name
// clash or a drop into the folder's own subtree. The undo entry reverses the
// whole directory tree.
func (a *app) moveFolderTo(v dragFolder, dstDir, dstRel string) {
	srcRoot := firstRoot(v.root, a.rootForPath(v.path))
	dstRoot := firstRoot(a.rootForPath(dstDir), a.root)
	dest, err := docmove.ResolveFolder(srcRoot, dstRoot, v.path, dstDir)
	if err != nil {
		switch {
		case errors.Is(err, docmove.ErrConflict):
			a.opErr = i18n.T("drag.folderConflict")
		case errors.Is(err, docmove.ErrDescendant):
			a.opErr = i18n.T("drag.folderDescendant")
		case errors.Is(err, docmove.ErrOutsideRoot):
			a.opErr = i18n.T("drag.reject")
		default:
			a.opErr = "移动文件夹失败：" + err.Error()
		}
		return
	}
	old := v.path
	oldRel := v.rel
	if oldRel == "" {
		oldRel = relToRoot(srcRoot, old)
	}
	newRel := relToRoot(dstRoot, dest)
	a.opErr = ""
	if err := docmove.MoveFolderCross(old, dest); err != nil {
		a.opErr = "移动文件夹失败：" + err.Error()
		return
	}
	a.moveOpenAfter(old, dest, true)
	a.undo.Push(safety.UndoEntry{
		Kind:     safety.KindRename,
		From:     old,
		To:       dest,
		FromRoot: srcRoot,
		ToRoot:   dstRoot,
		FromRel:  oldRel,
		ToRel:    newRel,
		IsDir:    true,
		At:       time.Now(),
	})
	a.refreshAfterMove(srcRoot, dstRoot)
	where := dstRel
	if where == "" {
		where = i18n.T("tr.rootName")
	}
	a.status = i18n.T("drag.moveFolderOk", map[string]any{"Where": where})
}

// moveOpenAfter keeps the open document (or a document under a moved folder)
// pointed at its new path after a move, without assuming the active root owns
// it.
func (a *app) moveOpenAfter(old, new string, dir bool) {
	if a.openPath == "" {
		return
	}
	if a.openPath == old {
		a.openPath = new
		a.rel = relToRoot(a.rootForPath(new), new)
		a.updateImageLoader()
		return
	}
	if dir && strings.HasPrefix(a.openPath, old+string(filepath.Separator)) {
		suffix := strings.TrimPrefix(a.openPath, old+string(filepath.Separator))
		a.openPath = filepath.Join(new, suffix)
		a.rel = relToRoot(a.rootForPath(a.openPath), a.openPath)
		a.updateImageLoader()
	}
}
