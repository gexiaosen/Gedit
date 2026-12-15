package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gexiaosen/gedit/internal/comment"
	"github.com/gexiaosen/gedit/internal/prefs"
)

func writeNavDoc(t *testing.T, root, rel, body string) string {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// F02: a second mounted root scans independently; its files never mix into
// the active root's result, and the sidebar rows carry the owning root.
func TestF02MultiRootScanIsolation(t *testing.T) {
	aRoot := t.TempDir()
	writeNavDoc(t, aRoot, "甲.md", "# 甲库文档\n\n关键词\n")
	bRoot := t.TempDir()
	writeNavDoc(t, bRoot, "乙.md", "# 乙库文档\n")

	a := newApp(aRoot)
	a.mountRoot(bRoot, "乙库")

	if active := a.scanMountedRoot(aRoot); active != nil {
		t.Error("active root must not be cached in rootScans")
	}
	rs := a.scanMountedRoot(bRoot)
	if rs == nil || rs.err != "" {
		t.Fatalf("scan second root: %+v", rs)
	}
	if len(rs.res.Files) != 1 || rs.res.Files[0].Rel != "乙.md" {
		t.Fatalf("second root files = %+v", rs.res.Files)
	}
	for _, f := range a.lib.Files {
		if f.Rel == "乙.md" {
			t.Error("second root file leaked into active library")
		}
	}

	a.rebuildRows()
	rootRow, fileRow := false, false
	for _, r := range a.rows {
		if sameRootPath(r.rootPath, bRoot) {
			rootRow = true
		}
		if r.node != nil && sameRootPath(r.node.root, bRoot) {
			fileRow = true
		}
	}
	if !rootRow || !fileRow {
		t.Errorf("rows missing second root: root=%v file=%v", rootRow, fileRow)
	}
}

// F05: a successful move writes the file to disk, undo restores it, and a
// failed move leaves the source untouched (rollback contract).
func TestF05MoveUndoAndFailedMoveRollback(t *testing.T) {
	root := t.TempDir()
	src := writeNavDoc(t, root, "src.md", "# 源文档\n\n正文\n")
	if err := os.MkdirAll(filepath.Join(root, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	v := dragDoc{path: src, rel: "src.md"}

	a.moveDocTo(v, filepath.Join(root, "notes"), "notes")
	if a.opErr != "" {
		t.Fatalf("move into notes failed: %s", a.opErr)
	}
	moved := filepath.Join(root, "notes", "src.md")
	if _, err := os.Lstat(src); !os.IsNotExist(err) {
		t.Error("source still at old path after move")
	}
	if _, err := os.Lstat(moved); err != nil {
		t.Fatalf("moved file missing: %v", err)
	}

	a.undoLastFileOp()
	if _, err := os.Lstat(src); err != nil {
		t.Errorf("undo did not restore source: %v", err)
	}
	if _, err := os.Lstat(moved); !os.IsNotExist(err) {
		t.Error("undo left the moved file behind")
	}

	// Failure rollback: a read-only target rejects the rename; the source
	// must remain on disk and no half-moved file may appear.
	ro := filepath.Join(root, "readonly")
	if err := os.MkdirAll(ro, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(ro, 0o555)
	defer os.Chmod(ro, 0o755)
	before, _ := os.Lstat(src)
	a.moveDocTo(v, ro, "readonly")
	after, _ := os.Lstat(src)
	if after == nil || before == nil {
		t.Fatal("source disappeared during rejected move")
	}
	if !os.SameFile(before, after) {
		t.Error("rejected move changed the source file")
	}
	if _, err := os.Lstat(filepath.Join(ro, "src.md")); !os.IsNotExist(err) {
		t.Error("rejected move left a half-moved file")
	}
	if a.opErr == "" {
		t.Error("rejected move should report an error")
	}
}

// E08: the new child lives under the parent-stem folder, links back to the
// parent, and survives the parent being removed.
func TestE08NewChildDocAndSurvival(t *testing.T) {
	root := t.TempDir()
	parent := writeNavDoc(t, root, "父文档.md", "# 父文档\n\n正文\n")
	a := newApp(root)
	a.openFileByPath(parent)
	a.newChildDoc()

	childDir := filepath.Join(root, "父文档")
	entries, err := os.ReadDir(childDir)
	if err != nil {
		t.Fatalf("child dir missing: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("children = %v", entries)
	}
	childPath := filepath.Join(childDir, entries[0].Name())
	body, err := os.ReadFile(childPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "[[父文档]]") {
		t.Errorf("child does not link back: %s", body)
	}

	// The parent's backlink list is its child list; rescan must see the child.
	a.rescan()
	parentFile, ok := a.fileByRel("父文档.md")
	if !ok {
		t.Fatal("parent missing after rescan")
	}
	children := a.findBacklinks(parentFile)
	if len(children) != 1 {
		t.Fatalf("backlinks = %d, want 1", len(children))
	}

	// Deleting the parent must not delete or corrupt the child file.
	if err := os.Remove(parent); err != nil {
		t.Fatal(err)
	}
	if !childSurvivesParent(childPath) {
		t.Error("child did not survive parent removal")
	}
}

// E08: if the child directory cannot be created, the failure must leave no
// half-written child document and must not damage the parent or blocker.
func TestE08ChildCreateFailureLeavesNoPartialFile(t *testing.T) {
	root := t.TempDir()
	parent := writeNavDoc(t, root, "父文档.md", "# 父文档\n\n正文\n")
	blocker := filepath.Join(root, "父文档")
	if err := os.WriteFile(blocker, []byte("blocker"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := newApp(root)
	a.openFileByPath(parent)
	a.newChildDoc()

	if a.opErr == "" {
		t.Error("expected child creation to fail")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() {
			t.Errorf("unexpected partial child directory: %s", e.Name())
		}
	}
	if _, err := os.Lstat(blocker); err != nil {
		t.Error("blocker file was damaged by failed child creation")
	}
}

// E10 / P10: outline visibility, side and panel-block switches persist to the
// per-library settings and survive a reload.
func TestE10P10PrefsPersist(t *testing.T) {
	root := t.TempDir()
	a := newApp(root)

	a.toggleOutlineVisible()
	if a.prefs.OutlineVisible {
		t.Error("outline toggle did not flip")
	}
	if loaded := prefs.Load(root); loaded.OutlineVisible {
		t.Error("outline visibility did not persist")
	}

	a.toggleOutlineSide()
	if loaded := prefs.Load(root); loaded.OutlineSide != "left" {
		t.Errorf("outline side = %q, want left", loaded.OutlineSide)
	}

	a.togglePanelBlock(panelBacklinks)
	a.togglePanelBlock(panelInfoRow)
	loaded := prefs.Load(root)
	if loaded.PanelBacklinks || loaded.PanelInfoRow {
		t.Errorf("panel blocks did not persist: %+v", loaded)
	}
	if !loaded.PanelWidth || !loaded.PanelReading || !loaded.PanelOutline {
		t.Error("untouched panel blocks should keep the default visible")
	}
}

// R01: closing a comment as a task writes a task line into the open document
// and marks the thread solved; a content action writes a plain paragraph.
func TestR01CommentToDocClosedLoop(t *testing.T) {
	root := t.TempDir()
	writeNavDoc(t, root, "note.md", "# 笔记\n\n原有内容\n")
	a := newApp(root)
	a.openFileByPath(filepath.Join(root, "note.md"))

	todo := &comment.Thread{ID: "t1", Quote: "需要办的事", Replies: []comment.Reply{{ID: "r1", Author: "我", At: 1, Text: "x"}}}
	a.commentToDoc(todo, true)
	if !todo.Solved {
		t.Error("closed-loop action did not solve the thread")
	}
	if !strings.Contains(a.content, "- [ ] 需要办的事") {
		t.Errorf("task line missing: %q", a.content)
	}

	content := &comment.Thread{ID: "t2", Quote: "记下来这句话", Replies: []comment.Reply{{ID: "r2", Author: "我", At: 1, Text: "x"}}}
	a.commentToDoc(content, false)
	if !strings.Contains(a.content, "记下来这句话") {
		t.Errorf("content paragraph missing: %q", a.content)
	}
}
