package backup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeBackupFile(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMirrorIncrementalPruneAndManifest(t *testing.T) {
	src := t.TempDir()
	writeBackupFile(t, src, "a.md", "v1")
	writeBackupFile(t, src, "sub/b.md", "b")
	writeBackupFile(t, src, ".gedit/versions/x.snap", "snap")
	writeBackupFile(t, src, ".trash/junk", "junk")
	dst := t.TempDir()

	rep, err := Mirror(src, dst, Options{Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Copied) != 2 {
		t.Fatalf("Copied = %v", rep.Copied)
	}
	if len(rep.Skipped) != 2 {
		t.Fatalf("Skipped = %v", rep.Skipped)
	}
	for _, want := range []string{"a.md", "sub/b.md"} {
		if _, err := os.Stat(filepath.Join(dst, filepath.FromSlash(want))); err != nil {
			t.Errorf("missing mirrored file %s: %v", want, err)
		}
	}
	manifest, err := readManifest(dst)
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Files) != 2 {
		t.Fatalf("manifest files = %d", len(manifest.Files))
	}
	for _, e := range manifest.Files {
		if len(e.SHA256) != 64 || e.Size <= 0 {
			t.Errorf("entry %+v missing hash/size", e)
		}
	}

	// Unchanged second pass copies nothing.
	rep, err = Mirror(src, dst, Options{Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Unchanged) != 2 || len(rep.Copied) != 0 {
		t.Fatalf("second pass: Copied=%v Unchanged=%v", rep.Copied, rep.Unchanged)
	}

	// Changed file is recopied; tampered target is restored by hash mismatch.
	writeBackupFile(t, src, "a.md", "v2")
	if err := os.WriteFile(filepath.Join(dst, "sub", "b.md"), []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err = Mirror(src, dst, Options{Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Copied) != 2 {
		t.Fatalf("expected changed + restored, Copied=%v", rep.Copied)
	}
	if body, _ := os.ReadFile(filepath.Join(dst, "sub", "b.md")); string(body) != "b" {
		t.Error("tampered target was not restored")
	}

	// Deleted source file: retained without --prune, removed with it.
	os.Remove(filepath.Join(src, "sub", "b.md"))
	rep, err = Mirror(src, dst, Options{Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Orphans) != 1 || len(rep.Removed) != 0 {
		t.Fatalf("without prune: Orphans=%v Removed=%v", rep.Orphans, rep.Removed)
	}
	if _, err := os.Stat(filepath.Join(dst, "sub", "b.md")); err != nil {
		t.Error("orphan target should be retained without prune")
	}

	rep, err = Mirror(src, dst, Options{Apply: true, Prune: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Removed) != 1 {
		t.Fatalf("Removed = %v", rep.Removed)
	}
	if _, err := os.Stat(filepath.Join(dst, "sub", "b.md")); !os.IsNotExist(err) {
		t.Error("pruned target should be gone")
	}
}

func TestMirrorDryRunWritesNothing(t *testing.T) {
	src := t.TempDir()
	writeBackupFile(t, src, "a.md", "x")
	dst := t.TempDir()

	rep, err := Mirror(src, dst, Options{Apply: false})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.DryRun || len(rep.Copied) != 1 {
		t.Fatalf("rep = %+v", rep)
	}
	if entries, _ := os.ReadDir(dst); len(entries) != 0 {
		t.Fatalf("dry-run wrote %d entries", len(entries))
	}
}

func TestMirrorRejectsTargetInsideSource(t *testing.T) {
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := Mirror(src, filepath.Join(src, "sub"), Options{Apply: true})
	if !errors.Is(err, ErrTargetInsideSource) {
		t.Fatalf("err = %v", err)
	}
}

func TestMirrorReplacesNonEmptyNonMirrorWithForce(t *testing.T) {
	src := t.TempDir()
	writeBackupFile(t, src, "a.md", "x")
	dst := t.TempDir()
	writeBackupFile(t, dst, "random.txt", "not a mirror")

	if _, err := Mirror(src, dst, Options{Apply: true}); !errors.Is(err, ErrNotMirror) {
		t.Fatalf("err = %v, want ErrNotMirror", err)
	}
	rep, err := Mirror(src, dst, Options{Apply: true, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Copied) != 1 {
		t.Fatalf("Copied = %v", rep.Copied)
	}
}

func TestGitMissingReportsFallback(t *testing.T) {
	oldLook := lookPath
	defer func() { lookPath = oldLook }()
	lookPath = func(file string) (string, error) { return "", errors.New("no git") }

	rep, err := Git(t.TempDir(), "status", Options{Apply: true})
	if !errors.Is(err, ErrNoGit) || !rep.MissingGit {
		t.Fatalf("rep=%+v err=%v", rep, err)
	}
	if !strings.Contains(err.Error(), "backup mirror") {
		t.Errorf("fallback hint lost: %v", err)
	}
}

func TestGitInitCommitStatus(t *testing.T) {
	if _, err := lookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root := t.TempDir()

	if _, err := Git(root, "init", Options{Apply: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		t.Fatal("git init did not create .git")
	}
	ignore, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	if !strings.Contains(string(ignore), ".gedit/versions/") {
		t.Errorf("gitignore = %s", ignore)
	}

	writeBackupFile(t, root, "note.md", "# 笔记\n快照内容\n")
	rep, err := Git(root, "commit", Options{Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Committed || rep.CommitMessage == "" {
		t.Fatalf("commit rep = %+v", rep)
	}

	status, err := Git(root, "status", Options{Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	if !status.Clean {
		t.Errorf("status changed = %v", status.Changed)
	}
}
