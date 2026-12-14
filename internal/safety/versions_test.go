package safety

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSnapshotKeepsNewestRetain(t *testing.T) {
	s := Store{Root: t.TempDir()}
	const rel = "notes/idea.md"
	const retain = 3

	for i := 0; i < 5; i++ {
		data := []byte("v" + string(rune('0'+i)))
		if _, err := s.Snapshot(rel, data, retain); err != nil {
			t.Fatalf("Snapshot %d: %v", i, err)
		}
		time.Sleep(time.Millisecond)
	}

	versions, err := s.Versions(rel)
	if err != nil {
		t.Fatalf("Versions: %v", err)
	}
	if len(versions) != retain {
		t.Fatalf("Versions = %d, want %d retained", len(versions), retain)
	}

	// Newest first, and the newest bytes survived pruning.
	data, err := s.Read(versions[0])
	if err != nil {
		t.Fatalf("Read newest: %v", err)
	}
	if string(data) != "v4" {
		t.Fatalf("newest snapshot = %q, want v4", data)
	}
	for _, v := range versions {
		got, err := s.Read(v)
		if err != nil {
			t.Fatalf("Read: %v", err)
		}
		if v.Size != int64(len(got)) {
			t.Errorf("Version.Size = %d, want %d", v.Size, len(got))
		}
	}
}

func TestSnapshotDefaultRetainIs20(t *testing.T) {
	s := Store{Root: t.TempDir()}
	const rel = "plain.md"

	for i := 0; i < defaultRetain+1; i++ {
		if _, err := s.Snapshot(rel, []byte("x"), 0); err != nil {
			t.Fatalf("Snapshot %d: %v", i, err)
		}
		time.Sleep(time.Millisecond)
	}
	versions, err := s.Versions(rel)
	if err != nil {
		t.Fatalf("Versions: %v", err)
	}
	if len(versions) != defaultRetain {
		t.Fatalf("Versions = %d, want default retain %d", len(versions), defaultRetain)
	}
}

func TestSnapshotHashDirectoryLayout(t *testing.T) {
	s := Store{Root: t.TempDir()}

	path, err := s.Snapshot("a/b.md", []byte("hello"), 5)
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	relPath, err := filepath.Rel(s.Root, path)
	if err != nil {
		t.Fatalf("Rel: %v", err)
	}
	parts := strings.Split(filepath.ToSlash(relPath), "/")
	if len(parts) != 4 || parts[0] != ".gedit" || parts[1] != "versions" || len(parts[2]) != 64 || !strings.HasSuffix(parts[3], ".snap") {
		t.Fatalf("snapshot layout = %q, want .gedit/versions/<sha256>/<unixnano>.snap", relPath)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat snapshot: %v", err)
	}
	if info.Size() != 5 {
		t.Fatalf("snapshot size = %d, want 5", info.Size())
	}

	// Same relative path shares one hash dir; a different path gets another.
	dirA := filepath.Dir(path)
	other, err := s.Snapshot("a/c.md", []byte("bye"), 5)
	if err != nil {
		t.Fatalf("Snapshot other: %v", err)
	}
	if dirA == filepath.Dir(other) {
		t.Fatal("different relative paths hash to the same directory")
	}

	missing, err := s.Versions("never-written.md")
	if err != nil {
		t.Fatalf("Versions missing: %v", err)
	}
	if missing != nil {
		t.Fatalf("Versions missing = %v, want nil", missing)
	}
}

func TestSnapshotNoWritingTempLeftBehind(t *testing.T) {
	s := Store{Root: t.TempDir()}
	if _, err := s.Snapshot("doc.md", []byte("data"), 5); err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	root := s.versionsDir()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.HasSuffix(e.Name(), ".writing") {
			t.Errorf("leftover atomic-write temp %s", e.Name())
		}
	}
}

func TestVersionNameRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := Store{Root: dir}
	if _, err := s.Snapshot("a.md", []byte("one"), 20); err != nil {
		t.Fatal(err)
	}
	items, err := s.Versions("a.md")
	if err != nil || len(items) != 1 {
		t.Fatalf("versions = %v, %v", items, err)
	}
	if err := s.SetName(items[0], "定稿"); err != nil {
		t.Fatal(err)
	}
	items, _ = s.Versions("a.md")
	if items[0].Name != "定稿" {
		t.Fatalf("name = %q", items[0].Name)
	}
	if err := s.SetName(items[0], ""); err != nil {
		t.Fatal(err)
	}
	items, _ = s.Versions("a.md")
	if items[0].Name != "" {
		t.Fatalf("name after clear = %q", items[0].Name)
	}
}
