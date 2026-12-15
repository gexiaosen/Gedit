package docxml

import (
	"strings"
	"testing"

	"github.com/gexiaosen/gedit/internal/richmeta"
)

func roundTripRich(t *testing.T, src string) string {
	t.Helper()
	rich, err := ToRichPage(src)
	if err != nil {
		t.Fatal(err)
	}
	out, err := FromRichTextRaw(rich.Text, rich.TitleXML, rich.PropertiesXML, rich.PreLangs, rich.PreMetas, rich.Raw, rich.Extras)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCalloutMetaRoundTrip(t *testing.T) {
	src := `<callout type="warning" title="注意" collapsed="true" color="red"><p>正文</p></callout>`
	out := roundTripRich(t, src)
	for _, want := range []string{`type="warning"`, `title="注意"`, `collapsed="true"`, `color="red"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	// An unknown type keeps the block in its source form instead of dropping
	// the unsupported attribute on the floor.
	raw := `<callout type="todo" emoji="💡"><p>x</p></callout>`
	rich, err := ToRichPage(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(rich.Raw) != 1 {
		t.Fatalf("unsupported callout should stay raw: %+v", rich.Raw)
	}

	// An empty title never reappears as an empty attribute.
	empty := `<callout emoji="💡" title=""><p>x</p></callout>`
	out2 := roundTripRich(t, empty)
	if strings.Contains(out2, `title=""`) || strings.Contains(out2, `title=`) {
		t.Fatalf("empty title reappeared:\n%s", out2)
	}
}

func TestPreMetaRoundTrip(t *testing.T) {
	src := `<pre lang="go" caption="启动" label="startup" wrap="true" line-numbers="false"><code>main()</code></pre>`
	rich, err := ToRichPage(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(rich.PreMetas) != 1 {
		t.Fatalf("pre meta count = %d", len(rich.PreMetas))
	}
	m := rich.PreMetas[0]
	if m.Caption != "启动" || m.Label != "startup" || m.Wrap == nil || !*m.Wrap ||
		m.LineNumbers == nil || *m.LineNumbers {
		t.Fatalf("meta = %+v", m)
	}
	out, err := FromRichTextRaw(rich.Text, rich.TitleXML, rich.PropertiesXML, rich.PreLangs, rich.PreMetas, rich.Raw, rich.Extras)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`caption="启动"`, `label="startup"`, `wrap="true"`, `line-numbers="false"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}

	// Unset tri-state flags stay absent on write-back.
	plain := `<pre lang="sh"><code>echo hi</code></pre>`
	rich2, err := ToRichPage(plain)
	if err != nil {
		t.Fatal(err)
	}
	out2, err := FromRichTextRaw(rich2.Text, rich2.TitleXML, rich2.PropertiesXML, rich2.PreLangs, rich2.PreMetas, rich2.Raw, rich2.Extras)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out2, "wrap") || strings.Contains(out2, "line-numbers") {
		t.Fatalf("unset flags reappeared:\n%s", out2)
	}
}

func TestImageMetaRoundTrip(t *testing.T) {
	src := `<img path=".assets/a.png" width="50%" align="full" crop="0.1,0,0.05,0" remote="false" caption="架构"/>`
	out := roundTripRich(t, src)
	for _, want := range []string{`width="50%"`, `align="full"`, `crop="0.1,0,0.05,0"`, `remote="false"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
}

func TestImageRemoteOffKeepsAttribute(t *testing.T) {
	src := `<img href="https://example.com/pic.png" remote="false"/>`
	rich, err := ToRichPage(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(rich.Raw) != 0 {
		t.Fatalf("supported remote-off image should structure, raw = %+v", rich.Raw)
	}
	out := roundTripRich(t, src)
	if !strings.Contains(out, `remote="false"`) {
		t.Fatalf("remote off dropped:\n%s", out)
	}
}

func TestTableSettersRoundTrip(t *testing.T) {
	src := `<table><thead><tr><th>A</th><th>B</th></tr></thead><tbody><tr><td>1</td><td>2</td></tr></tbody></table>`
	m, err := ParseTable(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetCaption("项目表"); err != nil {
		t.Fatal(err)
	}
	if err := m.SetHeaderRow(false); err != nil {
		t.Fatal(err)
	}
	if err := m.SetCellBackground(1, 0, "light-red"); err != nil {
		t.Fatal(err)
	}
	if err := m.SetCellVAlign(1, 1, "middle"); err != nil {
		t.Fatal(err)
	}
	if m.Caption() != "项目表" || m.HeaderRow() {
		t.Fatal("getters out of sync")
	}
	out := m.XML()
	for _, want := range []string{`caption="项目表"`, `background-color="light-red"`, `valign="middle"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "<th>") || strings.Contains(out, "<th ") {
		t.Fatalf("header row not switched to td:\n%s", out)
	}
	if err := m.SetCellVAlign(1, 1, "west"); err == nil {
		t.Fatal("invalid valign accepted")
	}
}

func TestMarkdownBlockMetaComments(t *testing.T) {
	src := strings.Join([]string{
		`<callout type="tip" title="提示" collapsed="false" color="green"><p>正文</p></callout>`,
		`<pre lang="py" caption="解析" label="parse" wrap="true" line-numbers="true"><code>x = 1</code></pre>`,
		`<img path="a.png" width="240px" align="center" crop="0.1,0.2,0.3,0.4" remote="false" caption="图"/>`,
		`<table caption="项目"><colgroup><col width="120"/><col width="160"/></colgroup><thead><tr><th>A</th><th>B</th></tr></thead><tbody><tr><td background-color="light-red" valign="middle">1</td><td>2</td></tr></tbody></table>`,
	}, "\n")
	view, err := ToMarkdown(src)
	if err != nil {
		t.Fatal(err)
	}
	var co richmeta.Callout
	if !richmeta.DecodeN(view.Markdown, richmeta.KindCallout, 0, &co) || co.Type != "tip" || co.Title != "提示" {
		t.Fatalf("callout meta: %+v", co)
	}
	var cm richmeta.Code
	if !richmeta.DecodeN(view.Markdown, richmeta.KindCode, 0, &cm) || cm.Caption != "解析" || cm.Label != "parse" || !cm.Wrap || !cm.LineNumbers {
		t.Fatalf("code meta: %+v", cm)
	}
	var im richmeta.Image
	if !richmeta.DecodeN(view.Markdown, richmeta.KindImage, 0, &im) || im.Width != "240px" || im.Align != "center" || len(im.Crop) != 4 || im.Remote == nil || *im.Remote {
		t.Fatalf("image meta: %+v", im)
	}
	var tm richmeta.Table
	if !richmeta.DecodeN(view.Markdown, richmeta.KindTable, 0, &tm) || tm.Caption != "项目" || len(tm.Cols) != 2 || tm.Header == nil || !*tm.Header {
		t.Fatalf("table meta: %+v", tm)
	}
	cell, ok := tm.Cells[richmeta.CellKey(1, 0)]
	if !ok || cell.Bg != "light-red" || cell.VAlign != "middle" {
		t.Fatalf("cell meta: %+v", cell)
	}

	plain := richmeta.StripMetadata(view.Markdown)
	if strings.Contains(plain, "gedit:") {
		t.Fatalf("comments survived strip:\n%s", plain)
	}
	if !strings.Contains(plain, "x = 1") || !strings.Contains(plain, "| A | B |") {
		t.Fatalf("body dropped on strip:\n%s", plain)
	}
}
