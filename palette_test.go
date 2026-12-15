package main

import (
	"testing"

	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/session"
)

func testApp(files []library.File, recent []string) *app {
	return &app{lib: library.Result{Files: files}, recent: recent, hist: session.NewHistory()}
}

func TestQuickItemsPutsRecentFirst(t *testing.T) {
	files := []library.File{
		{Path: "/l/a.md", Rel: "a.md", Name: "a.md", Title: "甲", Kind: library.Markdown},
		{Path: "/l/b.md", Rel: "b.md", Name: "b.md", Title: "乙", Kind: library.Markdown},
		{Path: "/l/c.md", Rel: "c.md", Name: "c.md", Title: "丙", Kind: library.Markdown},
	}
	a := testApp(files, []string{"c.md"})
	items := a.quickItems()
	if len(items) != 3 {
		t.Fatalf("items = %d, want 3", len(items))
	}
	if items[0].ID != "doc:/l/c.md" {
		t.Fatalf("first item = %q, want the recent one", items[0].ID)
	}
	if items[1].ID != "doc:/l/a.md" || items[2].ID != "doc:/l/b.md" {
		t.Fatalf("remaining order = %q, %q, want a.md then b.md", items[1].ID, items[2].ID)
	}
}

func TestQuickItemsDropsMissingRecent(t *testing.T) {
	files := []library.File{{Path: "/l/a.md", Rel: "a.md", Name: "a.md", Title: "甲"}}
	a := testApp(files, []string{"gone.md", "a.md"})
	items := a.quickItems()
	if len(items) != 1 || items[0].ID != "doc:/l/a.md" {
		t.Fatalf("items = %+v, want just a.md", items)
	}
}

func TestNoteRecentMovesToFrontAndCaps(t *testing.T) {
	a := &app{recent: []string{"b.md", "a.md"}}
	a.noteRecent("a.md")
	if a.recent[0] != "a.md" || len(a.recent) != 2 {
		t.Fatalf("recent = %v, want a.md first and no duplicate", a.recent)
	}
	a.recent = nil
	for i := 0; i < recentCap+5; i++ {
		a.noteRecent(string(rune('a'+i)) + ".md")
	}
	if len(a.recent) != recentCap {
		t.Fatalf("recent length = %d, want cap %d", len(a.recent), recentCap)
	}
	if a.recent[0] != string(rune('a'+recentCap+4))+".md" {
		t.Fatalf("newest first = %q", a.recent[0])
	}
}

func TestCommandItemsAreUniqueAndDisableWithoutDocument(t *testing.T) {
	a := testApp(nil, nil)
	seen := map[string]bool{}
	for _, it := range a.commandItems() {
		if it.ID == "" || seen[it.ID] {
			t.Fatalf("duplicate or empty command id %q", it.ID)
		}
		seen[it.ID] = true
	}
	for _, it := range a.commandItems() {
		if it.ID == "cmd:save" && !it.Disabled {
			t.Fatal("save must be disabled with no document")
		}
	}
}
