package safety

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSnapshotPolicyIntervalSkipsYoungest(t *testing.T) {
	s := Store{Root: t.TempDir()}
	base := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	clk := base
	p := Policy{Retain: 20, MinIntervalSec: 60, Now: func() time.Time { return clk }}

	first, err := s.SnapshotPolicy("a.md", []byte("one"), p)
	if err != nil {
		t.Fatal(err)
	}
	// Same clock: the second snapshot is inside the minimum gap and skipped.
	second, err := s.SnapshotPolicy("a.md", []byte("two"), p)
	if err != nil {
		t.Fatal(err)
	}
	if !second.Skipped || second.Existing != first.Path {
		t.Fatalf("second snapshot = %+v, want skipped to %s", second, first.Path)
	}
	versions, _ := s.Versions("a.md")
	if len(versions) != 1 {
		t.Fatalf("versions = %d, want 1 after interval skip", len(versions))
	}
}

func TestSnapshotBudgetEvictsOldestAndLogs(t *testing.T) {
	s := Store{Root: t.TempDir()}
	base := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	clk := base
	p := Policy{Retain: 20, BudgetBytes: 20, Now: func() time.Time { return clk }}

	if _, err := s.SnapshotPolicy("a.md", []byte("0123456789"), p); err != nil {
		t.Fatal(err)
	}
	clk = clk.Add(time.Second)
	if _, err := s.SnapshotPolicy("b.md", []byte("0123456789"), p); err != nil {
		t.Fatal(err)
	}
	clk = clk.Add(time.Second)
	res, err := s.SnapshotPolicy("a.md", []byte("0123456789"), p)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Evicted) != 1 {
		t.Fatalf("evicted = %d, want 1 oldest snapshot", len(res.Evicted))
	}
	if res.Evicted[0].Rel != "a.md" {
		t.Fatalf("evicted rel = %q, want a.md (first, oldest)", res.Evicted[0].Rel)
	}

	aVersions, _ := s.Versions("a.md")
	if len(aVersions) != 1 {
		t.Fatalf("a.md versions = %d, want newest kept, oldest evicted", len(aVersions))
	}
	bVersions, _ := s.Versions("b.md")
	if len(bVersions) != 1 {
		t.Fatalf("b.md versions = %d, want 1", len(bVersions))
	}

	log, err := os.ReadFile(filepath.Join(s.versionsDir(), ".evictions.log"))
	if err != nil {
		t.Fatalf("eviction log missing: %v", err)
	}
	if !strings.Contains(string(log), "a.md") || !strings.Contains(string(log), "size=10") {
		t.Fatalf("eviction log = %q, want rel and size", log)
	}
}

func TestVersionDeleteRemovesSnapshotAndLabel(t *testing.T) {
	s := Store{Root: t.TempDir()}
	if _, err := s.Snapshot("a.md", []byte("one"), 20); err != nil {
		t.Fatal(err)
	}
	versions, _ := s.Versions("a.md")
	if len(versions) != 1 {
		t.Fatalf("versions = %d", len(versions))
	}
	if err := s.SetName(versions[0], "定稿"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("a.md", versions[0]); err != nil {
		t.Fatal(err)
	}
	after, _ := s.Versions("a.md")
	if len(after) != 0 {
		t.Fatalf("versions after delete = %d, want 0", len(after))
	}
	nameSidecar := namePath(versions[0].Path)
	if _, err := os.Lstat(nameSidecar); !os.IsNotExist(err) {
		t.Fatal("label sidecar survived delete")
	}
}

func TestVersionDeleteRejectsEscapingPath(t *testing.T) {
	s := Store{Root: t.TempDir()}
	bad := Version{Path: filepath.Join(s.versionsDir(), "..", "..", "evil.snap")}
	if err := s.Delete("a.md", bad); err == nil {
		t.Fatal("delete must reject a path outside the versions directory")
	}
}

func TestCopyToLibraryUniqueSuffixAndTraversal(t *testing.T) {
	s := Store{Root: t.TempDir()}
	if _, err := s.Snapshot("src.md", []byte("snapshot-bytes"), 20); err != nil {
		t.Fatal(err)
	}
	versions, _ := s.Versions("src.md")
	first, err := s.CopyToLibrary(versions[0], "副本.md")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(s.Root, filepath.FromSlash(first)))
	if err != nil || string(data) != "snapshot-bytes" {
		t.Fatalf("copy bytes = %q, err %v", data, err)
	}
	second, err := s.CopyToLibrary(versions[0], "副本.md")
	if err != nil {
		t.Fatal(err)
	}
	if second == first || !strings.Contains(second, "副本") {
		t.Fatalf("second copy = %q, want unique suffix near %q", second, first)
	}
	if _, err := s.CopyToLibrary(versions[0], "../escape.md"); err == nil {
		t.Fatal("copy must reject a traversing destination")
	}
}
