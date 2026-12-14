package links

import (
	"reflect"
	"testing"

	"github.com/eason/gedit/internal/library"
)

func TestMatch(t *testing.T) {
	doc := library.File{
		Path:    "/lib/notes/Weekly.md",
		Rel:     "notes/Weekly.md",
		Name:    "Weekly.md",
		Title:   "周报",
		Ext:     ".md",
		Kind:    library.Markdown,
		Aliases: []string{"本周", "Weekly Note"},
	}
	cases := []struct {
		target string
		want   bool
	}{
		{"周报", true},              // title
		{"weekly", true},          // file name, case-insensitive
		{"notes/weekly", true},    // relative path without extension
		{"notes/weekly.md", true}, // path with extension
		{"周报#章节", true},           // anchor stripped
		{"周报|别名", true},           // display alias ignored
		{"本周", true},              // front matter alias
		{"weekly note", true},     // alias, case-insensitive
		{"其他", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := Match(tc.target, doc); got != tc.want {
			t.Errorf("Match(%q) = %v, 期望 %v", tc.target, got, tc.want)
		}
	}
}

func TestFind(t *testing.T) {
	src := "见 [[周报]] 与 [[notes/Weekly.md|本周]]，不匹配 [[[ 也不是链接。"
	got := Find(src)
	want := []string{"周报", "notes/Weekly.md|本周"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Find = %v, 期望 %v", got, want)
	}
}

func TestIncoming(t *testing.T) {
	target := library.File{Rel: "notes/Weekly.md", Title: "周报", Name: "Weekly.md", Kind: library.Markdown}
	docs := []library.File{
		{Rel: "Inbox.md", Title: "收件箱", Name: "Inbox.md", Kind: library.Markdown, Path: "/lib/Inbox.md"},
		{Rel: "notes/Today.md", Title: "今日", Name: "Today.md", Kind: library.Markdown, Path: "/lib/notes/Today.md"},
		{Rel: "notes/Weekly.md", Title: "周报", Name: "Weekly.md", Kind: library.Markdown, Path: "/lib/notes/Weekly.md"},
		{Rel: "sketch.excalidraw", Kind: library.Unsupported, Path: "/lib/sketch.excalidraw"},
	}
	texts := map[string]string{
		"Inbox.md":       "先看 [[周报]]，再看 [[notes/Weekly.md]]，重复链接只算一次。",
		"notes/Today.md": "今天没有链接。",
	}
	got := Incoming(target, docs, func(f library.File) string { return texts[f.Rel] })
	if len(got) != 1 || got[0].File.Rel != "Inbox.md" {
		t.Fatalf("Incoming = %+v, 期望只有 Inbox.md", got)
	}
	if got[0].Context == "" {
		t.Error("反向链接应带上下文摘要")
	}
}
