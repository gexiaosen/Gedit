package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func seedAttachLibrary(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeDoc(t, root, "note.md", "![已用](.assets/used.png)\n[PDF](docs/ref.pdf)\n")
	writeDoc(t, root, ".assets/used.png", "used-bytes")
	writeDoc(t, root, ".assets/orphan.png", "orphan-bytes")
	writeDoc(t, root, "docs/ref.pdf", "pdf-bytes")
	return root
}

func attachUnusedRels(t *testing.T, m map[string]any) map[string]bool {
	t.Helper()
	arr, ok := m["unused"].([]any)
	if !ok {
		t.Fatalf("unused 不是数组: %v", m)
	}
	out := map[string]bool{}
	for _, item := range arr {
		row, _ := item.(map[string]any)
		if rel, ok := row["rel"].(string); ok {
			out[rel] = true
		}
	}
	return out
}

func TestAttachmentsUnusedListsOnlyOrphan(t *testing.T) {
	root := seedAttachLibrary(t)
	code, out, stderr := runCLI(t, root, "attachments", "unused", "--json")
	if code != 0 {
		t.Fatalf("unused 退出码 = %d, stderr: %s", code, stderr)
	}
	m := decodeJSON(t, out)
	rels := attachUnusedRels(t, m)
	if !rels[".assets/orphan.png"] {
		t.Fatalf("orphan 应列为未引用: %v", rels)
	}
	for _, keep := range []string{".assets/used.png", "docs/ref.pdf"} {
		if rels[keep] {
			t.Fatalf("%s 不应列为未引用: %v", keep, rels)
		}
	}
	if m["used_count"].(float64) != 2 {
		t.Fatalf("used_count = %v, want 2", m["used_count"])
	}
}

func TestAttachmentsCleanDryRunKeepsFiles(t *testing.T) {
	root := seedAttachLibrary(t)
	code, out, stderr := runCLI(t, root, "attachments", "clean")
	if code != 0 {
		t.Fatalf("clean 退出码 = %d, stderr: %s", code, stderr)
	}
	if !strings.Contains(out, "预览") {
		t.Fatalf("dry-run 输出应提示预览: %s", out)
	}
	if _, err := os.Lstat(filepath.Join(root, ".assets", "orphan.png")); err != nil {
		t.Fatalf("dry-run 不应移动文件: %v", err)
	}
}

func TestAttachmentsCleanApplyThenUndo(t *testing.T) {
	root := seedAttachLibrary(t)
	code, out, stderr := runCLI(t, root, "attachments", "clean", "--apply", "--json")
	if code != 0 {
		t.Fatalf("clean --apply 退出码 = %d, stderr: %s", code, stderr)
	}
	m := decodeJSON(t, out)
	if m["applied"] != true {
		t.Fatalf("payload = %v", m)
	}
	trashName, _ := m["trash_name"].(string)
	if trashName == "" {
		t.Fatalf("缺少 trash_name: %v", m)
	}
	if _, err := os.Lstat(filepath.Join(root, ".assets", "orphan.png")); !os.IsNotExist(err) {
		t.Fatal("orphan 未移入回收站")
	}
	if _, err := os.Lstat(filepath.Join(root, ".assets", "used.png")); err != nil {
		t.Fatal("已引用附件被误删: ", err)
	}

	code, out, stderr = runCLI(t, root, "attachments", "undo", "--json")
	if code != 0 {
		t.Fatalf("undo 退出码 = %d, stderr: %s", code, stderr)
	}
	restored, err := os.ReadFile(filepath.Join(root, ".assets", "orphan.png"))
	if err != nil {
		t.Fatal("撤销后 orphan 缺失: ", err)
	}
	if string(restored) != "orphan-bytes" {
		t.Fatalf("撤销后字节不一致: %q", restored)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["restored"].(float64) != 1 {
		t.Fatalf("restored = %v", payload["restored"])
	}
}
