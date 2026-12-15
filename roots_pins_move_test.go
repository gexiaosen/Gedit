package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gexiaosen/gedit/internal/pins"
)

// TestDocPinPersistsAndSurvivesReload pins a document, checks the pins file
// keeps the relative path, and confirms a fresh app on the same restores the
// pin and shows its row in the sidebar.
func TestDocPinPersistsAndSurvivesReload(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "Alpha.md", "# Alpha\n")
	writeTestFile(t, root, "Beta.md", "# Beta\n")
	a := newApp(root)
	f := testFileRel(t, a, "Alpha.md")
	a.toggleDocPin(f)
	if !a.isDocPinned("Alpha.md") {
		t.Fatal("Alpha should be pinned")
	}
	data, err := os.ReadFile(pins.Path(root))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Alpha.md") {
		t.Fatalf("pins file = %s", data)
	}

	b := newApp(root)
	if !b.isDocPinned("Alpha.md") {
		t.Fatal("pin did not survive reload")
	}
	if b.rowForPath(f.Path) < 0 {
		t.Fatal("pinned row missing from sidebar")
	}
}

// TestMoveDocToFolderMovesFileAndMigratesPin moves a pinned document into a
// folder, checks the file landed there, the pin followed the new relative
// path, and the status bar reports the move.
func TestMoveDocToFolderMovesFileAndMigratesPin(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "Alpha.md", "# Alpha\n")
	if err := os.MkdirAll(filepath.Join(root, "子目录"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	f := testFileRel(t, a, "Alpha.md")
	a.toggleDocPin(f)

	dstDir := filepath.Join(root, "子目录")
	a.moveDocTo(dragDoc{path: f.Path, rel: f.Rel}, dstDir, "子目录")

	if _, err := os.Lstat(filepath.Join(dstDir, "Alpha.md")); err != nil {
		t.Fatalf("moved file missing: %v", err)
	}
	if _, err := os.Lstat(f.Path); !os.IsNotExist(err) {
		t.Error("source still exists")
	}
	if !strings.HasPrefix(a.status, "已移动到 ") {
		t.Fatalf("status = %q", a.status)
	}
	if !a.isDocPinned("子目录/Alpha.md") || a.isDocPinned("Alpha.md") {
		t.Fatalf("pin migration = %v", a.docPins)
	}
}

// TestMoveDocSameFolderReportsNoOp drops a document onto its own folder: the
// file stays put and the status explains the no-op.
func TestMoveDocSameFolderReportsNoOp(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "Alpha.md", "# Alpha\n")
	a := newApp(root)
	f := testFileRel(t, a, "Alpha.md")
	a.moveDocTo(dragDoc{path: f.Path, rel: f.Rel}, root, "")
	if a.status != "文档已经在这个文件夹里" {
		t.Fatalf("status = %q", a.status)
	}
	if _, err := os.Lstat(f.Path); err != nil {
		t.Error("source should stay put")
	}
}

// TestMoveDocConflictRenamesWithoutOverwrite drops onto a folder that already
// holds the same name: the existing file keeps its content and the moved
// document takes a conflict-renamed name.
func TestMoveDocConflictRenamesWithoutOverwrite(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "Alpha.md", "source\n")
	if err := os.MkdirAll(filepath.Join(root, "子目录"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, root, "子目录/Alpha.md", "keep\n")
	a := newApp(root)
	f := testFileRel(t, a, "Alpha.md")
	dstDir := filepath.Join(root, "子目录")
	a.moveDocTo(dragDoc{path: f.Path, rel: f.Rel}, dstDir, "子目录")

	keep, _ := os.ReadFile(filepath.Join(dstDir, "Alpha.md"))
	if string(keep) != "keep\n" {
		t.Error("existing file overwritten")
	}
	if _, err := os.Lstat(filepath.Join(dstDir, "Alpha 2.md")); err != nil {
		t.Fatalf("renamed copy missing: %v", err)
	}
}
