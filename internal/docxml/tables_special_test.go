package docxml

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const mergedTableSrc = `<table caption="进度" data-table="保留"><colgroup><col width="120"/><col width="80" wrap="false"/><col width="100"/></colgroup><thead><tr><th><p>月份</p></th><th colspan="2"><p>季度指标</p></th></tr></thead><tbody><tr><td><p>Q1</p></td><td><p>1月</p></td><td><p>2月</p></td></tr><tr><td><p>Q2</p></td><td><p>4月</p></td><td><p>5月</p></td></tr></tbody></table>`

const rowSpanTableSrc = `<table><tbody><tr><th rowspan="2"><p>d</p></th><td><p>e</p></td><td><p>f</p></td></tr><tr><td><p>h</p></td><td><p>i</p></td></tr></tbody></table>`

// TestTableMergeSplitRoundTrip merges a rectangle, splits it again, and
// requires the serialized table to be byte for byte identical to the source:
// the covered cells and the anchor's original attributes come back from the
// in-memory merge record.
func TestTableMergeSplitRoundTrip(t *testing.T) {
	src := `<table><tbody><tr><td><p>A</p></td><td><p>B</p></td></tr><tr><td><p>C</p></td><td><p>D</p></td></tr></tbody></table>`
	m, err := ParseTable(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.MergeCells(0, 0, 1, 1); err != nil {
		t.Fatal(err)
	}
	cells := m.Cells()
	if len(cells) != 1 || cells[0].ColSpan != 2 || cells[0].RowSpan != 2 {
		t.Fatalf("after merge cells = %+v", cells)
	}
	if err := m.SplitCell(0, 0); err != nil {
		t.Fatal(err)
	}
	if got := m.XML(); got != src {
		t.Fatalf("merge/split round trip mismatch:\nsource: %s\noutput: %s", src, got)
	}
}

// TestTableColWidthRoundTrip records a column width, clears it again, and
// requires the source to come back unchanged: a cleared width must not
// leave an empty <col> width attribute behind.
func TestTableColWidthRoundTrip(t *testing.T) {
	src := `<table><thead><tr><th><p>A</p></th><th><p>B</p></th></tr></thead><tbody><tr><td><p>1</p></td><td><p>2</p></td></tr></tbody></table>`
	m, err := ParseTable(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetColWidth(0, "120"); err != nil {
		t.Fatal(err)
	}
	got := m.XML()
	if !strings.Contains(got, `width="120"`) || !strings.Contains(got, "<colgroup>") {
		t.Fatalf("width not written back: %s", got)
	}
	if w := m.ColWidths()[0]; w != "120" {
		t.Fatalf("col width = %q", w)
	}
	if err := m.SetColWidth(0, ""); err != nil {
		t.Fatal(err)
	}
	if got := m.XML(); got != src {
		t.Fatalf("clearing width left markup behind:\nsource: %s\noutput: %s", src, got)
	}
}

// TestTableOriginalColWidthsPreserved keeps an existing <colgroup>: clearing
// one column's width must keep the other column's width and the col element.
func TestTableOriginalColWidthsPreserved(t *testing.T) {
	src := `<table><colgroup><col width="120"/><col width="80"/></colgroup><tbody><tr><td><p>1</p></td><td><p>2</p></td></tr></tbody></table>`
	m, err := ParseTable(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetColWidth(1, ""); err != nil {
		t.Fatal(err)
	}
	got := m.XML()
	if !strings.Contains(got, `width="120"`) {
		t.Fatalf("original first width lost: %s", got)
	}
	if strings.Contains(got, `width="80"`) {
		t.Fatalf("cleared second width still present: %s", got)
	}
	if strings.Contains(got, `width=""`) {
		t.Fatalf("empty width attribute added: %s", got)
	}
}

// TestTableUnsetAttrsNotAdded serializes a plain untouched table and requires
// no colspan, rowspan or width attribute to appear.
func TestTableUnsetAttrsNotAdded(t *testing.T) {
	src := `<table><tbody><tr><td><p>1</p></td><td><p>2</p></td></tr></tbody></table>`
	m, err := ParseTable(src)
	if err != nil {
		t.Fatal(err)
	}
	got := m.XML()
	if got != src {
		t.Fatalf("untouched table rewritten: %s", got)
	}
	for _, forbidden := range []string{"colspan", "rowspan", "width"} {
		if strings.Contains(got, forbidden) {
			t.Errorf("unset attribute %q added", forbidden)
		}
	}
}

// TestTableUnknownAttrAndChildPreserved keeps an unknown table attribute, an
// unknown cell attribute and an unknown child element verbatim after the
// table is serialized through the structured model.
func TestTableUnknownAttrAndChildPreserved(t *testing.T) {
	src := `<table data-table="保留"><tbody><tr><td data-x="保留"><p>1</p></td><td><aside data-y="保留">未知子元素</aside></td></tr></tbody></table>`
	m, err := ParseTable(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetColWidth(0, "100"); err != nil {
		t.Fatal(err)
	}
	got := m.XML()
	for _, want := range []string{`data-table="保留"`, `data-x="保留"`, `data-y="保留"`, "<aside"} {
		if !strings.Contains(got, want) {
			t.Errorf("unknown content lost, want %q in:\n%s", want, got)
		}
	}
}

// TestTableOccupancyGrid checks spans land on the right slots: the row-span
// anchor covers (1,0), the column-span anchor starts at (0,1).
func TestTableOccupancyGrid(t *testing.T) {
	m, err := ParseTable(mergedTableSrc)
	if err != nil {
		t.Fatal(err)
	}
	if m.Rows() != 3 || m.Cols() != 3 {
		t.Fatalf("grid = %d rows x %d cols", m.Rows(), m.Cols())
	}
	if w := m.ColWidths(); len(w) != 3 || w[0] != "120" || w[1] != "80" || w[2] != "100" {
		t.Fatalf("col widths = %v", w)
	}
	second, ok := m.CellAt(0, 1)
	if !ok || second.ColSpan != 2 || second.Text != "季度指标" {
		t.Fatalf("column-span anchor = %+v, ok=%v", second, ok)
	}
	rs, err := ParseTable(rowSpanTableSrc)
	if err != nil {
		t.Fatal(err)
	}
	first, ok := rs.CellAt(1, 0)
	if !ok || first.Col != 0 || first.RowSpan != 2 || first.Text != "d" {
		t.Fatalf("cell under row-span anchor = %+v, ok=%v", first, ok)
	}
}

const specialSrc = `<title>特殊块往返</title>
<p>前言段落，确认结构化段落与特殊块混排位置不变。</p>
<countdown timing="date" date="2099-01-01" time="09:00" notify="true" color="#FF8800"/>
<button action="OpenLink" src="https://example.com/next" background-color="light-blue">去下一步</button>
<time expire-time="1799999999000" should-notify="true">2027年1月1日，09:00</time>`

// TestSpecialBlocksRoundTrip partitions the special blocks into the rich
// model, writes them back, reads the result back and writes again: the two
// write-backs must be identical, and every recognized attribute and the
// button label must survive.
func TestSpecialBlocksRoundTrip(t *testing.T) {
	rich, err := ToRichPage(specialSrc)
	if err != nil {
		t.Fatal(err)
	}
	out1, err := FromRichTextRaw(rich.Text, rich.TitleXML, rich.PropertiesXML, rich.PreLangs, rich.PreMetas, rich.Raw, rich.Extras)
	if err != nil {
		t.Fatal(err)
	}
	rich2, err := ToRichPage(out1)
	if err != nil {
		t.Fatal(err)
	}
	out2, err := FromRichTextRaw(rich2.Text, rich2.TitleXML, rich2.PropertiesXML, rich2.PreLangs, rich2.PreMetas, rich2.Raw, rich2.Extras)
	if err != nil {
		t.Fatal(err)
	}
	if out1 != out2 {
		t.Fatalf("second pass mismatch:\n--- pass 1 ---\n%s\n--- pass 2 ---\n%s", out1, out2)
	}
	for _, want := range []string{
		`timing="date"`, `date="2099-01-01"`, `time="09:00"`, `notify="true"`,
		`action="OpenLink"`, `src="https://example.com/next"`, `background-color="light-blue"`,
		"去下一步", `expire-time="1799999999000"`, `should-notify="true"`, "2027年1月1日，09:00",
	} {
		if !strings.Contains(out1, want) {
			t.Errorf("write-back lost %q:\n%s", want, out1)
		}
	}
	for _, forbidden := range []string{`background-color=""`, `src=""`, `width=""`, `colspan="1"`} {
		if strings.Contains(out1, forbidden) {
			t.Errorf("empty/unset attribute written back: %s", out1)
		}
	}
}

// TestSpecialUnknownAttrRetained keeps a special block with an unknown
// attribute in its source form, written back byte for byte.
func TestSpecialUnknownAttrRetained(t *testing.T) {
	src := `<title>保留</title><countdown duration="60" custom="保留"/><button action="FollowPage" custom-x="保留">关注</button>`
	rich, err := ToRichPage(src)
	if err != nil {
		t.Fatal(err)
	}
	raw := map[string]string{}
	for _, rb := range rich.Raw {
		raw[rb.Name] = rb.XML
	}
	cd, ok := raw["countdown"]
	if !ok || !strings.Contains(cd, `custom="保留"`) {
		t.Errorf("countdown unknown attribute lost: %q", cd)
	}
	bt, ok := raw["button"]
	if !ok || !strings.Contains(bt, `custom-x="保留"`) {
		t.Errorf("button unknown attribute lost: %q", bt)
	}
	out, err := FromRichTextRaw(rich.Text, rich.TitleXML, rich.PropertiesXML, rich.PreLangs, rich.PreMetas, rich.Raw, rich.Extras)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`custom="保留"`, `custom-x="保留"`, "<countdown", "<button"} {
		if !strings.Contains(out, want) {
			t.Errorf("unknown-attr write-back lost %q:\n%s", want, out)
		}
	}
	// A second pass keeps the retained raw blocks in place.
	rich2, err := ToRichPage(out)
	if err != nil {
		t.Fatal(err)
	}
	out2, err := FromRichTextRaw(rich2.Text, rich2.TitleXML, rich2.PropertiesXML, rich2.PreLangs, rich2.PreMetas, rich2.Raw, rich2.Extras)
	if err != nil {
		t.Fatal(err)
	}
	if out != out2 {
		t.Fatalf("unknown-attr second pass mismatch:\n%s\n%s", out, out2)
	}
}

// TestSpecialBlocksExportDegradation checks the Markdown export: the countdown
// keeps a plain remaining-time line, the button degrades to a link, and the
// reminder degrades to a quoted emoji line.
func TestSpecialNewBlocksExportDegradation(t *testing.T) {
	export, err := ToMarkdownExport(specialSrc)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"倒计时：",
		"[去下一步](https://example.com/next)",
		"> 📅 2027年1月1日，09:00",
	} {
		if !strings.Contains(export.Markdown, want) {
			t.Errorf("export missing %q:\n%s", want, export.Markdown)
		}
	}
	reading, err := ToMarkdown(specialSrc)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"```countdown", "📅", "2099-01-01", "去下一步"} {
		if !strings.Contains(reading.Markdown, want) {
			t.Errorf("reading view missing %q:\n%s", want, reading.Markdown)
		}
	}
}

// TestCountdownRemainingFixed pins the clock and checks the day/hour split.
func TestCountdownRemainingFixed(t *testing.T) {
	prev := docNow
	defer func() { docNow = prev }()
	docNow = func() time.Time { return time.Date(2026, 12, 15, 10, 0, 0, 0, time.Local) }
	src := `<countdown timing="date" date="2026-12-18" time="09:00"/>`
	root, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	rem, ok := countdownRemaining(root.Children[0], docNow())
	if !ok {
		t.Fatal("no remaining time")
	}
	if !strings.HasPrefix(rem, "2天") {
		t.Fatalf("remaining = %q, want 2天 …", rem)
	}
}

// TestTableRenderTreeSmoke parses the merged fixture through the reading view
// and asserts the render text keeps every cell label; the model assertions
// above cover the span and width layout.
func TestTableRenderTreeSmoke(t *testing.T) {
	view, err := ToMarkdown(`<doc>` + mergedTableSrc + `</doc>`)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"月份", "季度", "Q1", "Q2", "1月", "4月"} {
		if !strings.Contains(view.Markdown, want) {
			t.Errorf("rendered table missing %q:\n%s", want, view.Markdown)
		}
	}
}

// TestApplyTableEditSplice checks the source-level helper the app menu calls:
// the serialized table replaces only the table element, every byte outside it
// stays untouched, and the written-back spans and widths reach the output.
func TestApplyTableEditSplice(t *testing.T) {
	src := `<title>外部</title><p>前缀段落</p><table><tbody><tr><td><p>A</p></td><td><p>B</p></td></tr><tr><td><p>C</p></td><td><p>D</p></td></tr></tbody></table><p>后缀段落</p>`
	merged, err := ApplyTableEdit(src, 0, func(m *TableModel) error {
		return m.MergeCells(0, 0, 1, 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`colspan="2"`, `rowspan="2"`, "前缀段落", "后缀段落", "<title>外部</title>"} {
		if !strings.Contains(merged, want) {
			t.Errorf("merged output lost %q:\n%s", want, merged)
		}
	}
	width, err := ApplyTableEdit(src, 0, func(m *TableModel) error {
		return m.SetColWidth(0, "140")
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<col width="140"/>`, "前缀段落", "后缀段落"} {
		if !strings.Contains(width, want) {
			t.Errorf("width output lost %q:\n%s", want, width)
		}
	}
}

// TestSampleLibrarySpecialCorpusPresent keeps the shipped corpus in the sample
// library so the smoke CLI and screenshots have a real document to open.
func TestSampleLibrarySpecialCorpusPresent(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "sample-library", "子目录", "表格与特殊块.xml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	src := string(data)
	for _, want := range []string{"colspan", "rowspan", "colgroup", "countdown", "button", "<time", `data-keep="保留"`} {
		if !strings.Contains(src, want) {
			t.Errorf("corpus missing %q", want)
		}
	}
	if _, err := ParseTable(src); err != nil {
		t.Fatalf("corpus table does not parse: %v", err)
	}
	if _, err := ToMarkdown(src); err != nil {
		t.Fatalf("corpus does not render: %v", err)
	}
}
