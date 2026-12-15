package docxml

import (
	"strings"
	"testing"
)

// TestPreMetaShowCodeRawRoundTrip keeps the show-code and raw attributes on
// the PreMeta record and writes them back to the <pre> element byte for byte.
func TestPreMetaShowCodeRawRoundTrip(t *testing.T) {
	src := `<pre lang="go" caption="启动" label="startup" wrap="true" line-numbers="true" show-code="false" raw="true"><code>main()</code></pre>`
	rich, err := ToRichPage(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(rich.PreMetas) != 1 {
		t.Fatalf("pre meta count = %d", len(rich.PreMetas))
	}
	m := rich.PreMetas[0]
	if m.ShowCode == nil || *m.ShowCode {
		t.Errorf("ShowCode = %+v, want explicit false", m.ShowCode)
	}
	if m.Raw == nil || !*m.Raw {
		t.Errorf("Raw = %+v, want explicit true", m.Raw)
	}
	out, err := FromRichTextRaw(rich.Text, rich.TitleXML, rich.PropertiesXML, rich.PreLangs, rich.PreMetas, rich.Raw, rich.Extras)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`show-code="false"`, `raw="true"`, `label="startup"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}

	// Unset show-code / raw stay absent on write-back.
	plain := `<pre lang="sh"><code>echo hi</code></pre>`
	rich2, err := ToRichPage(plain)
	if err != nil {
		t.Fatal(err)
	}
	out2, err := FromRichTextRaw(rich2.Text, rich2.TitleXML, rich2.PropertiesXML, rich2.PreLangs, rich2.PreMetas, rich2.Raw, rich2.Extras)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out2, "show-code") || strings.Contains(out2, "raw=") {
		t.Fatalf("unset raw flags reappeared:\n%s", out2)
	}
}

// TestButtonActionDispatch covers the B11 action grammar: library doc,
// external URL, palette command and the invalid / greyed-out cases.
func TestButtonActionDispatch(t *testing.T) {
	cases := []struct {
		action, src string
		kind        ButtonActionKind
		target      string
	}{
		{"open-doc:项目清单.csv", "", ActionInternalDoc, "项目清单.csv"},
		{"open-url:https://example.com", "", ActionExternalURL, "https://example.com"},
		{"open-url:notes/首页.md", "", ActionInternalDoc, "notes/首页.md"},
		{"command:save", "", ActionCommand, "save"},
		{"", "https://example.com", ActionExternalURL, "https://example.com"},
		{"", "notes/首页.md", ActionInternalDoc, "notes/首页.md"},
		{"command:", "", ActionInvalid, ""},
		{"open-doc:", "", ActionInvalid, ""},
		{"javascript:alert(1)", "", ActionInvalid, ""},
		{"", "https://bad space", ActionInvalid, ""},
		{"", "", ActionInvalid, ""},
	}
	for _, c := range cases {
		kind, target, _ := ButtonAction(c.action, c.src)
		if kind != c.kind || (c.target != "" && target != c.target) {
			t.Errorf("ButtonAction(%q,%q) = %q,%q, want %q,%q", c.action, c.src, kind, target, c.kind, c.target)
		}
	}
}

// TestNormalizeColor covers the B13 hex normalization: named colors keep
// their name, hex gains a leading #, short hex expands, uppercase folds to
// lowercase, and illegal values are rejected.
func TestNormalizeColor(t *testing.T) {
	cases := map[string]struct {
		want string
		ok   bool
	}{
		"#2563eb":     {"#2563eb", true},
		"#2563EB":     {"#2563eb", true},
		"2563EB":      {"#2563eb", true},
		"#abc":        {"#aabbcc", true},
		"red":         {"red", true},
		"light-red":   {"light-red", true},
		"":            {"", false},
		"#gg0011":     {"", false},
		"#12345":      {"", false},
		"not-a-color": {"", false},
	}
	for in, c := range cases {
		got, ok := NormalizeColor(in)
		if ok != c.ok || got != c.want {
			t.Errorf("NormalizeColor(%q) = %q, %v; want %q, %v", in, got, ok, c.want, c.ok)
		}
	}
}

// TestFootnotesParse maps references to definitions and degrades references
// whose definition is missing instead of dropping them.
func TestFootnotesParse(t *testing.T) {
	src := strings.Join([]string{
		"正文见说明[^1]，另见[^2]。",
		"",
		"[^1]: 第一处定义",
	}, "\n")
	fns := ParseFootnotes(src)
	if !fns.Defined("1") {
		t.Error("definition 1 should be parsed")
	}
	if fns.Defined("2") {
		t.Error("reference 2 without a definition must degrade")
	}
	if fns.Defs["1"] != "第一处定义" {
		t.Errorf("definition body = %q", fns.Defs["1"])
	}
	var saw []string
	for _, r := range fns.Refs {
		saw = append(saw, r.ID)
	}
	if len(saw) != 2 || saw[0] != "1" || saw[1] != "2" {
		t.Errorf("refs = %v", saw)
	}
	if !FootnoteID("a-1_2") || FootnoteID("bad id") {
		t.Error("footnote id validation failed")
	}
}

// TestOLCommentRoundTrip covers the B17 three operations through the Markdown
// comment: continue numbering, reset to a plain list, and a fixed start value.
func TestOLCommentRoundTrip(t *testing.T) {
	src := strings.Join([]string{"1. 第一项", "2. 第二项"}, "\n")

	auto := PatchOLMarkdown(src, ListNumbering{Mode: "seq_auto"})
	if !strings.Contains(auto, `<!-- gedit:ol numbering="seq_auto" -->`) {
		t.Fatalf("seq_auto comment missing:\n%s", auto)
	}
	if num, ok := OLCommentParse(strings.Split(auto, "\n")[0]); !ok || num.Mode != "seq_auto" {
		t.Fatalf("parse seq_auto = %+v, %v", num, ok)
	}
	autoNums := ListNumbering{Mode: "seq_auto"}.Numbers(2, 4, true)
	if autoNums[0] != 5 || autoNums[1] != 6 {
		t.Errorf("seq_auto continue = %v", autoNums)
	}

	fixed := PatchOLMarkdown(src, ListNumbering{Mode: "seq", Start: 3})
	if !strings.Contains(fixed, `numbering="seq"`) || !strings.Contains(fixed, `start="3"`) {
		t.Fatalf("fixed start comment missing:\n%s", fixed)
	}
	fixedNums := ListNumbering{Mode: "seq", Start: 3}.Numbers(2, 0, false)
	if fixedNums[0] != 3 || fixedNums[1] != 4 {
		t.Errorf("seq start = %v", fixedNums)
	}

	plain := PatchOLMarkdown(fixed, ListNumbering{})
	if strings.Contains(plain, "gedit:ol") {
		t.Fatalf("plain list should drop the comment:\n%s", plain)
	}
	plainNums := ListNumbering{}.Numbers(2, 0, false)
	if plainNums[0] != 1 || plainNums[1] != 2 {
		t.Errorf("plain numbering = %v", plainNums)
	}
}

// TestPatchOLXML rewrites the first <ol> element's numbering and start attrs.
func TestPatchOLXML(t *testing.T) {
	src := `<p>x</p><ol><li>a</li><li>b</li></ol>`
	got := PatchOLXML(src, ListNumbering{Mode: "seq_auto"})
	if !strings.Contains(got, `numbering="seq_auto"`) || strings.Contains(got, `start=`) {
		t.Fatalf("seq_auto xml = %s", got)
	}
	got = PatchOLXML(src, ListNumbering{Mode: "seq", Start: 7})
	if !strings.Contains(got, `numbering="seq"`) || !strings.Contains(got, `start="7"`) {
		t.Fatalf("fixed xml = %s", got)
	}
	got = PatchOLXML(src, ListNumbering{})
	if strings.Contains(got, "numbering") || strings.Contains(got, "start") {
		t.Fatalf("plain xml kept numbering attrs: %s", got)
	}
}
