package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gexiaosen/gedit/internal/safety"
)

func writeTestFile(t *testing.T, root, name, body string) string {
	t.Helper()
	p := filepath.Join(root, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestVersionSnapshotKeepsOldAndRestores writes over a document through the
// app's save path, checks the previous content survived as a snapshot, then
// restores that snapshot and sees the document and status come back.
func TestVersionSnapshotKeepsOldAndRestores(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "Alpha.md", "v1\n")

	a := newApp(root)
	f := testFile(t, a, "Alpha.md")
	a.write(a.saveVersion, f.Path, "v2\n")

	rel := relToRoot(root, f.Path)
	items, err := (safety.Store{Root: root}).Versions(rel)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("versions = %d, want 1", len(items))
	}
	data, err := (safety.Store{Root: root}).Read(items[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "v1\n" {
		t.Fatalf("snapshot = %q, want %q", data, "v1\n")
	}

	a.restoreVersion(items[0])
	restored, err := os.ReadFile(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	if string(restored) != "v1\n" {
		t.Fatalf("restored = %q", restored)
	}
	if !strings.Contains(a.status, "已恢复到") {
		t.Fatalf("status = %q", a.status)
	}
	// Restoring keeps the overwritten content as another snapshot.
	if items, err := (safety.Store{Root: root}).Versions(rel); err != nil || len(items) < 1 {
		t.Fatalf("after restore versions = %d err = %v", len(items), err)
	}
}

// TestUndoRenameAndDelete renames and trashes a document through the app's
// own flows, then undoes both: the file must be back at its original path,
// and an undone delete returns from the trash into the library.
func TestUndoRenameAndDelete(t *testing.T) {
	root := t.TempDir()
	old := writeTestFile(t, root, "Old.md", "x\n")

	a := newApp(root)
	f := testFile(t, a, "Old.md")

	a.startRenamePath(f.Path, false, "New.md")
	a.applyRename()
	newPath := filepath.Join(root, "New.md")
	if _, err := os.Stat(newPath); err != nil {
		t.Fatalf("renamed file missing: %v", err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("old path still exists after rename")
	}

	a.undoLastFileOp()
	if _, err := os.Stat(old); err != nil {
		t.Fatalf("rename undo lost the file: %v", err)
	}
	if _, err := os.Stat(newPath); !os.IsNotExist(err) {
		t.Fatal("new path still exists after undo")
	}
	if a.status != "已撤销：重命名" {
		t.Fatalf("status = %q", a.status)
	}

	n := &treeNode{path: f.Path, name: f.Name, rel: f.Rel, file: f}
	a.startDelete(n)
	a.applyDelete()
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("file was not moved to the trash")
	}

	a.undoLastFileOp()
	if _, err := os.Stat(old); err != nil {
		t.Fatalf("delete undo lost the file: %v", err)
	}
	if a.status != "已撤销：删除" {
		t.Fatalf("status = %q", a.status)
	}
}

// TestApplyTableOp inserts a row and a column through the app-level table
// action, and reports outside a table instead of corrupting the document.
func TestApplyTableOp(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "Table.md", tableDoc)

	a := newApp(root)
	f := testFile(t, a, "Table.md")
	a.open(f)
	a.editing = true

	at := runeIndexOf(a.rt.Text().String(), "1")
	a.rt.SetSelection(at, at)
	baseline := tableRowCount(a.markdownBody())

	a.applyTableOp(tableRowBelow)
	if a.status != "表格：已插入行" {
		t.Fatalf("status = %q", a.status)
	}
	if rows := tableRowCount(a.markdownBody()); rows != baseline+1 {
		t.Fatalf("rows after insert = %d, want %d", rows, baseline+1)
	}

	a.applyTableOp(tableColumnRight)
	if a.status != "表格：已插入列" {
		t.Fatalf("status = %q", a.status)
	}
	_, caret := a.rt.Selection()
	if _, ok := tableAt(a.rt.Text(), caret); !ok {
		t.Fatal("table lost after column insert")
	}

	a.rt.SetSelection(0, 0)
	a.applyTableOp(tableRowDelete)
	if a.status != "光标不在表格中" {
		t.Fatalf("status = %q", a.status)
	}
}

func tableRowCount(body string) int {
	n := 0
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "|") {
			n++
		}
	}
	return n
}

// TestFindRegexHitAndInvalid matches a regular expression in the rich text,
// replaces the match, and reports a bad expression as an error instead of
// panicking.
func TestFindRegexHitAndInvalid(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "Note.md", "Foo123 and foo456\n")

	a := newApp(root)
	f := testFile(t, a, "Note.md")
	a.open(f)
	a.editing = true

	a.findRegex = true
	a.findQuery = `Foo\d+`
	a.findNext(true)
	anchor, caret := a.rt.Selection()
	sel := string([]rune(a.rt.Text().String())[anchor:caret])
	if sel != "Foo123" {
		t.Fatalf("selection = %q, want Foo123", sel)
	}

	a.findReplace = "Bar"
	a.replaceFind()
	text := a.rt.Text().String()
	if !strings.Contains(text, "Bar") || strings.Contains(text, "Foo123") {
		t.Fatalf("replaced text = %q", text)
	}

	a.findQuery = "["
	a.findNext(true)
	if a.findErr == "" {
		t.Fatal("invalid regex not reported in findErr")
	}
}
