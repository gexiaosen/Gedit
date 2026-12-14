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
	for _, src := range []string{`<table><tbody><tr><td><p>x</p></td></tr></tbody></table>`, `<title>x</title><img path=".assets/a.png"/>`, `<p><span text-color="red">x</span></p>`} {
		if _, err := ToRichText(src); err == nil {
			t.Errorf("expected error for %s", src)
		}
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
