package vim

import (
	"testing"
)

type snapshot struct {
	text         string
	anchor, head int
}

type memBuf struct {
	text   string
	anchor int
	head   int
	undo   []snapshot
	redo   []snapshot
}

func (m *memBuf) Text() string      { return m.text }
func (m *memBuf) Caret() (int, int) { return m.anchor, m.head }
func (m *memBuf) SetCaret(a, h int) { m.anchor, m.head = a, h }
func (m *memBuf) Replace(s, e int, text string) {
	m.pushUndo()
	r := []rune(m.text)
	if s < 0 {
		s = 0
	}
	if e > len(r) {
		e = len(r)
	}
	m.text = string(r[:s]) + text + string(r[e:])
	m.redo = nil
}

func (m *memBuf) pushUndo() {
	m.undo = append(m.undo, snapshot{m.text, m.anchor, m.head})
}

func (m *memBuf) Undo() bool {
	if len(m.undo) == 0 {
		return false
	}
	last := m.undo[len(m.undo)-1]
	m.undo = m.undo[:len(m.undo)-1]
	m.redo = append(m.redo, snapshot{m.text, m.anchor, m.head})
	m.text, m.anchor, m.head = last.text, last.anchor, last.head
	return true
}

func (m *memBuf) Redo() bool {
	if len(m.redo) == 0 {
		return false
	}
	last := m.redo[len(m.redo)-1]
	m.redo = m.redo[:len(m.redo)-1]
	m.undo = append(m.undo, snapshot{m.text, m.anchor, m.head})
	m.text, m.anchor, m.head = last.text, last.anchor, last.head
	return true
}

func key(r rune) Key     { return Key{Rune: r} }
func named(n string) Key { return Key{Name: n} }

func TestMotions(t *testing.T) {
	b := &memBuf{text: "hello world\nfoo bar"}
	m := &Machine{}
	steps := []struct {
		key  Key
		head int
	}{
		{key('$'), 11}, {key('0'), 0}, {key('l'), 1}, {key('h'), 0},
		{key('w'), 6}, {key('b'), 0}, {key('e'), 4}, {key('j'), 12},
		{key('k'), 0}, {key('G'), len(b.text)}, {key('g'), len(b.text)}, {key('g'), 0},
	}
	for _, s := range steps {
		m.Handle(s.key, b)
		if b.head != s.head {
			t.Errorf("after %v: head = %d, want %d", s.key, b.head, s.head)
		}
	}
}

func TestDeleteLineYankPutAndUndo(t *testing.T) {
	b := &memBuf{text: "aaa\nbbb\nccc"}
	m := &Machine{}
	m.Handle(key('d'), b)
	m.Handle(key('d'), b)
	if b.text != "bbb\nccc" {
		t.Fatalf("dd text = %q", b.text)
	}
	m.Handle(key('y'), b)
	m.Handle(key('y'), b)
	m.Handle(key('p'), b)
	if b.text != "bbb\nbbb\nccc" {
		t.Fatalf("yy p text = %q", b.text)
	}
	m.Handle(key('u'), b)
	if b.text != "bbb\nccc" {
		t.Fatalf("undo text = %q", b.text)
	}
	m.Handle(named("CtrlR"), b)
	if b.text != "bbb\nbbb\nccc" {
		t.Fatalf("redo text = %q", b.text)
	}
}

func TestVisualDelete(t *testing.T) {
	b := &memBuf{text: "alpha beta\ngamma delta"}
	m := &Machine{}
	m.Handle(key('v'), b)
	m.Handle(key('j'), b)
	m.Handle(key('l'), b)
	m.Handle(key('d'), b)
	if m.Mode != Normal {
		t.Errorf("mode = %v, want Normal", m.Mode)
	}
	if b.text == "alpha beta\ngamma delta" {
		t.Error("visual d should delete the selection")
	}
}

func TestSearchForwardBackwardAndRepeat(t *testing.T) {
	b := &memBuf{text: "alpha beta gamma beta"}
	m := &Machine{}
	m.Handle(key('/'), b)
	m.Handle(key('b'), b)
	m.Handle(key('e'), b)
	m.Handle(key('t'), b)
	m.Handle(named("Enter"), b)
	if b.head != 6 {
		t.Errorf("forward match head = %d, want 6", b.head)
	}
	m.Handle(key('n'), b)
	if b.head != 17 {
		t.Errorf("repeat match head = %d, want 17", b.head)
	}
	m.Handle(key('?'), b)
	m.Handle(key('g'), b)
	m.Handle(key('a'), b)
	m.Handle(key('m'), b)
	m.Handle(key('m'), b)
	m.Handle(key('a'), b)
	m.Handle(named("Enter"), b)
	if b.head != 11 {
		t.Errorf("backward match head = %d, want 11", b.head)
	}
}

func TestCommands(t *testing.T) {
	b := &memBuf{text: "x"}
	m := &Machine{}
	run := func(cmd string) {
		m.Handle(key(':'), b)
		for _, r := range cmd {
			m.Handle(key(r), b)
		}
		m.Handle(named("Enter"), b)
	}
	run("w")
	if m.Command != "w" {
		t.Errorf("Command = %q, want w", m.Command)
	}
	run("q")
	if m.Command != "q" {
		t.Errorf("Command = %q, want q", m.Command)
	}
	run("noh")
	if m.Command != "noh" {
		t.Errorf("Command = %q, want noh", m.Command)
	}
	// Escape cancels the command line without running anything.
	m.Handle(key(':'), b)
	m.Handle(key('x'), b)
	m.Handle(named("Escape"), b)
	if m.Mode != Normal || m.cmd != "" {
		t.Errorf("escape left mode %v cmd %q", m.Mode, m.cmd)
	}
}

func TestInsertModeLetsEditorType(t *testing.T) {
	b := &memBuf{text: ""}
	m := &Machine{}
	m.Handle(key('i'), b)
	if m.Mode != Insert {
		t.Fatalf("mode = %v, want Insert", m.Mode)
	}
	if m.Handle(key('a'), b) {
		t.Error("Insert should pass typed keys to the editor")
	}
	if !m.Handle(named("Escape"), b) || m.Mode != Normal {
		t.Error("Escape should leave Insert and return to Normal")
	}
}

func TestUnmappedNormalKeysDoNotPanic(t *testing.T) {
	b := &memBuf{text: "one two three"}
	m := &Machine{}
	for _, r := range []rune{'z', 'q', 'Q', '?', '!', ';', ','} {
		m.Handle(key(r), b)
	}
	m.Handle(named("Enter"), b)
	m.Handle(named("Delete"), b)
	if b.head != 0 {
		t.Errorf("caret moved unexpectedly: %d", b.head)
	}
}

func TestOpenLine(t *testing.T) {
	b := &memBuf{text: "first\nthird"}
	m := &Machine{}
	m.Handle(key('o'), b)
	if m.Mode != Insert || b.text != "first\n\nthird" {
		t.Errorf("o: mode %v text %q", m.Mode, b.text)
	}
	b2 := &memBuf{text: "first\nthird", head: 6}
	m2 := &Machine{}
	m2.Handle(key('O'), b2)
	if b2.text != "first\n\nthird" || b2.head != 6 {
		t.Errorf("O: text %q head %d", b2.text, b2.head)
	}
}
