package main

import (
	"html"
	"strings"
	"time"

	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/comment"
	"github.com/gexiaosen/gedit/internal/library"
)

// R01: closed-loop actions that turn a comment into document content or a
// task, plus the range-anchor helpers shared by selection capture.

// paragraphStartOffset returns the global offset of the paragraph containing
// off, or 0 when the layout does not expose paragraphs.
func paragraphStartOffset(t richtext.Text, off int) int {
	for start := range t.Paragraphs() {
		ps, pe := t.ParagraphRange(start)
		if off >= ps && off <= pe {
			return ps
		}
	}
	return 0
}

// commentToDoc closes a thread by copying its quote into the open document:
// a task line when todo is true, otherwise a normal content paragraph. The
// thread is marked solved and the document is written through the existing
// atomic write path; comments are persisted with the solved state.
func (a *app) commentToDoc(th *comment.Thread, todo bool) {
	if th == nil || a.openPath == "" {
		return
	}
	quote := strings.Join(strings.Fields(th.Quote), " ")
	if quote == "" {
		return
	}
	var line string
	switch a.kind {
	case library.DocxXML:
		escaped := html.EscapeString(quote)
		if todo {
			line = "<p>- [ ] " + escaped + "</p>"
		} else {
			line = "<p>" + escaped + "</p>"
		}
	default:
		if todo {
			line = "- [ ] " + quote
		} else {
			line = quote
		}
	}
	text := a.currentSourceText()
	var newText string
	if a.kind == library.DocxXML {
		newText = strings.TrimSuffix(text, "\n") + "\n" + line + "\n"
	} else {
		body, front := splitFrontmatter(text)
		body = strings.TrimSuffix(strings.TrimSpace(body), "\n")
		newBody := body + "\n\n" + line + "\n"
		if front != "" {
			newText = "---\n" + front + "\n---\n\n" + newBody
		} else {
			newText = newBody
		}
	}
	a.write(a.saveVersion, a.openPath, newText)
	th.Solved = true
	th.SolvedBy = a.prefs.AuthorName()
	th.SolvedAt = time.Now().Unix()
	a.flushComments()
}
