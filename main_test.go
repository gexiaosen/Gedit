package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/library"
)

func TestViewShowsLibraryAndMarkdown(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Welcome.md"), []byte("# Welcome\n\nHello **Gedit**.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes", "Today.xml"), []byte("<doc><p>Today</p></doc>"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("Welcome") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if !tt.HasText("Hello **Gedit**.") && !tt.HasText("Hello Gedit.") {
		t.Fatalf("markdown body not shown: %q", tt.Texts())
	}
	a.query = "Today"
	a.filter()
	tt = ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("Today") {
		t.Fatalf("filtered view has no Today: %q", tt.Texts())
	}
}

func TestOpenDocxXML(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "Today.xml")
	if err := os.WriteFile(path, []byte("<doc><p>Today</p></doc>"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	if a.kind != library.DocxXML {
		t.Fatalf("kind = %v", a.kind)
	}
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("Today") || !tt.HasText("结构化阅读") {
		t.Fatalf("texts %q", tt.Texts())
	}
}

func TestMarkdownEditSavesWithFrontmatter(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "Note.md")
	src := `---
title: 旧标题
---
# 旧正文
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	a.editing = true
	a.rt = richtext.NewDocument(richtext.ParseMarkdown("# 新标题\n\n新正文\n"))
	a.markDirty()
	a.saveNow()
	if a.dirty {
		t.Fatalf("still dirty after save: %v", a.saveErr)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if !strings.HasPrefix(got, "---\ntitle: 旧标题\n---\n") {
		t.Fatalf("front matter not preserved: %q", got)
	}
	if !strings.Contains(got, "新正文") || !strings.Contains(got, "新标题") {
		t.Fatalf("edited text missing: %q", got)
	}
}

func TestSplitFrontmatter(t *testing.T) {
	body, front := splitFrontmatter("---\ntitle: x\n---\n# Body\n")
	if front != "---\ntitle: x\n---\n" || body != "# Body\n" {
		t.Fatalf("front=%q body=%q", front, body)
	}
	if body, front := splitFrontmatter("# Body\n"); front != "" || body != "# Body\n" {
		t.Fatalf("without front: front=%q body=%q", front, body)
	}
}

func TestCodeFenceLanguages(t *testing.T) {
	langs := codeFenceLanguages("```go\nfunc main() {}\n```\n\n```js\nlet x = 1\n```\n")
	if len(langs) != 2 || langs[0] != "go" || langs[1] != "js" {
		t.Fatalf("langs = %#v", langs)
	}
	out := restoreFenceLanguages("```\nfunc main() {}\n```\n\n```\nlet x = 1\n```\n", langs)
	if !strings.Contains(out, "```go\n") || !strings.Contains(out, "```js\n") {
		t.Fatalf("out = %q", out)
	}
}

func TestDocxXMLEditSaves(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "Page.xml")
	if err := os.WriteFile(path, []byte("<title>旧</title>\n<p>旧正文</p>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	a.xmlEditing = true
	a.xmlStructured = false
	a.xmlEditor.Buffer.Set("<title>新</title>\n<p>新正文</p>\n")
	a.markXMLDirty()
	if !a.saveNow() {
		t.Fatalf("save failed: %v", a.saveErr)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "新正文") {
		t.Fatalf("file = %q", data)
	}
	if !strings.Contains(a.shown, "新正文") {
		t.Fatalf("preview = %q", a.shown)
	}
}

func TestDocxXMLInvalidDoesNotWrite(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "Page.xml")
	original := "<title>旧</title>\n<p>正文</p>\n"
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	a.xmlEditing = true
	a.xmlStructured = false
	a.xmlEditor.Buffer.Set("<p>broken")
	a.markXMLDirty()
	if a.saveNow() {
		t.Fatal("invalid XML was saved")
	}
	data, _ := os.ReadFile(path)
	if string(data) != original {
		t.Fatalf("file changed: %q", data)
	}
	if a.saveErr == "" {
		t.Fatal("no save error")
	}
}

func TestDocxXMLStructuredSave(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "Page.xml")
	src := "<title>原标题</title>\n<properties><property name=\"tags\" type=\"list\"><item>keep</item></property></properties>\n<h1>旧标题</h1>\n<p>旧正文</p>\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	if !a.xmlStructured || a.xmlRich == nil {
		t.Fatal("simple page did not enter structured mode")
	}
	a.xmlEditing = true
	a.xmlRich = richtext.NewDocument(richtext.ParseMarkdown("# 新标题\n\n新正文\n\n- [x] 完成\n"))
	a.markXMLDirty()
	if !a.saveNow() {
		t.Fatalf("save failed: %v", a.saveErr)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	for _, want := range []string{"<title>原标题</title>", `name="tags"`, "<h1>新标题</h1>", "<p>新正文</p>", `<checkbox done="true">完成</checkbox>`} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
	if !strings.Contains(a.shown, "新正文") {
		t.Fatalf("preview = %q", a.shown)
	}
}

// TestDocxXMLStructuredKeepsHrRaw verifies D-5 end to end: a common page with
// a horizontal rule, todos, a quote and a code block enters structured
// editing, the hr stays a retained source block, and saving writes it back
// verbatim instead of dropping it.
func TestDocxXMLStructuredKeepsHrRaw(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "Page.xml")
	src := `<title>示例</title>
<h2>二级标题</h2>
<p>正文 <b>粗</b> 与 <code>代码</code>。</p>
<checkbox done="true">已完成</checkbox>
<checkbox done="false">未完成</checkbox>
<blockquote><p>引用段落。</p></blockquote>
<pre lang="go"><code>fmt.Println(1)</code></pre>
<hr/>`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	a.openPath = path
	if !a.buildRichXML(src) {
		t.Fatal("含 hr/待办/引用/代码的页面应进入结构化编辑")
	}
	if !a.xmlStructured || a.xmlRich == nil {
		t.Fatal("结构化编辑状态未建立")
	}
	if len(a.xmlRaw) != 1 || a.xmlRaw[0].Name != "hr" {
		t.Fatalf("xmlRaw = %+v，期望仅保留 hr 源码块", a.xmlRaw)
	}
	a.kind = library.DocxXML
	a.xmlEditing = true
	text, err := a.xmlCurrentText()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<hr/>", `<checkbox done="true">已完成</checkbox>`, "<blockquote>", `lang="go"`} {
		if !strings.Contains(text, want) {
			t.Errorf("写回丢失 %q:\n%s", want, text)
		}
	}
}

func TestMarkdownSourceSavesExactly(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "Raw.md")
	src := "---\ntitle: Keep\n---\n# Heading\n\n<div data-x=\"1\">HTML</div>\n\n- item\n  - nested\n\n> quote\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	if a.mdEditor == nil {
		t.Fatal("source editor missing")
	}
	a.mdSource = true
	a.mdCodeEditing = true
	a.mdEditor.Buffer.Set(src + "\n<div>tail</div>\n")
	a.markMarkdownDirty()
	if !a.saveNow() {
		t.Fatalf("save failed: %v", a.saveErr)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := src + "\n<div>tail</div>\n"
	if string(data) != want {
		t.Fatalf("source changed:\n%q\nwant\n%q", data, want)
	}
	if a.dirty || a.saveErr != "" {
		t.Fatalf("state dirty=%v err=%q", a.dirty, a.saveErr)
	}
}

func TestMarkdownSourceToggleLeavesFileAlone(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "Note.md")
	src := "# Keep\n\nplain\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	a.toggleMarkdownSource()
	if !a.mdSource || a.mdCodeEditing {
		t.Fatalf("source state = %v/%v", a.mdSource, a.mdCodeEditing)
	}
	data, _ := os.ReadFile(path)
	if string(data) != src {
		t.Fatalf("file changed: %q", data)
	}
	a.toggleMarkdownSource()
	if a.mdSource || a.rt == nil {
		t.Fatalf("return state = %v rt=%v", a.mdSource, a.rt)
	}
}

func TestFindRunes(t *testing.T) {
	text := []rune("Hello 世界 hello")
	if at := findRunes(text, []rune("hello"), 0, true); at != 0 {
		t.Fatalf("first = %d", at)
	}
	if at := findRunes(text, []rune("HELLO"), 1, true); at != 9 {
		t.Fatalf("case = %d", at)
	}
	if at := findRunes(text, []rune("世界"), 0, true); at != 6 {
		t.Fatalf("unicode = %d", at)
	}
	if at := findRunes(text, []rune("hello"), 9, false); at != 9 {
		t.Fatalf("back = %d", at)
	}
	if at := findRunes(text, []rune("missing"), 0, true); at != -1 {
		t.Fatalf("missing = %d", at)
	}
}

func TestRichFindReplace(t *testing.T) {
	a := &app{kind: library.Markdown, editing: true, rt: richtext.NewDocument(richtext.NewText("Hello 世界 hello"))}
	a.findQuery = "世界"
	a.findNext(true)
	anchor, caret := a.rt.Selection()
	if anchor != 6 || caret != 8 {
		t.Fatalf("selection = %d,%d", anchor, caret)
	}
	a.findReplace = "地球"
	a.replaceFind()
	if !strings.Contains(a.rt.Text().String(), "地球") || strings.Contains(a.rt.Text().String(), "世界") {
		t.Fatalf("text = %q", a.rt.Text().String())
	}
}

func TestTreeFollowsRealFolders(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Inbox.md", "# Inbox\n")
	write("Inbox/First.md", "# First\n")
	write("Notes/2026/Plan.xml", "<doc><p>Plan</p></doc>")
	if err := os.MkdirAll(filepath.Join(root, "Empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	if len(a.tree) < 4 {
		t.Fatalf("root tree = %+v", a.tree)
	}
	titles := func() []string {
		var out []string
		for _, r := range a.rows {
			out = append(out, r.title())
		}
		return out
	}
	if got := titles(); !contains(got, "Inbox") || !contains(got, "Empty") || !contains(got, "Notes") {
		t.Fatalf("rows = %v", got)
	}
	a.toggleFolder("Inbox")
	if got := titles(); !contains(got, "First") {
		t.Fatalf("Inbox did not open: %v", got)
	}
	a.toggleFolder("Notes")
	if got := titles(); !contains(got, "2026") {
		t.Fatalf("Notes did not open: %v", got)
	}
	a.toggleFolder("Notes/2026")
	if got := titles(); !contains(got, "Plan") {
		t.Fatalf("2026 did not open: %v", got)
	}
	a.query = "Plan"
	a.filter()
	if got := titles(); len(got) != 3 || got[0] != "Notes" || got[1] != "2026" || got[2] != "Plan" {
		t.Fatalf("filtered rows = %v", got)
	}
	if a.fileCount != 1 {
		t.Fatalf("fileCount = %d", a.fileCount)
	}
}

func contains(values []string, want string) bool {
	for _, v := range values {
		if strings.EqualFold(v, want) {
			return true
		}
	}
	return false
}

func TestNewDocumentRenameAndTrash(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Existing.md"), []byte("# Existing\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	a.newDocument()
	if !a.renameOpen || a.renameName != "未命名.md" {
		t.Fatalf("rename state = %v %q", a.renameOpen, a.renameName)
	}
	created := a.openPath
	if filepath.Base(created) != "未命名.md" {
		t.Fatalf("created = %s", created)
	}
	a.renameName = "Meeting"
	a.applyRename()
	if a.renameOpen || a.openPath != filepath.Join(root, "Meeting.md") {
		t.Fatalf("renamed = %v %s", a.renameOpen, a.openPath)
	}
	if a.title != "Meeting" {
		t.Fatalf("title = %q", a.title)
	}
	if _, err := os.Stat(filepath.Join(root, "Meeting.md")); err != nil {
		t.Fatal(err)
	}
	a.startDelete(&treeNode{name: "Meeting", path: a.openPath, file: library.File{Path: a.openPath}})
	a.applyDelete()
	if _, err := os.Stat(filepath.Join(root, "Meeting.md")); !os.IsNotExist(err) {
		t.Fatalf("file still exists: %v", err)
	}
	if a.openPath != "" {
		t.Fatalf("openPath = %s", a.openPath)
	}
	entries, err := os.ReadDir(filepath.Join(root, ".trash"))
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, e := range entries {
		if e.Name() != "index.json" {
			found++
		}
	}
	if found != 1 {
		t.Fatalf("trash = %v", entries)
	}
	if len(a.trashItems) != 1 || a.trashItems[0].Original != "Meeting.md" {
		t.Fatalf("trash items = %+v", a.trashItems)
	}
}

func TestTrashRestoreAndPurge(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "Inbox"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "Inbox", "Note.md")
	if err := os.WriteFile(path, []byte("# Note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	a.startDelete(&treeNode{name: "Note", path: path, file: library.File{Path: path}})
	a.applyDelete()
	if len(a.trashItems) != 1 {
		t.Fatalf("trash = %+v", a.trashItems)
	}
	if a.trashItems[0].Original != filepath.Join("Inbox", "Note.md") {
		t.Fatalf("original = %q", a.trashItems[0].Original)
	}
	a.openTrash()
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("回收站") || !tt.HasText("Note") {
		t.Fatalf("trash view texts %q", tt.Texts())
	}
	a.restoreTrash(a.trashItems[0])
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("restored file missing: %v", err)
	}
	if len(a.trashItems) != 0 {
		t.Fatalf("trash after restore = %+v", a.trashItems)
	}
	// Delete again, then permanently purge it.
	a.startDelete(&treeNode{name: "Note", path: path, file: library.File{Path: path}})
	a.applyDelete()
	if len(a.trashItems) != 1 {
		t.Fatalf("trash after second delete = %+v", a.trashItems)
	}
	a.askPurge(a.trashItems[0])
	a.applyPurge()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("file still exists after purge: %v", err)
	}
	if len(a.trashItems) != 0 {
		t.Fatalf("trash after purge = %+v", a.trashItems)
	}
	if _, err := os.Stat(filepath.Join(root, ".trash", "index.json")); !os.IsNotExist(err) {
		t.Fatalf("index remains: %v", err)
	}
}

func TestNewFolderRename(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Start.md"), []byte("# Start\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	a.newFolder()
	if !a.renameOpen || !a.renameIsDir {
		t.Fatalf("folder rename state = %v %v", a.renameOpen, a.renameIsDir)
	}
	created := a.renamePath
	if filepath.Base(created) != "新建文件夹" {
		t.Fatalf("created = %s", created)
	}
	a.renameName = "Projects"
	a.applyRename()
	if a.renameOpen {
		t.Fatal("rename dialog still open")
	}
	if _, err := os.Stat(filepath.Join(root, "Projects")); err != nil {
		t.Fatal(err)
	}
	if a.selected < 0 || !a.rows[a.selected].node.dir || a.rows[a.selected].node.name != "Projects" {
		t.Fatalf("selected = %d %+v", a.selected, a.rows)
	}
}

func TestTrashRestoreFolderCollisionAndEmpty(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "Inbox", "Projects")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Plan.md"), []byte("# Plan\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	a.startDelete(&treeNode{name: "Projects", path: dir, dir: true})
	a.applyDelete()
	if len(a.trashItems) != 1 || !a.trashItems[0].Dir {
		t.Fatalf("trash = %+v", a.trashItems)
	}
	// A new folder takes the original name before we restore.
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Keep.md"), []byte("# Keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.restoreTrash(a.trashItems[0])
	if _, err := os.Stat(filepath.Join(dir, "Plan.md")); !os.IsNotExist(err) {
		t.Fatalf("restore overwrote existing folder: %v", err)
	}
	restored := filepath.Join(root, "Inbox", "Projects 2", "Plan.md")
	if _, err := os.Stat(restored); err != nil {
		t.Fatalf("folder restore missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Keep.md")); err != nil {
		t.Fatalf("existing folder changed: %v", err)
	}
	// Delete the restored folder and empty the trash in one go.
	a.startDelete(&treeNode{name: "Projects 2", path: filepath.Join(root, "Inbox", "Projects 2"), dir: true})
	a.applyDelete()
	if len(a.trashItems) != 1 {
		t.Fatalf("trash before empty = %+v", a.trashItems)
	}
	a.askPurgeAll()
	a.applyPurge()
	if len(a.trashItems) != 0 {
		t.Fatalf("trash after empty = %+v", a.trashItems)
	}
	if entries, err := os.ReadDir(filepath.Join(root, ".trash")); err != nil || len(entries) != 0 {
		t.Fatalf("trash dir after empty = %v %v", entries, err)
	}
}

func TestLibrarySearchFindsTitlesAndBodies(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "One.md"), []byte("# One\n\nalpha beta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Two.xml"), []byte("<doc><p>alpha in xml</p></doc>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Other.md"), []byte("# Other\n\nzzz\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	a.query = "alpha"
	a.search()
	if len(a.searchHits) != 2 {
		t.Fatalf("hits = %+v", a.searchHits)
	}
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("2 个结果") || !tt.HasText("alpha") {
		t.Fatalf("search texts %q", tt.Texts())
	}
	a.query = "beta"
	a.queryChanged()
	if len(a.searchHits) != 1 || a.searchHits[0].File.Name != "One.md" {
		t.Fatalf("beta hits = %+v", a.searchHits)
	}
	a.query = "Two"
	a.queryChanged()
	if len(a.searchHits) != 1 || a.searchHits[0].File.Name != "Two.xml" {
		t.Fatalf("title hits = %+v", a.searchHits)
	}
	a.query = "   "
	a.queryChanged()
	if a.searching() || len(a.searchHits) != 0 {
		t.Fatalf("blank query still searching: %q %+v", a.query, a.searchHits)
	}
}

func TestSearchOpensSelectedResult(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "One.md"), []byte("# One\n\nalpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Two.md"), []byte("# Two\n\nalpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	a.query = "alpha"
	a.search()
	a.searchSelected = 1
	a.openSearchSelected()
	if filepath.Base(a.openPath) != a.searchHits[1].File.Name {
		t.Fatalf("opened %s, want %s", a.openPath, a.searchHits[1].File.Name)
	}
}

func TestOutlineAndBacklinks(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Index.md"), []byte("# Index\n\nSee [[Plan]] and [[Notes/Plan|plan]].\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := filepath.Join(root, "Notes", "Plan.md")
	if err := os.MkdirAll(filepath.Dir(plan), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plan, []byte("# Plan\n\n## 2026\n\n### Q1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	var planFile library.File
	for _, f := range a.lib.Files {
		if f.Path == plan {
			planFile = f
		}
	}
	a.open(planFile)
	items := a.outlineItems()
	if len(items) != 3 || items[0].Text != "Plan" || items[1].Text != "2026" || items[2].Text != "Q1" {
		t.Fatalf("outline = %+v", items)
	}
	if len(a.backlinks) != 1 || a.backlinks[0].File.Name != "Index.md" {
		t.Fatalf("backlinks = %+v", a.backlinks)
	}
	a.outlineOpen = true
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("大纲") || !tt.HasText("2026") || !tt.HasText("反向链接") || !tt.HasText("Index") {
		t.Fatalf("outline texts %q", tt.Texts())
	}
	// Reading mode has no rich editor to scroll, so the outline opens the
	// source at the heading.
	a.jumpToOutline(items[1])
	if !a.mdSource || a.editing || a.mdCodeEditing {
		t.Fatalf("jump state = source %v editing %v code %v", a.mdSource, a.editing, a.mdCodeEditing)
	}
	a.open(a.backlinks[0].File)
	if filepath.Base(a.openPath) != "Index.md" {
		t.Fatalf("backlink opened %s", a.openPath)
	}
}

func TestXmlOutline(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "Today.xml")
	if err := os.WriteFile(path, []byte("<doc><h1>Title</h1><p>Body</p><h2>Sub</h2></doc>"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	items := a.outlineItems()
	if len(items) != 2 || items[0].Text != "Title" || items[1].Text != "Sub" {
		t.Fatalf("xml outline = %+v", items)
	}
}

func TestInsertTableAddsBlockAfterText(t *testing.T) {
	a := &app{kind: library.Markdown, editing: true, rt: richtext.NewDocument(richtext.NewText("# 标题\n\n正文"))}
	a.insertTable()
	md := a.rt.Text().Markdown()
	if !strings.Contains(md, "| 列 1 | 列 2 | 列 3 |") {
		t.Fatalf("table missing: %q", md)
	}
	if strings.Index(md, "标题") < 0 || strings.Index(md, "标题") > strings.Index(md, "列 1") {
		t.Fatalf("table replaced the note: %q", md)
	}
	if a.dirty {
		t.Fatal("insertTable without a path marked the page dirty")
	}
}

func TestTabsAddAndRemove(t *testing.T) {
	a := &app{}
	a.addTab("/a.md")
	a.addTab("/b.md")
	a.addTab("/a.md")
	if len(a.tabs) != 2 || a.tabs[0] != "/a.md" || a.tabs[1] != "/b.md" {
		t.Fatalf("tabs = %q", a.tabs)
	}
	a.removeTab("/a.md")
	if len(a.tabs) != 1 || a.tabs[0] != "/b.md" {
		t.Fatalf("tabs after remove = %q", a.tabs)
	}
}

func TestLocalImagePath(t *testing.T) {
	a := &app{}
	dir := t.TempDir()
	path, ok := a.localImagePath(filepath.Join(dir, "note.md"), ".assets/cat.png")
	if !ok || path != filepath.Join(dir, ".assets", "cat.png") {
		t.Fatalf("relative path = %q, %v", path, ok)
	}
	if _, ok := a.localImagePath(filepath.Join(dir, "note.md"), "https://example.com/a.png"); ok {
		t.Fatal("remote URL resolved as a local file")
	}
}

func TestOpenDataTableGrid(t *testing.T) {
	root := t.TempDir()
	src := "项目,预算,完成\n\"首页, 改版\",12,true\n"
	path := filepath.Join(root, "项目清单.csv")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	if a.kind != library.DataTable || a.dt == nil {
		t.Fatalf("kind = %v, dt = %v", a.kind, a.dt)
	}
	tt := ui.NewTester(a.view, 1120, 760)
	for _, want := range []string{"项目", "预算", "完成", "增行", "字段…"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q: %q", want, tt.Texts())
		}
	}
	a.dtFieldsOpen = true
	tt = ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("字段管理") {
		t.Fatalf("fields modal missing: %q", tt.Texts())
	}
}

func TestDataTableSaveWritesCSV(t *testing.T) {
	root := t.TempDir()
	src := "项目,预算\n\"首页, 改版\",12\n"
	path := filepath.Join(root, "项目清单.csv")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	if a.kind != library.DataTable {
		t.Fatalf("kind = %v", a.kind)
	}
	if err := a.dt.SetCell(0, 1, "13"); err != nil {
		t.Fatal(err)
	}
	a.markDirty()
	if !a.saveNow() {
		t.Fatalf("save failed: %v", a.saveErr)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if !strings.Contains(got, `"首页, 改版"`) || !strings.Contains(got, "13") {
		t.Fatalf("CSV write = %q", got)
	}
}
