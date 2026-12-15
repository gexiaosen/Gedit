package recent

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAddDedupesAndCaps(t *testing.T) {
	var s Store
	base := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	for i := 0; i < Cap+5; i++ {
		s.Add("文档", "/lib", "doc/"+string(rune('a'+i))+".md", base.Add(time.Duration(i)*time.Minute))
	}
	if len(s.Entries) != Cap {
		t.Fatalf("entries = %d, want %d", len(s.Entries), Cap)
	}
	if newest := s.Entries[0].Path; newest != "doc/"+string(rune('a'+Cap+4))+".md" {
		t.Fatalf("newest = %q", newest)
	}
	// Reopening an existing entry moves it to the front without duplicating.
	s.Add("重开", "/lib", "doc/a.md", base.Add(100*time.Minute))
	if len(s.Entries) != Cap {
		t.Fatalf("after reopen entries = %d", len(s.Entries))
	}
	if s.Entries[0].Path != "doc/a.md" {
		t.Fatalf("reopened entry not first: %+v", s.Entries[0])
	}
	if s.Entries[0].Title != "重开" {
		t.Fatalf("title not refreshed: %q", s.Entries[0].Title)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "recent.json")
	var s Store
	now := time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)
	s.Add("首页", "/tmp/one", "首页.md", now)
	s.Add("子页", "/tmp/two", "notes/子页.md", now.Add(time.Minute))
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	got := Load(path)
	if len(got.Entries) != 2 {
		t.Fatalf("loaded %d entries", len(got.Entries))
	}
	if got.Entries[0].ID != Key("/tmp/two", "notes/子页.md") {
		t.Fatalf("unexpected newest: %+v", got.Entries[0])
	}
	if got.Entries[0].AbsPath() != filepath.Join("/tmp/two", "notes", "子页.md") {
		t.Fatalf("AbsPath = %q", got.Entries[0].AbsPath())
	}
}

func TestLoadMissingAndCorrupt(t *testing.T) {
	if s := Load(filepath.Join(t.TempDir(), "nope.json")); len(s.Entries) != 0 {
		t.Fatalf("missing file should give empty store, got %d", len(s.Entries))
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "recent.json")
	if err := os.WriteFile(p, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := Load(p); len(s.Entries) != 0 {
		t.Fatalf("corrupt file should give empty store, got %d", len(s.Entries))
	}
}

func TestRelativeTime(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	cases := map[time.Duration]string{
		30 * time.Second:   "刚刚",
		5 * time.Minute:    "5 分钟前",
		3 * time.Hour:      "3 小时前",
		2 * 24 * time.Hour: "2 天前",
	}
	for d, want := range cases {
		if got := RelativeTime(now.Add(-d), now); got != want {
			t.Errorf("RelativeTime(%v) = %q, want %q", d, got, want)
		}
	}
	if got := RelativeTime(now.Add(-30*24*time.Hour), now); got != "2026-11-15" {
		t.Errorf("old date = %q", got)
	}
}
