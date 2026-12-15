package main

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/gexiaosen/gedit/internal/comment"
	"github.com/gexiaosen/gedit/internal/docmove"
	"github.com/gexiaosen/gedit/internal/pins"
	"github.com/gexiaosen/gedit/internal/safety"
)

// undoLastFileOp reverses the most recent reversible file operation: a create
// goes back to the trash (it is not permanently deleted), a rename moves the
// file back to its old path, a delete returns its trash entry to the library,
// and a restore moves the just-restored item back to the trash. A failed
// reversal leaves the library untouched, reports why in status, and puts the
// entry back on the stack.
func (a *app) undoLastFileOp() {
	e, ok := a.undo.Pop()
	if !ok {
		return
	}
	switch e.Kind {
	case safety.KindRename:
		if e.ToRoot != "" {
			if !a.undoMoveCross(e) {
				return
			}
			a.status = "已撤销：移动"
			return
		}
		if _, err := os.Lstat(e.From); err == nil {
			a.undo.Push(e)
			a.opErr = "撤销失败：原路径已存在"
			return
		}
		if _, err := os.Lstat(e.To); errors.Is(err, os.ErrNotExist) {
			a.undo.Push(e)
			a.opErr = "撤销失败：新路径已不存在"
			return
		}
		if err := a.movePath(e.To, e.From); err != nil {
			a.undo.Push(e)
			a.opErr = "撤销重命名失败：" + err.Error()
			return
		}
		a.status = "已撤销：重命名"
	case safety.KindDelete:
		if !a.undoRestoreDeleted(e) {
			a.undo.Push(e)
			return
		}
		a.status = "已撤销：删除"
	case safety.KindCreate:
		if !a.undoMoveToTrash(e.From, "撤销新建") {
			a.undo.Push(e)
			return
		}
		a.status = "已撤销：新建"
	case safety.KindRestore:
		if !a.undoMoveToTrash(e.From, "撤销恢复") {
			a.undo.Push(e)
			return
		}
		a.status = "已撤销：恢复"
	default:
		return
	}
	a.rescan()
}

// undoMoveCross reverses a cross-library move: the file or folder goes back
// to the source root, the comment sidecar and pin record follow it, and the
// sidebar refreshes both scans. A failed reversal leaves the entry on the
// stack and reports why in the status bar.
func (a *app) undoMoveCross(e safety.UndoEntry) bool {
	if _, err := os.Lstat(e.From); err == nil {
		a.undo.Push(e)
		a.opErr = "撤销失败：原路径已存在"
		return false
	}
	if _, err := os.Lstat(e.To); errors.Is(err, os.ErrNotExist) {
		a.undo.Push(e)
		a.opErr = "撤销失败：新路径已不存在"
		return false
	}
	var err error
	if e.IsDir {
		err = docmove.MoveFolderCross(e.To, e.From)
	} else {
		err = docmove.MoveCross(e.To, e.From)
	}
	if err != nil {
		a.undo.Push(e)
		a.opErr = "撤销移动失败：" + err.Error()
		return false
	}
	if e.Sidecar {
		if _, rerr := comment.Relocate(e.ToRoot, e.ToRel, e.FromRoot, e.FromRel); rerr != nil {
			log.Printf("undo sidecar relocate: %v", rerr)
		}
	}
	if _, perr := pins.MoveRel(e.ToRoot, e.ToRel, e.FromRoot, e.FromRel); perr != nil {
		log.Printf("undo pin relocate: %v", perr)
	}
	if _, ok := a.docPins[e.ToRel]; ok {
		delete(a.docPins, e.ToRel)
		a.docPins[e.FromRel] = time.Now()
	}
	a.refreshAfterMove(e.FromRoot, e.ToRoot)
	return true
}

// undoRestoreDeleted moves the trash entry recorded in e back to its original
// library path, reusing restoreEntry so a missing meta falls back to the same
// rules restoreTrash uses.
func (a *app) undoRestoreDeleted(e safety.UndoEntry) bool {
	info, err := os.Stat(e.To)
	if err != nil {
		a.opErr = "撤销删除失败：回收站条目已不存在"
		return false
	}
	te := trashEntry{
		Path:     e.To,
		Trash:    filepath.Base(e.To),
		Name:     filepath.Base(e.From),
		Original: relToRoot(a.root, e.From),
		Dir:      info.IsDir(),
	}
	if _, err := a.restoreEntry(te); err != nil {
		a.opErr = "撤销删除失败：" + err.Error()
		return false
	}
	return true
}

// undoMoveToTrash sends a path back into the trash instead of deleting it, so
// undo of a create or a restore never destroys user data.
func (a *app) undoMoveToTrash(path, label string) bool {
	info, err := os.Stat(path)
	if err != nil {
		a.opErr = label + "失败：文件已不存在"
		return false
	}
	if _, _, err := a.sendToTrash(path, info.IsDir()); err != nil {
		a.opErr = label + "失败：" + err.Error()
		return false
	}
	return true
}
