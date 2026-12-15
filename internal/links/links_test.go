package links

import (
	"reflect"
	"testing"

	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/library"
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
		{"  周报  ", true},          // surrounding whitespace
		{"周报长", false},            // title prefix must not match
		{"notes/weekly-2", false}, // path prefix must not match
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

func TestMatchDocxXMLTitleAndPath(t *testing.T) {
	doc := library.File{
		Path:    "/lib/文档.xml",
		Rel:     "文档.xml",
		Name:    "文档.xml",
		Title:   "DocxXML 示例文档",
		Ext:     ".xml",
		Kind:    library.DocxXML,
		Aliases: []string{"示例"},
	}
	cases := []struct {
		target string
		want   bool
	}{
		{"DocxXML 示例文档", true},     // XML <title>
		{"  docxxml 示例文档  ", true}, // trim + case-insensitive
		{"DOCXXML 示例文档", true},     // case-insensitive
		{"文档.xml", true},           // resolved library-relative path
		{"文档", true},               // extensionless file name
		{"示例", true},               // alias
		{"notes/文档.xml", false},    // another directory must not match
		{"文档.xml.md", false},       // different extension must not match
		{"示例文档", false},            // title substring must not match
		{"", false},
	}
	for _, tc := range cases {
		if got := Match(tc.target, doc); got != tc.want {
			t.Errorf("Match(%q) = %v, 期望 %v", tc.target, got, tc.want)
		}
	}
}

func TestIncomingResolvesRelativeDocLink(t *testing.T) {
	target := library.File{
		Path: "/lib/文档.xml", Rel: "文档.xml", Name: "文档.xml",
		Title: "DocxXML 示例文档", Ext: ".xml", Kind: library.DocxXML,
	}
	source := library.File{
		Path: "/lib/子目录/相关文档.xml", Rel: "子目录/相关文档.xml", Name: "相关文档.xml",
		Title: "相关文档", Ext: ".xml", Kind: library.DocxXML,
	}
	escaped := library.File{
		Path: "/lib/子目录/逃逸.xml", Rel: "子目录/逃逸.xml", Name: "逃逸.xml",
		Title: "逃逸", Ext: ".xml", Kind: library.DocxXML,
	}
	docs := []library.File{target, source, escaped}
	sourceBody := `<title>相关文档</title><p><cite type="doc" href="../文档.xml">DocxXML 示例文档</cite></p>`
	escapedBody := `<title>逃逸</title><p><cite type="doc" href="../../外面.xml">外面</cite></p>`
	textOf := func(f library.File) string {
		switch f.Rel {
		case source.Rel:
			return docxml.ReferencedText(sourceBody, f.Rel)
		case escaped.Rel:
			return docxml.ReferencedText(escapedBody, f.Rel)
		}
		return ""
	}
	got := Incoming(target, docs, textOf)
	if len(got) != 1 || got[0].File.Rel != source.Rel {
		t.Fatalf("Incoming = %+v, 期望只有 子目录/相关文档.xml", got)
	}
}

func TestIncomingDedupeAndExcludesSelf(t *testing.T) {
	target := library.File{
		Path: "/lib/notes/Weekly.md", Rel: "notes/Weekly.md", Name: "Weekly.md",
		Title: "周报", Ext: ".md", Kind: library.Markdown, Aliases: []string{"本周"},
	}
	other := library.File{
		Path: "/lib/Inbox.md", Rel: "Inbox.md", Name: "Inbox.md",
		Title: "收件箱", Ext: ".md", Kind: library.Markdown,
	}
	docs := []library.File{target, other}
	texts := map[string]string{
		other.Rel:  "标题 [[周报]]、别名 [[本周]]、路径 [[notes/Weekly.md]]、文件名 [[Weekly]]，指向同一篇。",
		target.Rel: "自己引用自己 [[周报]]，不算反向链接。",
	}
	got := Incoming(target, docs, func(f library.File) string { return texts[f.Rel] })
	if len(got) != 1 || got[0].File.Rel != other.Rel {
		t.Fatalf("Incoming = %+v, 期望 Inbox.md 且自身引用被排除", got)
	}
}
