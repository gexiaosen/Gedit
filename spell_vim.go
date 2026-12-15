// spell_vim.go wires the B25 spelling checker and the B26 Vim key bindings
// into the app. The editor-agnostic rules and state machine live in
// internal/spell and internal/vim; this file only adapts them to the two
// editors the app owns: the rich text Document and the source editor State.

package main

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/spell"
	"github.com/gexiaosen/gedit/internal/vim"
)

// --- editor surface ---------------------------------------------------------
//
// surface hides whether the active editor is the rich text Document or the
// source editor State. The Vim machine and the spell suggestions drive it
// through the same small interface.

type surface interface {
	plain() string
	caret() (anchor, head int)
	setCaret(anchor, head int)
	replace(start, end int, text string)
	undo() bool
	redo() bool
	richDoc() *richtext.Document
	srcEditor() *editor.State
}

type richSurface struct{ doc *richtext.Document }

func (s richSurface) plain() string               { return s.doc.Text().String() }
func (s richSurface) caret() (int, int)           { return s.doc.Selection() }
func (s richSurface) setCaret(a, h int)           { s.doc.SetSelection(a, h) }
func (s richSurface) richDoc() *richtext.Document { return s.doc }
func (s richSurface) srcEditor() *editor.State    { return nil }

func (s richSurface) replace(start, end int, text string) {
	s.doc.Edit(func(e *richtext.Edit) {
		e.ReplaceString(start, end, text, richtext.Attributes{})
	})
}

func (s richSurface) undo() bool { s.doc.Undo(); return true }
func (s richSurface) redo() bool { s.doc.Redo(); return true }

type srcSurface struct{ st *editor.State }

func (s srcSurface) plain() string               { return s.st.Buffer.String() }
func (s srcSurface) caret() (int, int)           { sel := s.st.Selection(); return sel.Anchor, sel.Head }
func (s srcSurface) setCaret(a, h int)           { s.st.Select(a, h) }
func (s srcSurface) richDoc() *richtext.Document { return nil }
func (s srcSurface) srcEditor() *editor.State    { return s.st }

func (s srcSurface) replace(start, end int, text string) {
	s.st.Buffer.Edit(editor.Edit{Start: start, End: end, Text: text})
	at := start + utf8.RuneCountInString(text)
	s.st.Select(at, at)
}

func (s srcSurface) undo() bool { return s.st.Buffer.Undo() }
func (s srcSurface) redo() bool { return s.st.Buffer.Redo() }

// vimBuffer adapts the app surface to the editor-agnostic vim.Buffer
// interface: the machine offsets are plain rune offsets either editor shares.
type vimBuffer struct{ s surface }

func (v vimBuffer) Text() string               { return v.s.plain() }
func (v vimBuffer) Caret() (int, int)          { return v.s.caret() }
func (v vimBuffer) SetCaret(a, h int)          { v.s.setCaret(a, h) }
func (v vimBuffer) Replace(s, e int, t string) { v.s.replace(s, e, t) }
func (v vimBuffer) Undo() bool                 { return v.s.undo() }
func (v vimBuffer) Redo() bool                 { return v.s.redo() }

// activeSurface returns the editable surface the spell checker and Vim
// machine should drive, or nil when the visible pane is a reader or a
// data table.
func (a *app) activeSurface() surface {
	if doc := a.activeRichDoc(); doc != nil {
		return richSurface{doc}
	}
	if a.kind == library.Markdown && a.mdCodeEditing && a.mdEditor != nil {
		return srcSurface{a.mdEditor}
	}
	if a.kind == library.DocxXML && a.xmlEditing && !a.xmlStructured && a.xmlEditor != nil {
		return srcSurface{a.xmlEditor}
	}
	return nil
}

// --- spelling ---------------------------------------------------------------

// spellLang resolves the checker language for the visible note: the front
// matter override when the preference enables it, otherwise the global
// SpellLang setting.
func (a *app) spellLang() string {
	if a.prefs.SpellLangFrontMatter {
		return spell.ResolveLang(a.prefs.SpellLang, a.frontmatter)
	}
	return a.prefs.SpellLang
}

func (a *app) spellChecker() *spell.Checker {
	if a.spellEngine == nil || a.spellRoot != a.root {
		a.spellEngine = spell.New(a.spellLang())
		if words, err := spell.LoadUserDictionary(spell.DictionaryPath(a.root)); err == nil {
			a.spellEngine.SetUserWords(words)
		}
		a.spellRoot = a.root
	}
	a.spellEngine.SetLanguage(a.spellLang())
	return a.spellEngine
}

// spellIssues returns the cached checker result for the visible document,
// recomputing only when the text or the resolved language changed. The
// fallback plain text lets the reader pane show a count even without an
// editable surface.
func (a *app) spellIssues() []spell.Issue {
	if !a.prefs.SpellCheck {
		a.spellCacheText = ""
		return nil
	}
	plain := a.content
	if s := a.activeSurface(); s != nil {
		plain = s.plain()
	}
	cacheKey := plain + "\x00" + a.spellLang()
	if cacheKey == a.spellCacheText {
		return a.spellCacheIssues
	}
	a.spellCacheText = cacheKey
	a.spellCacheIssues = a.spellChecker().Check(plain)
	a.spellVersion++
	return a.spellCacheIssues
}

// issueAt returns the index of the flagged word containing offset, or -1.
func issueAt(issues []spell.Issue, offset int) int {
	for i, is := range issues {
		if offset >= is.Start && offset < is.End {
			return i
		}
	}
	return -1
}

// invalidateSpell forces the next spellIssues call to recheck the text, as
// after a suggestion replacement or an ignore/add-dictionary change.
func (a *app) invalidateSpell() { a.spellCacheText = "" }

// spellLine returns the 1-based line holding rune offset off in plain text.
func spellLine(plain string, off int) int {
	return strings.Count(plain[:off], "\n") + 1
}

// spanHook is the rich text Spans hook: it keeps paragraph-focus dimming and
// adds a wavy underline to every flagged word. MyGo's Span carries a
// WavyUnderline decoration, so the checker draws the underline itself
// instead of falling back to a plain status-bar list.
func (a *app) spanHook(p int, style richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
	spans = a.dimFocusParagraphs(p, style, spans)
	if !a.prefs.SpellCheck {
		return spans
	}
	doc := a.activeRichDoc()
	if doc == nil {
		return spans
	}
	issues := a.spellIssues()
	if len(issues) == 0 {
		return spans
	}
	plain := doc.Text().String()
	lines := strings.SplitAfter(plain, "\n")
	pStart, pEnd := 0, 0
	if p < len(lines) {
		for i := 0; i < p; i++ {
			pStart += utf8.RuneCountInString(lines[i])
		}
		pEnd = pStart + utf8.RuneCountInString(lines[p])
	}
	var clipped []spell.Issue
	for _, is := range issues {
		if is.End > pStart && is.Start < pEnd {
			clipped = append(clipped, is)
		}
	}
	if len(clipped) == 0 {
		return spans
	}
	danger := ui.RGBA(229, 72, 77, 255)
	if a.theme != nil {
		danger = a.theme.Danger
	}
	out := make([]ui.Span, 0, len(spans)+2)
	off := pStart
	for _, sp := range spans {
		r := utf8.RuneCountInString(sp.Text)
		s, e := off, off+r
		out = append(out, splitSpellSpan(sp, s, e, clipped, danger)...)
		off = e
	}
	return out
}

func splitSpellSpan(sp ui.Span, s, e int, issues []spell.Issue, color ui.Color) []ui.Span {
	cuts := []int{s, e}
	for _, is := range issues {
		if is.Start > s && is.Start < e {
			cuts = append(cuts, is.Start)
		}
		if is.End > s && is.End < e {
			cuts = append(cuts, is.End)
		}
	}
	sort.Ints(cuts)
	var out []ui.Span
	for i := 0; i+1 < len(cuts); i++ {
		x, y := cuts[i], cuts[i+1]
		if x == y {
			continue
		}
		piece := sp
		piece.Text = string([]rune(sp.Text)[x-s : y-s])
		if issueIntersects(issues, x, y) {
			piece.WavyUnderline = true
			piece.DecorationColor = color
			piece.DecorationThickness = 1
		}
		out = append(out, piece)
	}
	return out
}

func issueIntersects(issues []spell.Issue, s, e int) bool {
	for _, is := range issues {
		if is.End > s && is.Start < e {
			return true
		}
	}
	return false
}

// applySpellDiagnostics marks flagged words in a source editor through its
// diagnostic underline; the source editor has no rich text Span hook.
func (a *app) applySpellDiagnostics(st *editor.State) {
	if !a.prefs.SpellCheck || st == nil {
		return
	}
	issues := a.spellIssues()
	diags := make([]editor.Diagnostic, 0, len(issues))
	for _, is := range issues {
		diags = append(diags, editor.Diagnostic{
			Start:    is.Start,
			End:      is.End,
			Severity: editor.SeverityError,
			Message:  i18n.T("sp.suspectTitle", map[string]any{"Word": is.Word}),
			Source:   "spell",
		})
	}
	st.SetDiagnostics(st.Buffer.Version(), diags)
	st.OnHover = a.spellHover(st)
}

// spellHover selects the flagged word under the pointer and surfaces its
// suggestions in the editor's hover card, mirroring the rich text wavy mark.
func (a *app) spellHover(st *editor.State) func(editor.HoverRequest) {
	return func(req editor.HoverRequest) {
		issues := a.spellIssues()
		idx := issueAt(issues, req.Offset)
		if idx < 0 {
			return
		}
		a.spellSel = idx
		a.refreshSpellSuggestions()
		is := issues[idx]
		text := strings.Join(a.spellSuggest, ", ")
		if text == "" {
			text = is.Word
		}
		st.ShowHover(is.Start, is.End, text, nil)
	}
}

// spellBar is the slim row above the editing area: the error count, jump
// buttons and the suggestion menu entry. It is also the fallback list when a
// reader has no decoration hook.
func (a *app) spellBar(c *ui.Context) {
	issues := a.spellIssues()
	if len(issues) == 0 {
		return
	}
	ui.Row(c).WidthPercent(100).Padding(10, 52, 0, 52).Gap(8).Children(func() {
		ui.Text(c, i18n.T("sp.issueCount", map[string]any{"Count": len(issues)})).FontSize(11.5).TextColor(c.Theme().TextMuted)
		ui.Row(c).Grow(1)
		if ui.Button(c, i18n.T("sp.prev")).Clicked() {
			a.moveSpellSelection(-1)
			a.jumpSpellIssue()
		}
		if ui.Button(c, i18n.T("sp.next")).Clicked() {
			a.moveSpellSelection(1)
			a.jumpSpellIssue()
		}
		if ui.Button(c, i18n.T("palette.cmd.spell")).Clicked() {
			a.openSpellMenu()
		}
	})
}

func (a *app) openSpellMenu() {
	issues := a.spellIssues()
	if len(issues) == 0 {
		return
	}
	if a.spellSel >= len(issues) || a.spellSel < 0 {
		a.spellSel = 0
	}
	a.spellMenuOpen = true
	a.refreshSpellSuggestions()
}

func (a *app) moveSpellSelection(delta int) {
	issues := a.spellIssues()
	if len(issues) == 0 {
		return
	}
	a.spellSel = (a.spellSel + delta + len(issues)) % len(issues)
	a.refreshSpellSuggestions()
}

func (a *app) refreshSpellSuggestions() {
	issues := a.spellIssues()
	if a.spellSel < 0 || a.spellSel >= len(issues) {
		a.spellSuggest = nil
		return
	}
	a.spellSuggest = a.spellChecker().Suggest(issues[a.spellSel].Word, 8)
}

func (a *app) jumpSpellIssue() {
	issues := a.spellIssues()
	if a.spellSel < 0 || a.spellSel >= len(issues) {
		return
	}
	s := a.activeSurface()
	if s == nil {
		return
	}
	is := issues[a.spellSel]
	s.setCaret(is.Start, is.Start)
}

func (a *app) applySuggestion(index int) {
	issues := a.spellIssues()
	if a.spellSel < 0 || a.spellSel >= len(issues) || index < 0 || index >= len(a.spellSuggest) {
		return
	}
	s := a.activeSurface()
	if s == nil {
		return
	}
	is := issues[a.spellSel]
	s.replace(is.Start, is.End, a.spellSuggest[index])
	a.markDirty()
	a.invalidateSpell()
}

func (a *app) addSelectedToDictionary() {
	issues := a.spellIssues()
	if a.spellSel < 0 || a.spellSel >= len(issues) {
		return
	}
	a.spellChecker().AddUser(issues[a.spellSel].Word)
	if err := spell.SaveUserDictionary(spell.DictionaryPath(a.root), a.spellChecker().UserWords()); err != nil {
		a.status = i18n.T("spell.dictSaveFailed", map[string]any{"Error": err.Error()})
	}
	a.invalidateSpell()
}

func (a *app) ignoreSelectedWord() {
	issues := a.spellIssues()
	if a.spellSel < 0 || a.spellSel >= len(issues) {
		return
	}
	a.spellChecker().Ignore(issues[a.spellSel].Word)
	a.invalidateSpell()
}

// spellOverlay is the suggestion menu: the flagged words, their corrections,
// add-to-dictionary and ignore-this-session actions.
func (a *app) spellOverlay(c *ui.Context) {
	if !a.spellMenuOpen {
		return
	}
	issues := a.spellIssues()
	ui.Modal(c, &a.spellMenuOpen, func() {
		ui.Column(c).Width(480).Gap(10).Children(func() {
			ui.Text(c, i18n.T("palette.cmd.spell")).FontSize(15).Bold()
			if len(issues) == 0 {
				ui.Text(c, i18n.T("sp.noIssues")).FontSize(12).TextColor(c.Theme().TextMuted)
				return
			}
			plain := a.content
			if s := a.activeSurface(); s != nil {
				plain = s.plain()
			}
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Column(c).Gap(6).Children(func() {
					for i, is := range issues {
						row := i
						ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
							ui.Text(c, i18n.T("sp.line", map[string]any{"Line": spellLine(plain, is.Start)})).Font("monospace").FontSize(11).Width(48)
							ui.Text(c, is.Word).FontSize(12).Grow(1)
							if ui.Button(c, i18n.T("sp.locate")).Clicked() {
								a.spellSel = row
								a.jumpSpellIssue()
								a.refreshSpellSuggestions()
							}
						})
						if row == a.spellSel {
							ui.Column(c).Padding(8).Gap(6).Children(func() {
								if len(a.spellSuggest) == 0 {
									ui.Text(c, i18n.T("sp.noSuggestions")).FontSize(11).TextColor(c.Theme().TextMuted)
								}
								for j, sug := range a.spellSuggest {
									if ui.Button(c, sug).Clicked() {
										a.applySuggestion(j)
									}
								}
								ui.Row(c).Gap(8).Children(func() {
									if ui.Button(c, i18n.T("sp.addDict")).Clicked() {
										a.addSelectedToDictionary()
									}
									if ui.Button(c, i18n.T("sp.ignoreOnce")).Clicked() {
										a.ignoreSelectedWord()
									}
								})
							})
						}
					}
				})
			})
			if words := a.spellChecker().UserWords(); len(words) > 0 {
				ui.Text(c, i18n.T("sp.userDict", map[string]any{"Words": strings.Join(words, "、")})).FontSize(11).TextColor(c.Theme().TextMuted).MaxLines(2)
			}
		})
	})
}

// --- Vim --------------------------------------------------------------------

// vimKey translates a MyGo key into a machine Key. The second result reports
// whether the key maps to a Vim command at all.
func vimKey(key ui.Key, mods ui.Modifiers) (vim.Key, bool) {
	switch key {
	case ui.KeyEscape:
		return vim.Key{Name: "Escape"}, true
	case ui.KeyBackspace:
		return vim.Key{Name: "Backspace"}, true
	case ui.KeyDelete:
		return vim.Key{Name: "Delete"}, true
	case ui.KeyEnter:
		return vim.Key{Name: "Enter"}, true
	}
	if mods&ui.Ctrl != 0 {
		switch key {
		case ui.KeyR:
			return vim.Key{Name: "CtrlR"}, true
		case ui.KeyD:
			return vim.Key{Name: "CtrlD"}, true
		case ui.KeyU:
			return vim.Key{Name: "CtrlU"}, true
		case ui.KeyV:
			return vim.Key{Name: "CtrlV"}, true
		}
	}
	shift := mods&ui.Shift != 0
	letters := map[ui.Key]rune{
		ui.KeyH: 'h', ui.KeyJ: 'j', ui.KeyK: 'k', ui.KeyL: 'l',
		ui.KeyW: 'w', ui.KeyB: 'b', ui.KeyE: 'e', ui.KeyI: 'i',
		ui.KeyA: 'a', ui.KeyO: 'o', ui.KeyX: 'x', ui.KeyD: 'd',
		ui.KeyY: 'y', ui.KeyP: 'p', ui.KeyU: 'u', ui.KeyV: 'v',
		ui.KeyG: 'g', ui.KeyN: 'n',
	}
	if r, ok := letters[key]; ok {
		if shift {
			r -= 'a' - 'A'
		}
		return vim.Key{Rune: r}, true
	}
	switch key {
	case ui.KeySlash:
		if shift {
			return vim.Key{Rune: '?'}, true
		}
		return vim.Key{Rune: '/'}, true
	case ui.KeySemicolon:
		if shift {
			return vim.Key{Rune: ':'}, true
		}
	case ui.KeyQuote:
		if shift {
			return vim.Key{Rune: '"'}, true
		}
		return vim.Key{Rune: '\''}, true
	case ui.KeyBracketLeft:
		if shift {
			return vim.Key{Rune: '{'}, true
		}
		return vim.Key{Rune: '['}, true
	case ui.KeyBracketRight:
		if shift {
			return vim.Key{Rune: '}'}, true
		}
		return vim.Key{Rune: ']'}, true
	case ui.KeyComma:
		if shift {
			return vim.Key{Rune: '<'}, true
		}
	case ui.KeyPeriod:
		if shift {
			return vim.Key{Rune: '>'}, true
		}
	case ui.KeyBackquote:
		if shift {
			return vim.Key{Rune: '~'}, true
		}
	}
	return vim.Key{}, false
}

// vimTakeKey feeds one key to the Vim machine and reports whether it took
// the key. It mirrors the yank register to the system clipboard when the
// preference asks for it.
func (a *app) vimTakeKey(key ui.Key, mods ui.Modifiers) bool {
	if !a.prefs.VimKeys {
		return false
	}
	s := a.activeSurface()
	if s == nil {
		return false
	}
	m := &a.vimMachine
	if a.prefs.VimClipboard {
		if text, _ := m.Register(); text == "" {
			if cb := readClipboardText(); cb != "" {
				m.SetRegister(cb, false)
			}
		}
	}
	k, ok := vimKey(key, mods)
	if !ok {
		// Outside Insert mode the editor must not receive printable keys at
		// all: a pending 'd' that fell through used to be typed into the
		// line, so the second 'd' deleted the wrong one.
		return m.Mode != vim.Insert
	}
	took := m.Handle(k, vimBuffer{s})
	if a.prefs.VimClipboard && m.YankDirty() {
		if text, _ := m.Register(); text != "" {
			writeClipboardText(text)
		}
		m.ClearYankDirty()
	}
	return took
}

// vimSrcInput is the source editor's OnInput hook. Key events go to the
// machine; text and composition events belong to the editor.
func (a *app) vimSrcInput(ev ui.InputEvent) bool {
	if ev.Kind != ui.InputKeyDown {
		return false
	}
	return a.vimTakeKey(ev.Key, ev.Mods)
}

// syncVim applies the machine's per-mode side effects and consumes the
// app-level command a command-line command requested.
func (a *app) syncVim() {
	if !a.prefs.VimKeys {
		return
	}
	s := a.activeSurface()
	if s == nil {
		return
	}
	m := &a.vimMachine
	if st := s.srcEditor(); st != nil {
		// Normal mode bypasses the system input method; the source editor
		// exposes NoInputMethod. The rich editor has no such option, so its
		// IME follows the system — see docs/EDITING.md for the limitation.
		st.NoInputMethod = m.Mode == vim.Normal
		switch m.Mode {
		case vim.Normal:
			st.CursorShape = editor.CursorBlock
		case vim.Visual:
			st.CursorShape = editor.CursorUnderline
		default:
			st.CursorShape = editor.CursorBar
		}
	}
	if m.Command != "" {
		switch m.Command {
		case "w":
			a.saveNow()
		case "q":
			if a.editing || a.mdCodeEditing || a.xmlEditing {
				a.toggleEdit()
			}
		case "noh":
			a.findOpen = false
			a.findQuery = ""
		}
		m.Command = ""
	}
	if m.Msg != "" {
		a.status = m.Msg
		m.Msg = ""
	}
	a.vimCmdOpen = m.Mode == vim.CmdLine
}

// vimCmdRow renders the app-level command/search field the machine opens on
// ':' and '/'. The machine keeps the semantics; this field only types the
// buffer and submits it.
func (a *app) vimCmdRow(c *ui.Context) {
	if !a.vimCmdOpen {
		return
	}
	m := &a.vimMachine
	ui.Row(c).WidthPercent(100).Padding(10, 52, 0, 52).Children(func() {
		field := ui.SearchField(c, &a.vimCmd).Placeholder(i18n.T("vim.cmdPlaceholder"))
		if field.Changed() {
			m.SetCmd(a.vimCmd)
		}
		if field.Submitted() {
			m.SetCmd(a.vimCmd)
			if s := a.activeSurface(); s != nil {
				m.Submit(vimBuffer{s})
			}
			a.vimCmd = ""
			a.vimCmdOpen = false
		}
		if ui.Button(c, i18n.T("ext.cancel")).Clicked() {
			m.Cancel()
			a.vimCmd = ""
			a.vimCmdOpen = false
		}
	})
}

// vimLabel is the status-bar mode label, as Vim prints "-- INSERT --".
func (a *app) vimLabel() string {
	if !a.prefs.VimKeys || a.activeSurface() == nil {
		return ""
	}
	return a.vimMachine.Label()
}

// spellLangIndex maps the persisted language preference to the segmented
// control's position: 0 English, 1 Chinese (no correction).
func spellLangIndex(lang string) int {
	if lang == "zh" {
		return 1
	}
	return 0
}

// --- clipboard helpers -------------------------------------------------------

func readClipboardText() string {
	defer func() { recover() }()
	data, err := mygo.Clipboard.Read(transfer.Text)
	if err != nil {
		return ""
	}
	items := data.Items()
	if len(items) == 0 {
		return ""
	}
	b, err := items[0].Read(transfer.Text)
	if err != nil {
		return ""
	}
	return string(b)
}

func writeClipboardText(text string) {
	defer func() { recover() }()
	_ = mygo.Clipboard.Write(transfer.TextData(text))
}
