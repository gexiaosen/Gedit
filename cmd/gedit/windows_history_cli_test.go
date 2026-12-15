package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gexiaosen/gedit/internal/safety"
	trashpkg "github.com/gexiaosen/gedit/internal/trash"
)

func seedSnapshots(t *testing.T, root, rel string) safety.Store {
	t.Helper()
	store := safety.Store{Root: root}
	if _, err := store.Snapshot(rel, []byte("old"), 20); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Millisecond)
	if _, err := store.Snapshot(rel, []byte("new"), 20); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestVersionLabelDeleteCopyCLI(t *testing.T) {
	root := v2Library(t)
	rel := "notes/Weekly.md"
	store := seedSnapshots(t, root, rel)
	versions, _ := store.Versions(rel)
	if len(versions) != 2 {
		t.Fatalf("seed versions = %d", len(versions))
	}

	// Label the older snapshot (index 1).
	code, out, stderr := runCLI(t, root, "version", "label", rel, "--index", "1", "--name", "初稿")
	if code != 0 {
		t.Fatalf("label: %d %s", code, stderr)
	}
	code, out, stderr = runCLI(t, root, "version", "list", rel)
	if code != 0 {
		t.Fatalf("list: %d %s", code, stderr)
	}
	if !strings.Contains(out, "初稿") {
		t.Fatalf("list missing label:\n%s", out)
	}

	// Copy the newest snapshot into the library as a new document.
	code, out, stderr = runCLI(t, root, "version", "copy", rel, "--index", "0", "--to", "副本.md")
	if code != 0 {
		t.Fatalf("copy: %d %s", code, stderr)
	}
	if _, err := os.Lstat(filepath.Join(root, "副本.md")); err != nil {
		t.Fatalf("copy target missing: %v", err)
	}

	// Delete the older snapshot; the newest and the copy survive.
	code, _, stderr = runCLI(t, root, "version", "delete", rel, "--index", "1")
	if code != 0 {
		t.Fatalf("delete: %d %s", code, stderr)
	}
	versions, _ = store.Versions(rel)
	if len(versions) != 1 {
		t.Fatalf("versions after delete = %d, want 1", len(versions))
	}
	if _, err := os.Lstat(filepath.Join(root, "副本.md")); err != nil {
		t.Fatalf("copy was removed with the snapshot: %v", err)
	}
}

func TestTrashPolicyDryRunAndSetWindow(t *testing.T) {
	root := t.TempDir()
	f := filepath.Join(root, "old.md")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	e, err := trashpkg.MoveToTrash(root, f, false)
	if err != nil {
		t.Fatal(err)
	}
	e.DeletedAt = time.Now().AddDate(0, 0, -10)
	if err := trashpkg.Add(root, e); err != nil {
		t.Fatal(err)
	}

	// Read-only dry-run reports the expired item without deleting it.
	code, out, _ := runCLI(t, root, "trash", "policy", "--days", "7")
	if code != 0 {
		t.Fatalf("policy: %d", code)
	}
	if !strings.Contains(out, "1") || !strings.Contains(out, "old.md") {
		t.Fatalf("policy dry-run output:\n%s", out)
	}
	if items := trashpkg.Load(root); len(items) != 1 {
		t.Fatalf("dry-run mutated trash: %d items", len(items))
	}

	// Setting the window persists through preferences.
	code, _, _ = runCLI(t, root, "trash", "policy", "--days", "30")
	if code != 0 {
		t.Fatalf("policy set: %d", code)
	}
	code, out, _ = runCLI(t, root, "prefs", "get", "trashRetentionDays")
	if code != 0 || !strings.Contains(out, "30") {
		t.Fatalf("retention days not persisted: %s", out)
	}
}

func TestOpenAppURLAndBadLink(t *testing.T) {
	root := v2Library(t)
	code, out, stderr := runCLI(t, root, "open", "gedit://doc/notes/Weekly.md?library="+root)
	if code != 0 {
		t.Fatalf("open url: %d %s", code, stderr)
	}
	if !strings.Contains(out, "notes/Weekly.md") {
		t.Fatalf("open url output:\n%s", out)
	}

	code, _, stderr = runCLI(t, root, "open", "gedit://doc/../escape.md")
	if code == 0 {
		t.Fatal("traversing URL must fail with an explicit error")
	}
	if !strings.Contains(stderr, "escape") && !strings.Contains(stderr, "traversal") && !strings.Contains(stderr, "解析") {
		t.Fatalf("stderror should name the parse failure: %s", stderr)
	}
}

func TestPrefsNewKeysRoundTrip(t *testing.T) {
	root := t.TempDir()
	if code, _, stderr := runCLI(t, root, "prefs", "set", "versionBudgetBytes", "1048576"); code != 0 {
		t.Fatalf("set budget: %d %s", code, stderr)
	}
	if code, out, _ := runCLI(t, root, "prefs", "get", "versionBudgetBytes"); code != 0 || !strings.Contains(out, "1048576") {
		t.Fatalf("budget get: %s", out)
	}
	if code, _, stderr := runCLI(t, root, "prefs", "set", "noteTemplate", "{date}-{seq}-{title}.md"); code != 0 {
		t.Fatalf("set template: %d %s", code, stderr)
	}
	if code, out, _ := runCLI(t, root, "prefs", "get", "noteTemplate"); code != 0 || !strings.Contains(out, "{date}") {
		t.Fatalf("template get: %s", out)
	}
}
