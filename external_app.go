package main

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/i18n"
)

// onClose asks what to do with unsaved changes before the single-file window
// closes. Cancelling keeps the window open; saving that fails keeps it open too.
func (e *extDoc) onClose(ev *mygo.CloseEvent) {
	if e.content == e.savedContent {
		return
	}
	res, _ := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:       e.win,
		Type:         mygo.MessageQuestion,
		Title:        i18n.T("ext.unsavedTitle"),
		Message:      "当前文件有未保存的改动。",
		Buttons:      []string{"保存并退出", i18n.T("ext.unsavedDiscard"), i18n.T("ext.cancel")},
		CancelButton: 2,
	})
	switch res.Button {
	case 0:
		if !e.save() {
			ev.PreventDefault()
		}
	case 1:
		// 放弃改动，直接关闭。
	default:
		ev.PreventDefault()
	}
}

// pickExternalFile opens the native file chooser for a document outside any
// library.
func (a *app) pickExternalFile() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "打开外部文件"})
	if err != nil {
		a.status = "选择文件失败: " + err.Error()
		return
	}
	if len(paths) == 0 {
		return
	}
	a.openExternalWindow(paths[0])
}

// openExternalWindow opens one outside-library document in its own window. The
// window is independent of the library lock, the shared session and the split
// panes; app only keeps a reference so it is not garbage collected.
func (a *app) openExternalWindow(path string) {
	ext, err := newExtDoc(path)
	if err != nil {
		a.status = "打开外部文件失败: " + err.Error()
		return
	}
	a.extWindows = append(a.extWindows, ext)
	if a.win == nil {
		return
	}
	ext.win = mygo.NewWindow(mygo.WindowOptions{
		Title:           "Gedit · " + ext.name,
		Width:           960,
		Height:          700,
		MinWidth:        720,
		MinHeight:       520,
		StateKey:        "external-" + filepath.Base(path),
		BackgroundColor: "#f5f5f5",
		Content:         ui.View(ext.view),
	})
	if ext.win != nil {
		ext.win.OnFileDrop(func(e *mygo.FileDropEvent) {
			for _, p := range e.Paths {
				ext.openFile(p)
			}
		})
		ext.win.OnClose(ext.onClose)
	}
}

// withinRoot reports whether abs sits under root, after lexical cleaning.
func withinRoot(root, abs string) bool {
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return false
	}
	rel = filepath.ToSlash(rel)
	return rel != "." && !strings.HasPrefix(rel, "..")
}
