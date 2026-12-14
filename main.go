package main

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/eason/gedit/internal/library"
	"github.com/eason/gedit/internal/safety"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var bootAt = time.Now()

func main() {
	root, err := initialRoot()
	if err != nil {
		log.Fatal(err)
	}
	safety.MigrateMetaDir(root)
	// One window per library: a second instance would fight the first
	// over the same pages and their saves.
	lock, err := safety.Acquire(root, os.Getpid(), time.Now())
	if err != nil {
		if errors.Is(err, safety.ErrLocked) {
			log.Fatal("这个库已经在另一个 Gedit 窗口中打开：", root)
		}
		log.Printf("warning: library lock: %v", err)
	} else {
		defer lock.Release()
	}
	// Leftover temp files are what a crash in the middle of a save leaves
	// behind; they belong to no page and only clutter the library.
	if gone, err := safety.RecoverTemps(root, 10*time.Minute, time.Now()); err != nil {
		log.Printf("warning: recover temp files: %v", err)
	} else if len(gone) > 0 {
		log.Printf("recovered %d leftover temp files", len(gone))
	}
	a := newApp(root)
	// Test hook: open a page by name and optionally start its editor,
	// so the installed build can be checked without clicking the list.
	if name := os.Getenv("GEDIT_OPEN"); name != "" {
		for _, f := range a.visible {
			if f.Rel == name {
				a.open(f)
				break
			}
		}
	}
	if name := os.Getenv("GEDIT_OPEN2"); name != "" {
		for _, f := range a.visible {
			if f.Rel == name {
				a.open(f)
				break
			}
		}
	}
	if os.Getenv("GEDIT_TRASH") == "1" {
		a.openTrash()
	}
	if os.Getenv("GEDIT_OUTLINE") == "1" {
		a.outlineOpen = true
	}
	if os.Getenv("GEDIT_RICH") == "1" && a.kind == library.Markdown {
		a.toggleEdit()
	}
	// Test hook: render the open document straight to a PDF file, skipping
	// the save panel, so headless GUI verification can exercise the real
	// export path without automating the native dialog.
	if p := os.Getenv("GEDIT_PDF_OUT"); p != "" && a.rel != "" {
		a.writePDF(a.rel, p)
	}
	if os.Getenv("GEDIT_EDIT") == "1" {
		switch a.kind {
		case library.Markdown:
			if a.mdEditor != nil {
				a.mdSource = true
				a.mdCodeEditing = true
				a.mdEditor.Buffer.Reset(a.content)
				a.mdEditor.ReadOnly = false
				a.mdFocus = true
			}
		case library.DocxXML:
			a.buildRichXML(a.content)
			a.xmlEditing = true
			a.xmlSource = false
			a.focusRich = a.xmlStructured
		}
	}
	if os.Getenv("GEDIT_COMMENTS") == "1" {
		a.commentOpen = true
	}
	if v := os.Getenv("GEDIT_COMMENT_FILTER"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			a.commentFilter = n
		}
	}
	if text := os.Getenv("GEDIT_ADD_COMMENT"); text != "" {
		a.commentWhole = true
		a.commentNewText = text
		a.submitNewComment()
	}
	if text := os.Getenv("GEDIT_ADD_REPLY"); text != "" && len(a.commentThreads) > 0 {
		id := a.commentThreads[0].ID
		*a.replyDraft(id) = text
		a.submitReply(id)
	}
	if os.Getenv("GEDIT_SOLVE") == "1" && len(a.commentThreads) > 0 {
		a.toggleSolve(a.commentThreads[0])
	}
	if os.Getenv("GEDIT_TABLE_FIELDS") == "1" && a.kind == library.DataTable {
		a.dtFieldsOpen = true
	}
	if os.Getenv("GEDIT_TABLE_EDIT") == "1" && a.kind == library.DataTable && a.dt != nil && len(a.dt.Rows) > 0 {
		a.dtEditRow, a.dtEditCol = 0, 0
	}
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "Gedit",
			Width:           1120,
			Height:          760,
			MinWidth:        900,
			MinHeight:       560,
			StateKey:        "main",
			BackgroundColor: "#f5f5f5",
			Content:         ui.View(a.view),
		})
		if a.win != nil {
			a.win.OnFileDrop(func(e *mygo.FileDropEvent) { a.dropFiles(e.Paths) })
			a.win.SetTitle("Gedit — " + filepath.Base(root))
			a.win.OnClose(func(*mygo.CloseEvent) {
				a.saveNow()
			})
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func initialRoot() (string, error) {
	if p := os.Getenv("GEDIT_LIBRARY"); p != "" {
		return p, nil
	}
	if len(os.Args) > 1 {
		return os.Args[1], nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	candidates := []string{
		filepath.Join(home, "Documents", "Gedit"),
		filepath.Join(home, "Documents", "Quiet Notes"),
		filepath.Join(home, "Documents", "Quiet.md"),
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			return p, nil
		}
	}
	docs := filepath.Join(home, "Documents")
	if info, err := os.Stat(docs); err == nil && info.IsDir() {
		return docs, nil
	}
	return home, nil
}
