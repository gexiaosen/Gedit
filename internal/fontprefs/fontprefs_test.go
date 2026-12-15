package fontprefs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFavoritesRecentPersistence(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	if !s.AddFavorite("Noto Sans SC") || !s.IsFavorite("Noto Sans SC") {
		t.Error("favorite should persist in memory")
	}
	if s.AddFavorite("Noto Sans SC") {
		t.Error("duplicate favorite should report false")
	}
	for i := 0; i < 12; i++ {
		s.NoteRecent(string(rune('A' + i)))
	}
	if len(s.Recent) != RecentCap {
		t.Errorf("recent cap = %d, want %d", len(s.Recent), RecentCap)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	reloaded := New(root)
	if !reloaded.IsFavorite("Noto Sans SC") {
		t.Error("favorite did not survive reload")
	}
	if reloaded.Recent[0] != "L" || len(reloaded.Recent) != RecentCap {
		t.Errorf("recent after reload = %v", reloaded.Recent)
	}
	if !reloaded.RemoveFavorite("Noto Sans SC") || reloaded.IsFavorite("Noto Sans SC") {
		t.Error("remove favorite should take effect")
	}
}

func TestUnsafeNamesRejected(t *testing.T) {
	s := New(t.TempDir())
	if s.AddFavorite("../escape") || s.AddFavorite("") || s.AddFavorite("a;b") {
		t.Error("unsafe or empty family names must be rejected")
	}
	s.NoteRecent("/path/separated")
	if len(s.Recent) != 0 {
		t.Errorf("unsafe recent family = %v", s.Recent)
	}
}

func TestCorruptFileFallsBack(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(Path(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(root), []byte("!!!not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := New(root)
	if len(s.Favorites) != 0 || len(s.Recent) != 0 {
		t.Error("corrupt font prefs should fall back to empty lists")
	}
}
