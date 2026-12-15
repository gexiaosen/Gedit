package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gexiaosen/gedit/internal/recent"
)

func withRecentFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "recent.json")
	t.Setenv("GEDIT_RECENT_FILE", path)
	return path
}

func TestRecentCommandJSON(t *testing.T) {
	path := withRecentFile(t)
	now := time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)
	var store recent.Store
	store.Add("周报", "/tmp/one", "notes/周报.md", now)
	store.Add("首页", "/tmp/two", "首页.md", now.Add(time.Minute))
	if err := recent.Save(path, store); err != nil {
		t.Fatal(err)
	}

	code, out, err := runCLI(t, t.TempDir(), "recent", "--json")
	if code != 0 {
		t.Fatalf("recent 退出码 = %d, stderr: %s", code, err)
	}
	var entries []recent.Entry
	if err := json.Unmarshal([]byte(out), &entries); err != nil {
		t.Fatalf("recent --json 不是数组: %v\n%s", err, out)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(entries))
	}
	first := entries[0]
	if first.Library != "/tmp/two" || first.Path != "首页.md" || first.Title != "首页" {
		t.Fatalf("newest entry = %+v", first)
	}
	if first.ID == "" || first.OpenedAt.IsZero() {
		t.Fatalf("id/openedAt 缺失: %+v", first)
	}

	// 纯文本输出: 标题 · 库名 · 相对路径 · 相对时间。
	code, out, err = runCLI(t, t.TempDir(), "recent")
	if code != 0 {
		t.Fatalf("recent 文本退出码 = %d, stderr: %s", code, err)
	}
	if !strings.Contains(out, "首页") || !strings.Contains(out, "首页.md") {
		t.Errorf("文本输出缺少标题或路径:\n%s", out)
	}
}

func TestRecentCommandEmpty(t *testing.T) {
	withRecentFile(t)
	code, out, err := runCLI(t, t.TempDir(), "recent")
	if code != 0 {
		t.Fatalf("空 recent 退出码 = %d, stderr: %s", code, err)
	}
	if !strings.Contains(out, "还没有") {
		t.Errorf("空列表提示 = %q", out)
	}
}

func TestSearchLinesMetadata(t *testing.T) {
	root := t.TempDir()
	writeDoc(t, root, "notes/Hits.md", strings.Join([]string{
		"# 命中清单",
		"重复词 命中行 一",
		"重复词 命中行 二",
		"重复词 命中行 三",
		"重复词 命中行 四",
		"重复词 命中行 五",
	}, "\n"))
	writeDoc(t, root, "Other.md", "# 其他\n没有这个词。\n")

	code, out, err := runCLI(t, root, "search", "重复词", "--lines", "--json")
	if code != 0 {
		t.Fatalf("search --lines 退出码 = %d, stderr: %s", code, err)
	}
	payload := decodeJSON(t, out)
	items := jsonItems(t, payload)
	if len(items) != 1 {
		t.Fatalf("结果数 = %d, want 1: %s", len(items), out)
	}
	item := items[0].(map[string]any)
	if item["title"] != "命中清单" || item["rel"] != "notes/Hits.md" {
		t.Fatalf("item 元信息 = %v", item)
	}
	if item["name"] != "Hits.md" {
		t.Errorf("文件名 = %v", item["name"])
	}
	if total := item["total"].(float64); total != 5 {
		t.Errorf("命中总数 = %v, want 5", total)
	}
	lines := item["lines"].([]any)
	if len(lines) != 3 {
		t.Fatalf("可见行 = %d, want 3", len(lines))
	}
	if more := item["more"].(float64); more != 2 {
		t.Errorf("折叠数 = %v, want 2", more)
	}
	first := lines[0].(map[string]any)
	if first["line"].(float64) != 2 {
		t.Errorf("首命中行号 = %v, want 2", first["line"])
	}
	if first["start"].(float64) >= first["end"].(float64) {
		t.Errorf("偏移无效: %v", first)
	}
	if !strings.Contains(first["marked"].(string), "[[重复词]]") {
		t.Errorf("高亮标记缺失: %q", first["marked"])
	}

	// 不带 --lines 时不输出逐行明细，保持旧行为。
	code, out, err = runCLI(t, root, "search", "重复词", "--json")
	if code != 0 {
		t.Fatalf("search 退出码 = %d, stderr: %s", code, err)
	}
	plain := decodeJSON(t, out)
	plainItems := jsonItems(t, plain)
	plainItem := plainItems[0].(map[string]any)
	if _, ok := plainItem["lines"]; ok {
		t.Errorf("未加 --lines 不应返回 lines: %v", plainItem)
	}
}
