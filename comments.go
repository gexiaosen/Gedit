package main

import (
	"fmt"
	"hash/fnv"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/comment"
	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
)

// Comment filters shown in the panel.
const (
	commentUnresolved = iota
	commentSolved
	commentAll
)

// unanchoredBlock sorts whole-page and orphaned threads after anchored ones.
const unanchoredBlock = 1 << 30

// loadComments reads the threads stored beside the just-opened document:
// the <comments> block for DocxXML, the sidecar JSON for Markdown.
func (a *app) loadComments(f library.File) []*comment.Thread {
	switch f.Kind {
	case library.Markdown:
		return comment.LoadSidecar(a.root, f.Rel)
	case library.DocxXML:
		threads, err := comment.ParseThreads(a.content)
		if err != nil {
			a.err = i18n.T("cm.parseFailed", map[string]any{"Error": err.Error()})
			return nil
		}
		return threads
	}
	return nil
}

// commentCounts splits threads into open, solved and orphaned. An orphan is
// an open thread whose quoted text could not be relocated.
func (a *app) commentCounts() (open, solved, orphan int) {
	for _, t := range a.commentThreads {
		if t == nil {
			continue
		}
		switch {
		case t.Solved:
			solved++
		case !a.resolved(t).Found:
			orphan++
		default:
			open++
		}
	}
	return open, solved, orphan
}

// refreshResolved matches every thread against the current blocks and writes
// the relocated anchor (or the orphaned flag) back into the in-memory model.
// Old threads stored as quote-only are migrated to the new anchor structure
// this way; saving afterwards persists it.
func (a *app) refreshResolved() {
	sig := a.resolveSig()
	if sig == a.commentDocSig && a.commentResolved != nil {
		cached := true
		for _, th := range a.commentThreads {
			if th == nil {
				continue
			}
			if _, ok := a.commentResolved[th.ID]; !ok {
				cached = false
				break
			}
		}
		if cached {
			return
		}
	}
	blocks := a.docBlocks()
	a.commentDocSig = sig
	if a.commentResolved == nil {
		a.commentResolved = map[string]comment.Resolved{}
	}
	clear(a.commentResolved)
	for _, th := range a.commentThreads {
		if th == nil {
			continue
		}
		res := th.Resolve(blocks)
		th.ApplyResolved(blocks, res)
		a.commentResolved[th.ID] = res
	}
}

// resolved returns the cached match of a thread against the current document.
func (a *app) resolved(th *comment.Thread) comment.Resolved {
	a.refreshResolved()
	if r, ok := a.commentResolved[th.ID]; ok {
		return r
	}
	return comment.Resolved{Status: comment.ResolveOrphan, Found: false}
}

// resolveSig fingerprints the current document so stale matches are not
// reused after an edit: the richtext version in rendered mode, otherwise a
// short hash of the source text.
func (a *app) resolveSig() string {
	if doc := a.richDoc(); doc != nil {
		return fmt.Sprintf("rt-%d", doc.Version())
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(a.plainDocText()))
	return fmt.Sprintf("src-%d", h.Sum32())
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
// quote and its block/range anchor when a new comment is started; closing
// just hides the panel.
func (a *app) toggleComments() {
	if !a.commentOpen {
		a.commentPending, a.commentAnchor = a.selectionInfo()
		a.commentWhole = a.commentPending == ""
	}
	a.commentOpen = !a.commentOpen
}

// selectionInfo returns the selected quote plus the structured anchor: the
// rendered block and its block-local rune range. Rich editors give a block
// anchor; source editors only supply the quote, and the resolver migrates it
// to a block anchor afterwards.
func (a *app) selectionInfo() (quote string, anchor *comment.Anchor) {
	if doc := a.richDoc(); doc != nil {
		anchorPos, caret := doc.Selection()
		if anchorPos == caret {
			return "", nil
		}
		lo, hi := anchorPos, caret
		if lo > hi {
			lo, hi = hi, lo
		}
		text := doc.Text().Slice(lo, hi).String()
		quote = strings.TrimSpace(text)
		if quote == "" {
			return "", nil
		}
		t := doc.Text()
		startBlock := paragraphIndex(doc, lo)
		endBlock := paragraphIndex(doc, hi)
		ps, pe := t.ParagraphRange(lo)
		ls := lo - ps
		le := hi - ps
		if le > pe-ps {
			le = pe - ps
		}
		if ls < 0 {
			ls = 0
		}
		endPs := paragraphStartOffset(t, hi)
		eo := hi - endPs
		if eo < 0 {
			eo = 0
		}
		anchor = &comment.Anchor{
			BlockIndex:  startBlock,
			BlockTag:    styleTag(t.ParagraphStyleAt(lo)),
			RangeStart:  ls,
			RangeEnd:    le,
			Quote:       quote,
			QuoteHash:   comment.HashQuote(quote),
			StartBlock:  startBlock,
			EndBlock:    endBlock,
			StartOffset: ls,
			EndOffset:   eo,
		}
		return quote, anchor
	}
	switch {
	case a.mdCodeEditing && a.mdEditor != nil:
		quote = strings.TrimSpace(a.mdEditor.SelectedText())
	case a.xmlSource && a.xmlEditor != nil:
		quote = strings.TrimSpace(a.xmlEditor.SelectedText())
	}
	return quote, nil
}

// richDoc returns the current richtext document in rendered Markdown or
// DocxXML structured view; source-code editors expose their own buffers.
func (a *app) richDoc() *richtext.Document {
	switch a.kind {
	case library.Markdown:
		if !a.mdCodeEditing && !a.mdSource && a.rt != nil {
			return a.rt
		}
	case library.DocxXML:
		if !a.xmlSource && a.xmlStructured && a.xmlRich != nil {
			return a.xmlRich
		}
	}
	return nil
}

// docBlocks lists the current renderable blocks, each with a tag and plain
// text: richtext paragraphs in rendered mode, source lines in plain-text
// mode. The resolver matches these blocks without importing MyGo.
func (a *app) docBlocks() []comment.Block {
	if doc := a.richDoc(); doc != nil {
		return richBlocks(doc)
	}
	switch a.kind {
	case library.Markdown:
		if a.mdEditor != nil {
			return lineBlocks(a.mdEditor.Buffer.String())
		}
	case library.DocxXML:
		if a.xmlEditor != nil {
			return lineBlocks(a.xmlEditor.Buffer.String())
		}
	}
	return nil
}

func richBlocks(doc *richtext.Document) []comment.Block {
	t := doc.Text()
	var blocks []comment.Block
	for start, para := range t.Paragraphs() {
		ps, pe := t.ParagraphRange(start)
		blocks = append(blocks, comment.Block{
			Tag:  styleTag(para.Style),
			Text: t.Slice(ps, pe).String(),
		})
	}
	return blocks
}

func lineBlocks(src string) []comment.Block {
	lines := strings.Split(src, "\n")
	out := make([]comment.Block, len(lines))
	for i, l := range lines {
		out[i] = comment.Block{Tag: "line", Text: l}
	}
	return out
}

// blockRange returns the paragraph-local range of block p in t.
func blockRange(t richtext.Text, p int) (start, end int) {
	idx := 0
	for start, _ := range t.Paragraphs() {
		if idx == p {
			ps, pe := t.ParagraphRange(start)
			return ps, pe
		}
		idx++
	}
	ps, pe := t.ParagraphRange(0)
	return ps, pe
}

func styleTag(st richtext.ParagraphStyle) string {
	switch {
	case st.CodeBlock:
		return "code"
	case st.Quote:
		return "quote"
	case st.Heading > 0:
		return fmt.Sprintf("h%d", st.Heading)
	default:
		return "p"
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (a *app) submitNewComment() {
	text := strings.TrimSpace(a.commentNewText)
	if text == "" {
		return
	}
	ids := comment.ReplyIDs(a.commentThreads)
	now := time.Now().Unix()
	th := &comment.Thread{
		ID:     comment.NewID("c", ids),
		Quote:  strings.TrimSpace(a.commentPending),
		Whole:  a.commentWhole,
		Anchor: a.commentAnchor,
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
	a.commentAnchor = nil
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

// R01: inline reply editing. The write goes through comment.Thread.EditReply,
// the same storage path as the CLI `comment edit`, so the Edited timestamp
// and the own-reply check are shared by both surfaces.
func (a *app) editKey(threadID, replyID string) string { return threadID + "\x1f" + replyID }

func (a *app) editReplyDraft(threadID, replyID string) *string {
	if a.commentEditDrafts == nil {
		a.commentEditDrafts = map[string]*string{}
	}
	k := a.editKey(threadID, replyID)
	if a.commentEditDrafts[k] == nil {
		s := ""
		a.commentEditDrafts[k] = &s
	}
	return a.commentEditDrafts[k]
}

func (a *app) startReplyEdit(th *comment.Thread, r *comment.Reply) {
	if a.commentEditing == nil {
		a.commentEditing = map[string]bool{}
	}
	a.commentEditing[a.editKey(th.ID, r.ID)] = true
	*a.editReplyDraft(th.ID, r.ID) = r.Text
}

func (a *app) cancelReplyEdit(threadID, replyID string) {
	k := a.editKey(threadID, replyID)
	delete(a.commentEditing, k)
	delete(a.commentEditDrafts, k)
}

func (a *app) submitReplyEdit(threadID, replyID string) {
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
	text := strings.TrimSpace(*a.editReplyDraft(threadID, replyID))
	if text == "" {
		a.cancelReplyEdit(threadID, replyID)
		return
	}
	if _, err := th.EditReply(replyID, a.prefs.AuthorName(), text); err != nil {
		a.commentErr = err.Error()
		return
	}
	a.cancelReplyEdit(threadID, replyID)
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
		bi, bj := a.anchorBlock(out[i]), a.anchorBlock(out[j])
		if bi != bj {
			return bi < bj
		}
		si, sj := a.anchorStart(out[i]), a.anchorStart(out[j])
		if si != sj {
			return si < sj
		}
		return firstReplyAt(out[i]) < firstReplyAt(out[j])
	})
	return out
}

// anchorBlock orders anchored threads by their resolved block; whole-page and
// orphaned threads sort after anchored ones, keeping the same block grouped.
func (a *app) anchorBlock(th *comment.Thread) int {
	r := a.resolved(th)
	if !r.Found || r.Status == comment.ResolveWhole {
		return unanchoredBlock
	}
	return r.Block
}

func (a *app) anchorStart(th *comment.Thread) int {
	return a.resolved(th).Start
}

func firstReplyAt(t *comment.Thread) int64 {
	if r := t.FirstReply(); r != nil {
		return r.At
	}
	return 0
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

// locateQuote jumps to the resolved anchor range: the block-local selection
// in the richtext editor, the source line in plain-text mode. A missing
// quote is reported as a whole-page comment instead of pointing somewhere
// wrong.
func (a *app) locateQuote(th *comment.Thread) {
	res := a.resolved(th)
	if !res.Found {
		a.status = i18n.T("cm.movedToWhole")
		return
	}
	if res.Status == comment.ResolveWhole {
		a.status = i18n.T("cm.quoteFull")
		return
	}
	if doc := a.richDoc(); doc != nil {
		t := doc.Text()
		ps, pe := blockRange(t, res.Block)
		lo := clampInt(ps+res.Start, ps, pe)
		hi := clampInt(ps+res.End, ps, pe)
		doc.SetSelection(lo, hi)
		doc.ScrollToParagraph(res.Block, ui.ScrollStart)
		a.status = i18n.T("cm.quoteLocated")
		return
	}
	var src string
	switch a.kind {
	case library.Markdown:
		if a.mdEditor != nil {
			src = a.mdEditor.Buffer.String()
		}
	case library.DocxXML:
		if a.xmlEditor != nil {
			src = a.xmlEditor.Buffer.String()
		}
	}
	if src == "" {
		return
	}
	line := clampInt(res.Block, 0, strings.Count(src, "\n"))
	off := editorLineOffset(src, line)
	end := len(src)
	if n := strings.IndexByte(src[off:], '\n'); n >= 0 {
		end = off + n
	}
	editor := a.mdEditor
	if a.kind == library.DocxXML {
		editor = a.xmlEditor
	}
	editor.Select(off, end)
	editor.ScrollTo(line)
	a.status = i18n.T("cm.quoteLocated")
}

// toggleThreadReaction adds or removes emoji for the current reader on the
// thread itself; the same reader cannot repeat the same emoji.
func (a *app) toggleThreadReaction(th *comment.Thread, emoji string) {
	th.Reactions = comment.ToggleReaction(th.Reactions, emoji, a.prefs.AuthorName())
	a.flushComments()
}

// toggleReplyReaction adds or removes emoji for the current reader on one reply.
func (a *app) toggleReplyReaction(th *comment.Thread, replyIdx int, emoji string) {
	if replyIdx < 0 || replyIdx >= len(th.Replies) {
		return
	}
	th.Replies[replyIdx].Reactions = comment.ToggleReaction(th.Replies[replyIdx].Reactions, emoji, a.prefs.AuthorName())
	a.flushComments()
}

// reactionChips draws the fixed eight-emoji picker in picker order. Every
// emoji shows its distinct-responder count and whether the current reader
// reacted; chips wrap onto the next line instead of overflowing the panel.
func (a *app) reactionChips(c *ui.Context, list []comment.Reaction, toggle func(emoji string)) {
	who := a.prefs.AuthorName()
	counts := comment.CountReactions(list, who)
	by := map[string]comment.ReactionCount{}
	for _, rc := range counts {
		by[rc.Emoji] = rc
	}
	for _, emoji := range comment.AllowedReactions {
		rc := by[emoji]
		label := fmt.Sprintf("%s %d", emoji, rc.Count)
		if rc.Mine {
			label += " ✓"
		}
		if ui.Button(c, label).Clicked() {
			toggle(emoji)
		}
	}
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
		open, solved, orphan := a.commentCounts()
		ui.Row(c).Height(58).Children(func() {
			ui.Text(c, i18n.T("cm.submit")).FontSize(14).Bold().Grow(1)
			ui.Text(c, i18n.T("cm.summary", map[string]any{"Open": open, "Solved": solved, "Orphan": orphan})).FontSize(10).TextColor(t.TextMuted)
		})
		ui.Segmented(c, &a.commentFilter, i18n.T("cm.filterOpen"), i18n.T("cm.filterSolved"), i18n.T("cm.filterAll")).FillEqually()
		ui.Row(c).Gap(6).Padding(4, 0).Children(func() {
			field := ui.TextInput(c, &a.commentNewText).Placeholder(i18n.T("cm.inputPlaceholder")).Grow(1)
			if field.Submitted() {
				a.submitNewComment()
			}
			if ui.PrimaryButton(c, i18n.T("cm.submit")).Clicked() {
				a.submitNewComment()
			}
		})
		if a.commentErr != "" {
			ui.Text(c, a.commentErr).FontSize(11).TextColor(t.Danger).MaxLines(2)
		}
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).WidthPercent(100).Gap(8).Children(func() {
				if len(threads) == 0 {
					ui.Text(c, i18n.T("cm.empty")).FontSize(11.5).TextColor(t.TextMuted).Padding(6, 4)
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
				ui.Text(c, i18n.T("cm.deleteTitle")).FontSize(15).Bold()
				ui.Text(c, i18n.T("cm.deleteBody")).FontSize(12).TextColor(c.Theme().TextMuted)
				ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
					if ui.Button(c, i18n.T("ext.cancel")).Clicked() {
						a.commentDeleteOpen = false
					}
					if ui.PrimaryButton(c, i18n.T("cm.delete")).Clicked() {
						a.confirmDeleteThread()
					}
				})
			})
		})
	}
}

func (a *app) commentThreadCard(c *ui.Context, th *comment.Thread) {
	t := c.Theme()
	missing := !a.resolved(th).Found
	ui.Column(c).Padding(10, 10).Radius(8).Background(semSurface(t)).
		Border(1, semBorder(t)).Gap(6).Children(func() {
		quote := i18n.T("cm.quoteFull")
		if !th.Whole && th.Quote != "" {
			quote = truncateRunes(th.Quote, 40)
		}
		quoteRow := ui.Row(c).Gap(6).Grow(1)
		quoteRow.Children(func() {
			ui.Text(c, "“"+quote+"”").FontSize(12).Bold().MaxLines(2).Grow(1)
			if missing {
				ui.Text(c, i18n.T("cm.originalModified")).FontSize(10.5).TextColor(t.TextMuted)
			}
			if th.Solved {
				ui.Text(c, i18n.T("cm.filterSolved")).FontSize(10.5).TextColor(t.TextMuted)
			}
		})
		if quoteRow.Clicked() {
			a.locateQuote(th)
		}
		ui.Row(c).Gap(4).Wrap().Children(func() {
			a.reactionChips(c, th.Reactions, func(emoji string) { a.toggleThreadReaction(th, emoji) })
		})
		for i := range th.Replies {
			r := &th.Replies[i]
			if a.commentEditing[a.editKey(th.ID, r.ID)] {
				ui.Column(c).Gap(2).Children(func() {
					field := ui.TextInput(c, a.editReplyDraft(th.ID, r.ID)).Placeholder(i18n.T("cm.replyPlaceholder")).Grow(1)
					ui.Row(c).Gap(6).Children(func() {
						if ui.PrimaryButton(c, i18n.T("cm.save")).Clicked() || field.Submitted() {
							a.submitReplyEdit(th.ID, r.ID)
						}
						if ui.Button(c, i18n.T("cm.cancel")).Clicked() {
							a.cancelReplyEdit(th.ID, r.ID)
						}
					})
				})
				continue
			}
			ui.Column(c).Gap(2).Children(func() {
				ui.Row(c).Gap(6).Children(func() {
					ui.Text(c, r.Author).FontSize(11).TextColor(semTextMuted(t))
					ui.Text(c, commentTime(r.At)).FontSize(10).TextColor(semTextMuted(t))
				})
				ui.Text(c, r.Text).FontSize(12).MaxLines(6)
				ui.Row(c).Gap(4).Wrap().Children(func() {
					a.reactionChips(c, r.Reactions, func(emoji string) { a.toggleReplyReaction(th, i, emoji) })
					if ui.Button(c, i18n.T("cm.edit")).Clicked() {
						a.startReplyEdit(th, r)
					}
				})
			})
		}
		ui.Row(c).Gap(6).Children(func() {
			label := i18n.T("cm.resolve")
			if th.Solved {
				label = i18n.T("cm.reopen")
			}
			if ui.Button(c, label).Clicked() {
				a.toggleSolve(th)
			}
			if ui.Button(c, i18n.T("cm.toTodo")).Clicked() {
				a.commentToDoc(th, true)
			}
			if ui.Button(c, i18n.T("cm.toContent")).Clicked() {
				a.commentToDoc(th, false)
			}
			if ui.Button(c, i18n.T("cm.delete")).Clicked() {
				a.askDeleteThread(th.ID)
			}
			ui.Row(c).Grow(1)
			if th.Solved && th.SolvedBy != "" {
				ui.Text(c, i18n.T("cm.solvedBy", map[string]any{"Author": th.SolvedBy})).FontSize(10).TextColor(t.TextMuted)
			}
		})
		ui.Row(c).Gap(6).Children(func() {
			field := ui.TextInput(c, a.replyDraft(th.ID)).Placeholder(i18n.T("cm.replyPlaceholder")).Grow(1)
			if field.Submitted() {
				a.submitReply(th.ID)
			}
			if ui.Button(c, i18n.T("cm.reply")).Clicked() {
				a.submitReply(th.ID)
			}
		})
	})
}
