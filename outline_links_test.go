package main

import (
	"testing"

	"github.com/gexiaosen/gedit/internal/library"
)

func TestCleanWikiTarget(t *testing.T) {
	cases := map[string]string{
		"页面#章节":    "页面",
		"页面|别名":    "页面",
		"页面#章节|别名": "页面",
		"  空格  ":   "空格",
		"":         "",
	}
	for in, want := range cases {
		if got := cleanWikiTarget(in); got != want {
			t.Errorf("cleanWikiTarget(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOutgoingLinksDedupeResolveAndSkipSelf(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "Alpha.md", "# Alpha\n[[Beta]]\n")
	writeTestFile(t, root, "Beta.md", "# Beta\n正文 [[Alpha#章节]] 与 [[Beta|别名]] 与 [[缺失]] 再提 [[Alpha]]\n")

	a := newApp(root)
	beta := library.File{}
	for _, f := range a.lib.Files {
		if f.Name == "Beta.md" {
			beta = f
		}
	}
	if beta.Path == "" {
		t.Fatalf("Beta not scanned: %+v", a.lib.Files)
	}
	a.open(beta)

	links := a.outgoingLinks()
	want := []string{"Alpha", "Beta", "缺失"}
	if len(links) != len(want) {
		t.Fatalf("outgoing = %v, want %v", links, want)
	}
	for i, w := range want {
		if links[i].Target != w {
			t.Errorf("link %d = %q, want %q", i, links[i].Target, w)
		}
	}
	if links[0].File == nil {
		t.Errorf("Alpha should resolve to its library file")
	}
	if links[1].File != nil {
		t.Errorf("self target must not resolve")
	}
	if links[2].File != nil {
		t.Errorf("missing page must stay unresolved")
	}
}
