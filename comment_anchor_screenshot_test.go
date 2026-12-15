package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/comment"
)

// TestCommentAnchorScreenshots drives the selection → comment → paragraph
// edit → relocated-location chain headlessly and saves four panel shots:
// the selected-span comment, the still-resolved comment after editing, the
// orphaned "原文已修改" card, and the emoji reaction chips.
func TestCommentAnchorScreenshots(t *testing.T) {
	root := t.TempDir()
	rel := "周报.md"
	content := "# 项目周报\n\n本周完成了评论锚点的结构化定位工作。\n\n第二段落里还有一些需要复核的细节。\n"
	if err := os.WriteFile(filepath.Join(root, rel), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	for i := range a.lib.Files {
		if a.lib.Files[i].Rel == rel {
			a.open(a.lib.Files[i])
			break
		}
	}
	if a.rt == nil {
		t.Fatal("richtext document missing after open")
	}
	a.editing = true
	a.commentOpen = true

	// Select the second paragraph and start a comment from the selection.
	txt := a.rt.Text()
	for start := range txt.Paragraphs() {
		ps, pe := txt.ParagraphRange(start)
		if strings.Contains(txt.Slice(ps, pe).String(), "评论锚点") {
			a.rt.SetSelection(ps, pe)
			break
		}
	}
	a.commentPending, a.commentAnchor = a.selectionInfo()
	a.commentWhole = a.commentPending == ""
	if a.commentPending == "" {
		t.Fatal("selection produced no quote")
	}
	a.commentNewText = "这里需要复核定位区间"
	a.submitNewComment()
	th := a.commentThreads[0]

	if res := a.resolved(th); !res.Found || res.Block != 1 {
		t.Fatalf("fresh anchor not resolved: %+v", res)
	}
	saveCommentShot(t, a, "comment-selected")

	// Edit the paragraph around the quote: insert before and after the span.
	a.rt.Edit(func(e *richtext.Edit) {
		t := e.Text()
		for start := range t.Paragraphs() {
			ps, pe := t.ParagraphRange(start)
			if strings.Contains(t.Slice(ps, pe).String(), "评论锚点") {
				e.ReplaceString(pe, pe, "（已复核）", richtext.Attributes{})
				e.ReplaceString(ps, ps, "补充：", richtext.Attributes{})
				break
			}
		}
	})
	res := a.resolved(th)
	if !res.Found || res.Block != 1 {
		t.Fatalf("relocation lost the paragraph: %+v", res)
	}
	saveCommentShot(t, a, "comment-relocated")

	// A thread whose quote disappeared entirely becomes orphaned.
	orphan := &comment.Thread{
		ID:      "c2",
		Quote:   "一段已经彻底删除的旧引文",
		Replies: []comment.Reply{{ID: "r2", Author: "我", At: 2, Text: "后来原文被改掉了"}},
	}
	a.commentThreads = append(a.commentThreads, orphan)
	if res := a.resolved(orphan); res.Found || !orphan.Orphaned {
		t.Fatalf("missing quote should be orphaned: %+v", res)
	}
	saveCommentShot(t, a, "comment-orphan")

	// Reaction chips: aggregated distinct responders, current reader marked.
	th.Reactions = []comment.Reaction{
		{Emoji: "👍", Who: "甲"}, {Emoji: "👍", Who: "乙"}, {Emoji: "❤️", Who: "甲"},
	}
	th.Replies[0].Reactions = []comment.Reaction{{Emoji: "👍", Who: "乙"}}
	orphan.Reactions = []comment.Reaction{{Emoji: "🎉", Who: "甲"}}
	a.flushComments()
	saveCommentShot(t, a, "comment-reactions")
}

func saveCommentShot(t *testing.T, a *app, name string) {
	t.Helper()
	tt := ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, name+".png")
}
