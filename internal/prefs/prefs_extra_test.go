package prefs

import (
	"testing"
)

func TestFolderThemeAutostartRoundTrip(t *testing.T) {
	root := t.TempDir()
	s := Default()
	s.CustomTheme = "warm"
	s.FolderLayout = "card"
	s.FolderSort = "size"
	s.FolderSortDesc = true
	s.Autostart = true
	if err := s.Save(root); err != nil {
		t.Fatal(err)
	}
	got := Load(root)
	if got.CustomTheme != "warm" || got.FolderLayout != "card" || got.FolderSort != "size" ||
		!got.FolderSortDesc || !got.Autostart {
		t.Fatalf("round trip = %+v", got)
	}
}

func TestNewPrefsNormalization(t *testing.T) {
	s := Default()
	s.CustomTheme = "../evil"
	s.FolderLayout = "weird"
	s.FolderSort = "bogus"
	n := s.Normalize()
	if n.CustomTheme != "" {
		t.Errorf("theme path traversal must be rejected: %q", n.CustomTheme)
	}
	if n.FolderLayout != "" {
		t.Errorf("layout must fall back to default: %q", n.FolderLayout)
	}
	if n.FolderSort != "name" {
		t.Errorf("sort must fall back to name: %q", n.FolderSort)
	}
}
