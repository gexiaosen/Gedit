package main

import (
	"os"
	"strings"
	"testing"

	"github.com/gexiaosen/gedit/internal/comment"
	"github.com/gexiaosen/gedit/internal/library"
)

func TestSaveTextInjectsDocxXMLCommentsAndStripsThem(t *testing.T) {
	a := &app{
		root:    t.TempDir(),
		kind:    library.DocxXML,
		content: "<title>标题</title>\n<p>正文段落</p>\n",
		commentThreads: []*comment.Thread{{
			ID:    "c1",
			Quote: "正文段落",
			Replies: []comment.Reply{{
				ID:     "r1",
				Author: "我",
				At:     1700000000,
				Text:   "第一段评论",
			}},
		}},
	}
	out, err := a.saveText()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `<comment id="c1"`) {
		t.Errorf("comments missing from saved XML: %s", out)
	}
	if !strings.Contains(out, "<title>标题</title>") || !strings.Contains(out, "<p>正文段落</p>") {
		t.Errorf("body blocks lost: %s", out)
	}
	threads, err := comment.ParseThreads(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(threads) != 1 || threads[0].ID != "c1" || threads[0].Replies[0].Text != "第一段评论" {
		t.Errorf("parsed threads = %+v", threads)
	}

	a.commentThreads = nil
	out2, err := a.saveText()
	if err != nil {
		t.Fatal(err)
	}
	if out2 != a.content {
		t.Errorf("no-comment XML changed:\nwant:\n%s\ngot:\n%s", a.content, out2)
	}
	if strings.Contains(out2, "<comments") {
		t.Errorf("saved XML gained an empty comments block: %s", out2)
	}
}

func TestFlushCommentsMarkdownSidecarPersistsAndDeletes(t *testing.T) {
	root := t.TempDir()
	a := &app{root: root, rel: "笔记.md", openPath: root + "/笔记.md", kind: library.Markdown}
	a.commentThreads = []*comment.Thread{{
		ID:      "c1",
		Whole:   true,
		Replies: []comment.Reply{{ID: "r1", Author: "我", At: 1, Text: "全文评论"}},
	}}
	a.flushComments()

	loaded := comment.LoadSidecar(root, "笔记.md")
	if len(loaded) != 1 || loaded[0].ID != "c1" || loaded[0].Replies[0].Text != "全文评论" {
		t.Errorf("loaded sidecar = %+v", loaded)
	}

	a.commentThreads = nil
	a.flushComments()
	path := comment.SidecarPath(root, "笔记.md")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("sidecar should be removed after deleting all threads, stat = %v", err)
	}
}

func TestFilteredThreadsSortByAnchorBlockAndRange(t *testing.T) {
	a := &app{kind: library.Markdown}
	mk := func(id string, at int64) *comment.Thread {
		return &comment.Thread{ID: id, Replies: []comment.Reply{{ID: "r" + id, Author: "我", At: at, Text: "x"}}}
	}
	c1, c2, c3, c4 := mk("c1", 2), mk("c2", 3), mk("c3", 4), mk("c4", 5)
	a.commentThreads = []*comment.Thread{c1, c2, c3, c4}
	a.commentResolved = map[string]comment.Resolved{
		"c1": {Status: comment.ResolveHit, Block: 1, Start: 5, Found: true},
		"c2": {Status: comment.ResolveHit, Block: 0, Start: 9, Found: true},
		"c3": {Status: comment.ResolveHit, Block: 0, Start: 2, Found: true},
		"c4": {Status: comment.ResolveWhole, Found: true},
	}
	a.commentDocSig = a.resolveSig()
	got := a.filteredThreads()
	want := []string{"c3", "c2", "c1", "c4"}
	for i, th := range got {
		if th.ID != want[i] {
			t.Errorf("order %d = %s, want %s (%+v)", i, th.ID, want[i], got)
		}
	}
}

func TestCommentCountsSplitOpenSolvedOrphan(t *testing.T) {
	a := &app{kind: library.Markdown}
	mk := func(id string) *comment.Thread {
		return &comment.Thread{ID: id, Replies: []comment.Reply{{ID: "r" + id, Author: "我", At: 1, Text: "x"}}}
	}
	open, solved, orphan := mk("open"), mk("solved"), mk("orphan")
	solved.Solved = true
	a.commentThreads = []*comment.Thread{open, solved, orphan}
	a.commentResolved = map[string]comment.Resolved{
		"open":   {Status: comment.ResolveHit, Found: true},
		"solved": {Status: comment.ResolveHit, Found: true},
		"orphan": {Status: comment.ResolveOrphan, Found: false},
	}
	a.commentDocSig = a.resolveSig()
	o, s, k := a.commentCounts()
	if o != 1 || s != 1 || k != 1 {
		t.Errorf("counts = open %d solved %d orphan %d", o, s, k)
	}
}

func TestNewIDIsUniqueAndPrefixed(t *testing.T) {
	existing := map[string]bool{}
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		id := comment.NewID("c", existing)
		if !strings.HasPrefix(id, "c") || len(id) != 13 {
			t.Errorf("id = %q", id)
		}
		if seen[id] {
			t.Errorf("duplicate id %q", id)
		}
		seen[id] = true
		existing[id] = true
	}
}
