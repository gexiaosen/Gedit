package vim

import (
	"strings"
	"testing"
)

func feed(b *memBuf, m *Machine, keys ...rune) {
	for _, r := range keys {
		m.Handle(key(r), b)
	}
}

func TestOperatorMotionsDelete(t *testing.T) {
	cases := []struct {
		name string
		text string
		head int
		keys []rune
		want string
		mode Mode
	}{
		{"dw", "one two three", 0, []rune{'d', 'w'}, "two three", Normal},
		{"de", "one two", 0, []rune{'d', 'e'}, " two", Normal},
		{"db", "one two", 4, []rune{'d', 'b'}, "two", Normal},
		{"d$", "abc def\nghi", 0, []rune{'d', '$'}, "\nghi", Normal},
		{"d0", "abc def", 4, []rune{'d', '0'}, "def", Normal},
		{"d^", "  abc", 5, []rune{'d', '^'}, "  ", Normal},
		{"dG", "aaa\nbbb", 0, []rune{'d', 'G'}, "", Normal},
		{"dgg", "aaa\nbbb", 6, []rune{'d', 'g', 'g'}, "", Normal},
		{"d}", "line one\n\nline two", 0, []rune{'d', '}'}, "line two", Normal},
		{"d{", "line one\n\nline two", 13, []rune{'d', '{'}, "line one\n\n", Normal},
		{"yw", "one two", 0, []rune{'y', 'w'}, "one two", Normal},
		{"ye", "one two", 0, []rune{'y', 'e'}, "one two", Normal},
		{"yb", "one two", 4, []rune{'y', 'b'}, "one two", Normal},
		{"y$", "abc def", 0, []rune{'y', '$'}, "abc def", Normal},
		{"y0", "abc def", 4, []rune{'y', '0'}, "abc def", Normal},
		{"cw", "one two", 0, []rune{'c', 'w'}, "two", Insert},
		{"ce", "one two", 0, []rune{'c', 'e'}, " two", Insert},
		{"cb", "one two", 4, []rune{'c', 'b'}, "two", Insert},
	}
	for _, tc := range cases {
		b := &memBuf{text: tc.text, head: tc.head}
		m := &Machine{}
		feed(b, m, tc.keys...)
		if b.text != tc.want {
			t.Errorf("%s: text = %q, want %q", tc.name, b.text, tc.want)
		}
		if m.Mode != tc.mode {
			t.Errorf("%s: mode = %v, want %v", tc.name, m.Mode, tc.mode)
		}
	}
}

// TestUndoGranularityDW: one dw is one Replace and therefore one undo unit.
func TestUndoGranularityDW(t *testing.T) {
	b := &memBuf{text: "one two three", head: 0}
	m := &Machine{}
	feed(b, m, 'd', 'w')
	if b.text != "two three" {
		t.Fatalf("dw text = %q", b.text)
	}
	if len(b.undo) != 1 {
		t.Errorf("undo entries = %d, want 1", len(b.undo))
	}
	m.Handle(key('u'), b)
	if b.text != "one two three" {
		t.Errorf("after undo text = %q", b.text)
	}
}

func TestWordTextObjects(t *testing.T) {
	inner := &memBuf{text: "foo bar", head: 4}
	mi := &Machine{}
	feed(inner, mi, 'd', 'i', 'w')
	if inner.text != "foo " {
		t.Errorf("diw text = %q, want %q", inner.text, "foo ")
	}

	around := &memBuf{text: "foo bar", head: 4}
	ma := &Machine{}
	feed(around, ma, 'd', 'a', 'w')
	if around.text != "foo" {
		t.Errorf("daw text = %q, want %q", around.text, "foo")
	}

	ci := &memBuf{text: "foo bar", head: 4}
	mci := &Machine{}
	feed(ci, mci, 'c', 'i', 'w')
	if ci.text != "foo " || mci.Mode != Insert {
		t.Errorf("ciw text = %q mode = %v", ci.text, mci.Mode)
	}

	caw := &memBuf{text: "foo bar", head: 4}
	mcaw := &Machine{}
	feed(caw, mcaw, 'c', 'a', 'w')
	if caw.text != "foo" || mcaw.Mode != Insert {
		t.Errorf("caw text = %q mode = %v", caw.text, mcaw.Mode)
	}
}

func TestPairTextObjects(t *testing.T) {
	cases := []struct {
		name string
		text string
		head int
		keys []rune
		want string
	}{
		{"di(", "(alpha beta)", 3, []rune{'d', 'i', '('}, "()"},
		{"da(", "(alpha beta)", 3, []rune{'d', 'a', '('}, ""},
		{"ci(", "(alpha)", 3, []rune{'c', 'i', '('}, "()"},
		{"ca(", "(alpha)", 3, []rune{'c', 'a', '('}, ""},
		{"di\"", "\"alpha\"", 3, []rune{'d', 'i', '"'}, "\"\""},
		{"da\"", "\"alpha\"", 3, []rune{'d', 'a', '"'}, ""},
		{"ci\"", "\"alpha\"", 3, []rune{'c', 'i', '"'}, "\"\""},
		{"di'", "'alpha'", 3, []rune{'d', 'i', '\''}, "''"},
		{"da'", "'alpha'", 3, []rune{'d', 'a', '\''}, ""},
		{"di{", "{alpha}", 3, []rune{'d', 'i', '{'}, "{}"},
		{"da{", "{alpha}", 3, []rune{'d', 'a', '{'}, ""},
		{"ci{", "{alpha}", 3, []rune{'c', 'i', '{'}, "{}"},
		{"ca{", "{alpha}", 3, []rune{'c', 'a', '{'}, ""},
	}
	for _, tc := range cases {
		b := &memBuf{text: tc.text, head: tc.head}
		m := &Machine{}
		feed(b, m, tc.keys...)
		if b.text != tc.want {
			t.Errorf("%s: text = %q, want %q", tc.name, b.text, tc.want)
		}
		if tc.keys[0] == 'c' && m.Mode != Insert {
			t.Errorf("%s: mode = %v, want Insert", tc.name, m.Mode)
		}
	}
}

// TestMissingPairIsSafe: an unmatched delimiter leaves the buffer untouched
// and clears the pending object instead of deleting an arbitrary range.
func TestMissingPairIsSafe(t *testing.T) {
	b := &memBuf{text: "no parens here", head: 3}
	m := &Machine{}
	feed(b, m, 'd', 'i', '(')
	if b.text != "no parens here" {
		t.Errorf("unmatched pair changed text to %q", b.text)
	}
	if m.pending != "" {
		t.Errorf("pending = %q, want cleared", m.pending)
	}
	if m.Msg == "" {
		t.Error("missing pair should report a status message")
	}

	// Empty document and file-end boundaries must not panic.
	empty := &memBuf{text: ""}
	me := &Machine{}
	feed(empty, me, 'd', 'i', 'w')
	feed(empty, me, 'd', 'i', '"')
	feed(empty, me, 'c', 'a', ')')
}

func TestIndentToggleJoin(t *testing.T) {
	indent := &memBuf{text: "abc", head: 1}
	mi := &Machine{}
	feed(indent, mi, '>', '>')
	if indent.text != "  abc" {
		t.Errorf(">> text = %q", indent.text)
	}
	feed(indent, mi, '<', '<')
	if indent.text != "abc" {
		t.Errorf("<< text = %q", indent.text)
	}

	toggle := &memBuf{text: "Ab", head: 0}
	mt := &Machine{}
	mt.Handle(key('~'), toggle)
	if toggle.text != "ab" || toggle.head != 1 {
		t.Errorf("~ text = %q head = %d", toggle.text, toggle.head)
	}

	join := &memBuf{text: "foo\nbar", head: 0}
	mj := &Machine{}
	mj.Handle(key('J'), join)
	if join.text != "foo bar" {
		t.Errorf("J text = %q", join.text)
	}
	// Joining the last line is a no-op.
	last := &memBuf{text: "only", head: 0}
	ml := &Machine{}
	ml.Handle(key('J'), last)
	if last.text != "only" {
		t.Errorf("J on last line = %q", last.text)
	}
}

func TestScrollHalfPage(t *testing.T) {
	text := ""
	for i := 0; i < 24; i++ {
		text += "line\n"
	}
	b := &memBuf{text: text}
	m := &Machine{}
	m.Handle(named("CtrlD"), b)
	if b.head <= 0 {
		t.Errorf("CtrlD should move down, head = %d", b.head)
	}
	head := b.head
	m.Handle(named("CtrlU"), b)
	if b.head >= head {
		t.Errorf("CtrlU should move back up: %d -> %d", head, b.head)
	}
}

func TestVisualLineSelectAndGv(t *testing.T) {
	b := &memBuf{text: "aaa\nbbb\nccc"}
	m := &Machine{}
	m.Reset()

	m.Handle(key('i'), b)
	m.Handle(named("Escape"), b)

	m.Handle(key('V'), b)
	if m.Mode != Visual || m.VisualKind() != 1 {
		t.Fatalf("V should enter line-wise Visual, got mode=%d kind=%d", m.Mode, m.VisualKind())
	}
	m.Handle(key('j'), b)
	a, h := b.Caret()
	lo, hi := order(a, h)
	if lo != 0 || hi != 8 {
		t.Fatalf("line-wise j selection = [%d,%d), want [0,8)", lo, hi)
	}

	m.Handle(named("Escape"), b)
	if m.Mode != Normal || !m.lastVisual {
		t.Fatal("Escape should remember the visual selection for gv")
	}

	m.Handle(key('g'), b)
	m.Handle(key('v'), b)
	if m.Mode != Visual || m.anchor != lo || m.lastHead != hi {
		t.Fatalf("gv should restore [%d,%d), got anchor=%d head=%d", lo, hi, m.anchor, m.lastHead)
	}
}

func TestStarSearchCurrentWord(t *testing.T) {
	b := &memBuf{text: "foo bar foo"}
	m := &Machine{}
	m.Reset()
	m.Handle(key('*'), b)
	if m.lastSearch != "foo" {
		t.Fatalf("* should search the word under caret, got %q", m.lastSearch)
	}
	if m.backward {
		t.Fatal("* searches forward")
	}
	if anchor, _ := b.Caret(); anchor != 8 {
		t.Fatalf("* should jump to the next foo at 8, got %d", anchor)
	}
	m.Handle(key('n'), b)
	if anchor, _ := b.Caret(); anchor != 0 {
		t.Fatalf("n wraps to the first foo at 0, got %d", anchor)
	}
	m.Handle(key('N'), b)
	if anchor, _ := b.Caret(); anchor != 8 {
		t.Fatalf("N goes back to the second foo at 8, got %d", anchor)
	}
}

func TestIMECompositionEscapeAndOperators(t *testing.T) {
	b := &memBuf{text: "ab\ncd"}
	m := &Machine{}
	m.Reset()
	m.Handle(key('i'), b)

	m.SetIMEComposing(true)
	if !m.Handle(named("Escape"), b) || m.imeComposing {
		t.Fatal("first Escape should cancel the IME composition and stay in Insert")
	}
	if m.Mode != Insert {
		t.Fatal("composition cancellation must not leave Insert")
	}
	m.Handle(named("Escape"), b)
	if m.Mode != Normal {
		t.Fatal("second Escape should leave Insert")
	}

	m.SetIMEComposing(true)
	caretBefore := b.anchor
	m.Handle(key('j'), b)
	if b.anchor == caretBefore {
		t.Fatal("Normal motion keys must work while an IME composition is active")
	}
}

// TestMacroRecordReplay records an x-delete into register a, replays it with
// @a, then repeats the register with @@: the buffer loses one character per
// replay and the macro never records its own playback.
func TestMacroRecordReplay(t *testing.T) {
	b := &memBuf{text: "abcdef"}
	m := &Machine{}
	m.Reset()

	m.Handle(key('q'), b)
	m.Handle(key('a'), b)
	m.Handle(key('x'), b)
	m.Handle(key('q'), b)
	if b.text != "bcdef" {
		t.Fatalf("recorded delete should apply once: %q", b.text)
	}

	m.Handle(key('l'), b)
	m.Handle(key('l'), b)
	m.Handle(key('@'), b)
	m.Handle(key('a'), b)
	if b.text != "bcef" {
		t.Fatalf("@a should replay the recorded delete: %q", b.text)
	}

	m.Handle(key('@'), b)
	m.Handle(key('@'), b)
	if b.text != "bcf" {
		t.Fatalf("@@ should repeat the last macro register: %q", b.text)
	}
}

// TestBlockVisualDelete selects a rectangle with Ctrl-V, moves down and right,
// then deletes: only the selected column segment on each line is removed.
func TestBlockVisualDelete(t *testing.T) {
	b := &memBuf{text: "aaaa bbbb\ncccc dddd\neeee ffff"}
	m := &Machine{}
	m.Reset()

	m.Handle(named("CtrlV"), b)
	m.Handle(key('j'), b)
	m.Handle(key('j'), b)
	m.Handle(key('l'), b)
	m.Handle(key('d'), b)

	want := "aaa bbbb\nccc dddd\neee ffff"
	if b.text != want {
		t.Errorf("block delete = %q, want %q", b.text, want)
	}
	if m.Mode != Normal {
		t.Errorf("after block delete mode = %d, want Normal", m.Mode)
	}
}

// TestBlockPendingInsert records the unfinished block Insert spec: I and A
// remember the anchor/head and leave the machine in Insert mode; c deletes
// the block first and remembers the change.
func TestBlockPendingInsert(t *testing.T) {
	for _, spec := range []struct {
		key  rune
		want byte
	}{
		{'I', 'I'},
		{'A', 'A'},
	} {
		b := &memBuf{text: "aaaa\ncccc"}
		m := &Machine{}
		m.Reset()
		m.Handle(named("CtrlV"), b)
		m.Handle(key('j'), b)
		m.Handle(key(spec.key), b)
		if m.Mode != Insert {
			t.Errorf("%c: should enter Insert", spec.key)
		}
		pending := m.BlockPending()
		if pending == nil || pending.Kind != spec.want {
			t.Errorf("%c: pending = %+v", spec.key, pending)
		}
	}

	b := &memBuf{text: "aaaa\ncccc"}
	m := &Machine{}
	m.Reset()
	m.Handle(named("CtrlV"), b)
	m.Handle(key('j'), b)
	m.Handle(key('l'), b)
	m.Handle(key('c'), b)
	if m.Mode != Insert || m.BlockPending() == nil {
		t.Error("block c should delete the block and enter Insert with a pending change")
	}
	if b.text == "aaaa\ncccc" {
		t.Error("block c should delete the selected segments")
	}
}

// TestDotRepeat replays the last Normal-mode edit: two dw commands remove the
// first two words, and the undo history records both deletions.
func TestDotRepeat(t *testing.T) {
	b := &memBuf{text: "foo bar baz"}
	m := &Machine{}
	m.Reset()

	m.Handle(key('d'), b)
	m.Handle(key('w'), b)
	first := b.text
	m.Handle(key('.'), b)

	if b.text == first || !strings.Contains(b.text, "baz") {
		t.Errorf("dot repeat should repeat the word delete: first=%q now=%q", first, b.text)
	}
	if len(b.undo) < 2 {
		t.Errorf("expected two recorded deletions, undo=%d", len(b.undo))
	}
}
