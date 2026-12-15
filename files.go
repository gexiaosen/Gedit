package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/props"
	"github.com/gexiaosen/gedit/internal/safety"
	trashpkg "github.com/gexiaosen/gedit/internal/trash"
)

// rescan reads the library again without changing the open page. File
// operations use it so a rename or delete does not bounce the reader to
// whatever happens to sort first.
func (a *app) rescan() bool {
	res, err := library.Scan(a.root)
	if err != nil {
		a.opErr = "扫描失败：" + err.Error()
		return false
	}
	a.lib = res
	a.tree = buildTree(res, a.root)
	a.visible = library.Filter(res.Files, a.query)
	oldFolder := ""
	if a.selected >= 0 && a.selected < len(a.rows) && a.rows[a.selected].node.dir {
		oldFolder = a.rows[a.selected].node.rel
	}
	a.rows = nil
	a.rebuildRows()
	a.selected = a.rowForPath(a.openPath)
	if a.selected < 0 && oldFolder != "" {
		a.selected = a.rowForFolder(oldFolder)
	}
	if a.selected < 0 {
		a.selected = a.firstFileRow()
	}
	a.refreshTrash()
	return true
}

// targetDir is where a new document or folder goes: inside the selected
// folder, beside the selected file, or at the library root.
func (a *app) targetDir() string {
	if a.selected >= 0 && a.selected < len(a.rows) {
		n := a.rows[a.selected].node
		if n.dir {
			return n.path
		}
		return filepath.Dir(n.path)
	}
	return a.root
}

func (a *app) targetRel() string {
	rel, err := filepath.Rel(a.root, a.targetDir())
	if err != nil || rel == "." {
		return ""
	}
	return filepath.ToSlash(rel)
}

func (a *app) expandFolder(rel string) {
	if a.expanded == nil {
		a.expanded = map[string]bool{}
	}
	for p := rel; p != ""; p = parentRel(p) {
		a.expanded[p] = true
	}
}

func uniqueFile(dir, base, ext string) string {
	for i := 0; ; i++ {
		name := base + ext
		if i > 0 {
			name = fmt.Sprintf("%s %d%s", base, i+1, ext)
		}
		p := filepath.Join(dir, name)
		if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
			return p
		}
	}
}

func uniqueDir(dir, base string) string {
	for i := 0; ; i++ {
		name := base
		if i > 0 {
			name = fmt.Sprintf("%s %d", base, i+1)
		}
		p := filepath.Join(dir, name)
		if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
			return p
		}
	}
}

func createExclusive(path string, content []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, werr := f.Write(content)
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

func (a *app) newDocument() {
	if !a.saveNow() {
		return
	}
	dir := a.targetDir()
	p := uniqueFile(dir, "未命名", ".md")
	if err := createExclusive(p, nil); err != nil {
		a.opErr = "新建文档失败：" + err.Error()
		return
	}
	a.undo.Push(safety.UndoEntry{Kind: safety.KindCreate, From: p, At: time.Now()})
	a.opErr = ""
	if !a.rescan() {
		return
	}
	a.openFileByPath(p)
	a.selectPath(p)
	a.editing = true
	a.focusRich = true
	a.startRenamePath(p, false, filepath.Base(p))
}

func (a *app) newFolder() {
	if !a.saveNow() {
		return
	}
	dir := a.targetDir()
	p := uniqueDir(dir, i18n.T("menu.newFolder"))
	if err := os.Mkdir(p, 0o755); err != nil {
		a.opErr = "新建文件夹失败：" + err.Error()
		return
	}
	a.undo.Push(safety.UndoEntry{Kind: safety.KindCreate, From: p, At: time.Now()})
	a.opErr = ""
	rel := relToRoot(a.root, p)
	a.expandFolder(parentRel(rel))
	a.expandFolder(rel)
	if !a.rescan() {
		return
	}
	a.selected = a.rowForFolder(rel)
	a.startRenamePath(p, true, filepath.Base(p))
}

func (a *app) openFileByPath(path string) {
	for _, f := range a.lib.Files {
		if f.Path == path {
			a.open(f)
			return
		}
	}
	a.opErr = "新文件没有出现在扫描结果里"
}

func (a *app) selectPath(path string) {
	if i := a.rowForPath(path); i >= 0 {
		a.selected = i
	}
}

func relToRoot(root, p string) string {
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == "." {
		return ""
	}
	return filepath.ToSlash(rel)
}

func (a *app) startRenamePath(path string, dir bool, name string) {
	a.renamePath = path
	a.renameName = name
	a.renameIsDir = dir
	a.renameErr = ""
	a.renameOpen = true
}

func (a *app) startRename(n *treeNode) {
	if n == nil {
		return
	}
	if n.dir {
		a.startRenamePath(n.path, true, n.name)
	} else {
		a.startRenamePath(n.file.Path, false, filepath.Base(n.file.Path))
	}
}

func validName(name string) error {
	if name == "" || name == "." || name == ".." {
		return errors.New("名称不能为空")
	}
	if strings.ContainsAny(name, "/\\") {
		return errors.New("名称不能包含路径分隔符")
	}
	if strings.HasPrefix(name, ".") {
		return errors.New("名称不能以 . 开头")
	}
	return nil
}

func (a *app) applyRename() {
	if a.renamePath == "" {
		return
	}
	old := a.renamePath
	openBefore := a.openPath
	raw := strings.TrimSpace(a.renameName)
	if err := validName(raw); err != nil {
		a.renameErr = err.Error()
		return
	}
	if a.renameIsDir {
		newPath := filepath.Join(filepath.Dir(old), raw)
		if newPath == old {
			a.renameOpen = false
			return
		}
		if err := a.movePath(old, newPath); err != nil {
			a.renameErr = err.Error()
			return
		}
		a.updateOpenAfterMove(old, newPath, true)
		a.undo.Push(safety.UndoEntry{Kind: safety.KindRename, From: old, To: newPath, At: time.Now()})
	} else {
		ext := filepath.Ext(old)
		if !strings.HasSuffix(strings.ToLower(raw), strings.ToLower(ext)) {
			raw += ext
		}
		if filepath.Ext(raw) != ext {
			a.renameErr = "文件扩展名不能修改"
			return
		}
		newPath := filepath.Join(filepath.Dir(old), raw)
		if newPath == old {
			a.renameOpen = false
			return
		}
		if err := a.movePath(old, newPath); err != nil {
			a.renameErr = err.Error()
			return
		}
		a.updateOpenAfterMove(old, newPath, false)
		a.undo.Push(safety.UndoEntry{Kind: safety.KindRename, From: old, To: newPath, At: time.Now()})
		if openBefore == old {
			a.title = strings.TrimSuffix(filepath.Base(newPath), filepath.Ext(newPath))
		}
	}
	a.renameOpen = false
	a.renamePath = ""
	a.renameErr = ""
	a.rescan()
	if a.renameIsDir {
		// The row is selected by path only for files; select the renamed
		// folder through its relative path.
		a.selected = a.rowForFolder(relToRoot(a.root, filepath.Join(filepath.Dir(old), raw)))
	} else {
		a.selectPath(filepath.Join(filepath.Dir(old), raw))
	}
}

func (a *app) movePath(old, new string) error {
	if _, err := os.Lstat(new); err == nil {
		return errors.New("同名文件或文件夹已经存在")
	}
	if err := os.Rename(old, new); err != nil {
		return err
	}
	return nil
}

func (a *app) updateOpenAfterMove(old, new string, dir bool) {
	if a.openPath == "" {
		return
	}
	if a.openPath == old {
		a.openPath = new
		a.rel = relToRoot(a.root, new)
		a.updateImageLoader()
		return
	}
	if dir && strings.HasPrefix(a.openPath, old+string(filepath.Separator)) {
		suffix := strings.TrimPrefix(a.openPath, old+string(filepath.Separator))
		a.openPath = filepath.Join(new, suffix)
		a.rel = relToRoot(a.root, a.openPath)
		a.updateImageLoader()
	}
}

func (a *app) updateImageLoader() {
	if a.md.LoadImage == nil {
		return
	}
	if a.kind == library.Markdown {
		a.md.LoadImage = markdown.FileImages(filepath.Dir(a.openPath))
	} else {
		a.md.LoadImage = markdown.FileImages(a.root)
	}
}

func (a *app) startDelete(n *treeNode) {
	if n == nil {
		return
	}
	a.deletePath = n.path
	a.deleteName = n.name
	a.deleteIsDir = n.dir
	a.deleteErr = ""
	a.deleteOpen = true
}

func (a *app) applyDelete() {
	if a.deletePath == "" {
		return
	}
	if !a.saveNow() {
		a.deleteErr = "当前文档尚未保存成功"
		return
	}
	old := a.deletePath
	dest, metaErr, err := a.sendToTrash(old, a.deleteIsDir)
	if err != nil {
		a.deleteErr = "移到回收站失败：" + err.Error()
		return
	}
	a.undo.Push(safety.UndoEntry{Kind: safety.KindDelete, From: old, To: dest, At: time.Now()})
	if a.openPath == old || (a.deleteIsDir && strings.HasPrefix(a.openPath, old+string(filepath.Separator))) {
		a.clearOpen()
	}
	a.deleteOpen = false
	a.deletePath = ""
	a.deleteErr = ""
	a.opErr = ""
	if metaErr != nil {
		a.opErr = "回收站索引保存失败：" + metaErr.Error()
	}
	a.refreshTrash()
	a.rescan()
	if a.selected >= len(a.rows) {
		a.selected = a.firstFileRow()
	}
}

// sendToTrash moves path into the library's .trash, records its original
// location, and returns the trash path and any error. The item is never
// permanently deleted here; the index rules live in internal/trash.
func (a *app) sendToTrash(path string, dir bool) (string, error, error) {
	e, err := trashpkg.MoveToTrash(a.root, path, dir)
	if err != nil {
		return "", nil, err
	}
	return filepath.Join(a.root, ".trash", e.TrashName), nil, nil
}

func (a *app) clearOpen() {
	a.openPath = ""
	a.title = ""
	a.rel = ""
	a.content = ""
	a.shown = ""
	a.err = ""
	a.status = ""
	a.editing = false
	a.mdSource = false
	a.mdCodeEditing = false
	a.mdEditor = nil
	a.xmlSource = false
	a.xmlEditing = false
	a.xmlEditor = nil
	a.xmlRich = nil
	a.rt = nil
	a.dirty = false
	a.saveErr = ""
}

func (a *app) fileMenu(m *ui.Menu, n *treeNode) {
	if a.undo.Len() > 0 {
		if m.Item(i18n.T("menu.undoFile")).Chosen() {
			a.undoLastFileOp()
		}
		m.Separator()
	}
	if n.dir {
		if m.Item(i18n.T("menu.newMarkdown")).Chosen() {
			a.selected = a.rowForFolder(n.rel)
			a.newDocument()
		}
		if m.Item(i18n.T("menu.newFolder")).Chosen() {
			a.selected = a.rowForFolder(n.rel)
			a.newFolder()
		}
		m.Separator()
	}
	if !n.dir && (n.file.Kind == library.Markdown || n.file.Kind == library.DocxXML) {
		label := i18n.T("menu.pinDoc")
		if a.isDocPinned(n.file.Rel) {
			label = i18n.T("menu.unpinDoc")
		}
		if m.Item(label).Chosen() {
			a.toggleDocPin(n.file)
		}
	}
	if !n.dir {
		if m.Item(i18n.T("menu.openNewWindow")).Chosen() {
			a.openNewWindow(n.file.Rel)
		}
	}
	if m.Item(i18n.T("fs.rename")).Chosen() {
		a.startRename(n)
	}
	if m.Item(i18n.T("fs.moveTrash")).Chosen() {
		a.startDelete(n)
	}
	if !n.dir && (n.file.Kind == library.Markdown || n.file.Kind == library.DocxXML) {
		if m.Item(i18n.T("dp.exportHTML")).Chosen() {
			a.exportFile(n.file.Rel)
		}
	}
}

func (a *app) newMenu(m *ui.Menu) {
	if m.Item(i18n.T("menu.newMarkdown")).Chosen() {
		a.newDocument()
	}
	if m.Item(i18n.T("menu.newFolder")).Chosen() {
		a.newFolder()
	}
	if names, err := props.Templates(a.root); err == nil && len(names) > 0 {
		m.Submenu(i18n.T("menu.templateNew"), func(sub *ui.Menu) {
			for _, name := range names {
				if sub.Item(name).Chosen() {
					a.newFromTemplate(name)
				}
			}
		})
	}
}

// newFromTemplate builds a new Markdown document from the named library
// template, opens it in the rich editor and reports the status.
func (a *app) newFromTemplate(name string) {
	if !a.saveNow() {
		return
	}
	dir := a.targetDir()
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if base == "" {
		base = "未命名"
	}
	p := uniqueFile(dir, base, ".md")
	title := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	content, err := props.NewFromTemplate(a.root, name, title, time.Now())
	if err != nil {
		a.opErr = "模板读取失败：" + err.Error()
		return
	}
	if err := createExclusive(p, []byte(content)); err != nil {
		a.opErr = "新建文档失败：" + err.Error()
		return
	}
	a.undo.Push(safety.UndoEntry{Kind: safety.KindCreate, From: p, At: time.Now()})
	a.opErr = ""
	if !a.rescan() {
		return
	}
	a.openFileByPath(p)
	a.selectPath(p)
	a.editing = true
	a.focusRich = true
	a.status = i18n.T("fs.fromTemplate")
}

func (a *app) dialogs(c *ui.Context) {
	if a.dtFieldsOpen {
		a.datatableFieldsModal(c)
	}
	if a.renameOpen {
		title := i18n.T("fs.renameDocTitle")
		if a.renameIsDir {
			title = i18n.T("fs.renameFolderTitle")
		}
		ui.Modal(c, &a.renameOpen, func() {
			ui.Column(c).Width(360).Gap(10).Children(func() {
				ui.Text(c, title).FontSize(15).Bold()
				field := ui.TextInput(c, &a.renameName).Label(i18n.T("ap.addNameLabel")).AutoFocus()
				if field.Submitted() {
					a.applyRename()
				}
				if a.renameErr != "" {
					ui.Text(c, a.renameErr).FontSize(11).TextColor(c.Theme().Danger).MaxLines(2)
				}
				ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
					if ui.Button(c, i18n.T("ext.cancel")).Clicked() {
						a.renameOpen = false
					}
					if ui.PrimaryButton(c, i18n.T("fs.rename")).Clicked() {
						a.applyRename()
					}
				})
			})
		})
	}
	if a.deleteOpen {
		ui.Modal(c, &a.deleteOpen, func() {
			ui.Column(c).Width(380).Gap(10).Children(func() {
				ui.Text(c, i18n.T("fs.trashConfirmTitle")).FontSize(15).Bold()
				what := i18n.T("fs.trashDocWhat")
				if a.deleteIsDir {
					what = i18n.T("fs.trashFolderWhat")
				}
				ui.Text(c, i18n.T("fs.trashConfirmBody", map[string]any{"Name": a.deleteName, "What": what})).
					FontSize(12).TextColor(c.Theme().TextMuted).MaxLines(3)
				if a.deleteErr != "" {
					ui.Text(c, a.deleteErr).FontSize(11).TextColor(c.Theme().Danger).MaxLines(2)
				}
				ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
					if ui.Button(c, i18n.T("ext.cancel")).Clicked() {
						a.deleteOpen = false
					}
					if ui.PrimaryButton(c, i18n.T("fs.moveTrash")).Clicked() {
						a.applyDelete()
					}
				})
			})
		})
	}
	if a.purgeOpen {
		title := i18n.T("fs.purgeTitle")
		body := i18n.T("fs.purgeBody", map[string]any{"Name": a.purgeName})
		if a.purgeAll {
			title = i18n.T("fs.purgeAllTitle")
			body = i18n.T("fs.purgeAllBody")
		}
		ui.Modal(c, &a.purgeOpen, func() {
			ui.Column(c).Width(380).Gap(10).Children(func() {
				ui.Text(c, title).FontSize(15).Bold()
				ui.Text(c, body).FontSize(12).TextColor(c.Theme().TextMuted).MaxLines(3)
				if a.purgeErr != "" {
					ui.Text(c, a.purgeErr).FontSize(11).TextColor(c.Theme().Danger).MaxLines(2)
				}
				ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
					if ui.Button(c, i18n.T("ext.cancel")).Clicked() {
						a.purgeOpen = false
					}
					if ui.PrimaryButton(c, i18n.T("tr.purge")).Clicked() {
						a.applyPurge()
					}
				})
			})
		})
	}
	a.versionsModal(c)
	a.propsModal(c)
	a.templateModal(c)
}
