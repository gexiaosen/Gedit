package export

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMarkdownToHTMLStructure(t *testing.T) {
	html := MarkdownToHTML("# 标题\n\n正文", "我的 文档")
	if !strings.HasPrefix(html, "<!doctype html>") {
		t.Fatalf("missing doctype: %q", html[:40])
	}
	for _, want := range []string{
		`<meta charset="utf-8">`,
		`max-width: 720px`,
		`<title>我的 文档</title>`,
		`<main>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in HTML", want)
		}
	}
	// The document must carry no external JavaScript or CSS dependency;
	// inline links in the Markdown body are allowed.
	for _, banned := range []string{"<script src", "<link rel", "stylesheet", ".js\"", ".css\""} {
		if strings.Contains(html, banned) {
			t.Fatalf("external dependency %q in standalone HTML", banned)
		}
	}
}

// TestRenderHTMLStripsFrontMatter reproduces the export defect: in the
// standalone HTML (and the PDF that renders through it) the front matter must
// not render as body text, and its title becomes the document title.
func TestRenderHTMLStripsFrontMatterAndUsesTitle(t *testing.T) {
	root := t.TempDir()
	src := "---\ntitle: 网页标题\ntags: [工作]\naliases: [别名]\n---\n# 正文章节\n\n正文段落。\n"
	mustWrite(t, filepath.Join(root, "note.md"), src)

	html, err := RenderHTML(root, "note.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, leaked := range []string{"---", "tags:", "工作", "aliases:", "别名"} {
		if strings.Contains(html, leaked) {
			t.Errorf("front matter 被当作正文渲染 (%q):\n%s", leaked, html)
		}
	}
	if !strings.Contains(html, "<title>网页标题</title>") {
		t.Errorf("front matter title 未用作文档标题:\n%s", html)
	}
	for _, want := range []string{"正文章节", "正文段落"} {
		if !strings.Contains(html, want) {
			t.Errorf("正文丢失 %q:\n%s", want, html)
		}
	}
}

// TestMarkdownToHTMLStripsLeadingFrontMatter guards the direct renderer: a
// caller passing source that still carries its front matter must not see the
// YAML block rendered as paragraphs.
func TestMarkdownToHTMLStripsLeadingFrontMatter(t *testing.T) {
	html := MarkdownToHTML("---\ntitle: T\ntags: [a]\n---\n正文", "T")
	for _, leaked := range []string{"---", "tags:", "[a]"} {
		if strings.Contains(html, leaked) {
			t.Errorf("front matter 进入 HTML 正文 (%q):\n%s", leaked, html)
		}
	}
	if !strings.Contains(html, "正文") {
		t.Errorf("正文丢失:\n%s", html)
	}
}

func TestMarkdownToHTMLBlocks(t *testing.T) {
	cases := []struct {
		name  string
		src   string
		title string
		want  []string
	}{
		{"heading", "# 一级标题", "", []string{"<h1>一级标题</h1>"}},
		{"heading h3", "### 三级", "", []string{"<h3>三级</h3>"}},
		{"paragraph", "这是一段正文。", "", []string{"<p>这是一段正文。</p>"}},
		{"bold", "这是 **粗体** 字", "", []string{"<strong>粗体</strong>"}},
		{"italic", "这是 *斜体* 字", "", []string{"<em>斜体</em>"}},
		{"strikethrough", "这是 ~~删除线~~", "", []string{"<del>删除线</del>"}},
		{"inline code", "行内 `fmt.Println` 代码", "", []string{"<code>fmt.Println</code>"}},
		{"link", "[站点](https://example.com)", "", []string{
			`<a href="https://example.com">站点</a>`,
		}},
		{"image", "![示意图](.assets/fig.png)", "", []string{
			`<img src=".assets/fig.png" alt="示意图">`,
		}},
		{"quote", "> 一段引用", "", []string{
			"<blockquote><p>一段引用</p></blockquote>",
		}},
		{"unordered", "- 苹果\n- 香蕉", "", []string{
			"<ul><li>苹果</li><li>香蕉</li></ul>",
		}},
		{"ordered", "1. 第一步\n2. 第二步", "", []string{
			"<ol><li>第一步</li><li>第二步</li></ol>",
		}},
		{"nested list", "- 父项\n  - 子项\n- 平级", "", []string{
			"<ul><li>父项<ul><li>子项</li></ul></li><li>平级</li></ul>",
		}},
		{"task list", "- [x] 已完成\n- [ ] 待办", "", []string{
			`<li class="task"><input type="checkbox" disabled checked> 已完成</li>`,
			`<li class="task"><input type="checkbox" disabled> 待办</li>`,
		}},
		{"code block", "```go\nfunc main() {}\n```", "", []string{
			`<pre><code class="language-go">func main() {}</code></pre>`,
			`<div class="code-lang">go</div>`,
		}},
		{"table", "| A | B |\n| --- | --- |\n| 1 | 2 |", "", []string{
			"<table><thead><tr><th>A</th><th>B</th></tr></thead><tbody><tr><td>1</td><td>2</td></tr></tbody></table>",
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := MarkdownToHTML(tc.src, tc.title)
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Fatalf("HTML = %q\nmissing %q", out, want)
				}
			}
		})
	}
}

func TestMarkdownToHTMLEscape(t *testing.T) {
	src := `标签 <script>alert("x")</script> 与实体 a & b 以及 <c>`
	out := MarkdownToHTML(src, "<转义>&\"标题\"")
	for _, want := range []string{
		"&lt;script&gt;",
		"&lt;c&gt;",
		"a &amp; b",
		`&lt;转义&gt;&amp;&#34;标题&#34;`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("escaped output %q missing %q", out, want)
		}
	}
	if strings.Contains(out, "<script>alert") {
		t.Fatalf("raw script tag survived escaping: %q", out)
	}
	// Attribute values are escaped too: a dangerous URL stays inert text.
	link := MarkdownToHTML(`[x](javascript:alert(1))`, "")
	if !strings.Contains(link, `href="javascript:alert(1)"`) {
		t.Fatalf("link attribute not preserved/escaped: %q", link)
	}
}

func TestExportMarkdownKeepsFrontMatterAndNormalizesBody(t *testing.T) {
	root := t.TempDir()
	src := "---\ntitle: 我的文档\ntags: [a]\ndraft: true\n---\n# 标题\n\n\n正文  \n\n\n第二段\n"
	rel := "note.md"
	if err := os.WriteFile(filepath.Join(root, rel), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out", "note.md")
	if err := ExportMarkdown(root, rel, out); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	for _, want := range []string{"title: 我的文档", "tags: [a]", "draft: true", "# 标题"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in:\n%s", want, s)
		}
	}
	if strings.Contains(s, "正文  ") {
		t.Fatalf("trailing space kept:\n%s", s)
	}
	if strings.Contains(s, "\n\n\n") {
		t.Fatalf("blank lines not collapsed:\n%s", s)
	}
	if again := NormalizeMarkdown(s); again != s {
		t.Fatalf("normalize not idempotent:\n%q\n%q", s, again)
	}
}

func TestExportMarkdownXMLPreservesUnknownBlock(t *testing.T) {
	root := t.TempDir()
	src := "<title>页</title>\n<p>正文</p>\n<aside>未支持的内容</aside>\n"
	rel := "page.xml"
	if err := os.WriteFile(filepath.Join(root, rel), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out", "page.md")
	if err := ExportMarkdown(root, rel, out); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(out)
	s := string(got)
	for _, want := range []string{"# 页", "正文", "gedit:unsupported", "<aside>未支持的内容</aside>"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in:\n%s", want, s)
		}
	}
}

func TestNormalizeMarkdownNoFrontMatter(t *testing.T) {
	got := NormalizeMarkdown("  \n# A\n\n\nB  \n")
	if want := "# A\n\nB\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestExportMarkdownRoundTripKeepsFrontMatterAndLinks(t *testing.T) {
	root := t.TempDir()
	src := "---\ntitle: 我的文档\ntags: [工作, 日记]\naliases: [别名]\nicon: 🌿\ncover: .assets/cover.png\nupdated: 2026-01-01\n---\n# 标题\n\n正文引用 [[另一篇]] 与 [[缺失页面#章节]]。\n"
	rel := "note.md"
	if err := os.WriteFile(filepath.Join(root, rel), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "note.md")
	if err := ExportMarkdown(root, rel, out); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	for _, want := range []string{
		"title: 我的文档", "tags: [工作, 日记]", "aliases: [别名]",
		"icon: 🌿", "cover: .assets/cover.png", "updated: 2026-01-01",
		"[[另一篇]]", "[[缺失页面#章节]]", "# 标题",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q after round trip:\n%s", want, s)
		}
	}
	// Normalization must be idempotent, so importing the exported file again
	// cannot drop or reorder the front matter.
	again := NormalizeMarkdown(s)
	if again != s {
		t.Fatalf("re-export changed the document:\n--- first ---\n%s\n--- again ---\n%s", s, again)
	}
}

func TestImportMarkdown(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	mustWrite(t, filepath.Join(src, "readme.md"), "# 索引\n")
	mustWrite(t, filepath.Join(src, "guide", "start.md"), "# 上手\n")
	mustWrite(t, filepath.Join(src, "doc.xml"), "<title>文档</title><p>正文</p>\n")
	mustWrite(t, filepath.Join(src, "pic.md"), "![](.assets/img.png)\n")
	mustWrite(t, filepath.Join(src, ".assets", "img.png"), "PNG")
	mustWrite(t, filepath.Join(src, "data.json"), "{}")
	mustWrite(t, filepath.Join(src, ".secret", "hidden.md"), "# 隐藏\n")

	// A pre-existing destination file must survive; the incoming copy is renamed.
	mustWrite(t, filepath.Join(dst, "readme.md"), "existing")

	rep, err := ImportMarkdown(src, dst)
	if err != nil {
		t.Fatal(err)
	}

	// Nested directory structure preserved, notes and XML copied raw.
	checkExists(t, filepath.Join(dst, "guide", "start.md"))
	xml, err := os.ReadFile(filepath.Join(dst, "doc.xml"))
	if err != nil || string(xml) != "<title>文档</title><p>正文</p>\n" {
		t.Fatalf("xml not copied raw: %q, %v", xml, err)
	}

	// The .assets directory traveled with the note.
	checkExists(t, filepath.Join(dst, ".assets", "img.png"))

	// Existing file untouched; collision renamed to "readme 2.md".
	if got := mustRead(t, filepath.Join(dst, "readme.md")); got != "existing" {
		t.Fatalf("existing file overwritten: %q", got)
	}
	checkExists(t, filepath.Join(dst, "readme 2.md"))

	// Hidden directory and unsupported extension skipped and reported.
	if _, err := os.Stat(filepath.Join(dst, ".secret")); !os.IsNotExist(err) {
		t.Fatal("hidden directory was copied")
	}
	var skipped []string
	for _, s := range rep.Skipped {
		skipped = append(skipped, filepath.ToSlash(s))
	}
	for _, want := range []string{"data.json", ".secret"} {
		if !contains(skipped, want) {
			t.Fatalf("Skipped = %v, want %q", skipped, want)
		}
	}
	if contains(rep.Files, "data.json") || contains(rep.Files, ".secret/hidden.md") {
		t.Fatalf("Files = %v, unsupported entries copied", rep.Files)
	}
}

func TestImportMarkdownCollisionChain(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	mustWrite(t, filepath.Join(src, "note.md"), "src")
	mustWrite(t, filepath.Join(dst, "note.md"), "1")
	mustWrite(t, filepath.Join(dst, "note 2.md"), "2")

	if _, err := ImportMarkdown(src, dst); err != nil {
		t.Fatal(err)
	}
	if got := mustRead(t, filepath.Join(dst, "note.md")); got != "1" {
		t.Fatalf("note.md changed: %q", got)
	}
	if got := mustRead(t, filepath.Join(dst, "note 2.md")); got != "2" {
		t.Fatalf("note 2.md changed: %q", got)
	}
	if got := mustRead(t, filepath.Join(dst, "note 3.md")); got != "src" {
		t.Fatalf("note 3.md = %q, want src", got)
	}
}

func TestExportHTML(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(t.TempDir(), "export", "page.html")
	mustWrite(t, filepath.Join(root, "page.md"), "# 你好\n\n正文 **加粗**。\n")

	if err := ExportHTML(root, "page.md", out); err != nil {
		t.Fatal(err)
	}
	html := mustRead(t, out)
	for _, want := range []string{
		"<!doctype html>",
		"<h1>你好</h1>",
		"<title>你好</title>",
		"<strong>加粗</strong>",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("exported HTML missing %q", want)
		}
	}

	// DocxXML goes through docxml.ToMarkdown before conversion.
	xmlOut := filepath.Join(t.TempDir(), "doc.html")
	mustWrite(t, filepath.Join(root, "doc.xml"), "<title>XML 文档</title><p>XML 正文</p>\n")
	if err := ExportHTML(root, "doc.xml", xmlOut); err != nil {
		t.Fatal(err)
	}
	xmlHTML := mustRead(t, xmlOut)
	if !strings.Contains(xmlHTML, "<title>XML 文档</title>") || !strings.Contains(xmlHTML, "XML 正文") {
		t.Fatalf("xml export = %q", xmlHTML)
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func checkExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected %s: %v", path, err)
	}
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if filepath.ToSlash(s) == want {
			return true
		}
	}
	return false
}
