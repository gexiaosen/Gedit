package main

import (
	"strings"
	"testing"

	"github.com/gexiaosen/gedit/internal/library"
)

func TestTemplateBodyDropsFrontMatter(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "Note.md", "---\ntags: [a]\nicon: 🌿\n---\n# 标题\n\n正文\n")
	a := newApp(root)
	var f library.File
	for _, x := range a.lib.Files {
		if x.Name == "Note.md" {
			f = x
		}
	}
	a.open(f)

	body, err := a.templateBody()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body, "tags:") || strings.Contains(body, "icon:") {
		t.Fatalf("front matter leaked into template body: %q", body)
	}
	if !strings.Contains(body, "# 标题") || !strings.Contains(body, "正文") {
		t.Fatalf("template body lost content: %q", body)
	}
}

func TestSanitizeFileName(t *testing.T) {
	cases := map[string]string{
		"普通标题":               "普通标题",
		"a/b:c*d?e\"f<g>h|i": "abcdefghi",
		"  空格  ":             "空格",
	}
	for in, want := range cases {
		if got := sanitizeFileName(in); got != want {
			t.Errorf("sanitizeFileName(%q) = %q, want %q", in, got, want)
		}
	}
}
