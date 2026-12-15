package inbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func read(t *testing.T, root string) string {
	t.Helper()
	b, err := os.ReadFile(Path(root))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAppendCreatesFileWithHeadingAndPrefix(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 12, 15, 9, 5, 0, 0, time.UTC)
	if _, err := Append(root, "买牛奶", now); err != nil {
		t.Fatal(err)
	}
	got := read(t, root)
	if !strings.HasPrefix(got, "# 收件箱\n\n") {
		t.Errorf("missing heading: %q", got)
	}
	want := "- 2026-12-15 09:05 买牛奶\n"
	if !strings.HasSuffix(got, want) {
		t.Errorf("line = %q, want suffix %q", got, want)
	}
}

func TestAppendDoesNotOverwritePreviousNotes(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	if _, err := Append(root, "第一条", now); err != nil {
		t.Fatal(err)
	}
	if _, err := Append(root, "第二条", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got := read(t, root)
	if !strings.Contains(got, "- 2026-12-15 10:00 第一条\n") {
		t.Errorf("first note lost: %q", got)
	}
	if !strings.Contains(got, "- 2026-12-15 11:00 第二条\n") {
		t.Errorf("second note lost: %q", got)
	}
	if n := strings.Count(got, "- 2026-12-15"); n != 2 {
		t.Errorf("note lines = %d, want 2: %q", n, got)
	}
}

func TestAppendBlankIsNoop(t *testing.T) {
	root := t.TempDir()
	if _, err := Append(root, "   ", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(Path(root)); !os.IsNotExist(err) {
		t.Fatalf("blank note must not create the inbox: %v", err)
	}
}

func TestAppendKeepsNoNewlineBetweenNotes(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	// Pre-existing file without a trailing newline: the appended note must
	// start on its own line.
	existing := "# 收件箱\n\n- 2026-12-15 11:59 旧笔记"
	if err := os.WriteFile(Path(root), []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Append(root, "新笔记", now); err != nil {
		t.Fatal(err)
	}
	got := read(t, root)
	if !strings.Contains(got, "旧笔记\n- 2026-12-15 12:00 新笔记\n") {
		t.Errorf("missing line break before appended note: %q", got)
	}
}

func TestAppendLeavesNoTempFile(t *testing.T) {
	root := t.TempDir()
	if _, err := Append(root, "笔记", time.Now()); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") && strings.Contains(e.Name(), ".tmp-") {
			t.Errorf("leftover temp file: %s", e.Name())
		}
	}
	if _, err := os.Stat(filepath.Join(root, "收件箱.md")); err != nil {
		t.Fatal(err)
	}
}

func TestAppendFoldsInnerNewlinesIntoOneLine(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 12, 15, 13, 0, 0, 0, time.UTC)
	if _, err := Append(root, "第一行\n第二行", now); err != nil {
		t.Fatal(err)
	}
	got := read(t, root)
	if strings.Contains(got, "第一行\n第二行") {
		t.Errorf("inner newline kept: %q", got)
	}
	if strings.Count(got, "- 2026-12-15 13:00") != 1 {
		t.Errorf("one note line expected: %q", got)
	}
}
