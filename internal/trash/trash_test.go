package trash

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, root, rel, content string) string {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMoveToTrashAndRestoreRoundTrip(t *testing.T) {
	root := t.TempDir()
	abs := writeFile(t, root, "Inbox/Note.md", "# 笔记\n")

	e, err := MoveToTrash(root, abs, false)
	if err != nil {
		t.Fatalf("MoveToTrash: %v", err)
	}
	if e.Original != "Inbox/Note.md" || e.Dir {
		t.Errorf("Entry = %+v", e)
	}
	if _, err := os.Lstat(abs); !os.IsNotExist(err) {
		t.Error("原文件应已移入回收站")
	}
	if entries := Load(root); len(entries) != 1 || entries[0].TrashName != e.TrashName {
		t.Errorf("Load = %+v", entries)
	}

	rel, err := Restore(root, e)
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if rel != "Inbox/Note.md" {
		t.Errorf("恢复路径 = %q", rel)
	}
	if _, err := os.Lstat(abs); err != nil {
		t.Errorf("恢复后原路径应存在: %v", err)
	}
	if entries := Load(root); len(entries) != 0 {
		t.Errorf("恢复后索引应为空: %+v", entries)
	}
	if _, err := os.Lstat(IndexPath(root)); !os.IsNotExist(err) {
		t.Error("空索引应删除 index.json")
	}
}

func TestRestoreCollisionGetsUniqueName(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "Inbox/Note.md", "# 冲突\n")

	// A second trash record claims the same original location.
	trashDir := filepath.Join(root, ".trash")
	if err := os.MkdirAll(trashDir, 0o755); err != nil {
		t.Fatal(err)
	}
	trashAbs := filepath.Join(trashDir, "old-note.md")
	if err := os.WriteFile(trashAbs, []byte("# 旧笔记\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := Entry{TrashName: "old-note.md", Name: "Note.md", Original: "Inbox/Note.md"}
	if err := Add(root, e); err != nil {
		t.Fatal(err)
	}

	rel, err := Restore(root, e)
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if !strings.HasPrefix(rel, "Inbox/Note ") {
		t.Errorf("冲突恢复应使用唯一名, 得到 %q", rel)
	}
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
		t.Errorf("恢复文件应存在: %v", err)
	}
}

func TestPurgeAndPurgeAll(t *testing.T) {
	root := t.TempDir()
	a := writeFile(t, root, "A.md", "a")
	b := writeFile(t, root, "B.md", "b")
	ea, err := MoveToTrash(root, a, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := MoveToTrash(root, b, false); err != nil {
		t.Fatal(err)
	}

	if err := Purge(root, ea.TrashName); err != nil {
		t.Fatalf("Purge: %v", err)
	}
	if entries := Load(root); len(entries) != 1 {
		t.Errorf("Purge 后应剩 1 项: %+v", entries)
	}

	if err := PurgeAll(root); err != nil {
		t.Fatalf("PurgeAll: %v", err)
	}
	if entries := Load(root); len(entries) != 0 {
		t.Errorf("PurgeAll 后应为空: %+v", entries)
	}
}

func TestPurgeRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	if err := Purge(root, "../escape"); err == nil {
		t.Error("遍历路径应被拒绝")
	}
}

func TestLoadMissingOrCorruptIndex(t *testing.T) {
	root := t.TempDir()
	if entries := Load(root); len(entries) != 0 {
		t.Errorf("缺失索引应返回空, 得到 %+v", entries)
	}
	if err := os.MkdirAll(filepath.Join(root, ".trash"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(IndexPath(root), []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if entries := Load(root); len(entries) != 0 {
		t.Errorf("损坏索引应返回空, 得到 %+v", entries)
	}
}

func TestLoadSynthesizesLegacyItem(t *testing.T) {
	root := t.TempDir()
	trashDir := filepath.Join(root, ".trash")
	if err := os.MkdirAll(trashDir, 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := "20261214-141817-Meeting.md"
	if err := os.WriteFile(filepath.Join(trashDir, legacy), []byte("# old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	entries := Load(root)
	if len(entries) != 1 {
		t.Fatalf("Load = %+v", entries)
	}
	if entries[0].Name != "Meeting.md" || entries[0].TrashName != legacy {
		t.Errorf("legacy entry = %+v", entries[0])
	}
}

func TestPurgeExpiredRemovesOldItems(t *testing.T) {
	root := t.TempDir()
	f := filepath.Join(root, "old.md")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	e, err := MoveToTrash(root, f, false)
	if err != nil {
		t.Fatal(err)
	}
	// Age the entry by rewriting its index record.
	e.DeletedAt = time.Now().AddDate(0, 0, -10)
	if err := Add(root, e); err != nil {
		t.Fatal(err)
	}
	gone, err := PurgeExpired(root, time.Now().AddDate(0, 0, -7))
	if err != nil {
		t.Fatal(err)
	}
	if len(gone) != 1 {
		t.Fatalf("purged %d, want 1", len(gone))
	}
	if items := Load(root); len(items) != 0 {
		t.Fatalf("trash still has %d items", len(items))
	}
	if _, err := os.Lstat(filepath.Join(root, ".trash", e.TrashName)); !os.IsNotExist(err) {
		t.Fatalf("item still on disk: %v", err)
	}
}
