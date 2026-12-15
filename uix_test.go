package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/session"
)

func testFile(t *testing.T, a *app, name string) library.File {
	t.Helper()
	for _, f := range a.lib.Files {
		if f.Name == name {
			return f
		}
	}
	t.Fatalf("file %q not scanned: %+v", name, a.lib.Files)
	return library.File{}
}

// TestPinTabOrderAndRestore pins a tab, checks the display order (pinned
// first, open order inside each group), and then restores the session in a
// fresh app to see the pinned flag and active path come back.
func TestPinTabOrderAndRestore(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		p := filepath.Join(root, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Alpha.md", "# Alpha\n\none\n")
	write("Beta.md", "# Beta\n\ntwo\n")
	write("Gamma.md", "# Gamma\n\nthree\n")

	a := newApp(root)
	beta := testFile(t, a, "Beta.md")
	gamma := testFile(t, a, "Gamma.md")
	a.open(beta)
	a.open(gamma)
	a.togglePin(beta.Path)

	if got := a.orderedTabPaths(); len(got) != 2 || got[0] != beta.Path || got[1] != gamma.Path {
		t.Fatalf("ordered tabs = %q", got)
	}
	if !a.pinned[beta.Path] || a.pinned[gamma.Path] {
		t.Fatalf("pinned = %v", a.pinned)
	}

	// The persisted session keeps the pinned flag and the active path.
	st, err := session.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if st.Active != gamma.Path {
		t.Fatalf("active = %q", st.Active)
	}
	var pinned string
	for _, tab := range st.Tabs {
		if tab.Pinned {
			pinned = tab.Path
		}
	}
	if pinned != beta.Path {
		t.Fatalf("persisted pinned = %q", pinned)
	}

	b := newApp(root)
	if len(b.tabs) != 2 || !b.pinned[beta.Path] {
		t.Fatalf("restored tabs = %q pinned = %v", b.tabs, b.pinned)
	}
	if b.openPath != gamma.Path {
		t.Fatalf("restored active = %q", b.openPath)
	}
	if got := b.orderedTabPaths(); len(got) != 2 || got[0] != beta.Path || got[1] != gamma.Path {
		t.Fatalf("restored order = %q", got)
	}
}

// TestSessionValidateDropsMissing writes a session whose active tab and one
// open tab no longer exist, and checks Validate (applied at restore) drops
// the missing tabs and falls back to the first surviving document.
func TestSessionValidateDropsMissing(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "Alpha.md")
	if err := os.WriteFile(alpha, []byte("# Alpha\n\none\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(root, "Missing.md")
	st := session.State{
		Tabs:   []session.Tab{{Path: alpha, Pinned: true}, {Path: missing}},
		Active: missing,
	}
	if err := session.Save(root, st); err != nil {
		t.Fatal(err)
	}

	a := newApp(root)
	if len(a.tabs) != 1 || a.tabs[0] != alpha {
		t.Fatalf("restored tabs = %q", a.tabs)
	}
	if !a.pinned[alpha] {
		t.Fatalf("pinned = %v", a.pinned)
	}
	if a.openPath != alpha {
		t.Fatalf("active fell back to %q, want %q", a.openPath, alpha)
	}
}

// TestSessionHistoryBackForward visits two documents, walks back and
// forward, and checks the navigation does not record history while going
// through the history itself.
func TestSessionHistoryBackForward(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Alpha.md", "# Alpha\n\none\n")
	write("Beta.md", "# Beta\n\ntwo\n")
	write("Gamma.md", "# Gamma\n\nthree\n")

	a := newApp(root)
	beta := testFile(t, a, "Beta.md")
	gamma := testFile(t, a, "Gamma.md")
	a.open(beta)
	a.open(gamma)

	if !a.hist.CanBack() || a.hist.CanForward() {
		t.Fatalf("history state back=%v forward=%v", a.hist.CanBack(), a.hist.CanForward())
	}
	a.navigateBack()
	if a.openPath != beta.Path {
		t.Fatalf("back opened %s", a.openPath)
	}
	if !a.hist.CanForward() {
		t.Fatal("forward stack lost after back")
	}
	a.navigateForward()
	if a.openPath != gamma.Path {
		t.Fatalf("forward opened %s", a.openPath)
	}
}

// TestSearchRegexAndPinyin checks the regex and pinyin switches: a regular
// expression matches where words do not, a bad expression is reported as an
// error instead of panicking, and pinyin initials match Chinese text only
// when the pinyin switch is on.
func TestSearchRegexAndPinyin(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Alpha.md", "# Alpha\n\nFoo123 bar\n")
	write("Beijing.md", "# Beijing\n\n北京\n")

	a := newApp(root)

	a.searchRegex = true
	a.query = `Foo\d+`
	a.search()
	if a.searchErr != "" || len(a.searchHits) != 1 {
		t.Fatalf("regex hits = %+v err = %q", a.searchHits, a.searchErr)
	}

	a.query = "["
	a.search()
	if a.searchErr == "" || len(a.searchHits) != 0 {
		t.Fatalf("bad regex hits = %+v err = %q", a.searchHits, a.searchErr)
	}

	a.searchRegex = false
	a.query = "bj"
	a.searchPinyin = false
	a.search()
	if len(a.searchHits) != 0 {
		t.Fatalf("pinyin off still matched: %+v", a.searchHits)
	}
	a.searchPinyin = true
	a.search()
	if len(a.searchHits) != 1 || a.searchHits[0].File.Name != "Beijing.md" {
		t.Fatalf("pinyin hits = %+v", a.searchHits)
	}
}

// TestPropsTagsShowInHeader parses a Markdown document's tags and shows them
// under the path in the header, then builds a document from a library
// template.
func TestPropsTagsAndTemplate(t *testing.T) {
	root := t.TempDir()
	note := `---
tags: [工作, 项目]
---
# Note

body
`
	if err := os.WriteFile(filepath.Join(root, "Note.md"), []byte(note), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".gedit", "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	tmpl := "# {{title}}\n\nCreated {{date}}.\n"
	if err := os.WriteFile(filepath.Join(root, ".gedit", "templates", "会议.md"), []byte(tmpl), 0o644); err != nil {
		t.Fatal(err)
	}

	a := newApp(root)
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("工作 · 项目") {
		t.Fatalf("tags not shown: %q", tt.Texts())
	}

	a.newFromTemplate("会议")
	created := filepath.Join(root, "会议.md")
	if _, err := os.Stat(created); err != nil {
		t.Fatalf("template document missing: %v", err)
	}
	data, err := os.ReadFile(created)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if !strings.Contains(got, "会议") || !strings.Contains(got, "Created ") {
		t.Fatalf("template body = %q", got)
	}
	if !a.editing || a.status != "已从模板新建" {
		t.Fatalf("state editing=%v status=%q", a.editing, a.status)
	}
}

// TestImagePathsCollectsLocal skips remote URLs and resolves local images
// against the document's folder.
func TestImagePathsCollectsLocal(t *testing.T) {
	root := t.TempDir()
	md := filepath.Join(root, "Note.md")
	content := "![local](.assets/cat.png)\n![remote](https://example.com/dog.png)\n"
	a := &app{root: root, openPath: md, kind: library.Markdown, content: content}
	paths := a.imagePaths()
	if len(paths) != 1 || paths[0] != filepath.Join(root, ".assets", "cat.png") {
		t.Fatalf("paths = %q", paths)
	}

	xml := filepath.Join(root, "Page.xml")
	xmlContent := `<doc><image path="photo.jpg"/><image path="https://example.com/p.png"/></doc>`
	a2 := &app{root: root, openPath: xml, kind: library.DocxXML, content: xmlContent}
	paths = a2.imagePaths()
	if len(paths) != 1 || paths[0] != filepath.Join(root, "photo.jpg") {
		t.Fatalf("xml paths = %q", paths)
	}
}
