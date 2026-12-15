// Package vim is the editor-mode-agnostic Vim state machine: Normal, Insert,
// Visual and a command-line for : commands and / ? search. It drives any
// editor through the Buffer interface, so the same machine backs the rich
// text and the Markdown source editors and can be unit tested without MyGo.
package vim

// Mode is one of the Vim modes the machine tracks.
type Mode int

const (
	// Normal moves the caret and edits through operators such as dd and yy.
	Normal Mode = iota
	// Insert lets the editor's own text entry take over; the machine only
	// watches for Escape back to Normal.
	Insert
	// Visual extends a selection from a fixed anchor.
	Visual
	// CmdLine collects a : command or a / ? search query in an app-level
	// input field.
	CmdLine
)

// Key is the key the machine is asked to handle. Name names the named keys;
// Rune holds the typed character for letter and punctuation keys.
type Key struct {
	Rune rune
	Name string // "", "Enter", "Escape", "Backspace", "Delete", "Space", "CtrlR"
}

// Buffer is the editing surface the machine moves and edits. Offsets are rune
// offsets into the whole document; SetCaret takes anchor then head.
type Buffer interface {
	Text() string
	Caret() (anchor, head int)
	SetCaret(anchor, head int)
	Replace(start, end int, text string)
	Undo() bool
	Redo() bool
}

// Machine holds the transient Vim state. The app keeps one per window and
// resets it when the document or the focus changes.
type Machine struct {
	Mode Mode

	// pending is a partly typed operator or digraph: "d", "y" or "g".
	pending string
	// cmd collects the CmdLine buffer; cmdKind is ':' for a command, '/' or
	// '?' for a search.
	cmd     string
	cmdKind rune

	lastSearch string
	backward   bool
	match      int

	// yank is the last deleted or copied text; linewise pastes a whole line.
	yank     string
	linewise bool
	// yankDirty reports whether the register changed since the last sync, so
	// the app can mirror it to the system clipboard when that preference is
	// on.
	yankDirty bool

	// anchor fixes the Visual selection; head moves with the motion keys.
	anchor int

	// Command is the app-level command the machine requests after Handle,
	// one of "w", "q", "noh"; the app reads and clears it.
	Command string
	// Msg is a short status message for the command, such as an unknown
	// command.
	Msg string
}

func (m *Machine) setYank(text string, linewise bool) {
	m.yank, m.linewise, m.yankDirty = text, linewise, true
}

// Register returns the current yank register and whether it is linewise.
func (m *Machine) Register() (string, bool) { return m.yank, m.linewise }

// SetRegister replaces the yank register, as a paste from the system
// clipboard does.
func (m *Machine) SetRegister(text string, linewise bool) {
	m.yank, m.linewise, m.yankDirty = text, linewise, false
}

// YankDirty reports whether the register changed since ClearYankDirty.
func (m *Machine) YankDirty() bool { return m.yankDirty }

// ClearYankDirty clears the register-changed flag after a clipboard sync.
func (m *Machine) ClearYankDirty() { m.yankDirty = false }

// SetCmd sets the command-line buffer, as the app-level input field types it.
func (m *Machine) SetCmd(s string) { m.cmd = s }

// Submit runs the current command or search query, as Enter does.
func (m *Machine) Submit(b Buffer) { m.cmdLine(Key{Name: "Enter"}, b) }

// Cancel leaves the command line without running anything.
func (m *Machine) Cancel() { m.Mode = Normal; m.cmd = "" }

// Reset leaves the machine in Normal mode and clears pending state.
func (m *Machine) Reset() {
	m.Mode = Normal
	m.pending = ""
	m.cmd = ""
	m.cmdKind = 0
	m.Command = ""
	m.Msg = ""
}

// Label is the status-bar mode label, as Vim shows it: "-- NORMAL --".
func (m *Machine) Label() string {
	switch m.Mode {
	case Insert:
		return "-- INSERT --"
	case Visual:
		return "-- VISUAL --"
	case CmdLine:
		return "-- CMDLINE --"
	default:
		return "-- NORMAL --"
	}
}

// Handle feeds one key to the machine. It reports whether the machine took
// the key: false lets the underlying editor act on it, as typed text does in
// Insert mode.
func (m *Machine) Handle(k Key, b Buffer) (took bool) {
	m.Command = ""
	switch m.Mode {
	case Insert:
		if k.Name == "Escape" {
			m.Mode = Normal
			m.pending = ""
			return true
		}
		return false
	case Visual:
		return m.visual(k, b)
	case CmdLine:
		m.cmdLine(k, b)
		return true
	default:
		return m.normal(k, b)
	}
}

// --- Normal -----------------------------------------------------------------

func (m *Machine) normal(k Key, b Buffer) bool {
	switch k.Name {
	case "Escape":
		m.pending = ""
		return true
	case "CtrlR":
		b.Redo()
		return true
	}
	r := k.Rune

	// Operator + motion or doubled operator.
	if m.pending != "" {
		return m.operatorSecond(r, b)
	}

	switch r {
	case 'd', 'y':
		m.pending = string(r)
		return true
	case 'g':
		m.pending = "g"
		return true
	case 'h':
		m.move(b, caret(b)-1, false)
	case 'l':
		m.move(b, caret(b)+1, false)
	case 'j':
		m.moveLine(b, +1)
	case 'k':
		m.moveLine(b, -1)
	case 'w':
		m.move(b, wordNext(text(b), caret(b)), false)
	case 'b':
		m.move(b, wordPrev(text(b), caret(b)), false)
	case 'e':
		m.move(b, wordEnd(text(b), caret(b)), false)
	case '0':
		m.move(b, lineStart(text(b), caret(b)), false)
	case '$':
		m.move(b, lineEnd(text(b), caret(b)), false)
	case 'G':
		m.move(b, len([]rune(text(b))), false)
	case 'i':
		m.Mode = Insert
	case 'I':
		b.SetCaret(lineStart(text(b), caret(b)), lineStart(text(b), caret(b)))
		m.Mode = Insert
	case 'a':
		m.move(b, caret(b)+1, false)
		m.Mode = Insert
	case 'A':
		b.SetCaret(lineEnd(text(b), caret(b)), lineEnd(text(b), caret(b)))
		m.Mode = Insert
	case 'o':
		m.openLine(b, false)
	case 'O':
		m.openLine(b, true)
	case 'x':
		m.deleteChar(b)
	case 'p':
		m.put(b, false)
	case 'P':
		m.put(b, true)
	case 'u':
		b.Undo()
	case 'v':
		m.anchor = caret(b)
		m.Mode = Visual
	case '/', '?':
		m.startSearch(r, b)
	case ':':
		m.cmdKind = ':'
		m.cmd = ""
		m.Mode = CmdLine
	case 'n':
		m.repeatSearch(b, false)
	case 'N':
		m.repeatSearch(b, true)
	default:
		// An unmapped Normal key is left for the editor but the pending
		// operator, if any, is cancelled so a stray key cannot stick.
		m.pending = ""
	}
	return true
}

// operatorSecond finishes a pending d/y operator or a gg digraph.
func (m *Machine) operatorSecond(r rune, b Buffer) bool {
	pending := m.pending
	m.pending = ""
	t := text(b)
	head := caret(b)
	switch pending {
	case "g":
		if r == 'g' {
			m.move(b, 0, false)
		}
		return true
	case "d":
		switch r {
		case 'd':
			m.deleteLine(b)
		case 'w':
			m.deleteRange(b, head, wordNext(t, head), false)
		case 'b':
			m.deleteRange(b, wordPrev(t, head), head, false)
		case 'e':
			m.deleteRange(b, head, wordEnd(t, head)+1, false)
		case '0':
			m.deleteRange(b, lineStart(t, head), head, false)
		case '$':
			m.deleteRange(b, head, lineEnd(t, head), false)
		case 'h':
			m.deleteRange(b, head-1, head, false)
		case 'l':
			m.deleteRange(b, head, head+1, false)
		}
	case "y":
		switch r {
		case 'y':
			m.yankLine(b)
		case 'w':
			m.yankRange(b, head, wordNext(t, head), false)
		case 'b':
			m.yankRange(b, wordPrev(t, head), head, false)
		case 'e':
			m.yankRange(b, head, wordEnd(t, head)+1, false)
		}
	}
	return true
}

// --- Visual -----------------------------------------------------------------

func (m *Machine) visual(k Key, b Buffer) bool {
	t := text(b)
	head := caret(b)
	switch k.Name {
	case "Escape":
		m.Mode = Normal
		return true
	}
	switch k.Rune {
	case 'h':
		head--
	case 'l':
		head++
	case 'j':
		head = nextLineStart(t, head)
	case 'k':
		head = prevLineStart(t, head)
	case 'w':
		head = wordNext(t, head)
	case 'b':
		head = wordPrev(t, head)
	case 'e':
		head = wordEnd(t, head)
	case 'v':
		m.Mode = Normal
		return true
	case 'y':
		m.yankRange(b, m.anchor, head, false)
		m.Mode = Normal
		return true
	case 'd', 'x':
		m.deleteRange(b, m.anchor, head, false)
		m.Mode = Normal
		return true
	}
	head = clamp(head, 0, len([]rune(t)))
	b.SetCaret(m.anchor, head)
	return true
}

// --- CmdLine ----------------------------------------------------------------

func (m *Machine) cmdLine(k Key, b Buffer) {
	switch k.Name {
	case "Escape":
		m.Mode = Normal
		m.cmd = ""
		return
	case "Enter":
		cmd := m.cmd
		m.Mode = Normal
		m.cmd = ""
		if m.cmdKind == ':' {
			m.runCommand(cmd)
		} else if cmd != "" {
			m.lastSearch = cmd
			m.backward = m.cmdKind == '?'
			m.searchFrom(b, caret(b), m.backward)
		}
		return
	case "Backspace":
		if n := len([]rune(m.cmd)); n > 0 {
			m.cmd = string([]rune(m.cmd)[:n-1])
		}
		return
	}
	if k.Rune != 0 {
		m.cmd += string(k.Rune)
	}
}

func (m *Machine) runCommand(cmd string) {
	fields := fields(cmd)
	if len(fields) == 0 {
		return
	}
	switch fields[0] {
	case "w":
		m.Command = "w"
	case "q":
		m.Command = "q"
	case "noh", "nohlsearch":
		m.Command = "noh"
	default:
		m.Msg = "未识别的命令: " + fields[0]
	}
}

// --- Search -----------------------------------------------------------------

func (m *Machine) startSearch(kind rune, b Buffer) {
	m.cmdKind = kind
	m.cmd = ""
	m.backward = kind == '?'
	m.Mode = CmdLine
}

func (m *Machine) repeatSearch(b Buffer, opposite bool) {
	if m.lastSearch == "" {
		return
	}
	backward := m.backward
	if opposite {
		backward = !backward
	}
	head := caret(b)
	if backward {
		head--
	} else {
		head++
	}
	m.searchFrom(b, head, backward)
}

func (m *Machine) searchFrom(b Buffer, from int, backward bool) {
	t := []rune(text(b))
	q := m.lastSearch
	if q == "" || len(t) == 0 {
		return
	}
	qt := []rune(q)
	idx := -1
	if backward {
		idx = lastRuneIndex(t, qt, from)
		if idx < 0 {
			idx = lastRuneIndex(t, qt, len(t))
		}
	} else {
		idx = runeIndex(t, qt, from)
		if idx < 0 {
			idx = runeIndex(t, qt, 0)
		}
	}
	if idx >= 0 {
		m.match = idx
		b.SetCaret(idx, idx)
	}
}

// --- Editing helpers ---------------------------------------------------------

func (m *Machine) deleteLine(b Buffer) {
	t := text(b)
	start := lineStart(t, caret(b))
	end := lineEnd(t, caret(b))
	if end < len([]rune(t)) {
		end++ // swallow the newline, as Vim dd does.
	}
	m.setYank(slice(t, start, lineEnd(t, caret(b))), true)
	b.Replace(start, end, "")
	b.SetCaret(start, start)
}

func (m *Machine) yankLine(b Buffer) {
	t := text(b)
	m.setYank(slice(t, lineStart(t, caret(b)), lineEnd(t, caret(b))), true)
}

func (m *Machine) yankRange(b Buffer, a, z int, linewise bool) {
	a, z = order(a, z)
	m.setYank(slice(text(b), a, z), linewise)
}

func (m *Machine) deleteRange(b Buffer, a, z int, linewise bool) {
	a, z = order(a, z)
	t := text(b)
	if z > len([]rune(t)) {
		z = len([]rune(t))
	}
	m.setYank(slice(t, a, z), linewise)
	b.Replace(a, z, "")
	b.SetCaret(a, a)
}

func (m *Machine) deleteChar(b Buffer) {
	t := text(b)
	head := caret(b)
	if head >= len([]rune(t)) {
		return
	}
	m.setYank(slice(t, head, head+1), false)
	b.Replace(head, head+1, "")
}

func (m *Machine) put(b Buffer, before bool) {
	if m.yank == "" {
		return
	}
	t := text(b)
	head := caret(b)
	if m.linewise {
		if before {
			start := lineStart(t, head)
			b.Replace(start, start, m.yank+"\n")
			b.SetCaret(start, start)
		} else {
			end := lineEnd(t, head)
			at := end
			if end < len([]rune(t)) {
				at++
			}
			b.Replace(at, at, m.yank+"\n")
			b.SetCaret(at, at)
		}
		return
	}
	if before {
		b.Replace(head, head, m.yank)
	} else {
		at := min(head+1, len([]rune(t)))
		b.Replace(at, at, m.yank)
	}
}

func (m *Machine) openLine(b Buffer, above bool) {
	t := text(b)
	head := caret(b)
	if above {
		start := lineStart(t, head)
		b.Replace(start, start, "\n")
		b.SetCaret(start, start)
	} else {
		end := lineEnd(t, head)
		b.Replace(end, end, "\n")
		b.SetCaret(end+1, end+1)
	}
	m.Mode = Insert
}

func (m *Machine) move(b Buffer, target int, _ bool) {
	t := text(b)
	target = clamp(target, 0, len([]rune(t)))
	b.SetCaret(target, target)
}

func (m *Machine) moveLine(b Buffer, delta int) {
	t := text(b)
	head := caret(b)
	target := head
	if delta > 0 {
		target = nextLineStart(t, head)
	} else {
		target = prevLineStart(t, head)
	}
	m.move(b, target, false)
}

// --- small text helpers ------------------------------------------------------

func caret(b Buffer) int {
	_, head := b.Caret()
	return head
}

func text(b Buffer) string { return b.Text() }

func slice(t string, a, z int) string {
	r := []rune(t)
	a, z = order(a, z)
	if z > len(r) {
		z = len(r)
	}
	return string(r[a:z])
}

func lineStart(t string, off int) int {
	r := []rune(t)
	for off > 0 && r[off-1] != '\n' {
		off--
	}
	return off
}

func lineEnd(t string, off int) int {
	r := []rune(t)
	for off < len(r) && r[off] != '\n' {
		off++
	}
	return off
}

func nextLineStart(t string, off int) int {
	r := []rune(t)
	end := lineEnd(t, off)
	if end >= len(r) {
		return off
	}
	return end + 1
}

func prevLineStart(t string, off int) int {
	start := lineStart(t, off)
	if start == 0 {
		return 0
	}
	prev := start - 1
	for prev > 0 && runeAt(t, prev-1) != '\n' {
		prev--
	}
	return prev
}

func wordNext(t string, off int) int {
	r := []rune(t)
	n := len(r)
	for off < n && !isWord(r[off]) {
		off++
	}
	for off < n && isWord(r[off]) {
		off++
	}
	for off < n && !isWord(r[off]) {
		off++
	}
	return clamp(off, 0, n)
}

func wordPrev(t string, off int) int {
	r := []rune(t)
	for off > 0 && !isWord(r[off-1]) {
		off--
	}
	for off > 0 && isWord(r[off-1]) {
		off--
	}
	return clamp(off, 0, len(r))
}

func wordEnd(t string, off int) int {
	r := []rune(t)
	n := len(r)
	if off >= n {
		return n
	}
	if !isWord(r[off]) {
		off++
	}
	for off < n && !isWord(r[off]) {
		off++
	}
	for off < n && isWord(r[off]) {
		off++
	}
	return clamp(off-1, 0, n-1)
}

func runeIndex(t, q []rune, from int) int {
	if len(q) == 0 || from > len(t) {
		return -1
	}
	for i := max(from, 0); i+len(q) <= len(t); i++ {
		if matchRunes(t, q, i) {
			return i
		}
	}
	return -1
}

func lastRuneIndex(t, q []rune, upTo int) int {
	if len(q) == 0 {
		return -1
	}
	for i := min(upTo, len(t)) - len(q); i >= 0; i-- {
		if matchRunes(t, q, i) {
			return i
		}
	}
	return -1
}

func matchRunes(t, q []rune, i int) bool {
	for k := range q {
		if t[i+k] != q[k] {
			return false
		}
	}
	return true
}

func runeAt(t string, i int) rune {
	r := []rune(t)
	if i < 0 || i >= len(r) {
		return 0
	}
	return r[i]
}

func isWord(r rune) bool {
	return r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

func order(a, z int) (int, int) {
	if a > z {
		return z, a
	}
	return a, z
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func fields(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == ' ' || r == '\t' {
			if cur != "" {
				out = append(out, cur)
				cur = ""
			}
			continue
		}
		cur += string(r)
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}
