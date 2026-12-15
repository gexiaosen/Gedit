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

func TestNewTypographyAndEmojiDefaults(t *testing.T) {
	d := Default()
	if d.ParagraphGap != DefaultParagraphGap || d.HeadingScale != DefaultHeadingScale {
		t.Errorf("defaults = gap %g scale %g", d.ParagraphGap, d.HeadingScale)
	}
	if d.EmojiStyle != DefaultEmojiStyle {
		t.Errorf("emoji style = %q", d.EmojiStyle)
	}
	if d.CJKSpacing || d.AutoCalculate || d.SpellLangFrontMatter {
		t.Error("new switches default off")
	}
}

func TestNormalizeNewFields(t *testing.T) {
	s := Settings{
		ParagraphGap:         9,
		HeadingScale:         0.2,
		EmojiStyle:           "cartoon",
		SpellLangFrontMatter: true,
		CJKSpacing:           true,
		AutoCalculate:        true,
	}
	out := s.Normalize()
	if out.ParagraphGap != DefaultParagraphGap {
		t.Errorf("out-of-range gap = %g", out.ParagraphGap)
	}
	if out.HeadingScale != DefaultHeadingScale {
		t.Errorf("out-of-range scale = %g", out.HeadingScale)
	}
	if out.EmojiStyle != DefaultEmojiStyle {
		t.Errorf("unknown emoji style = %q", out.EmojiStyle)
	}
	if !out.SpellLangFrontMatter || !out.CJKSpacing || !out.AutoCalculate {
		t.Error("boolean switches must survive normalization")
	}
}
