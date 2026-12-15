// Package vim is the editor-mode-agnostic Vim state machine: Normal, Insert,
// Visual and a command-line for : commands and / ? search. It drives any
// editor through the Buffer interface, so the same machine backs the rich
// text and the Markdown source editors and can be unit tested without MyGo.
package vim

import (
	"strings"
	"unicode"
)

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

// pager is an optional Buffer extension reporting the visible line count.
// Buffers without it fall back to a fixed half-page for Ctrl-d / Ctrl-u.
type pager interface {
	PageHeight() int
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
	// visualKind distinguishes character-wise (0) and line-wise (1) Visual
	// mode; Ctrl-V block-wise selection is not supported yet.
	visualKind int

	// lastAnchor / lastHead remember the previous Visual selection so gv
	// restores it; lastVisual reports whether that pair is populated.
	lastAnchor, lastHead int
	lastVisual           bool

	// imeComposing reports an active input-method composition. While it is
	// on, Escape first cancels the composition instead of leaving Insert;
	// Normal-mode operators still take their keys.
	imeComposing bool

	// Macros: q{reg} records, q stops, @{reg} plays, @@ repeats the last
	// register. Registers are a-z plus the unnamed `"` register.
	macros       map[rune][]Key
	recReg       rune
	recording    bool
	recKeys      []Key
	lastMacroReg rune
	pendingReg   bool
	pendingAt    bool

	// replay drains a macro or the dot-repeat recipe one key at a time.
	replay []Key
	// lastRecipe is the key sequence that formed the last Normal-mode edit;
	// "." replays it.
	lastRecipe []Key
	recipe     []Key

	// blockPending records an unfinished block-wise Insert (`I` / `A` in
	// Visual-Block) so the app glue can mirror the inserted text onto the
	// other lines of the block when Insert ends.
	blockPending *BlockInsert

	// Command is the app-level command the machine requests after Handle,
	// one of "w", "q", "noh"; the app reads and clears it.
	Command string
	// Msg is a short status message for the command, such as an unknown
	// command.
	Msg string
}

// BlockInsert records an unfinished Visual-Block Insert: the anchor/head
// offsets of the block when I/A was pressed, and whether it inserts before
// (I) or after (A) each block line's selected span.
type BlockInsert struct {
	Kind         byte
	Anchor, Head int
}

// BlockPending reports the unfinished block Insert, if any.
func (m *Machine) BlockPending() *BlockInsert { return m.blockPending }

// EnterBlockVisual starts Visual-Block mode from the buffer caret; the app
// glue and tests use it to open a block selection without a Ctrl-V event.
func (m *Machine) EnterBlockVisual(b Buffer) {
	m.anchor = caret(b)
	m.visualKind = 2
	m.Mode = Visual
}

// ClearBlockPending drops the remembered block Insert after the app glue has
// mirrored its inserted text onto the other block lines.
func (m *Machine) ClearBlockPending() { m.blockPending = nil }

// SetIMEComposing records whether the active input method is composing
// text. It lets Escape cancel the composition before it returns to Normal,
// and keeps Normal-mode operators working while the IME is on.
func (m *Machine) SetIMEComposing(on bool) { m.imeComposing = on }

// VisualKind reports the active Visual mode: 0 character-wise, 1 line-wise.
func (m *Machine) VisualKind() int { return m.visualKind }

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
	m.match = -1
	m.recording = false
	m.pendingReg = false
	m.replay = nil
	m.recipe = nil
	m.blockPending = nil
}

// Label is the status-bar mode label, as Vim shows it: "-- NORMAL --".
func (m *Machine) Label() string {
	switch m.Mode {
	case Insert:
		return "-- INSERT --"
	case Visual:
		if m.visualKind == 1 {
			return "-- VISUAL LINE --"
		}
		if m.visualKind == 2 {
			return "-- VISUAL BLOCK --"
		}
		return "-- VISUAL --"
	case CmdLine:
		return "-- CMDLINE --"
	default:
		return "-- NORMAL --"
	}
}

// Handle feeds one key to the machine. It reports whether the machine took
// the key: false lets the underlying editor act on it, as typed text does in
// Insert mode. Recorded macro and dot-repeat keys are drained through dispatch
// directly, so they are not appended to the recording buffer.
func (m *Machine) Handle(k Key, b Buffer) (took bool) {
	if m.recording {
		defer func() {
			// The stop key (q) and the register-selection key are not part of
			// the recorded sequence: dispatch flips recording off / on before
			// this deferred append runs.
			if m.recording {
				m.recKeys = append(m.recKeys, k)
			}
		}()
	}
	if len(m.replay) > 0 {
		kk := m.replay[0]
		m.replay = m.replay[1:]
		return m.dispatch(kk, b)
	}
	return m.dispatch(k, b)
}

func (m *Machine) dispatch(k Key, b Buffer) (took bool) {
	m.Command = ""
	switch m.Mode {
	case Insert:
		if k.Name == "Escape" {
			// An active IME composition is cancelled first; a second
			// Escape (or Escape with no composition) leaves Insert.
			if m.imeComposing {
				m.imeComposing = false
				return true
			}
			m.Mode = Normal
			m.pending = ""
			m.blockPending = nil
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
		m.recipe = nil
		return true
	case "CtrlR":
		b.Redo()
		return true
	case "CtrlD":
		m.scrollHalf(b, +1)
		return true
	case "CtrlU":
		m.scrollHalf(b, -1)
		return true
	case "CtrlV":
		m.anchor = caret(b)
		m.visualKind = 2
		m.Mode = Visual
		return true
	}
	r := k.Rune

	// Pending macro register: q{reg} records, @{reg} plays, @@ repeats the
	// last register.
	if m.pendingReg {
		wasAt := m.pendingAt
		reg := r
		m.pendingReg, m.pendingAt = false, false
		switch {
		case r == '@' && wasAt:
			m.playMacro(m.lastMacroReg, b)
		case (r >= 'a' && r <= 'z') || r == '"':
			if wasAt {
				m.lastMacroReg = reg
				m.playMacro(reg, b)
			} else {
				if m.macros == nil {
					m.macros = map[rune][]Key{}
				}
				m.recReg = reg
				m.recording = true
				m.recKeys = nil
			}
		default:
			m.Msg = "无效的宏寄存器"
		}
		return true
	}

	if m.pending != "" {
		return m.operatorSecond(r, b)
	}

	m.recipe = nil
	switch r {
	case 'd', 'y', 'c':
		m.pending = string(r)
		m.recipe = []Key{k}
	case 'g':
		m.pending = "g"
		m.recipe = []Key{k}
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
		m.snapshotRecipe()
	case 'O':
		m.openLine(b, true)
		m.snapshotRecipe()
	case 'x':
		m.deleteChar(b)
		m.snapshotRecipe()
	case 'p':
		m.put(b, false)
		m.snapshotRecipe()
	case 'P':
		m.put(b, true)
		m.snapshotRecipe()
	case 'u':
		b.Undo()
	case 'v':
		m.anchor = caret(b)
		m.visualKind = 0
		m.Mode = Visual
	case 'V':
		m.enterLineVisual(b)
	case '*':
		m.searchWord(b, false)
	case '#':
		m.searchWord(b, true)
	case 'q':
		if m.recording {
			m.macros[m.recReg] = m.recKeys
			m.recording = false
			m.pendingReg = false
			return true
		}
		m.pendingReg, m.pendingAt = true, false
	case '@':
		if m.pendingReg {
			m.playMacro(m.lastMacroReg, b)
			return true
		}
		m.pendingReg, m.pendingAt = true, true
	case '.':
		m.replayRecipe(b)
	case 'J':
		m.joinLines(b)
		m.snapshotRecipe()
	case '~':
		m.toggleCase(b)
		m.snapshotRecipe()
	case '>':
		m.pending = ">"
		m.recipe = []Key{k}
	case '<':
		m.pending = "<"
		m.recipe = []Key{k}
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
		m.pending = ""
	}
	return true
}

// snapshotRecipe copies the keys that formed the just-completed edit into the
// dot-repeat recipe; an empty recipe stays empty so "." reports "no change".
func (m *Machine) snapshotRecipe() {
	if len(m.recipe) > 0 {
		m.lastRecipe = append([]Key(nil), m.recipe...)
	}
	m.recipe = nil
}

// playMacro replays the recorded key sequence for register reg through
// dispatch, so a recorded edit repeats as the same machine commands.
func (m *Machine) playMacro(reg rune, b Buffer) {
	if reg == 0 {
		m.Msg = "宏为空"
		return
	}
	keys := m.macros[reg]
	if len(keys) == 0 {
		m.Msg = "宏为空"
		return
	}
	m.replay = append(m.replay, keys...)
	m.drainReplay(b)
}

// replayRecipe repeats the last Normal-mode edit through the replay queue.
func (m *Machine) replayRecipe(b Buffer) {
	if len(m.lastRecipe) == 0 {
		m.Msg = "无可重复修改"
		return
	}
	m.replay = append(m.replay, m.lastRecipe...)
	m.drainReplay(b)
}

func (m *Machine) drainReplay(b Buffer) {
	for len(m.replay) > 0 {
		kk := m.replay[0]
		m.replay = m.replay[1:]
		m.dispatch(kk, b)
	}
}

// operatorSecond finishes a pending operator, digraph or doubled operator.
// "di" / "da" / "ci" / "ca" keep the i/a suffix pending until the text
// object character arrives as the third key.
func (m *Machine) operatorSecond(r rune, b Buffer) bool {
	pending := m.pending
	m.pending = ""
	m.recipe = append(m.recipe, Key{Rune: r})
	edited := false
	switch pending {
	case "g":
		switch r {
		case 'g':
			m.move(b, 0, false)
		case 'v':
			m.reselectVisual(b)
		}
		return true
	case ">":
		if r == '>' {
			m.indentLine(b, +1)
			edited = true
		}
	case "<":
		if r == '<' {
			m.indentLine(b, -1)
			edited = true
		}
	case "d", "y", "c":
		if r == 'i' || r == 'a' {
			m.pending = pending + string(r)
			return true
		}
		m.motionOperator(pending, r, b)
		edited = pending != "y"
	case "di", "da", "ci", "ca":
		m.objectOperator(pending, r, b)
		edited = pending[0] != 'y'
	}
	if edited {
		m.snapshotRecipe()
	}
	return true
}

// motionOperator applies a d/y/c operator to a motion character.
func (m *Machine) motionOperator(op string, r rune, b Buffer) {
	t := text(b)
	head := caret(b)
	del := func(a, z int) { m.deleteRange(b, a, z, false) }
	yank := func(a, z int) { m.yankRange(b, a, z, false) }
	change := func(a, z int) {
		m.deleteRange(b, a, z, false)
		b.SetCaret(a, a)
		m.Mode = Insert
	}
	switch op {
	case "d":
		switch r {
		case 'd':
			m.deleteLine(b)
		case 'w':
			del(head, wordNext(t, head))
		case 'e':
			del(head, wordEnd(t, head)+1)
		case 'b':
			del(wordPrev(t, head), head)
		case '0':
			del(lineStart(t, head), head)
		case '$':
			del(head, lineEnd(t, head))
		case '^':
			del(lineFirstNonBlank(t, head), head)
		case 'G':
			del(head, len([]rune(t)))
		case 'g':
			del(0, lineEnd(t, head)+1)
		case '{':
			del(paraBackward(t, head), lineEnd(t, head)+1)
		case '}':
			del(lineStart(t, head), paraForward(t, head))
		case 'h':
			del(head-1, head)
		case 'l':
			del(head, head+1)
		}
	case "y":
		switch r {
		case 'y':
			m.yankLine(b)
		case 'w':
			yank(head, wordNext(t, head))
		case 'e':
			yank(head, wordEnd(t, head)+1)
		case 'b':
			yank(wordPrev(t, head), head)
		case '0':
			yank(lineStart(t, head), head)
		case '$':
			yank(head, lineEnd(t, head))
		}
	case "c":
		switch r {
		case 'w':
			change(head, wordNext(t, head))
		case 'e':
			change(head, wordEnd(t, head)+1)
		case 'b':
			change(wordPrev(t, head), head)
		}
	}
}

// objectOperator resolves an i/a text object and applies d, y or c to it.
// A missing pair or word leaves the buffer untouched and reports a message,
// so an incomplete sequence never deletes the wrong range.
func (m *Machine) objectOperator(pending string, r rune, b Buffer) {
	op, inner := pending[0], pending[1] == 'i'
	t := text(b)
	head := caret(b)
	a, z, ok := 0, 0, false
	switch r {
	case 'w':
		a, z, ok = wordObject(t, head, inner)
	case '(', ')':
		a, z, ok = pairObject(t, head, '(', ')', inner)
	case '{', '}':
		a, z, ok = pairObject(t, head, '{', '}', inner)
	case '[', ']':
		a, z, ok = pairObject(t, head, '[', ']', inner)
	case '"':
		a, z, ok = quoteObject(t, head, '"', inner)
	case '\'':
		a, z, ok = quoteObject(t, head, '\'', inner)
	default:
		ok = false
	}
	if !ok {
		m.Msg = "文本对象缺少配对"
		return
	}
	switch op {
	case 'd':
		m.deleteRange(b, a, z, false)
	case 'y':
		m.yankRange(b, a, z, false)
	case 'c':
		m.deleteRange(b, a, z, false)
		b.SetCaret(a, a)
		m.Mode = Insert
	}
}

// --- Visual -----------------------------------------------------------------

func (m *Machine) visual(k Key, b Buffer) bool {
	t := text(b)
	head := caret(b)
	switch k.Name {
	case "Escape":
		m.saveLastVisual(head)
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
	case 'V':
		if m.visualKind == 1 {
			m.enterCharVisual(b)
		} else {
			m.enterLineVisual(b)
		}
		return true
	case 'v':
		m.saveLastVisual(head)
		m.Mode = Normal
		return true
	case 'y':
		if m.visualKind == 2 {
			m.yankBlock(b, m.anchor, head)
		} else {
			m.yankRange(b, m.anchor, head, m.visualKind == 1)
		}
		m.saveLastVisual(head)
		m.Mode = Normal
		return true
	case 'd', 'x':
		if m.visualKind == 2 {
			m.deleteBlock(b, m.anchor, head)
		} else {
			m.deleteRange(b, m.anchor, head, m.visualKind == 1)
		}
		m.saveLastVisual(head)
		m.Mode = Normal
		return true
	case 'c':
		if m.visualKind == 2 {
			m.deleteBlock(b, m.anchor, head)
			m.blockPending = &BlockInsert{Kind: 'c', Anchor: m.anchor, Head: head}
			m.Mode = Insert
			return true
		}
	case 'I':
		if m.visualKind == 2 {
			m.blockPending = &BlockInsert{Kind: 'I', Anchor: m.anchor, Head: head}
			m.Mode = Insert
			return true
		}
	case 'A':
		if m.visualKind == 2 {
			m.blockPending = &BlockInsert{Kind: 'A', Anchor: m.anchor, Head: head}
			m.Mode = Insert
			return true
		}
	}
	head = clamp(head, 0, len([]rune(t)))
	if m.visualKind == 1 {
		a, z := lineRange(t, m.anchor, head)
		m.anchor, head = a, z
	}
	b.SetCaret(m.anchor, head)
	return true
}

// enterLineVisual switches to line-wise Visual from the caret line outward.
func (m *Machine) enterLineVisual(b Buffer) {
	t := text(b)
	head := caret(b)
	m.anchor = lineStart(t, head)
	m.visualKind = 1
	m.Mode = Visual
	b.SetCaret(m.anchor, lineEnd(t, head))
}

// enterCharVisual switches back to character-wise Visual at the caret.
func (m *Machine) enterCharVisual(b Buffer) {
	m.anchor = caret(b)
	m.visualKind = 0
	m.Mode = Visual
	b.SetCaret(m.anchor, m.anchor)
}

// saveLastVisual remembers the current selection for gv, if it spans any
// character or whole line.
func (m *Machine) saveLastVisual(head int) {
	a, z := order(m.anchor, head)
	if a != z {
		m.lastAnchor, m.lastHead, m.lastVisual = a, z, true
	}
}

// reselectVisual restores the selection gv remembers; without one it reports
// a status message and stays in Normal.
func (m *Machine) reselectVisual(b Buffer) {
	if !m.lastVisual {
		m.Msg = "没有上次选择"
		return
	}
	m.Mode = Visual
	m.anchor = m.lastAnchor
	m.visualKind = 0
	b.SetCaret(m.lastAnchor, m.lastHead)
}

// lineRange expands a visual selection to the full lines holding a and z,
// swallowing the trailing newline like Vim's line-wise motion.
func lineRange(t string, a, z int) (int, int) {
	r := []rune(t)
	a = lineStart(t, a)
	z = lineEnd(t, z)
	if z < len(r) {
		z++
	}
	return a, z
}

// searchWord searches the word under the caret, as Vim's * and # do.
func (m *Machine) searchWord(b Buffer, backward bool) {
	t := text(b)
	r := []rune(t)
	head := caret(b)
	ws, we := wordBounds(r, head)
	if ws >= we {
		return
	}
	m.lastSearch = string(r[ws:we])
	m.backward = backward
	from := head
	if backward {
		from--
	} else {
		from = we
	}
	m.searchFrom(b, from, backward)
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
	if m.match >= 0 {
		// Advance past the current match so n/N repeat to the next or
		// previous occurrence instead of matching the same one again.
		if backward {
			head = m.match - 1
		} else {
			head = m.match + len([]rune(m.lastSearch))
		}
	} else if backward {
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
	} else {
		m.match = -1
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

// blockSpan is one rectangle selection segment on a single line, rune offsets.
type blockSpan struct{ start, end int }

// blockSpans resolves the rectangle between anchor and head into per-line
// spans. Columns are measured from each line's start; a short line is clamped
// to its own end so the span never crosses a newline.
func (m *Machine) blockSpans(b Buffer, anchor, head int) []blockSpan {
	t := text(b)
	r := []rune(t)
	anchorLine := lineStart(t, anchor)
	headLine := lineStart(t, head)
	aCol := anchor - anchorLine
	hCol := head - headLine
	top, bottom := anchorLine, headLine
	if top > bottom {
		top, bottom = bottom, top
	}
	lo, hi := aCol, hCol
	if lo > hi {
		lo, hi = hi, lo
	}
	var out []blockSpan
	for off := top; off <= bottom && off < len(r); {
		ls := lineStart(t, off)
		le := lineEnd(t, off)
		end := ls + hi
		if end > le {
			end = le
		}
		start := ls + lo
		if start > end {
			start = end
		}
		if start < end {
			out = append(out, blockSpan{start, end})
		}
		nl := strings.IndexByte(string(r[off:]), '\n')
		if nl < 0 {
			break
		}
		off += nl + 1
	}
	return out
}

// yankBlock copies the rectangle's per-line segments into the yank register,
// joined by newlines, without changing the buffer.
func (m *Machine) yankBlock(b Buffer, anchor, head int) {
	spans := m.blockSpans(b, anchor, head)
	t := text(b)
	var yb strings.Builder
	for i, s := range spans {
		if i > 0 {
			yb.WriteByte('\n')
		}
		yb.WriteString(slice(t, s.start, s.end))
	}
	m.setYank(yb.String(), false)
}

// deleteBlock removes the rectangle's per-line segments from bottom up so
// earlier offsets stay valid, and yanks them the same way yankBlock does.
func (m *Machine) deleteBlock(b Buffer, anchor, head int) {
	spans := m.blockSpans(b, anchor, head)
	if len(spans) == 0 {
		return
	}
	t := text(b)
	var yb strings.Builder
	for i, s := range spans {
		if i > 0 {
			yb.WriteByte('\n')
		}
		yb.WriteString(slice(t, s.start, s.end))
	}
	m.setYank(yb.String(), false)
	for i := len(spans) - 1; i >= 0; i-- {
		b.Replace(spans[i].start, spans[i].end, "")
	}
	b.SetCaret(spans[0].start, spans[0].start)
}

// indentUnit is the spaces one >> / << moves. It matches the source editor's
// two-space tab width; the whole line is replaced in one edit so an indent
// command stays a single undo unit.
const indentUnit = "  "

func (m *Machine) indentLine(b Buffer, delta int) {
	t := text(b)
	r := []rune(t)
	head := caret(b)
	start := lineStart(t, head)
	end := lineEnd(t, head)
	line := string(r[start:end])
	if delta > 0 {
		line = indentUnit + line
	} else {
		line = strings.TrimPrefix(line, indentUnit)
		line = strings.TrimPrefix(line, "\t")
	}
	next := string(r[:start]) + line + string(r[end:])
	b.Replace(0, len(r), next)
	b.SetCaret(start, start)
}

// joinLines merges the current line with the next one, collapsing the new
// newline and any leading spaces on the next line to a single space.
func (m *Machine) joinLines(b Buffer) {
	t := text(b)
	r := []rune(t)
	head := caret(b)
	end := lineEnd(t, head)
	if end >= len(r) {
		return
	}
	nextStart := end + 1
	nextEnd := lineEnd(t, nextStart)
	next := strings.TrimLeft(string(r[nextStart:nextEnd]), " \t")
	joined := string(r[:end]) + " " + next + string(r[nextEnd:])
	b.Replace(0, len(r), joined)
	b.SetCaret(end, end)
}

// toggleCase flips the rune under the caret and advances one character, as
// Vim's ~ does.
func (m *Machine) toggleCase(b Buffer) {
	t := text(b)
	r := []rune(t)
	head := caret(b)
	if head >= len(r) {
		return
	}
	ch := r[head]
	nc := unicode.ToLower(ch)
	if unicode.IsLower(ch) {
		nc = unicode.ToUpper(ch)
	}
	next := string(r[:head]) + string(nc) + string(r[head+1:])
	b.Replace(0, len(r), next)
	m.move(b, head+1, false)
}

// scrollHalf moves the caret half a page up or down, one line at a time. The
// machine cannot scroll the viewport directly; the app follows the caret.
func (m *Machine) scrollHalf(b Buffer, dir int) {
	lines := halfPage(b)
	t := text(b)
	target := caret(b)
	for k := 0; k < lines; k++ {
		if dir > 0 {
			target = nextLineStart(t, target)
		} else {
			target = prevLineStart(t, target)
		}
	}
	m.move(b, target, false)
}

func halfPage(b Buffer) int {
	if pg, ok := b.(pager); ok && pg.PageHeight() > 0 {
		return pg.PageHeight() / 2
	}
	return 12
}

// --- text objects -----------------------------------------------------------

// wordObject returns the inner or around range of the word nearest off.
func wordObject(t string, off int, inner bool) (int, int, bool) {
	r := []rune(t)
	n := len(r)
	ws, we := wordBounds(r, off)
	if ws >= we {
		return 0, 0, false
	}
	if inner {
		return ws, we, true
	}
	end := we
	for end < n && r[end] != '\n' && !isWord(r[end]) {
		end++
	}
	if end > we {
		return ws, end, true
	}
	start := ws
	for start > 0 && r[start-1] != '\n' && !isWord(r[start-1]) {
		start--
	}
	return start, we, true
}

func wordBounds(r []rune, off int) (int, int) {
	n := len(r)
	if n == 0 {
		return 0, 0
	}
	if off >= n {
		off = n - 1
	}
	if off >= 0 && off < n && !isWord(r[off]) {
		if next := wordNext(string(r), off); next < n {
			off = next
		} else if prev := wordPrev(string(r), off); prev > 0 {
			off = prev
		}
	}
	if off < 0 {
		off = 0
	}
	if off >= n {
		off = n - 1
	}
	if !isWord(r[off]) {
		return 0, 0
	}
	s := off
	for s > 0 && isWord(r[s-1]) {
		s--
	}
	e := off
	for e < n && isWord(r[e]) {
		e++
	}
	return s, e
}

// pairObject returns the range between an enclosing or following opener and
// closer. inner excludes the delimiters; around includes them. A missing or
// unmatched pair reports !ok so the operator deletes nothing.
func pairObject(t string, off int, opener, closer rune, inner bool) (int, int, bool) {
	r := []rune(t)
	oi, ci := -1, -1
	enclosed := false
	for i := off - 1; i >= 0; i-- {
		if r[i] == opener {
			oi = i
			break
		}
	}
	if oi >= 0 {
		for i := oi + 1; i < len(r); i++ {
			if r[i] == closer {
				ci = i
				break
			}
		}
	}
	if oi >= 0 && ci > oi && off >= oi && off <= ci {
		enclosed = true
	}
	if !enclosed {
		oi = -1
		for i := off; i < len(r); i++ {
			if r[i] == opener {
				oi = i
				break
			}
		}
		if oi >= 0 {
			for i := oi + 1; i < len(r); i++ {
				if r[i] == closer {
					ci = i
					break
				}
			}
		}
	}
	if oi < 0 || ci < 0 || ci <= oi {
		return 0, 0, false
	}
	if inner {
		return oi + 1, ci, true
	}
	return oi, ci + 1, true
}

// quoteObject is pairObject for a repeated quote delimiter.
func quoteObject(t string, off int, q rune, inner bool) (int, int, bool) {
	r := []rune(t)
	q1, q2 := -1, -1
	enclosed := false
	for i := off - 1; i >= 0; i-- {
		if r[i] == q {
			q1 = i
			break
		}
	}
	if q1 >= 0 {
		for i := q1 + 1; i < len(r); i++ {
			if r[i] == q {
				q2 = i
				break
			}
		}
	}
	if q1 >= 0 && q2 > q1 && off >= q1 && off <= q2 {
		enclosed = true
	}
	if !enclosed {
		q1 = -1
		for i := off; i < len(r); i++ {
			if r[i] == q {
				q1 = i
				break
			}
		}
		if q1 >= 0 {
			for i := q1 + 1; i < len(r); i++ {
				if r[i] == q {
					q2 = i
					break
				}
			}
		}
	}
	if q1 < 0 || q2 < 0 || q2 <= q1 {
		return 0, 0, false
	}
	if inner {
		return q1 + 1, q2, true
	}
	return q1, q2 + 1, true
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

// lineFirstNonBlank returns the first non-space, non-tab column of the line
// holding off, as ^ moves to.
func lineFirstNonBlank(t string, off int) int {
	r := []rune(t)
	s := lineStart(t, off)
	for s < len(r) && (r[s] == ' ' || r[s] == '\t') {
		s++
	}
	return s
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

// paraForward returns the start of the next paragraph: the line after the
// next empty line, or the end of the document when none follows.
func paraForward(t string, off int) int {
	r := []rune(t)
	n := len(r)
	i := lineEnd(t, off) + 1
	for i < n {
		ls := lineStart(t, i)
		le := lineEnd(t, i)
		if strings.TrimSpace(string(r[ls:le])) == "" {
			return le + 1
		}
		i = le + 1
	}
	return n
}

// paraBackward returns the start of the current paragraph's first line: the
// line after the previous empty line, or the start of the document.
func paraBackward(t string, off int) int {
	r := []rune(t)
	i := lineStart(t, off) - 1
	for i > 0 {
		le := lineEnd(t, i)
		ls := lineStart(t, i)
		if strings.TrimSpace(string(r[ls:le])) == "" {
			return le + 1
		}
		i = ls - 1
	}
	return 0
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
