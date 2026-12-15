package trash

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDryRunLeavesIndexAndDiskUntouched(t *testing.T) {
	root := t.TempDir()
	f := filepath.Join(root, "old.md")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	e, err := MoveToTrash(root, f, false)
	if err != nil {
		t.Fatal(err)
	}
	e.DeletedAt = time.Now().AddDate(0, 0, -10)
	if err := Add(root, e); err != nil {
		t.Fatal(err)
	}

	expired := DryRun(root, time.Now().AddDate(0, 0, -7))
	if len(expired) != 1 {
		t.Fatalf("dry-run expired = %d, want 1", len(expired))
	}
	if items := Load(root); len(items) != 1 {
		t.Fatalf("dry-run mutated the index: %d items", len(items))
	}
	if _, err := os.Lstat(filepath.Join(root, ".trash", e.TrashName)); err != nil {
		t.Fatalf("dry-run removed the on-disk item: %v", err)
	}
}

func TestPurgeExpiredWritesAuditLog(t *testing.T) {
	root := t.TempDir()
	f := filepath.Join(root, "old.md")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	e, err := MoveToTrash(root, f, false)
	if err != nil {
		t.Fatal(err)
	}
	e.DeletedAt = time.Now().AddDate(0, 0, -10)
	if err := Add(root, e); err != nil {
		t.Fatal(err)
	}
	if _, err := PurgeExpired(root, time.Now().AddDate(0, 0, -7)); err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(PurgeLogPath(root))
	if err != nil {
		t.Fatalf("purge audit log missing: %v", err)
	}
	if !strings.Contains(string(log), e.Original) || !strings.Contains(string(log), "purged_at=") {
		t.Fatalf("purge log = %q, want original and purge time", log)
	}
	// The audit log itself must not be listed as a trashed item.
	if items := Load(root); len(items) != 0 {
		t.Fatalf("purge.log leaked into trash index: %d items", len(items))
	}
}
