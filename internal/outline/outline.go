// Package outline extracts the headings of a Markdown or DocxXML document,
// with their level, text and 0-based source line. It backs both the GUI
// outline pane and the CLI outline command, so the two never diverge.
package outline

import (
	"regexp"
	"strings"

	"github.com/gexiaosen/gedit/internal/docxml"
)

// Item is one heading in a document. Line is the 0-based source line in the
// original text; -1 means the source line is not known.
type Item struct {
	Level int
	Text  string
	Line  int
}

// HeadingText trims heading markers and inline emphasis from a heading label.
func HeadingText(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, "#")
	s = strings.TrimSpace(s)
	r := strings.NewReplacer("**", "", "__", "", "`", "", "*", "", "_", "", "~~", "")
	return r.Replace(s)
}

// Markdown returns the headings of a Markdown source. Front matter and
// fenced code blocks are skipped; a heading indented four spaces or more is
// treated as a code block and ignored.
func Markdown(src string) []Item {
	body, front := splitFrontmatter(src)
	base := 0
	if front != "" {
		base = strings.Count(front, "\n")
	}
	var out []Item
	inFence := false
	for line, raw := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if len(raw)-len(strings.TrimLeft(raw, " ")) >= 4 {
			continue
		}
		n := 0
		for n < len(trimmed) && trimmed[n] == '#' {
			n++
		}
		if n == 0 || n > 6 || n == len(trimmed) {
			continue
		}
		if trimmed[n] != ' ' && trimmed[n] != '\t' {
			continue
		}
		text := HeadingText(trimmed[n:])
		if text == "" {
			continue
		}
		out = append(out, Item{Level: n, Text: text, Line: line + base})
	}
	return out
}

var xmlHeadingRe = regexp.MustCompile(`<h([1-6])[^>]*>(.*?)</h[1-6]>`)

// DocxXML returns the h1–h6 headings of a DocxXML source, with their
// 0-based source line.
func DocxXML(src string) []Item {
	var out []Item
	for _, m := range xmlHeadingRe.FindAllStringSubmatchIndex(src, -1) {
		if len(m) < 6 {
			continue
		}
		level := int(src[m[2]] - '0')
		text := HeadingText(docxml.PlainText(src[m[4]:m[5]]))
		if text == "" {
			continue
		}
		line := strings.Count(src[:m[0]], "\n")
		out = append(out, Item{Level: level, Text: text, Line: line})
	}
	return out
}

// splitFrontmatter keeps a leading YAML block out of the body, mirroring the
// editor's own split: the opener is a --- line, the closer a --- or ... line.
func splitFrontmatter(src string) (body, front string) {
	if !strings.HasPrefix(src, "---") {
		return src, ""
	}
	start := len("---")
	if start < len(src) && src[start] == '\n' {
		start++
	} else if start+1 < len(src) && src[start] == '\r' && src[start+1] == '\n' {
		start += 2
	} else {
		return src, ""
	}
	rest := src[start:]
	for i := 0; i < len(rest); {
		lineEnd := strings.IndexByte(rest[i:], '\n')
		if lineEnd < 0 {
			break
		}
		lineEnd += i
		line := strings.TrimSuffix(rest[i:lineEnd], "\r")
		if line == "---" || line == "..." {
			return rest[lineEnd+1:], src[:start+lineEnd+1]
		}
		i = lineEnd + 1
	}
	return src, ""
}
