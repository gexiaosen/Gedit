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
