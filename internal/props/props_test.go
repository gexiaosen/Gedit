package props

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseInlineAndBlockLists(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want Props
	}{
		{
			name: "inline tags",
			src:  "---\ntags: [工作, \"读书 笔记\"]\naliases: [别名一, 别名二]\nicon: 🌿\ncover: .assets/cover.png\n---\n正文\n",
			want: Props{Tags: []string{"工作", "读书 笔记"}, Aliases: []string{"别名一", "别名二"}, Icon: "🌿", Cover: ".assets/cover.png"},
		},
		{
			name: "block tags",
			src:  "---\ntags:\n  - a\n  - b\nicon: \"star\"\n---\n正文\n",
			want: Props{Tags: []string{"a", "b"}, Icon: "star"},
		},
		{
			name: "crlf",
			src:  "---\r\ntags: [x]\r\n---\r\n正文\r\n",
			want: Props{Tags: []string{"x"}},
		},
		{
			name: "no front matter",
			src:  "# 标题\n正文\n",
			want: Props{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Parse(tc.src)
			if !equal(got.Tags, tc.want.Tags) || !equal(got.Aliases, tc.want.Aliases) || got.Icon != tc.want.Icon || got.Cover != tc.want.Cover {
				t.Fatalf("Parse = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestSetTagsKeepsRest(t *testing.T) {
	src := "---\ntitle: 我的文档\ntags:\n  - 旧\nicon: 🌿\n---\n正文\n第二行\n"
	out := SetTags(src, []string{"新一", "新 二"})
	if !strings.Contains(out, "title: 我的文档") || !strings.Contains(out, "icon: 🌿") {
		t.Fatalf("other keys lost:\n%s", out)
	}
	if strings.Contains(out, "旧") {
		t.Fatalf("old tags kept:\n%s", out)
	}
	if !strings.Contains(out, "tags: [新一, \"新 二\"]") {
		t.Fatalf("new tags missing:\n%s", out)
	}
	if !strings.HasSuffix(out, "---\n正文\n第二行\n") {
		t.Fatalf("body changed:\n%s", out)
	}
	if p := Parse(out); !equal(p.Tags, []string{"新一", "新 二"}) {
		t.Fatalf("round trip tags = %v\n%s", p.Tags, out)
	}
}

func TestSetTagsWithoutFrontMatter(t *testing.T) {
	out := SetTags("# 标题\n", []string{"a"})
	if !strings.HasPrefix(out, "---\ntags: [a]\n---\n") {
		t.Fatalf("out = %q", out)
	}
	if !strings.HasSuffix(out, "# 标题\n") {
		t.Fatalf("body lost: %q", out)
	}
	// Clearing tags on a plain document leaves it alone.
	if got := SetTags("# 标题\n", nil); got != "# 标题\n" {
		t.Fatalf("clearing changed a document without front matter: %q", got)
	}
}

func TestSetTagsEmptyRemovesFrontMatter(t *testing.T) {
	out := SetTags("---\ntags: [a]\n---\n正文\n", nil)
	if out != "正文\n" {
		t.Fatalf("out = %q", out)
	}
}

func TestSetTagsIdempotent(t *testing.T) {
	src := "---\ntags: [a, b]\n---\n正文\n"
	once := SetTags(src, []string{"a", "b"})
	twice := SetTags(once, []string{"a", "b"})
	if once != twice {
		t.Fatalf("not idempotent:\n%q\n%q", once, twice)
	}
	if p := Parse(once); !equal(p.Tags, []string{"a", "b"}) {
		t.Fatalf("tags = %v", p.Tags)
	}
}

func TestSaveTemplateOverwriteAndRename(t *testing.T) {
	root := t.TempDir()

	path, existed, err := SaveTemplate(root, "周报", "# {{title}}\n", false)
	if err != nil {
		t.Fatal(err)
	}
	if existed {
		t.Errorf("first save should not report an existing template")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("template written: %v", err)
	}

	// A non-overwriting second save picks a fresh suffixed name instead of
	// touching the original template.
	second, existed, err := SaveTemplate(root, "周报", "# 新正文\n", false)
	if err != nil {
		t.Fatal(err)
	}
	if existed || second == path {
		t.Errorf("rename on conflict: path=%s existed=%v", second, existed)
	}
	first, _ := os.ReadFile(path)
	if !strings.Contains(string(first), "# {{title}}") {
		t.Errorf("original template was overwritten: %q", first)
	}

	// An overwrite replaces the body in place.
	third, existed, err := SaveTemplate(root, "周报", "# 覆盖\n", true)
	if err != nil || !existed || third != path {
		t.Errorf("overwrite: path=%s existed=%v err=%v", third, existed, err)
	}
	body, _ := os.ReadFile(path)
	if !strings.Contains(string(body), "# 覆盖") {
		t.Errorf("overwrite did not replace body: %q", body)
	}

	if _, _, err := SaveTemplate(root, " ", "x", false); err == nil {
		t.Errorf("empty template name should fail")
	}
}

func TestNewFromTemplateFillsPlaceholders(t *testing.T) {
	root := t.TempDir()
	if _, _, err := SaveTemplate(root, "日记", "# {{title}} · {{date}}\n正文 {{weekday}}\n", false); err != nil {
		t.Fatal(err)
	}
	body, err := NewFromTemplate(root, "日记", "周一记事", time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "# 周一记事 · 2026-12-15") || !strings.Contains(body, "正文 周二") {
		t.Fatalf("placeholders not filled: %q", body)
	}
}

func TestTemplatesAndNewFromTemplate(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".gedit", "templates")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "周报.md"), []byte("# {{title}} · {{date}}\n\n## 本周\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "日记.md"), []byte("今天是 {{date}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "not-a-template.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	names, err := Templates(root)
	if err != nil {
		t.Fatal(err)
	}
	if !equal(names, []string{"周报", "日记"}) {
		t.Fatalf("Templates = %v", names)
	}

	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	out, err := NewFromTemplate(root, "周报", "第 50 周", now)
	if err != nil {
		t.Fatal(err)
	}
	if out != "# 第 50 周 · 2026-12-14\n\n## 本周\n" {
		t.Fatalf("out = %q", out)
	}
	plain, err := NewFromTemplate(root, "缺失", "无题", now)
	if err != nil {
		t.Fatal(err)
	}
	if plain != "# 无题\n\n" {
		t.Fatalf("plain = %q", plain)
	}
	missing, err := Templates(t.TempDir())
	if err != nil || len(missing) != 0 {
		t.Fatalf("missing templates = %v, %v", missing, err)
	}
}

func TestRenderTemplatePlaceholders(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 30, 45, 0, time.UTC)
	src := "{{title}}|{{date}}|{{time}}|{{datetime}}|{{weekday}}|{{date:2006/01/02}}|{{标题}}|{{日期}}|{{时间}}|{{星期}}|{{unknown}}"
	got := RenderTemplate(src, "我的笔记", now)
	want := "我的笔记|2026-12-14|10:30:45|2026-12-14 10:30:45|周一|2026/12/14|我的笔记|2026-12-14|10:30:45|周一|{{unknown}}"
	if got != want {
		t.Fatalf("RenderTemplate =\n%q\nwant\n%q", got, want)
	}
}

func TestSetAliasesIconCoverKeepsOrderAndUnknown(t *testing.T) {
	src := "---\ntitle: 我的文档\ntags: [a]\naliases: [旧别名]\nicon: 🌿\ncover: .assets/old.png\nupdated: 2026-01-01\n---\n正文\n"
	out := SetAliases(src, []string{"新别名"})
	out = SetIcon(out, "📝")
	out = SetCover(out, ".assets/new.png")

	for _, key := range []string{"title:", "tags:", "aliases:", "icon:", "cover:", "updated:"} {
		if strings.Index(out, key) < 0 {
			t.Fatalf("key %s lost:\n%s", key, out)
		}
	}
	// Original key order must survive: title < tags < aliases < icon < cover < updated.
	order := []string{"title:", "tags:", "aliases:", "icon:", "cover:", "updated:"}
	prev := -1
	for _, key := range order {
		i := strings.Index(out, key)
		if i <= prev {
			t.Fatalf("key order broken at %s:\n%s", key, out)
		}
		prev = i
	}
	if !strings.HasSuffix(out, "---\n正文\n") {
		t.Fatalf("body changed:\n%s", out)
	}
	p := Parse(out)
	if !equal(p.Aliases, []string{"新别名"}) || p.Icon != "📝" || p.Cover != ".assets/new.png" {
		t.Fatalf("props = %+v", p)
	}

	// Clearing icon and cover removes only those lines; tags and updated stay.
	out2 := SetIcon(out, "")
	out2 = SetCover(out2, "")
	if strings.Contains(out2, "icon:") || strings.Contains(out2, "cover:") {
		t.Fatalf("cleared keys survived:\n%s", out2)
	}
	if !strings.Contains(out2, "tags:") || !strings.Contains(out2, "updated: 2026-01-01") {
		t.Fatalf("other keys lost on clear:\n%s", out2)
	}
}

func TestSetScalarWithoutFrontMatter(t *testing.T) {
	src := "# 标题\n正文\n"
	out := SetIcon(src, "🌿")
	if !strings.HasPrefix(out, "---\nicon: 🌿\n---\n") || !strings.HasSuffix(out, "# 标题\n正文\n") {
		t.Fatalf("out = %q", out)
	}
	if got := SetIcon(src, ""); got != src {
		t.Fatalf("clearing touched a document without front matter: %q", got)
	}
}

func TestSettersBadFrontMatterUntouched(t *testing.T) {
	// A front matter block that never closes is body; clearing a list on it
	// must not rewrite the text.
	src := "---\ntags: [a]\n正文没有闭合\n"
	if got := SetTags(src, nil); got != src {
		t.Fatalf("bad front matter rewritten:\n%q", got)
	}
	if got := SetAliases(src, nil); got != src {
		t.Fatalf("bad front matter rewritten:\n%q", got)
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
