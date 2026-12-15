package vim

import "testing"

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
