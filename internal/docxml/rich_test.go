package docxml

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

func TestRichRoundTripSimple(t *testing.T) {
	src := `<title>标题</title>
<properties><property name="tags" type="list"><item>a</item><item>b</item></property></properties>
<h1>一级</h1>
<p>正文 <b>粗</b> <em>斜</em> <a href="https://a.com">链接</a></p>
<ul><li>一<ul><li>一.一</li></ul></li></ul>
<ol><li>三</li></ol>
<checkbox done="true">完成</checkbox>
<blockquote><p>引用</p></blockquote>
<pre lang="go"><code>a := 1
b := 2</code></pre>`
	r, err := ToRichText(src)
	if err != nil {
		t.Fatal(err)
	}
	// The walk itself checks that the rich text was built.
	for _, p := range r.Text.Paragraphs() {
		_ = p
	}
	out, err := FromRichText(r.Text, r.TitleXML, r.PropertiesXML, r.PreLangs)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<h1>一级</h1>", "<b>粗</b>", "<em>斜</em>", `<a href="https://a.com">链接</a>`, `<ul>`, `<li>一`, `lang="go"`, "a := 1", "b := 2", `<checkbox done="true">完成</checkbox>`, "<blockquote>"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}
func TestRichRejectsUnsupported(t *testing.T) {
	for _, src := range []string{
		`<table><tbody><tr><td><p>x</p></td></tr></tbody></table>`,
		`<img path=".assets/a.png" height="200"/>`,
		`<p><span text-color="#ff0000">x</span></p>`,
		`<callout scheme="todo" emoji="📌"><p>x</p></callout>`,
	} {
		if _, err := ToRichText(src); err == nil {
			t.Errorf("expected error for %s", src)
		}
	}
}

// TestRichPassthroughHRKeepsStructuredEditing reproduces D-5: a common page
// with headings, lists, todos, a quote and a code block plus a horizontal
// rule must open in the structured editor; the hr stays a verbatim source
// block instead of pushing the whole page back to the source editor.
func TestRichPassthroughHRKeepsStructuredEditing(t *testing.T) {
	src := `<title>DocxXML 示例文档</title>
<h2>二级标题</h2>
<p>正文段落，包含 <b>粗体</b>、<em>斜体</em>、<del>删除线</del> 与 <code>行内代码</code>，并可指向 <a href="https://example.com">链接</a>。</p>
<ul>
  <li>列表项一
  <ul>
    <li>嵌套子项</li>
  </ul>
  </li>
  <li>列表项二</li>
</ul>
<checkbox done="true">已完成的任务
  <checkbox done="false">嵌套子任务</checkbox>
</checkbox>
<checkbox done="false">尚未完成的任务</checkbox>
<blockquote>
  <p>引用段落，用于验收 DocxXML 引用块的渲染与往返保存。</p>
</blockquote>
<pre lang="go"><code>package main

import "fmt"

func main() {
	fmt.Println("DocxXML 代码块")
}</code></pre>
<hr/>`
	r, err := ToRichText(src)
	if err != nil {
		t.Fatalf("含 hr/待办/引用/代码的常见页面应进入结构化编辑: %v", err)
	}
	if len(r.Raw) != 1 || r.Raw[0].Name != "hr" {
		t.Fatalf("Raw = %+v，期望仅保留 hr 源码块", r.Raw)
	}
	out, err := FromRichTextRaw(r.Text, r.TitleXML, r.PropertiesXML, r.PreLangs, r.PreMetas, r.Raw, r.Extras)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "<hr/>") {
		t.Errorf("hr 未原样保留:\n%s", out)
	}
	if strings.Index(out, "<pre") > strings.Index(out, "<hr/>") {
		t.Errorf("hr 位置被移动到代码块之前:\n%s", out)
	}
	// A second round trip keeps the hr in place instead of dropping it.
	r2, err := ToRichPage(out)
	if err != nil {
		t.Fatal(err)
	}
	out2, err := FromRichTextRaw(r2.Text, r2.TitleXML, r2.PropertiesXML, r2.PreLangs, r2.PreMetas, r2.Raw, r2.Extras)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out2, "<hr/>") {
		t.Errorf("二次往返后 hr 丢失:\n%s", out2)
	}
}

func TestCalloutRoundTripPreservesAttrs(t *testing.T) {
	src := `<callout emoji="💡" background-color="light-orange" border-color="orange" text-color="orange"><p>提示 <b>重点</b></p></callout>`
	r, err := ToRichText(src)
	if err != nil {
		t.Fatal(err)
	}
	out, err := FromRichTextRaw(r.Text, r.TitleXML, r.PropertiesXML, r.PreLangs, r.PreMetas, r.Raw, r.Extras)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := ToRichPage(out)
	if err != nil {
		t.Fatal(err)
	}
	out2, err := FromRichTextRaw(r2.Text, r2.TitleXML, r2.PropertiesXML, r2.PreLangs, r2.PreMetas, r2.Raw, r2.Extras)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`emoji="💡"`, `background-color="light-orange"`, `border-color="orange"`,
		`text-color="orange"`, `<p>提示 <b>重点</b></p>`,
	} {
		if !strings.Contains(out2, want) {
			t.Errorf("missing %q in:\n%s", want, out2)
		}
	}
	if out2 != out {
		t.Errorf("second pass mismatch:\n--- pass 1 ---\n%s\n--- pass 2 ---\n%s", out, out2)
	}
}

func TestImageAttrsRoundTrip(t *testing.T) {
	src := `<img path=".assets/a.png" width="320" align="center" caption="示意图" width-ratio="0.8"/>`
	r, err := ToRichText(src)
	if err != nil {
		t.Fatal(err)
	}
	out, err := FromRichText(r.Text, r.TitleXML, r.PropertiesXML, r.PreLangs)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`path=".assets/a.png"`, `width="320"`, `align="center"`, `caption="示意图"`, `width-ratio="0.8"`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	// An unset attribute is not added.
	bare := `<img path=".assets/b.png"/>`
	r2, err := ToRichText(bare)
	if err != nil {
		t.Fatal(err)
	}
	out2, err := FromRichText(r2.Text, r2.TitleXML, r2.PropertiesXML, r2.PreLangs)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out2, "align=") || strings.Contains(out2, "caption=") {
		t.Errorf("unset attributes were added:\n%s", out2)
	}
}

func TestSourceBlockRoundTrip(t *testing.T) {
	for _, src := range []string{
		`<source path=".assets/报告.pdf" name="报告.pdf"/>`,
		`<figure><source path=".assets/数据.xlsx" name="数据.xlsx"/></figure>`,
	} {
		r, err := ToRichText(src)
		if err != nil {
			t.Fatal(err)
		}
		out, err := FromRichText(r.Text, r.TitleXML, r.PropertiesXML, r.PreLangs)
		if err != nil {
			t.Fatal(err)
		}
		r2, err := ToRichPage(out)
		if err != nil {
			t.Fatal(err)
		}
		out2, err := FromRichTextRaw(r2.Text, r2.TitleXML, r2.PropertiesXML, r2.PreLangs, r2.PreMetas, r2.Raw, r2.Extras)
		if err != nil {
			t.Fatal(err)
		}
		if out2 != out {
			t.Errorf("source round trip mismatch:\n--- pass 1 ---\n%s\n--- pass 2 ---\n%s", out, out2)
		}
	}
}

func TestSpanColorRoundTrip(t *testing.T) {
	src := `<p>普通 <span text-color="red" background-color="light-yellow">重点</span> 结束</p>`
	r, err := ToRichText(src)
	if err != nil {
		t.Fatal(err)
	}
	out, err := FromRichText(r.Text, r.TitleXML, r.PropertiesXML, r.PreLangs)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`text-color="red"`, `background-color="light-yellow"`, `<span `, `重点`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestUnsupportedBlockKeptVerbatim(t *testing.T) {
	src := `<p>正文</p>
<callout scheme="todo" emoji="📌" background-color="light-red"><p>待办</p></callout>
<img path=".assets/a.png" height="200"/>
`
	rich, err := ToRichPage(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(rich.Raw) != 2 {
		t.Fatalf("expected 2 raw blocks, got %d", len(rich.Raw))
	}
	out, err := FromRichTextRaw(rich.Text, rich.TitleXML, rich.PropertiesXML, rich.PreLangs, rich.PreMetas, rich.Raw, rich.Extras)
	if err != nil {
		t.Fatal(err)
	}
	if out != src {
		t.Fatalf("unsupported blocks changed:\n--- source ---\n%s\n--- output ---\n%s", src, out)
	}
}
func TestRichEditsText(t *testing.T) {
	r, err := ToRichText("<h1>旧</h1>\n<p>正文</p>")
	if err != nil {
		t.Fatal(err)
	}
	r.Text = r.Text.ReplaceString(0, 1, "新", richtext.Attributes{})
	out, err := FromRichText(r.Text, r.TitleXML, r.PropertiesXML, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "新") {
		t.Fatalf("out=%s", out)
	}
}
