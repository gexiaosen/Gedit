package htmlpaste

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sampleHTML(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "sample.html"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestMarkdownKeepsStructure(t *testing.T) {
	md, st := Markdown(sampleHTML(t))

	want := []string{
		"## 粘贴标题",
		"**加粗**",
		"*斜体*",
		"~~删除线~~",
		"`行内代码`",
		"[链接](https://example.com)",
		"- 第一项",
		"> 引用段落",
		"```go",
		"fmt.Println(\"hi\")",
		"| 列A | 列B |",
		"![图片](pic.png)",
	}
	for _, w := range want {
		if !strings.Contains(md, w) {
			t.Errorf("Markdown missing %q:\n%s", w, md)
		}
	}
	if st.Headings != 1 || st.Lists != 1 || st.Quotes != 1 || st.CodeBlocks != 1 || st.Tables != 1 || st.Links != 1 {
		t.Errorf("stats = %+v", st)
	}
	if len(st.Limitations) == 0 {
		t.Error("Markdown should list its limitations")
	}
}

func TestDocxXMLKeepsBlocksAndDropsColorImage(t *testing.T) {
	xml, st := DocxXML(sampleHTML(t))

	want := []string{
		"<h2>粘贴标题</h2>",
		"<b>加粗</b>",
		"<em>斜体</em>",
		"<s>删除线</s>",
		"<code>行内代码</code>",
		`<a href="https://example.com">链接</a>`,
		"<ul><li>第一项",
		"<blockquote><p>引用段落</p></blockquote>",
		"<pre><code>fmt.Println(\"hi\")</code></pre>",
		"<table><thead><tr><th>列A</th><th>列B</th></tr></thead>",
		"<td>1</td><td>2</td>",
	}
	for _, w := range want {
		if !strings.Contains(xml, w) {
			t.Errorf("DocxXML missing %q:\n%s", w, xml)
		}
	}
	if strings.Contains(xml, "<img") || strings.Contains(xml, "color:") {
		t.Errorf("image and color should not enter the XML fragment:\n%s", xml)
	}
	if st.Headings != 1 || st.Tables != 1 {
		t.Errorf("stats = %+v", st)
	}
	if len(st.Limitations) == 0 {
		t.Error("DocxXML should list its limitations")
	}
}

func TestRichtextReturnsModelTextAndLimitations(t *testing.T) {
	text, st := Richtext(sampleHTML(t))
	if text.String() == "" {
		t.Error("richtext parsed empty text")
	}
	if len(st.Limitations) != 3 {
		t.Errorf("richtext limitations = %v", st.Limitations)
	}
}

func TestMarkdownEmptyInputIsSafe(t *testing.T) {
	if md, st := Markdown("<p></p>"); md != "" || st.Headings != 0 {
		t.Errorf("empty paste = %q %+v", md, st)
	}
	if xml, _ := DocxXML("<p></p>"); xml != "" {
		t.Errorf("empty XML paste = %q", xml)
	}
}
