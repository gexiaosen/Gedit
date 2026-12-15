package docxml

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readSpecialFixture(t *testing.T) string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("testdata", "special-blocks.xml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(src)
}

// TestSpecialBlocksByteRoundTrip parses the special-blocks fixture, partitions
// it into the rich model and retained source blocks, writes it back, and
// requires the result to be byte for byte equal. Blocks the editor cannot
// model (the alias doc-link with an unknown attribute, the footnote/latex
// paragraph, aside) stay raw in place; the recognized passthrough blocks
// (sub-page-list, toc, math) are retained the same way.
func TestSpecialBlocksByteRoundTrip(t *testing.T) {
	page := readSpecialFixture(t)

	rich, err := ToRichPage(page)
	if err != nil {
		t.Fatal(err)
	}
	out, err := FromRichTextRaw(rich.Text, rich.TitleXML, rich.PropertiesXML, rich.PreLangs, rich.PreMetas, rich.Raw, rich.Extras)
	if err != nil {
		t.Fatal(err)
	}
	if out != page {
		t.Fatalf("round trip mismatch:\n--- source ---\n%s\n--- output ---\n%s", page, out)
	}

	// A second pass stays stable: write back, read back, write back again.
	rich2, err := ToRichPage(out)
	if err != nil {
		t.Fatal(err)
	}
	out2, err := FromRichTextRaw(rich2.Text, rich2.TitleXML, rich2.PropertiesXML, rich2.PreLangs, rich2.PreMetas, rich2.Raw, rich2.Extras)
	if err != nil {
		t.Fatal(err)
	}
	if out2 != out {
		t.Fatalf("second pass mismatch:\n--- pass 1 ---\n%s\n--- pass 2 ---\n%s", out, out2)
	}

	raw := map[string]string{}
	for _, rb := range rich.Raw {
		raw[rb.Name] = rb.XML
	}
	// An unknown attribute on a retained element survives untouched.
	if got := raw["doc-link"]; !strings.Contains(got, `custom="保留"`) {
		t.Errorf("doc-link unknown attribute lost:\n%s", got)
	}
	for _, want := range []string{"sub-page-list", "toc", "math", "aside", "doc-link"} {
		if _, ok := raw[want]; !ok {
			t.Errorf("block <%s> was not retained as raw source", want)
		}
	}
}

func TestDocLinksParsed(t *testing.T) {
	src := `<p>x</p>` +
		`<cite type="doc" href="a/b.xml" file-type="docx">B 页</cite>` +
		`<cite type="doc" doc-id="id-123">ID 页</cite>` +
		`<doc-link href="c.md">C 页</doc-link>` +
		`<cite type="user" href="u">用户</cite>` +
		`<a href="https://example.com">普通链接</a>`
	got := DocLinks(src, "")
	want := []DocLink{
		{Target: "a/b.xml", Title: "B 页", Rel: "a/b.xml", ByID: false},
		{Target: "id-123", Title: "ID 页", Rel: "", ByID: true},
		{Target: "c.md", Title: "C 页", Rel: "c.md", ByID: false},
	}
	if len(got) != len(want) {
		t.Fatalf("DocLinks = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("DocLinks[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// TestSpecialBlocksExportDegradation checks the Markdown export keeps the
// content: a document link degrades to a [[wiki link]], the footnote keeps
// its reference, and math keeps its source in a code span/fence. The reading
// view instead keeps an internal clickable destination.
func TestSpecialBlocksExportDegradation(t *testing.T) {
	page := readSpecialFixture(t)

	export, err := ToMarkdownExport(page)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"[[嵌套文档]]",
		"[[北京笔记]]",
		"[^n1]",
		"x^2 + y^2 = z^2",
		"e^{i\\pi} + 1 = 0",
		"gedit:unsupported: <aside>",
		"gedit:sub-page-list",
		"gedit:toc",
	} {
		if !strings.Contains(export.Markdown, want) {
			t.Errorf("export markdown missing %q:\n%s", want, export.Markdown)
		}
	}

	reading, err := ToMarkdown(page)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"gedit-doc://",
		"子目录/嵌套.xml",
		"北京笔记.md",
		"嵌套文档",
	} {
		if !strings.Contains(reading.Markdown, want) {
			t.Errorf("reading markdown missing %q:\n%s", want, reading.Markdown)
		}
	}
}
