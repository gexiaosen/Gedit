package main

// B16 Markdown input experience: soft line-start auto formatting and the "/"
// insert menu. The formatting rules live as a pure function so they can be
// tested without an editor; the editor hook only reads the caret line and
// rewrites the marker itself, never surrounding text.

import (
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

// FormatPrefix recognizes a marker typed at the start of an empty line and
// returns the normalized prefix the line should carry. ok=false leaves the
// line untouched. The rule is soft: only the marker is rewritten, any text
// already after it stays as typed.
func FormatPrefix(marker string) (string, bool) {
	switch strings.TrimSpace(marker) {
	case "#", "##", "###", "####", "#####", "######":
		return strings.TrimSpace(marker) + " ", true
	case "-", "*":
		return "- ", true
	case "[]", "[ ]":
		return "- [ ] ", true
	case "1.":
		return "1. ", true
	case ">":
		return "> ", true
	}
	return "", false
}

// linePrefix returns the text from the current line start to the caret.
func linePrefix(st *editor.State) string {
	caret := st.Cursor()
	if caret == 0 {
		return ""
	}
	before := st.Buffer.Slice(0, caret)
	if i := strings.LastIndexByte(before, '\n'); i >= 0 {
		return before[i+1:]
	}
	return before
}

// autoFormatSpace applies a line-start prefix completion when the user types
// space right after a recognized marker. It reports whether it consumed the
// typed space; an unrecognized prefix falls through to the editor untouched.
func autoFormatSpace(st *editor.State) bool {
	caret := st.Cursor()
	before := st.Buffer.Slice(0, caret)
	lineStart := 0
	if i := strings.LastIndexByte(before, '\n'); i >= 0 {
		lineStart = i + 1
	}
	raw := before[lineStart:]
	indent := raw[:len(raw)-len(strings.TrimLeft(raw, " \t"))]
	marker := strings.TrimSpace(raw)
	repl, ok := FormatPrefix(marker)
	if !ok {
		return false
	}
	st.Select(lineStart, caret)
	st.Insert(indent + repl)
	return true
}

// IsLoneFence reports whether a typed source line carries only a triple
// backtick or tilde fence marker (leading/trailing spaces allowed).
func IsLoneFence(line string) bool {
	t := strings.TrimSpace(line)
	return t == "```" || t == "~~~"
}

// wrapMarkers maps the wrap commands to their delimiter pair. Code uses a
// single backtick; bold and strike use doubled delimiters.
var wrapMarkers = map[string]string{
	"bold":   "**",
	"italic": "*",
	"code":   "`",
	"strike": "~~",
}

// ApplyWrap wraps the selection with marker, or unwraps it when the selected
// core already carries the marker pair. Leading and trailing whitespace of
// the selection stays outside the marker pair; an already wrapped selection
// strips only the outer pair, leaving any nested markers intact. With an empty
// selection the marker pair is inserted around the caret. It returns the new
// buffer, the inner selection range and whether anything changed.
func ApplyWrap(buf string, anchor, caret int, marker string) (out string, selA, selB int, applied bool) {
	if marker == "" {
		return buf, anchor, caret, false
	}
	a, z := anchor, caret
	if a > z {
		a, z = z, a
	}
	if a == z {
		out = buf[:a] + marker + buf[a:]
		return out, a + len(marker), a + len(marker), true
	}
	coreStart := a + leadSpace(buf[a:z])
	coreEnd := z - trailSpace(buf[a:z])
	core := buf[coreStart:coreEnd]
	outer := len(core) >= 2*len(marker) && strings.HasPrefix(core, marker) && strings.HasSuffix(core, marker)
	var inner string
	if outer {
		inner = core[len(marker) : len(core)-len(marker)]
	} else {
		inner = marker + core + marker
	}
	seg := buf[a:coreStart] + inner + buf[coreEnd:z]
	out = buf[:a] + seg + buf[z:]
	if outer {
		return out, coreStart, coreStart + len(inner), true
	}
	return out, coreStart + len(marker), coreStart + len(marker) + len(core), true
}

func leadSpace(s string) int {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

func trailSpace(s string) int {
	i := len(s)
	for i > 0 && (s[i-1] == ' ' || s[i-1] == '\t') {
		i--
	}
	return len(s) - i
}

// InsertFenceLanguage writes lang into the opening fence line nearest the
// caret (the line holding the caret, or the previous lone fence line). An
// empty or space-bearing language is rejected; an existing info string is
// replaced. ok reports whether a fence line was updated.
func InsertFenceLanguage(buf string, caret int, lang string) (out string, ok bool) {
	lang = strings.TrimSpace(lang)
	if lang == "" || strings.ContainsAny(lang, " \t\r\n") || len(lang) > 40 {
		return buf, false
	}
	lines := strings.Split(buf, "\n")
	lineIdx := strings.Count(buf[:caret], "\n")
	if lineIdx >= len(lines) {
		lineIdx = len(lines) - 1
	}
	target := -1
	for i := lineIdx; i >= 0; i-- {
		if t := strings.TrimSpace(lines[i]); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			target = i
			break
		}
	}
	if target < 0 {
		return buf, false
	}
	ln := lines[target]
	indent := ln[:leadSpace(ln)]
	marker := "```"
	if strings.HasPrefix(strings.TrimSpace(ln), "~~~") {
		marker = "~~~"
	}
	lines[target] = indent + marker + lang
	return strings.Join(lines, "\n"), true
}

// autoFenceCode turns a lone ``` line into an empty fenced code block:
// ```\n<caret>\n```. It is soft: any other text on the line or after the
// caret leaves the line untouched.
func autoFenceCode(st *editor.State) bool {
	caret := st.Cursor()
	before := st.Buffer.Slice(0, caret)
	lineStart := 0
	if i := strings.LastIndexByte(before, '\n'); i >= 0 {
		lineStart = i + 1
	}
	if !IsLoneFence(before[lineStart:]) {
		return false
	}
	rest := st.Buffer.Slice(caret, st.Buffer.Len())
	if i := strings.IndexByte(rest, '\n'); i >= 0 {
		rest = rest[:i]
	}
	if strings.TrimSpace(rest) != "" {
		return false
	}
	st.Select(lineStart, caret)
	st.Insert("```\n\n```")
	st.Select(lineStart+4, lineStart+4)
	return true
}

// slashAtLineStart reports whether a "/" just typed sits at the very start of
// its line, which is the only position the insert menu opens from.
func slashAtLineStart(st *editor.State) bool {
	caret := st.Cursor()
	if caret == 0 {
		return true
	}
	prev := st.Buffer.Slice(caret-1, caret)
	return prev == "\n"
}

// wrapSelection applies a wrap marker to the source editor selection through
// ApplyWrap and restores the inner selection. It reports whether the buffer
// changed.
func wrapSelection(st *editor.State, marker string) bool {
	sel := st.Selection()
	buf := st.Buffer.Slice(0, st.Buffer.Len())
	out, a, b, applied := ApplyWrap(buf, sel.Anchor, sel.Head, marker)
	if !applied {
		return false
	}
	st.Select(0, len(buf))
	st.Insert(out)
	st.Select(a, b)
	return true
}
