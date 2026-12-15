package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/library"
)

// seedFenceApp writes a CSV table and a Markdown note whose ```datatable
// fence references it, then opens the note through the real app view.
func seedFenceApp(t *testing.T, root, csv, note, csvBody, noteBody string) *app {
	t.Helper()
	write := func(rel, text string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(csv, csvBody)
	write(note, noteBody)
	a := newApp(root)
	var target library.File
	for _, f := range a.lib.Files {
		if f.Rel == note {
			target = f
		}
	}
	if target.Path == "" {
		t.Fatalf("note not scanned: %+v", a.lib.Files)
	}
	a.open(target)
	return a
}

func TestFenceTableReloadsAfterSourceChange(t *testing.T) {
	root := t.TempDir()
	csv := "项目.csv"
	write := func(body string) string {
		p := filepath.Join(root, filepath.FromSlash(csv))
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		future := time.Now().Add(time.Second)
		_ = os.Chtimes(p, future, future)
		return p
	}
	write(strings.Join([]string{"任务,状态", "旧任务,进行中"}, "\n") + "\n")

	a := newApp(root)
	first, err := a.fenceTable(csv)
	if err != nil {
		t.Fatal(err)
	}
	if !rowHasCell(first.Rows, "旧任务") {
		t.Fatalf("first load rows = %+v", first.Rows)
	}
	// A second call before the source changes returns the cached table.
	cached, err := a.fenceTable(csv)
	if err != nil || cached != first {
		t.Fatalf("cache hit = %p/%p, err %v", cached, first, err)
	}

	write(strings.Join([]string{"任务,状态", "新任务,已完成"}, "\n") + "\n")
	fresh, err := a.fenceTable(csv)
	if err != nil {
		t.Fatal(err)
	}
	if fresh == first {
		t.Fatal("source changed but the fence reused the stale cached table")
	}
	if !rowHasCell(fresh.Rows, "新任务") || rowHasCell(fresh.Rows, "旧任务") {
		t.Fatalf("reloaded rows = %+v", fresh.Rows)
	}
}

func TestEmbeddedDatatableFenceRefreshesInView(t *testing.T) {
	root := t.TempDir()
	csvBody := strings.Join([]string{"任务,状态", "旧任务,进行中"}, "\n") + "\n"
	noteBody := "# 笔记\n\n```datatable\nsrc: 项目.csv\n```\n"
	a := seedFenceApp(t, root, "项目.csv", "笔记.md", csvBody, noteBody)

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Advance(20 * time.Millisecond)
	if !tt.HasText("旧任务") {
		t.Fatalf("fence did not render the source row; texts = %q", tt.Texts())
	}

	// Rewrite the source table; the next render must pick up the new row.
	path := filepath.Join(root, filepath.FromSlash("项目.csv"))
	next := strings.Join([]string{"任务,状态", "新任务,已完成"}, "\n") + "\n"
	if err := os.WriteFile(path, []byte(next), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Second)
	_ = os.Chtimes(path, future, future)

	tt2 := ui.NewTester(a.view, 1120, 760)
	tt2.Advance(20 * time.Millisecond)
	if !tt2.HasText("新任务") {
		t.Fatalf("fence did not refresh after source change; texts = %q", tt2.Texts())
	}
	if tt2.HasText("旧任务") {
		t.Fatalf("stale row still rendered; texts = %q", tt2.Texts())
	}
}

func rowHasCell(rows [][]string, want string) bool {
	for _, row := range rows {
		for _, cell := range row {
			if strings.TrimSpace(cell) == want {
				return true
			}
		}
	}
	return false
}
