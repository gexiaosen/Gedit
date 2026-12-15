package main

// Z09 wiring for the source editors: IME composition tracking for the Vim
// machine, CJK-to-Latin spacing as a rune is typed, and the trailing "="
// arithmetic calculation on Enter. The pure rules live in internal/typo; this
// file only adapts them to the editor surface.

import (
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/gexiaosen/gedit/internal/typo"
)

// trackVimIME records whether an IME composition is active, so the Vim machine
// can cancel the composition on the first Escape and keep Normal operators
// usable while the input method is on.
func (a *app) trackVimIME(ev ui.InputEvent) {
	switch ev.Kind {
	case ui.InputCompose:
		a.vimMachine.SetIMEComposing(true)
	case ui.InputText, ui.InputKeyDown:
		a.vimMachine.SetIMEComposing(false)
	}
}

// insertCJKSpaced prefixes a space before the typed text when it crosses the
// CJK / Latin boundary at the caret. It reports whether it consumed the
// insertion; a plain insert falls through to the editor untouched.
func (a *app) insertCJKSpaced(st *editor.State, text string) bool {
	prev := runeBeforeCaret(st)
	first, _ := utf8.DecodeRuneInString(text)
	if first == 0 {
		return false
	}
	prefix := typo.SpaceBefore(prev, first)
	if prefix == "" {
		return false
	}
	st.Insert(prefix + text)
	a.markDirty()
	return true
}

// calcSourceLine evaluates the calculation on the caret line when it ends with
// "="; on success the line becomes the expression and result, followed by a
// newline. It reports whether the Enter was consumed.
func (a *app) calcSourceLine(st *editor.State) bool {
	plain := st.Buffer.String()
	runes := []rune(plain)
	caret := st.Cursor()
	if caret < 0 || caret > len(runes) {
		return false
	}
	ls := lineStartRune(runes, caret)
	le := lineEndRune(runes, caret)
	line := string(runes[ls:le])
	res, ok := typo.Calculate(line)
	if !ok {
		return false
	}
	st.Buffer.Edit(editor.Edit{Start: ls, End: le, Text: res})
	at := ls + utf8.RuneCountInString(res)
	st.Select(at, at)
	st.Insert("\n")
	a.markDirty()
	return true
}

func runeBeforeCaret(st *editor.State) rune {
	caret := st.Cursor()
	plain := st.Buffer.String()
	runes := []rune(plain)
	if caret <= 0 || caret > len(runes) {
		return 0
	}
	return runes[caret-1]
}

func lineStartRune(runes []rune, off int) int {
	for off > 0 && runes[off-1] != '\n' {
		off--
	}
	return off
}

func lineEndRune(runes []rune, off int) int {
	for off < len(runes) && runes[off] != '\n' {
		off++
	}
	return off
}
