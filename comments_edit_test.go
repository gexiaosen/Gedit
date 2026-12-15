package main

import (
	"path/filepath"
	"testing"

	"github.com/gexiaosen/gedit/internal/comment"
	"github.com/gexiaosen/gedit/internal/library"
)

// TestInlineCommentEditPersistsThroughSharedPath exercises the GUI inline
// editor's write path: it must reuse comment.Thread.EditReply (same as CLI
// `comment edit`), keep the Edited timestamp, and persist through the sidecar.
func TestInlineCommentEditPersistsThroughSharedPath(t *testing.T) {
	root := t.TempDir()
	rel := "笔记.md"
	a := &app{
		root:     root,
		rel:      rel,
		openPath: filepath.Join(root, rel),
		kind:     library.Markdown,
	}
	a.commentThreads = []*comment.Thread{{
		ID:      "c1",
		Replies: []comment.Reply{{ID: "r1", Author: "", At: 1, Text: "旧正文"}},
	}}
	a.commentEditDrafts = map[string]*string{}
	a.commentEditing = map[string]bool{}

	a.startReplyEdit(a.commentThreads[0], &a.commentThreads[0].Replies[0])
	*a.editReplyDraft("c1", "r1") = "新正文"
	a.submitReplyEdit("c1", "r1")
	if a.commentErr != "" {
		t.Fatalf("inline edit failed: %s", a.commentErr)
	}

	loaded := comment.LoadSidecar(root, rel)
	if len(loaded) != 1 {
		t.Fatalf("sidecar threads = %+v", loaded)
	}
	reply := loaded[0].Replies[0]
	if reply.Text != "新正文" {
		t.Fatalf("text = %q", reply.Text)
	}
	if reply.Edited == 0 {
		t.Fatal("Edited 时间戳未保留")
	}
	if a.commentEditing[a.editKey("c1", "r1")] {
		t.Fatal("编辑态未在提交后清除")
	}

	// A blank draft cancels the edit instead of clearing the stored reply.
	a.startReplyEdit(loaded[0], &loaded[0].Replies[0])
	*a.editReplyDraft("c1", "r1") = "   "
	a.submitReplyEdit("c1", "r1")
	reloaded := comment.LoadSidecar(root, rel)
	if reloaded[0].Replies[0].Text != "新正文" {
		t.Fatalf("空白编辑不应清空正文: %q", reloaded[0].Replies[0].Text)
	}
}
