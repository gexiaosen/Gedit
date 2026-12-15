package docxml

import (
	"strings"
	"testing"
)

func TestToMarkdownCommonBlocks(t *testing.T) {
	src := `<title>我的 <b>文档</b></title>
<h2>标题</h2>
<p>正文 <b>粗体</b> <em>斜体</em> <a href="https://example.com">链接</a><br/>下一行</p>
<ul><li>一<ul><li>一.一</li></ul></li><li>二</li></ul>
<ol><li>三</li><li>四</li></ol>
<checkbox done="true">完成</checkbox><checkbox done="false">未完成<checkbox done="false">子任务</checkbox></checkbox>
<blockquote><p>引用</p></blockquote>
<pre lang="go"><code>func main() {
	println("hi")
}</code></pre>
<hr/>
<callout emoji="💡"><p>提示</p></callout>
<img path=".assets/a.png" caption="图"/>
<table caption="表"><thead><tr><th><p>A</p></th><th><p>B</p></th></tr></thead><tbody><tr><td><p>1</p></td><td><p>2</p></td></tr></tbody></table>
<whiteboard type="excalidraw" height="300">{"elements":[]}</whiteboard>`
	view, err := ToMarkdown(src)
	if err != nil {
		t.Fatal(err)
	}
	if view.Title != "我的 文档" {
		t.Fatalf("title = %q", view.Title)
	}
	for _, want := range []string{
		"## 标题",
		"**粗体**", "*斜体*", "[链接](https://example.com)",
		"- 一", "  - 一.一", "- 二",
		"1. 三", "1. 四",
		"- [x] 完成", "- [ ] 未完成", "  - [ ] 子任务",
		"> 引用",
		"```go", "func main()",
		"---",
		"> 提示",
		"![图](.assets/a.png \"图\")",
		"| A | B |", "| 1 | 2 |",
		"画板未实现",
	} {
		if !strings.Contains(view.Markdown, want) {
			t.Errorf("markdown missing %q:\n%s", want, view.Markdown)
		}
	}
}

func TestToMarkdownUnknownBlockKeptVerbatim(t *testing.T) {
	src := "<p>正文</p>\n<aside data-x=\"1\">未支持 <b>内容</b></aside>\n"
	view, err := ToMarkdown(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(view.Markdown, "gedit:unsupported: <aside>") {
		t.Fatalf("missing placeholder:\n%s", view.Markdown)
	}
	if !strings.Contains(view.Markdown, "<aside data-x=\"1\">未支持 <b>内容</b></aside>") {
		t.Fatalf("raw block lost:\n%s", view.Markdown)
	}
}

func TestToMarkdownEmpty(t *testing.T) {
	if _, err := ToMarkdown(""); err == nil {
		t.Fatal("expected an error for empty XML")
	}
}
