package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/prefs"
)

func writeShotDoc(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestHTMLReadOnlyOpen checks the library recognizes HTML, the reader shows
// de-tagged text, no editor state is created, and the on-disk bytes do not
// change after opening.
func TestHTMLReadOnlyOpen(t *testing.T) {
	root := t.TempDir()
	body := `<!doctype html>
<html><head><title>报告 &amp; 笔记</title>
<style>.secret { color: red; }</style>
<script>var dontindex = "脚本内容不进正文";</script>
</head><body><h1>季度报告</h1>
<p>正文关键词 提取命中 第二处</p>
<p>实体示例 &lt;tag&gt; &amp; 引号&quot;</p></body></html>`
	writeShotDoc(t, root, "report.html", body)

	a := newApp(root)
	f := testFile(t, a, "report.html")
	before, err := os.ReadFile(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	a.open(f)

	if a.kind != library.HTML {
		t.Fatalf("kind = %v, want HTML", a.kind)
	}
	if a.editing || a.mdEditor != nil || a.xmlEditor != nil || a.dirty {
		t.Fatal("HTML must not create an editor or mark the document dirty")
	}
	if strings.Contains(a.shown, "<script") || strings.Contains(a.shown, "</") ||
		strings.Contains(a.shown, "dontindex") || strings.Contains(a.shown, "secret") {
		t.Fatalf("markup/script leaked into reader text: %q", a.shown)
	}
	if !strings.Contains(a.shown, "季度报告") || !strings.Contains(a.shown, "提取命中") {
		t.Fatalf("readable text missing: %q", a.shown)
	}
	if !strings.Contains(a.shown, "<tag>") {
		t.Fatalf("entity not decoded: %q", a.shown)
	}
	after, err := os.ReadFile(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("opening an HTML document changed the file bytes")
	}

	// Body search matches extracted text, not the script or markup.
	text := a.searchText(f)
	if !strings.Contains(text, "提取命中") || strings.Contains(text, "dontindex") {
		t.Fatalf("search text = %q", text)
	}
	hits := a.searchLibrary("提取命中")
	if len(hits) == 0 {
		t.Fatal("HTML body must participate in library search")
	}
}

func TestFolderSortModel(t *testing.T) {
	files := []library.File{
		{Title: "Beta", Name: "b.md", Size: 20, Aliases: []string{"zebra"}, ModTime: time.Unix(3, 0)},
		{Title: "Alpha", Name: "a.md", Size: 10, Aliases: []string{"alpha"}, ModTime: time.Unix(1, 0)},
		{Title: "Gamma", Name: "g.md", Size: 30, Aliases: []string{"mango"}, ModTime: time.Unix(2, 0)},
	}
	byName := sortFolderFiles(files, folderSortName, false)
	if byName[0].Title != "Alpha" || byName[2].Title != "Gamma" {
		t.Errorf("name sort = %s", []string{byName[0].Title, byName[1].Title, byName[2].Title})
	}
	bySize := sortFolderFiles(files, folderSortSize, false)
	if bySize[0].Size != 10 || bySize[2].Size != 30 {
		t.Errorf("size sort = %+v", bySize)
	}
	bySizeDesc := sortFolderFiles(files, folderSortSize, true)
	if bySizeDesc[0].Size != 30 || bySizeDesc[2].Size != 10 {
		t.Errorf("size desc = %+v", bySizeDesc)
	}
	byModified := sortFolderFiles(files, folderSortModified, false)
	if byModified[0].Title != "Alpha" || byModified[2].Title != "Beta" {
		t.Errorf("modified sort = %s", []string{byModified[0].Title, byModified[2].Title})
	}
	byTags := sortFolderFiles(files, folderSortTags, false)
	if byTags[0].Aliases[0] != "alpha" || byTags[2].Aliases[0] != "zebra" {
		t.Errorf("tags sort = %+v", byTags)
	}
}

// TestFolderModelTwoThousand measures the folder page model (filter + sort)
// for a 2000-file folder. The UI grid and list are virtualized, so this model
// is the per-frame work the folder page adds on top of the scan.
func TestFolderModelTwoThousand(t *testing.T) {
	root := t.TempDir()
	dir := "notes"
	for i := 0; i < 2000; i++ {
		writeShotDoc(t, root, filepath.Join(dir, "Note "+strconv.Itoa(i)+".md"),
			"# 笔记\n正文内容。\n")
	}
	a := newApp(root)
	a.openFolder(dir)
	start := time.Now()
	items := a.folderModel()
	elapsed := time.Since(start)
	if len(items) != 2000 {
		t.Fatalf("model returned %d files, want 2000", len(items))
	}
	t.Logf("folder model 2000 files: %s", elapsed)
	if elapsed >= 100*time.Millisecond {
		t.Errorf("folder model took %s, want < 100ms", elapsed)
	}
}

func TestCustomThemeOverlayAndFallback(t *testing.T) {
	root := t.TempDir()
	writeShotDoc(t, root, filepath.Join(".gedit", "themes", "warm.css"),
		":root {\n  --bg: #112233;\n  --text: rgb(200, 190, 180);\n  --radius: 10px;\n}\n")
	a := &app{root: root, prefs: prefs.Default()}
	a.prefs.CustomTheme = "warm"
	th := a.loadCustomTheme()
	if th == nil || th.BG == nil || th.Text == nil || th.Radius == nil {
		t.Fatalf("overlay = %+v err=%q", th, a.themeLoadErr)
	}
	base := quietTheme()
	out := applyThemeOverlay(base, th)
	if out.Background != themeColor(*th.BG) {
		t.Error("overlay did not patch background")
	}
	if out.Surface != base.Surface {
		t.Error("undeclared Surface must keep the built-in value")
	}
	if out.Radius != 10 {
		t.Errorf("Radius = %v", out.Radius)
	}

	// A deleted theme falls back to the built-in palette and records a warning.
	a.prefs.CustomTheme = "ghost"
	a.themeCacheName = ""
	if th := a.loadCustomTheme(); th != nil {
		t.Error("missing theme must fall back to nil overlay")
	}
	if a.themeLoadErr == "" {
		t.Error("missing theme should record a load warning")
	}
}

// TestViewsThemeScreenshots renders the folder cards, sorted list, HTML
// read-only view and the custom theme before/after to testdata/screenshots.
// Skipped unless GEDIT_WRITE_SHOTS=1, like the other screenshot tests.
func TestViewsThemeScreenshots(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the views/theme screenshots")
	}
	root := t.TempDir()
	names := []string{"Alpha", "Beta", "Gamma", "Delta"}
	for _, n := range names {
		writeShotDoc(t, root, filepath.Join("notes", n+".md"),
			"# "+n+"\n\n正文段落，用于卡片与列表视图截图。\n")
	}
	// Distinct modification times so the modified column has a real order.
	base := time.Now().Add(-time.Hour)
	for i, n := range names {
		p := filepath.Join(root, "notes", n+".md")
		_ = os.Chtimes(p, base.Add(time.Duration(i)*time.Minute), base.Add(time.Duration(i)*time.Minute))
	}
	writeShotDoc(t, root, "report.html",
		`<html><head><title>HTML 示例</title><style>body{color:red}</style><script>x()</script></head>
<body><h1>只读 HTML</h1><p>这是一段<strong>去标签</strong>后的正文，用于只读视图截图。</p></body></html>`)
	writeShotDoc(t, root, filepath.Join(".gedit", "themes", "warm.css"),
		`:root { --bg: #2b2622; --paper: #3a332c; --text: #f2ede4; --muted: #b8ab9c; --accent: #d98a4a; --code-bg: #221e1a; --radius: 10px; }`)

	a := newApp(root)

	a.prefs.FolderLayout = "card"
	a.openFolder("notes")
	tt := ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "folder-cards.png")

	a.prefs.FolderLayout = "list"
	a.prefs.FolderSort = folderSortModified
	a.folderItems = a.folderModel()
	tt = ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "folder-list-sorted.png")

	f := testFile(t, a, "report.html")
	a.open(f)
	tt = ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "html-readonly.png")
	a.htmlSource = true
	tt = ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "html-source.png")

	a.openFolder("notes")
	a.setFolderLayout("card")
	a.prefs.CustomTheme = ""
	a.themeCacheName = ""
	a.commitAppearance()
	tt = ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "theme-default.png")

	a.prefs.CustomTheme = "warm"
	a.themeCacheName = ""
	a.commitAppearance()
	tt = ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "theme-custom.png")
}
