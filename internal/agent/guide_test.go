package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestImportGuideIdempotent(t *testing.T) {
	root := t.TempDir()
	rel, created, err := ImportGuide(root, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("first import should create the guide")
	}
	path := filepath.Join(root, filepath.FromSlash(rel))
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) == 0 {
		t.Fatal("guide body is empty")
	}

	// Second import without overwrite leaves the user's edits untouched.
	if err := os.WriteFile(path, []byte("# 开始指南\n\n用户修改过的内容。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rel2, created2, err := ImportGuide(root, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if rel2 != rel || created2 {
		t.Fatalf("second import: rel=%q created=%v", rel2, created2)
	}
	after, _ := os.ReadFile(path)
	if string(after) != "# 开始指南\n\n用户修改过的内容。\n" {
		t.Fatalf("existing guide was overwritten: %q", after)
	}

	// overwrite=true restores the embedded guide.
	_, created3, err := ImportGuide(root, "", true)
	if err != nil || !created3 {
		t.Fatalf("overwrite import: created=%v err=%v", created3, err)
	}
}

func TestImportGuideRejectsEscape(t *testing.T) {
	root := t.TempDir()
	if _, _, err := ImportGuide(root, "../escape.md", false); err == nil {
		t.Fatal("path escape must be rejected")
	}
}
