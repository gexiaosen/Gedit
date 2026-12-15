package inbox

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestResolveNamePlaceholders(t *testing.T) {
	now := time.Date(2026, 12, 15, 9, 30, 5, 0, time.UTC)
	name, err := ResolveName("{date}-{seq}-{title}.md", now, 3, "计划/月底")
	if err != nil {
		t.Fatal(err)
	}
	if name != "20261215-0003-计划-月底.md" {
		t.Fatalf("name = %q", name)
	}
	if !strings.Contains(name, "{") {
		// all placeholders substituted
	}
}

func TestResolveNameRejectsTraversal(t *testing.T) {
	now := time.Now()
	if _, err := ResolveName("../{title}", now, 1, "x"); !errors.Is(err, ErrBadTemplate) {
		t.Fatalf("err = %v, want ErrBadTemplate", err)
	}
	if _, err := ResolveName("sub/../../x", now, 1, "x"); !errors.Is(err, ErrBadTemplate) {
		t.Fatalf("err = %v, want ErrBadTemplate", err)
	}
}

func TestWriteNoteUniqueSuffixAndFolder(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	first, err := WriteNote(root, "日记", "20260101-0001-笔记.md", "第一条", now)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(first, "日记/") {
		t.Fatalf("rel = %q, want folder prefix", first)
	}
	second, err := WriteNote(root, "日记", "20260101-0001-笔记.md", "第二条", now)
	if err != nil {
		t.Fatal(err)
	}
	if second == first {
		t.Fatal("colliding note overwrote the first one")
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(first)))
	if err != nil || !strings.Contains(string(data), "第一条") {
		t.Fatalf("note body = %q, err %v", data, err)
	}
}

func TestWriteNoteRejectsTraversingFolder(t *testing.T) {
	root := t.TempDir()
	if _, err := WriteNote(root, "../escape", "x.md", "body", time.Now()); err == nil {
		t.Fatal("folder traversal must be rejected")
	}
}

func TestNextSeqCountsTodayFiles(t *testing.T) {
	dir := t.TempDir()
	stamp := "20260101"
	if seq := NextSeq(dir, stamp); seq != 1 {
		t.Fatalf("empty dir seq = %d, want 1", seq)
	}
	if err := os.WriteFile(filepath.Join(dir, stamp+"-0001-a.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "other-0002.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if seq := NextSeq(dir, stamp); seq != 2 {
		t.Fatalf("seq = %d, want 2 (only same-day files count)", seq)
	}
}
