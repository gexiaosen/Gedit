package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/comment"
	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/library"
)

// Comment filters shown in the panel.
const (
	commentUnresolved = iota
	commentSolved
	commentAll
)

// loadComments reads the threads stored beside the just-opened document:
// the <comments> block for DocxXML, the sidecar JSON for Markdown.
func (a *app) loadComments(f library.File) []*comment.Thread {
	switch f.Kind {
	case library.Markdown:
		return comment.LoadSidecar(a.root, f.Rel)
	case library.DocxXML:
		threads, err := comment.ParseThreads(a.content)
		if err != nil {
			a.err = "评论解析失败：" + err.Error()
			return nil
		}
		return threads
	}
	return nil
}

// unresolvedComments counts threads still open, for the header badge.
func (a *app) unresolvedComments() int {
	n := 0
	for _, t := range a.commentThreads {
		if t != nil && !t.Solved {
			n++
		}
	}
	return n
}

// flushComments persists the current threads through the existing write path:
// Markdown threads go to the sidecar, DocxXML threads are written back into
// the page through the snapshot and atomic document write.
func (a *app) flushComments() {
	if a.openPath == "" {
		return
	}
	switch a.kind {
	case library.Markdown:
		if err := comment.SaveSidecar(a.root, a.rel, a.commentThreads); err != nil {
			a.commentErr = err.Error()
		}
	case library.DocxXML:
		text, err := a.saveText()
		if err != nil {
			a.commentErr = err.Error()
			return
		}
		if err := a.validateWrite(text); err != nil {
			a.commentErr = err.Error()
			return
		}
		a.saveMu.Lock()
		a.snapshotBeforeWrite(a.openPath, text)
		err = writeFileAtomic(a.openPath, text)
		a.saveMu.Unlock()
		if err != nil {
			a.commentErr = err.Error()
			return
		}
		a.applySaved(text)
	}
}

// toggleComments opens the panel, recording the current selection as the
// quote when a new comment is started; closing just hides the panel.
func (a *app) toggleComments() {
	if !a.commentOpen {
		a.commentPending = strings.TrimSpace(a.captureSelection())
		a.commentWhole = a.commentPending == ""
	}
	a.commentOpen = !a.commentOpen
}

func (a *app) captureSelection() string {
	if doc := a.activeRichDoc(); doc != nil {
		anchor, caret := doc.Selection()
		if anchor != caret {
			lo, hi := anchor, caret
			if lo > hi {
				lo, hi = hi, lo
			}
			return strings.TrimSpace(doc.Text().Slice(lo, hi).String())
		}
		return ""
	}
	switch {
	case a.mdCodeEditing && a.mdEditor != nil:
		return strings.TrimSpace(a.mdEditor.SelectedText())
	case a.xmlSource && a.xmlEditor != nil:
		return strings.TrimSpace(a.xmlEditor.SelectedText())
	}
	return ""
}

func (a *app) submitNewComment() {
	text := strings.TrimSpace(a.commentNewText)
	if text == "" {
		return
	}
	ids := comment.ReplyIDs(a.commentThreads)
	now := time.Now().Unix()
	th := &comment.Thread{
		ID:    comment.NewID("c", ids),
		Quote: strings.TrimSpace(a.commentPending),
		Whole: a.commentWhole,
		Replies: []comment.Reply{{
			ID:     comment.NewID("r", ids),
			Author: a.prefs.AuthorName(),
			At:     now,
			Text:   text,
		}},
	}
	a.commentThreads = append(a.commentThreads, th)
	a.commentNewText = ""
	a.commentPending = ""
	a.commentWhole = false
	a.flushComments()
}

func (a *app) replyDraft(threadID string) *string {
	if a.commentDrafts[threadID] == nil {
		s := ""
		a.commentDrafts[threadID] = &s
	}
	return a.commentDrafts[threadID]
}

func (a *app) submitReply(threadID string) {
	text := strings.TrimSpace(*a.replyDraft(threadID))
	if text == "" {
		return
	}
	var th *comment.Thread
	for _, t := range a.commentThreads {
		if t.ID == threadID {
			th = t
			break
		}
	}
	if th == nil {
		return
	}
	ids := comment.ReplyIDs(a.commentThreads)
	th.Replies = append(th.Replies, comment.Reply{
		ID:     comment.NewID("r", ids),
		Author: a.prefs.AuthorName(),
		At:     time.Now().Unix(),
		Text:   text,
	})
	*a.commentDrafts[threadID] = ""
	a.flushComments()
}

func (a *app) toggleSolve(th *comment.Thread) {
	if th.Solved {
		th.Solved = false
		th.SolvedBy = ""
		th.SolvedAt = 0
	} else {
		th.Solved = true
		th.SolvedBy = a.prefs.AuthorName()
		th.SolvedAt = time.Now().Unix()
	}
	a.flushComments()
}

func (a *app) askDeleteThread(id string) {
	a.commentDeleteID = id
	a.commentDeleteOpen = true
}

func (a *app) confirmDeleteThread() {
	id := a.commentDeleteID
	out := a.commentThreads[:0]
	for _, t := range a.commentThreads {
		if t.ID != id {
			out = append(out, t)
		}
	}
	a.commentThreads = out
	delete(a.commentDrafts, id)
	a.commentDeleteOpen = false
	a.commentDeleteID = ""
	a.flushComments()
}

// filteredThreads returns the visible threads: open first, then solved, each
// in creation order, with the active filter applied.
func (a *app) filteredThreads() []*comment.Thread {
	var out []*comment.Thread
	for _, t := range a.commentThreads {
		if t == nil {
			continue
		}
		switch a.commentFilter {
		case commentUnresolved:
			if t.Solved {
				continue
			}
		case commentSolved:
			if !t.Solved {
				continue
			}
		}
		out = append(out, t)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Solved != out[j].Solved {
			return !out[i].Solved
		}
		return firstReplyAt(out[i]) < firstReplyAt(out[j])
	})
	return out
}

func firstReplyAt(t *comment.Thread) int64 {
	if r := t.FirstReply(); r != nil {
		return r.At
	}
	return 0
}

// quotePresent reports whether the quoted span still exists in the current
// document. A whole-page thread always anchors; a missing quote means the
// original text was edited away.
func (a *app) quotePresent(th *comment.Thread) bool {
	if th.Whole {
		return true
	}
	if strings.TrimSpace(th.Quote) == "" {
		return false
	}
	return strings.Contains(normalizeSpace(a.plainDocText()), normalizeSpace(th.Quote))
}

func (a *app) plainDocText() string {
	switch a.kind {
	case library.Markdown:
		if a.mdEditor != nil && (a.mdCodeEditing || a.mdSource) {
			return a.mdEditor.Buffer.String()
		}
		if a.rt != nil {
			return a.rt.Text().String()
		}
		return a.content
	case library.DocxXML:
		return docxml.PlainText(a.content)
	}
	return ""
}

// locateQuote jumps to the quoted span: a text search in the Markdown source
// or rich text, a text-node search in the DocxXML source or structured
// editor. When the quote cannot be found the status reports it as deleted.
func (a *app) locateQuote(th *comment.Thread) {
	if !a.quotePresent(th) {
		a.status = "原文已删除"
		return
	}
	switch a.kind {
	case library.Markdown:
		if a.editing && a.rt != nil {
			if p := richParagraphContaining(a.rt, th.Quote); p >= 0 {
				start, end := a.rt.Text().ParagraphRange(p)
				a.rt.SetSelection(start, end)
				a.rt.ScrollToParagraph(p, ui.ScrollStart)
			}
		} else if a.mdEditor != nil {
			if line := sourceLineContaining(a.mdEditor.Buffer.String(), th.Quote); line >= 0 {
				off := editorLineOffset(a.mdEditor.Buffer.String(), line)
				a.mdEditor.Select(off, off)
				a.mdEditor.ScrollTo(line)
			}
		}
	case library.DocxXML:
		if a.xmlEditing && a.xmlRich != nil {
			if p := richParagraphContaining(a.xmlRich, th.Quote); p >= 0 {
				start, end := a.xmlRich.Text().ParagraphRange(p)
				a.xmlRich.SetSelection(start, end)
				a.xmlRich.ScrollToParagraph(p, ui.ScrollStart)
			}
		} else if a.xmlEditor != nil {
			if line := sourceLineContaining(a.xmlEditor.Buffer.String(), th.Quote); line >= 0 {
				off := editorLineOffset(a.xmlEditor.Buffer.String(), line)
				a.xmlEditor.Select(off, off)
				a.xmlEditor.ScrollTo(line)
			}
		}
	}
	a.status = "已定位到引文"
}

func richParagraphContaining(doc *richtext.Document, quote string) int {
	q := normalizeSpace(quote)
	for p := 0; p < doc.Text().ParagraphCount(); p++ {
		start, end := doc.Text().ParagraphRange(p)
		if strings.Contains(normalizeSpace(doc.Text().Slice(start, end).String()), q) {
			return p
		}
	}
	return -1
}

func sourceLineContaining(src, quote string) int {
	q := normalizeSpace(quote)
	for i, line := range strings.Split(src, "\n") {
		if strings.Contains(normalizeSpace(line), q) {
			return i
		}
	}
	return -1
}

func normalizeSpace(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\u2028", " ")), " ")
}

func commentTime(at int64) string {
	if at <= 0 {
		return ""
	}
	return time.Unix(at, 0).Local().Format("01-02 15:04")
}

func truncateRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}

// commentPanel draws the right-hand thread list: the filter, a composer, and
// one card per thread with replies, solve state, reply box and delete.
func (a *app) commentPanel(c *ui.Context) {
	t := c.Theme()
	threads := a.filteredThreads()
	ui.Column(c).Fill().Background(t.Background).Padding(0, 14, 8, 14).Children(func() {
		ui.Row(c).Height(58).Children(func() {
			ui.Text(c, "评论").FontSize(14).Bold().Grow(1)
			ui.Text(c, fmt.Sprintf("%d 条", len(a.commentThreads))).FontSize(10).TextColor(t.TextMuted)
		})
		ui.Segmented(c, &a.commentFilter, "未解决", "已解决", "全部").FillEqually()
		ui.Row(c).Gap(6).Padding(4, 0).Children(func() {
			field := ui.TextInput(c, &a.commentNewText).Placeholder("写下评论，选中文字后可引用…").Grow(1)
			if field.Submitted() {
				a.submitNewComment()
			}
			if ui.PrimaryButton(c, "评论").Clicked() {
				a.submitNewComment()
			}
		})
		if a.commentErr != "" {
			ui.Text(c, a.commentErr).FontSize(11).TextColor(t.Danger).MaxLines(2)
		}
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).WidthPercent(100).Gap(8).Children(func() {
				if len(threads) == 0 {
					ui.Text(c, "还没有评论").FontSize(11.5).TextColor(t.TextMuted).Padding(6, 4)
				}
				for _, th := range threads {
					a.commentThreadCard(c, th)
				}
			})
		})
	})
	if a.commentDeleteOpen {
		ui.Modal(c, &a.commentDeleteOpen, func() {
			ui.Column(c).Width(360).Gap(10).Children(func() {
				ui.Text(c, "删除这条评论？").FontSize(15).Bold()
				ui.Text(c, "删除后回复与讨论都会移除，且不能恢复。").FontSize(12).TextColor(c.Theme().TextMuted)
				ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
					if ui.Button(c, "取消").Clicked() {
						a.commentDeleteOpen = false
					}
					if ui.PrimaryButton(c, "删除").Clicked() {
						a.confirmDeleteThread()
					}
				})
			})
		})
	}
}

func (a *app) commentThreadCard(c *ui.Context, th *comment.Thread) {
	t := c.Theme()
	missing := !a.quotePresent(th)
	ui.Column(c).Padding(10, 10).Radius(8).Background(semSurface(t)).
		Border(1, semBorder(t)).Gap(6).Children(func() {
		quote := "全文评论"
		if !th.Whole && th.Quote != "" {
			quote = truncateRunes(th.Quote, 40)
		}
		quoteRow := ui.Row(c).Gap(6).Grow(1)
		quoteRow.Children(func() {
			ui.Text(c, "“"+quote+"”").FontSize(12).Bold().MaxLines(2).Grow(1)
			if missing {
				ui.Text(c, "原文已删除").FontSize(10.5).TextColor(t.TextMuted)
			}
			if th.Solved {
				ui.Text(c, "已解决").FontSize(10.5).TextColor(t.TextMuted)
			}
		})
		if quoteRow.Clicked() {
			a.locateQuote(th)
		}
		for i := range th.Replies {
			r := &th.Replies[i]
			ui.Column(c).Gap(2).Children(func() {
				ui.Row(c).Gap(6).Children(func() {
					ui.Text(c, r.Author).FontSize(11).TextColor(semTextMuted(t))
					ui.Text(c, commentTime(r.At)).FontSize(10).TextColor(semTextMuted(t))
				})
				ui.Text(c, r.Text).FontSize(12).MaxLines(6)
			})
		}
		ui.Row(c).Gap(6).Children(func() {
			label := "解决"
			if th.Solved {
				label = "重开"
			}
			if ui.Button(c, label).Clicked() {
				a.toggleSolve(th)
			}
			if ui.Button(c, "删除").Clicked() {
				a.askDeleteThread(th.ID)
			}
			ui.Row(c).Grow(1)
			if th.Solved && th.SolvedBy != "" {
				ui.Text(c, th.SolvedBy+" 解决").FontSize(10).TextColor(t.TextMuted)
			}
		})
		ui.Row(c).Gap(6).Children(func() {
			field := ui.TextInput(c, a.replyDraft(th.ID)).Placeholder("回复…").Grow(1)
			if field.Submitted() {
				a.submitReply(th.ID)
			}
			if ui.Button(c, "回复").Clicked() {
				a.submitReply(th.ID)
			}
		})
	})
}
