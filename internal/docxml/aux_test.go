package docxml

import (
	"strings"
	"testing"
	"time"
)

func fixedClock(t time.Time) func() time.Time { return func() time.Time { return t } }

// TestCountdownClockInjected pins the clock so the countdown never reads the
// real wall time: a future target reports positive days, a past target reports
// a negative day count and the past flag.
func TestCountdownClockInjected(t *testing.T) {
	base := time.Date(2026, 12, 15, 10, 0, 0, 0, time.Local)
	SetNow(fixedClock(base))
	defer SetNow(time.Now)

	future := &node{Name: "countdown", Attrs: map[string]string{"timing": "date", "date": "2026-12-18", "time": "10:00"}}
	days, past, ok := CountdownStatus(future, base)
	if !ok || past || days != 3 {
		t.Errorf("future: days=%d past=%v ok=%v", days, past, ok)
	}

	pastNode := &node{Name: "countdown", Attrs: map[string]string{"timing": "date", "date": "2026-12-10", "time": "10:00"}}
	days, past, ok = CountdownStatus(pastNode, base)
	if !ok || !past || days >= 0 {
		t.Errorf("past: days=%d past=%v ok=%v", days, past, ok)
	}

	// A duration countdown exposes no whole-day status.
	dur := &node{Name: "countdown", Attrs: map[string]string{"duration": "60"}}
	if _, _, ok := CountdownStatus(dur, base); ok {
		t.Error("duration countdown should report no day status")
	}

	// Bad date never panics and reports not ok.
	bad := &node{Name: "countdown", Attrs: map[string]string{"timing": "date", "date": "not-a-date"}}
	if _, _, ok := CountdownStatus(bad, base); ok {
		t.Error("bad date should report not ok")
	}
}

// TestReminderDue covers instant and whole-day reminders, an unset target and
// a malformed stamp: missing data degrades to never due, never a panic.
func TestReminderDue(t *testing.T) {
	base := time.Date(2026, 12, 15, 9, 0, 0, 0, time.Local)

	attrs := map[string]string{"expire-time": "2026-12-15 10:00"}
	if ReminderDue(attrs, base) {
		t.Error("instant reminder not yet due")
	}
	attrs["expire-time"] = "2026-12-15 08:00"
	if !ReminderDue(attrs, base) {
		t.Error("instant reminder past should be due")
	}

	whole := map[string]string{"expire-time": "2026-12-15", "is-whole-day": "true"}
	if !ReminderDue(whole, base) {
		t.Error("whole-day reminder should be due from midnight")
	}
	whole["expire-time"] = "2026-12-16"
	if ReminderDue(whole, base) {
		t.Error("future whole-day reminder should not be due")
	}

	if ReminderDue(map[string]string{}, base) {
		t.Error("empty reminder never due")
	}
	if ReminderDue(map[string]string{"expire-time": "???"}, base) {
		t.Error("malformed reminder never due")
	}
	if !ReminderShouldNotify(map[string]string{}) {
		t.Error("unset notify flag defaults to notify")
	}
	if ReminderShouldNotify(map[string]string{"should-notify": "false"}) {
		t.Error("should-notify=false must stay false")
	}
}

func TestButtonTarget(t *testing.T) {
	cases := []struct {
		src  string
		kind ButtonTargetKind
	}{
		{"https://example.com", ButtonExternal},
		{"http://a.b/x", ButtonExternal},
		{"mailto:o@x.com", ButtonExternal},
		{"notes/北京笔记.md", ButtonInternal},
		{"docs/表格.xml", ButtonInternal},
		{"", ButtonInvalid},
		{"https://example.com/a b", ButtonInvalid},
		{"javascript:alert(1)", ButtonInvalid},
		{"example.com/x y", ButtonInvalid},
	}
	for _, c := range cases {
		if kind, _ := ButtonTarget(c.src); kind != c.kind {
			t.Errorf("ButtonTarget(%q) = %s, want %s", c.src, kind, c.kind)
		}
	}
}

func TestDataBlockParse(t *testing.T) {
	// Source-only block: no inline rows.
	block, err := ParseDataBlockText("src: 项目清单.csv\n")
	if err != nil || block.Src != "项目清单.csv" || len(block.Header) != 0 {
		t.Fatalf("src-only: %+v err=%v", block, err)
	}

	// Inline CSV: first line is the header.
	block, err = ParseDataBlockText("src: local.csv\n名称,金额\nA,1\nB,2\n")
	if err != nil {
		t.Fatal(err)
	}
	if block.Src != "local.csv" || len(block.Header) != 2 || len(block.Rows) != 2 {
		t.Fatalf("inline: %+v", block)
	}
	if block.Header[0] != "名称" || block.Rows[1][1] != "2" {
		t.Errorf("cells lost: %+v", block)
	}

	// A body without a source and without parseable rows degrades to an
	// empty block instead of panicking.
	empty, err := ParseDataBlockText("")
	if err != nil || empty.Src != "" || len(empty.Header) != 0 {
		t.Errorf("empty body: %+v err=%v", empty, err)
	}
}

// TestNumberingSeqFixed: a seq list always starts at Start and increments,
// even when another list ended before it.
func TestNumberingSeqFixed(t *testing.T) {
	n := ListNumbering{Mode: "seq", Start: 5}
	got := n.Numbers(3, 12, true)
	want := []int{5, 6, 7}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("seq[%d]=%d want %d", i, got[i], want[i])
		}
	}
}

// TestNumberingSeqAutoContinues: seq_auto picks up the previous list's last
// number; an inserted middle item renumbers the whole list from the head, so
// neighbors stay consecutive.
func TestNumberingSeqAutoContinues(t *testing.T) {
	n := ListNumbering{Mode: "seq_auto"}
	// Previous list ended at 4; new list of 3 continues 5,6,7.
	got := n.Numbers(3, 4, true)
	want := []int{5, 6, 7}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("continuation[%d]=%d want %d", i, got[i], want[i])
		}
	}

	// Simulate inserting an item in the middle: recompute the 4-item list
	// continuing from 4: 5,6,7,8 — the neighbors of the insertion stay ordered.
	got = n.Numbers(4, 4, true)
	want = []int{5, 6, 7, 8}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("recomputed[%d]=%d want %d", i, got[i], want[i])
		}
	}
}

// TestNumberingResetsAfterParagraph: a non-list paragraph between two ordered
// lists clears the active flag, so seq_auto restarts at 1.
func TestNumberingResetsAfterParagraph(t *testing.T) {
	n := ListNumbering{Mode: "seq_auto"}
	got := n.Numbers(3, 9, false)
	want := []int{1, 2, 3}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("reset[%d]=%d want %d", i, got[i], want[i])
		}
	}
}

func TestNumberingParse(t *testing.T) {
	if n := ParseListNumbering(map[string]string{"numbering": "seq_auto"}); n.Mode != "seq_auto" || n.Start != 0 {
		t.Errorf("seq_auto: %+v", n)
	}
	if n := ParseListNumbering(map[string]string{"start": "3"}); n.Mode != "seq" || n.Start != 3 {
		t.Errorf("start-only: %+v", n)
	}
	if n := ParseListNumbering(map[string]string{"numbering": "weird", "start": "-2"}); n.Mode != "" || n.Start != 0 {
		t.Errorf("unknown expression must normalize: %+v", n)
	}
}

func TestColorHexRoundTrip(t *testing.T) {
	if !ColorValid("#dc2626") || !ColorValid("#abc") || !ColorValid("red") {
		t.Error("valid colors rejected")
	}
	if ColorValid("javascript:alert(1)") || ColorValid("") {
		t.Error("invalid color accepted")
	}
	h, ok := ColorHexValue("#abc")
	if !ok || h != "#aabbcc" {
		t.Errorf("short hex = %q %v", h, ok)
	}
	if h, _ := ColorHexValue("green"); h != "#16a34a" {
		t.Errorf("named hex = %q", h)
	}
}

// TestAuxBlocksMarkdownRoundTrip parses a DocxXML page carrying the auxiliary
// blocks and colored runs, and checks the Markdown export keeps the data: the
// sub-page-list and datatable fences, the button/reminder labels, the color
// styles and the ordered-list numbering comment.
func TestAuxBlocksMarkdownExport(t *testing.T) {
	src := `<title>t</title>` +
		`<sub-page-list title="子页面"/>` +
		`<datatable src="项目清单.csv" caption="清单"><p>名称,金额</p><p>A,1</p></datatable>` +
		`<button src="https://example.com">打开</button>` +
		`<time expire-time="2026-12-15 10:00" is-whole-day="true" should-notify="true">提醒我</time>` +
		`<p><span text-color="red"><span background-color="light-yellow">重点</span></span></p>` +
		`<ol numbering="seq_auto"><li>一</li><li>二</li></ol>`
	doc, err := ToMarkdown(src)
	if err != nil {
		t.Fatal(err)
	}
	md := doc.Markdown
	for _, want := range []string{
		"```sub-page-list",
		"```datatable",
		"src: 项目清单.csv",
		"[打开](https://example.com)",
		"📅 提醒我",
		`<span style="color:#dc2626">`,
		"<mark>",
		`<!-- gedit:ol numbering="seq_auto"`,
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q\n---\n%s", want, md)
		}
	}
}
