package emoji

import (
	"strings"
	"testing"
	"time"
)

func TestSearchNameKeywordsCategory(t *testing.T) {
	face := Search("face", nil, 20)
	if len(face) == 0 {
		t.Fatal("query 'face' should match smiley keywords")
	}
	heart := Search("heart", nil, 20)
	for _, e := range heart {
		if e.Category != "hearts" && e.Category != "smileys" {
			t.Errorf("heart match %q outside hearts/smileys", e.Char)
		}
	}
	animals := Search("", nil, 200)
	if len(animals) < 100 {
		t.Errorf("empty query should list the built-in set, got %d", len(animals))
	}
}

func TestRecentFirstAndCap(t *testing.T) {
	s := NewStore(t.TempDir())
	known := Entries[0].Char
	others := Entries[1 : 1+RecentCap]
	s.NoteRecent(known)
	for _, e := range others {
		s.NoteRecent(e.Char)
	}
	if len(s.Recent) != RecentCap {
		t.Errorf("recent cap = %d, want %d", len(s.Recent), RecentCap)
	}
	if s.Recent[0] != others[len(others)-1].Char {
		t.Errorf("newest first, got %q", s.Recent[0])
	}
	s.NoteRecent(known)
	if s.Recent[0] != known {
		t.Errorf("reusing an entry should move it to the front, got %q", s.Recent[0])
	}

	entries := Search("", s.Recent, 200)
	if len(entries) == 0 || entries[0].Char != known {
		t.Error("recent entries should rank first on the empty query")
	}
}

func TestInsertStyles(t *testing.T) {
	e, _ := ByName("grinning")
	if Insert("native", e) != e.Char {
		t.Error("native style inserts the glyph")
	}
	if Insert("text", e) != ":grinning:" {
		t.Error("text style inserts the shortcode")
	}
	if Insert("bogus", e) != e.Char {
		t.Error("unknown style falls back to native")
	}
}

func TestSearchBudget(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	start := time.Now()
	for i := 0; i < 200; i++ {
		Search("face smile", nil, 60)
	}
	avg := time.Since(start) / 200
	if avg > 20*time.Millisecond {
		t.Errorf("emoji search avg %s exceeds the 20ms budget", avg)
	}
}

func BenchmarkSearch(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		Search("face", nil, 60)
	}
}

func TestRenderTextStyle(t *testing.T) {
	e := Entries[0]
	if got := RenderText("native", e.Char+" x"); got != e.Char+" x" {
		t.Errorf("native style must keep glyphs: %q", got)
	}
	got := RenderText("text", e.Char+" plain "+Entries[1].Char)
	if !strings.Contains(got, ":"+e.Name+":") {
		t.Errorf("text style must render shortcode: %q", got)
	}
	if strings.Contains(got, e.Char) {
		t.Errorf("text style must not keep the glyph: %q", got)
	}
	if got := RenderText("text", "plain 文字"); got != "plain 文字" {
		t.Errorf("unknown text must be preserved: %q", got)
	}
}
