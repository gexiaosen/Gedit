package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gexiaosen/gedit/internal/session"
)

func TestSecondaryWindowRecordRestoresGeometryAndID(t *testing.T) {
	root := twoDocLibrary(t)
	a := newApp(root)
	rec := session.WindowRecord{ID: 42, Width: 900, Height: 700, X: 11, Y: 22}
	w := a.openNewWindowRecord("", &rec)
	if w.id != 42 || w.w != 900 || w.h != 700 || w.x != 11 || w.y != 22 {
		t.Fatalf("window = id %d size %dx%d at %d,%d", w.id, w.w, w.h, w.x, w.y)
	}
	a.saveSession()

	b := newApp(root)
	if len(b.pendingWindows) != 1 {
		t.Fatalf("pending windows = %d", len(b.pendingWindows))
	}
	got := b.pendingWindows[0]
	if got.ID != 42 || got.Width != 900 || got.Height != 700 || got.X != 11 || got.Y != 22 {
		t.Fatalf("restored record = %+v", got)
	}
}

func TestPaneEditSaveRoundtrip(t *testing.T) {
	root := twoDocLibrary(t)
	a := newApp(root)
	second, ok := a.fileByRel("乙.md")
	if !ok {
		t.Fatal("second document missing")
	}
	if !a.openInPane(&a.splitPane, second.Path) {
		t.Fatal("openInPane failed")
	}
	a.togglePaneEdit(&a.splitPane)
	if !a.splitPane.editing {
		t.Fatal("togglePaneEdit did not enter edit mode")
	}
	a.splitPane.content = "# 乙\n\n编辑后的内容。"
	a.savePaneDoc(&a.splitPane)
	data, err := os.ReadFile(second.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "编辑后的内容") {
		t.Fatalf("pane save did not persist: %q", data)
	}
	if a.splitPane.editing {
		t.Fatal("pane still editing after save")
	}
}

func TestQuickNoteTemplateWritesNamedFile(t *testing.T) {
	root := t.TempDir()
	a := newApp(root)
	a.prefs.NoteFolder = "日记"
	a.prefs.NoteTemplate = "{date}-{seq}-{title}.md"
	a.prefs.NoteClearAttachments = true
	a.quickAttachments = []string{"draft.bin"}

	a.submitQuickNote("月底计划\n第二行")

	entries, err := os.ReadDir(filepath.Join(root, "日记"))
	if err != nil {
		t.Fatalf("template folder missing: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("note files = %d, want 1: %v", len(entries), entries)
	}
	name := entries[0].Name()
	if !strings.HasPrefix(name, "20") || !strings.Contains(name, "月底计划") {
		t.Fatalf("note name = %q, want date + title", name)
	}
	if len(a.quickAttachments) != 0 {
		t.Fatal("attachments not cleared after submit")
	}
}

func TestOpenNewWindowSharesGuardCount(t *testing.T) {
	root := twoDocLibrary(t)
	a := newApp(root)
	w := a.openNewWindow("")
	if len(a.windows) != 1 {
		t.Fatalf("windows = %d", len(a.windows))
	}
	a.closeTopWindow(w)
	if len(a.windows) != 0 {
		t.Fatal("secondary window not removed")
	}
}
