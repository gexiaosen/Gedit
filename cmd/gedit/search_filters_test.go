package main

import (
	"strings"
	"testing"
)

func TestSearchFiltersTagFolderSince(t *testing.T) {
	root := t.TempDir()
	writeDoc(t, root, "project/A.md", strings.Join([]string{
		"---",
		"tags: [工作, 重要]",
		"---",
		"# A",
		"关键词 命中",
	}, "\n"))
	writeDoc(t, root, "project/B.md", strings.Join([]string{
		"---",
		"tags: [生活]",
		"---",
		"# B",
		"关键词 命中",
	}, "\n"))
	writeDoc(t, root, "archive/C.md", "# C\n关键词 命中\n")

	code, out, err := runCLI(t, root, "search", "关键词", "--folder", "project", "--tag", "工作", "--since", "7", "--json")
	if code != 0 {
		t.Fatalf("search 退出码 = %d, stderr: %s", code, err)
	}
	items := jsonItems(t, decodeJSON(t, out))
	if len(items) != 1 {
		t.Fatalf("结果数 = %d, want 1: %s", len(items), out)
	}
	item := items[0].(map[string]any)
	if item["rel"] != "project/A.md" {
		t.Fatalf("rel = %v", item["rel"])
	}
	tags := item["tags"].([]any)
	if len(tags) != 2 || tags[0] != "工作" {
		t.Errorf("tags = %v", tags)
	}
	if item["folder"] != "project" {
		t.Errorf("folder = %v", item["folder"])
	}
	if item["modifiedAt"] == "" || item["modifiedAt"] == nil {
		t.Errorf("modifiedAt = %v", item["modifiedAt"])
	}

	code, out, err = runCLI(t, root, "search", "关键词", "--tag", "生活", "--json")
	if code != 0 {
		t.Fatalf("search tag 退出码 = %d, stderr: %s", code, err)
	}
	items = jsonItems(t, decodeJSON(t, out))
	if len(items) != 1 || items[0].(map[string]any)["rel"] != "project/B.md" {
		t.Fatalf("生活 tag 结果 = %v", items)
	}

	code, out, err = runCLI(t, root, "search", "关键词", "--folder", "archive", "--json")
	if code != 0 {
		t.Fatalf("search folder 退出码 = %d, stderr: %s", code, err)
	}
	if items = jsonItems(t, decodeJSON(t, out)); len(items) != 1 || items[0].(map[string]any)["rel"] != "archive/C.md" {
		t.Fatalf("archive 结果 = %v", items)
	}
}
