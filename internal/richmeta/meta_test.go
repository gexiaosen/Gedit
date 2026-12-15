package richmeta

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCalloutRoundTrip(t *testing.T) {
	in := Callout{Type: "warning", Title: "注意", Collapsed: true, Color: "red"}
	line, err := Encode(KindCallout, in)
	if err != nil {
		t.Fatal(err)
	}
	var out Callout
	kind, ok, err := Decode(line, &out)
	if err != nil || !ok {
		t.Fatalf("decode: ok=%v err=%v", ok, err)
	}
	if kind != KindCallout || out != in {
		t.Fatalf("round trip = %+v, kind %s", out, kind)
	}
}

func TestCalloutEmptyTitleStaysEmpty(t *testing.T) {
	in := Callout{Type: "note", Collapsed: false}
	line, _ := Encode(KindCallout, in)
	if strings.Contains(line, "title") {
		t.Fatalf("empty title must be omitted: %s", line)
	}
	var out Callout
	if _, ok, _ := Decode(line, &out); !ok || out.Title != "" || out.Type != "note" {
		t.Fatalf("out = %+v", out)
	}
}

func TestCodeRoundTripAndDefaults(t *testing.T) {
	in := Code{Caption: "启动脚本", Label: "startup", Wrap: true, LineNumbers: false}
	line, err := Encode(KindCode, in)
	if err != nil {
		t.Fatal(err)
	}
	var out Code
	if _, ok, err := Decode(line, &out); err != nil || !ok {
		t.Fatalf("decode: %v", err)
	}
	if out != in {
		t.Fatalf("round trip = %+v", out)
	}
	// A code block with no flags keeps plain omitempty JSON.
	plain, _ := Encode(KindCode, Code{})
	if strings.Contains(plain, "wrap") || strings.Contains(plain, "lines") {
		t.Fatalf("default flags must be omitted: %s", plain)
	}
}

func TestTableHeaderTriState(t *testing.T) {
	withHeader := Table{Caption: "项目", Header: BoolPtr(true), Cols: []string{"120", "160"}}
	line, _ := Encode(KindTable, withHeader)
	var a Table
	if _, ok, _ := Decode(line, &a); !ok || a.Header == nil || *a.Header != true {
		t.Fatalf("header true = %+v", a.Header)
	}

	noHeader := Table{Header: BoolPtr(false)}
	line, _ = Encode(KindTable, noHeader)
	var b Table
	if _, ok, _ := Decode(line, &b); !ok || b.Header == nil || *b.Header != false {
		t.Fatalf("header false = %+v", b.Header)
	}

	unset := Table{}
	line, _ = Encode(KindTable, unset)
	var c Table
	if _, ok, _ := Decode(line, &c); !ok || c.Header != nil {
		t.Fatalf("unset header = %+v", c.Header)
	}
}

func TestTableCellCoordsRoundTrip(t *testing.T) {
	in := Table{Cells: map[string]TableCellMeta{
		CellKey(1, 2): {Bg: "light-red", VAlign: "middle"},
	}}
	line, _ := Encode(KindTable, in)
	var out Table
	if _, ok, _ := Decode(line, &out); !ok {
		t.Fatal("decode failed")
	}
	cell, ok := out.Cells[CellKey(1, 2)]
	if !ok || cell.Bg != "light-red" || cell.VAlign != "middle" {
		t.Fatalf("cell = %+v", cell)
	}
	r, c, ok := ParseCellKey(CellKey(1, 2))
	if !ok || r != 1 || c != 2 {
		t.Fatalf("ParseCellKey = %d,%d,%v", r, c, ok)
	}
	for _, bad := range []string{"", "a,2", "1,", "-1,2", "1,x"} {
		if _, _, ok := ParseCellKey(bad); ok {
			t.Fatalf("bad key %q accepted", bad)
		}
	}
}

func TestImageRoundTripRemoteOff(t *testing.T) {
	in := Image{Width: "50%", Align: "center", Caption: "架构图", Crop: []float64{0.1, 0, 0.05, 0}, Remote: BoolPtr(false)}
	line, _ := Encode(KindImage, in)
	var out Image
	if _, ok, err := Decode(line, &out); err != nil || !ok {
		t.Fatalf("decode: %v", err)
	}
	if out.Remote == nil || *out.Remote != false || len(out.Crop) != 4 {
		t.Fatalf("out = %+v", out)
	}

	// No remote override: the pointer stays nil and the flag is omitted.
	line, _ = Encode(KindImage, Image{})
	if strings.Contains(line, "remote") {
		t.Fatalf("nil remote must be omitted: %s", line)
	}
}

func TestDecodeIgnoresUnknownAndBadPayload(t *testing.T) {
	body := "# 标题\n\n普通段落\n\n> 普通引用\n"
	if kind, ok, _ := Decode("> [!NOTE] 备注", &Callout{}); ok || kind != "" {
		t.Fatalf("markdown line decoded: %q", kind)
	}
	if _, ok, _ := Decode("<!-- gedit:callout {bad json -->", &Callout{}); ok {
		t.Fatal("bad JSON must not decode")
	}
	if _, _, err := Decode("<!-- gedit:callout {bad json -->", &Callout{}); err == nil {
		t.Fatal("bad JSON must report the error so the comment survives")
	}
	if _, ok, _ := Decode("<!-- gedit:board {\"a\":1} -->", &Callout{}); ok {
		t.Fatal("unknown kind must not decode")
	}
	if DecodeN(body, KindTable, 0, &Table{}) {
		t.Fatal("missing comment should report false")
	}
}

func TestStripMetadataKeepsOtherComments(t *testing.T) {
	src := strings.Join([]string{
		"# 文档",
		"",
		"<!-- 作者备注：这条要保留 -->",
		"",
		"<!-- gedit:table {\"caption\":\"项目\"} -->",
		"| A | B |",
		"| --- | --- |",
		"| 1 | 2 |",
		"",
		"<!-- gedit:image {\"width\":\"50%\"} -->",
		"![图](a.png)",
		"",
		"<!-- gedit:code {\"wrap\":true} -->",
		"```go",
		"go run .",
		"```",
		"",
		"<!-- gedit:table {unclosed",
		"| X |",
		"| --- |",
	}, "\n")
	out := StripMetadata(src)
	for _, kept := range []string{`gedit:table {"caption":"项目"}`, `gedit:image {"width":"50%"}`, `gedit:code {"wrap":true}`} {
		if strings.Contains(out, kept) {
			t.Fatalf("metadata comment survived strip: %s", kept)
		}
	}
	if !strings.Contains(out, "作者备注") {
		t.Fatalf("other comment dropped:\n%s", out)
	}
	if !strings.Contains(out, "gedit:table {unclosed") {
		t.Fatal("malformed-looking line must be preserved by strip")
	}
}

func TestNormalizeValidation(t *testing.T) {
	cases := []struct {
		got  string
		want string
	}{
		{"NOTE", "note"}, {"Danger", "danger"}, {"quote", "quote"}, {"todo", ""}, {"", ""},
	}
	for _, c := range cases {
		if v := NormalizeCalloutType(c.got); v != c.want {
			t.Errorf("type %q = %q, want %q", c.got, v, c.want)
		}
	}
	align := map[string]string{"Left": "left", "CENTER": "center", "right": "right", "wide": "full", "justify": "full", "near": ""}
	for in, want := range align {
		if v := NormalizeAlign(in); v != want {
			t.Errorf("align %q = %q, want %q", in, v, want)
		}
	}
	valign := map[string]string{"TOP": "top", "center": "middle", "bottom": "bottom", "west": ""}
	for in, want := range valign {
		if v := NormalizeVAlign(in); v != want {
			t.Errorf("valign %q = %q, want %q", in, v, want)
		}
	}
	if crop := NormalizeCrop([]float64{2, -1, 0.5, 0}); len(crop) != 4 || crop[0] != 1 || crop[1] != 0 || crop[2] != 0.5 {
		t.Fatalf("crop clamp = %v", crop)
	}
	if NormalizeCrop([]float64{0, 0, 0, 0}) != nil {
		t.Fatal("all-zero crop must drop")
	}
}

func TestSanitizeFreeText(t *testing.T) {
	if got := SanitizeFreeText(" 标题--第二行\n  内容 "); got != "标题-第二行 内容" {
		t.Fatalf("sanitize = %q", got)
	}
}

func TestEmptyPredicates(t *testing.T) {
	if !CodeEmpty(Code{}) || !TableEmpty(Table{}) || !ImageEmpty(Image{}) {
		t.Fatal("zero metadata must count as empty")
	}
	if CodeEmpty(Code{Caption: "x"}) || TableEmpty(Table{Caption: "x"}) || ImageEmpty(Image{Width: "120"}) {
		t.Fatal("any field must make metadata non-empty")
	}
	header := BoolPtr(false)
	if TableEmpty(Table{Header: header}) {
		t.Fatal("explicit header=false is non-empty tri-state metadata")
	}
}

func TestBackgroundCSS(t *testing.T) {
	cases := map[string]string{
		"light-red": "#fecaca",
		"#abc":      "#abc",
		"#aabbcc":   "#aabbcc",
		"unknown":   "",
		"":          "",
		"#12":       "",
	}
	for in, want := range cases {
		if got := BackgroundCSS(in); got != want {
			t.Errorf("BackgroundCSS(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParsePreservesSpacesInJSON(t *testing.T) {
	line := `<!-- gedit:table {"caption":"x", "cols":["120", "160"]} -->`
	k, p, ok := Parse(line)
	if !ok || k != "table" || p != `{"caption":"x", "cols":["120", "160"]}` {
		t.Fatalf("Parse = %q, %q, %v", k, p, ok)
	}
	var m Table
	if err := json.Unmarshal([]byte(p), &m); err != nil {
		t.Fatal(err)
	}
	if m.Caption != "x" || len(m.Cols) != 2 {
		t.Fatalf("decoded table = %+v", m)
	}
}

func TestIsRemoteURL(t *testing.T) {
	remote := []string{"https://example.com/a.png", "http://127.0.0.1/x", "data:image/png;base64,xx"}
	local := []string{".assets/a.png", "/tmp/a.png", "file:///tmp/a.png", "a.png"}
	for _, u := range remote {
		if !IsRemoteURL(u) {
			t.Errorf("%q should be remote", u)
		}
	}
	for _, u := range local {
		if IsRemoteURL(u) {
			t.Errorf("%q should be local", u)
		}
	}
}
