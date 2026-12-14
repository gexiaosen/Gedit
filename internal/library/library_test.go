package library

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScanListsSupportedDocumentsAndSkipsInternalDirs(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Inbox.md", "# Inbox\n")
	write("notes/Today.xml", "<doc/>\n")
	write("notes/.hidden.md", "hidden\n")
	write(".assets/image.png", "not an image, but skipped\n")
	write("node_modules/pkg/readme.md", "dependency\n")
	write("sketch.excalidraw", "{}\n")
	write("ignore.txt", "ignore\n")

	res, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := len(res.Files), 3; got != want {
		t.Fatalf("got %d files, want %d: %+v", got, want, res.Files)
	}
	if res.Files[0].Rel != "Inbox.md" || res.Files[0].Kind != Markdown {
		t.Errorf("first file = %+v", res.Files[0])
	}
	if res.Files[1].Rel != "notes/Today.xml" || res.Files[1].Kind != DocxXML {
		t.Errorf("second file = %+v", res.Files[1])
	}
	if res.Files[2].Rel != "sketch.excalidraw" || res.Files[2].Kind != Unsupported {
		t.Errorf("third file = %+v", res.Files[2])
	}
}

func TestScanReadsFrontMatterAliases(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Plan.md", "---\naliases: [方案, 计划]\ntags: [工作]\n---\n# Plan\n")
	write("Empty.xml", "<doc/>")

	res, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 2 {
		t.Fatalf("files = %+v", res.Files)
	}
	var plan *File
	for i := range res.Files {
		if res.Files[i].Rel == "Plan.md" {
			plan = &res.Files[i]
		}
	}
	if plan == nil {
		t.Fatal("Plan.md not scanned")
	}
	if len(plan.Aliases) != 2 || plan.Aliases[0] != "方案" || plan.Aliases[1] != "计划" {
		t.Fatalf("aliases = %v, 期望 [方案 计划]", plan.Aliases)
	}
}

func TestFilter(t *testing.T) {
	files := []File{
		{Rel: "Inbox.md", Title: "Inbox"},
		{Rel: "notes/Daily.md", Title: "Daily"},
		{Rel: "notes/Today.xml", Title: "Today"},
	}
	if got := len(Filter(files, "  daily ")); got != 1 {
		t.Fatalf("filter daily = %d files", got)
	}
	if got := len(Filter(files, "notes/")); got != 2 {
		t.Fatalf("filter notes/ = %d files", got)
	}
	if got := len(Filter(files, "")); got != 3 {
		t.Fatalf("empty filter = %d files", got)
	}
}

func TestScanListsRealFoldersIncludingEmptyOnes(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "Notes", "2026"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "Empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Notes", "2026", "Plan.md"), []byte("# Plan\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := len(res.Folders), 3; got != want {
		t.Fatalf("folders = %d, want %d: %+v", got, want, res.Folders)
	}
	if res.Folders[0].Rel != "Empty" || res.Folders[1].Rel != "Notes" || res.Folders[2].Rel != "Notes/2026" {
		t.Fatalf("folder order = %+v", res.Folders)
	}
	if res.Folders[2].Depth != 2 || res.Folders[2].Name != "2026" {
		t.Fatalf("nested folder = %+v", res.Folders[2])
	}
}

func writeTestFile(tb testing.TB, root, rel, text string) {
	tb.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		tb.Fatal(err)
	}
}

func TestScanTitleExtraction(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "Front.md", "---\ntitle: 方案标题\naliases: [方案, 计划]\n---\n# 正文标题\n")
	writeTestFile(t, root, "Heading.md", "# 笔记标题\n正文\n")
	writeTestFile(t, root, "Plain.md", "正文没有标题\n")
	writeTestFile(t, root, "Broken.md", "---\ntitle: [未闭合\n# 坏标题\n正文\n")
	writeTestFile(t, root, "Fence.md", "# 外面\n```\n# 代码里的标题\n```\n")
	writeTestFile(t, root, "Doc.xml", "<title>XML 标题</title><p>x</p>")
	writeTestFile(t, root, "Plain.xml", "<doc/>")

	res, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	byRel := map[string]File{}
	for _, f := range res.Files {
		byRel[f.Rel] = f
	}
	checks := map[string]string{
		"Front.md":   "方案标题",
		"Heading.md": "笔记标题",
		"Plain.md":   "Plain",
		"Broken.md":  "坏标题",
		"Fence.md":   "外面",
		"Doc.xml":    "XML 标题",
		"Plain.xml":  "Plain",
	}
	for rel, want := range checks {
		if got := byRel[rel].Title; got != want {
			t.Errorf("%s Title = %q, 期望 %q", rel, got, want)
		}
	}
	if aliases := byRel["Front.md"].Aliases; len(aliases) != 2 || aliases[0] != "方案" {
		t.Errorf("Front.md aliases = %v, 期望 [方案 计划]", aliases)
	}
}

func TestScanOneThousandFilesStaysFast(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 1000; i++ {
		rel := fmt.Sprintf("docs/%04d.md", i)
		body := "---\ntags: [验收]\n---\n# 标题 " + fmt.Sprint(i) + "\n\n" + strings.Repeat("正文片段。", 16) + "\n"
		if i%2 == 0 {
			rel = fmt.Sprintf("docs/%04d.xml", i)
			body = "<title>标题 " + fmt.Sprint(i) + "</title>\n<p>" + strings.Repeat("正文片段。", 16) + "</p>\n"
		}
		writeTestFile(t, root, rel, body)
	}
	start := time.Now()
	res, err := Scan(root)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 1000 {
		t.Fatalf("files = %d, 期望 1000", len(res.Files))
	}
	if elapsed > 2*time.Second {
		t.Errorf("扫描 1000 文件耗时 %v, 期望低于 2 秒", elapsed)
	}
}

func BenchmarkScanLibrary(b *testing.B) {
	root := b.TempDir()
	for i := 0; i < 500; i++ {
		writeTestFile(b, root, fmt.Sprintf("docs/%04d.md", i),
			"---\ntags: [验收]\naliases: [别名]\n---\n# 标题 "+fmt.Sprint(i)+"\n\n"+strings.Repeat("正文片段。", 8)+"\n")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Scan(root); err != nil {
			b.Fatal(err)
		}
	}
}
