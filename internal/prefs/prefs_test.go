package prefs

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadMissingFallsBackToDefaults(t *testing.T) {
	root := t.TempDir()
	got := Load(root)
	if want := Default(); got != want {
		t.Errorf("missing file: got %+v, want %+v", got, want)
	}
}

func writeSettings(t *testing.T, root, raw string) {
	t.Helper()
	if err := os.MkdirAll(Dir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(root), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadCorruptJSONFallsBackToDefaults(t *testing.T) {
	root := t.TempDir()
	writeSettings(t, root, "{not json")
	got := Load(root)
	if want := Default(); got != want {
		t.Errorf("corrupt file: got %+v, want %+v", got, want)
	}
}

func TestLoadOutOfRangeFallsBackPerField(t *testing.T) {
	root := t.TempDir()
	raw := `{
		"theme": "sepia",
		"fontSize": 9,
		"lineHeight": 2.2,
		"pageWidth": 500,
		"typewriter": true
	}`
	writeSettings(t, root, raw)
	got := Load(root)
	want := Settings{
		Theme:                 DefaultTheme,
		FontSize:              DefaultFontSize,
		LineHeight:            DefaultLineHeight,
		PageWidth:             PageWidthUnlimited,
		Typewriter:            true,
		ParagraphFocus:        false,
		VersionRetention:      DefaultVersionRetention,
		VersionMinIntervalSec: 0,
		TrashRetentionDays:    DefaultTrashDays,
		SpellLang:             DefaultSpellLang,
	}
	if got != want {
		t.Errorf("out of range: got %+v, want %+v", got, want)
	}
}

func TestLoadPartialKeepsDefaults(t *testing.T) {
	root := t.TempDir()
	writeSettings(t, root, `{"theme": "dark", "paragraphFocus": true}`)
	got := Load(root)
	if got.Theme != "dark" || got.ParagraphFocus != true {
		t.Errorf("partial: got %+v", got)
	}
	if got.FontSize != DefaultFontSize || got.LineHeight != DefaultLineHeight || got.PageWidth != 0 {
		t.Errorf("partial should keep defaults: got %+v", got)
	}
}

func TestSaveNormalizesOutOfRange(t *testing.T) {
	root := t.TempDir()
	bad := Settings{Theme: "neon", FontSize: 99, LineHeight: 0.5, PageWidth: 300, Typewriter: true}
	if err := bad.Save(root); err != nil {
		t.Fatal(err)
	}
	got := Load(root)
	want := Default()
	want.Typewriter = true
	if got != want {
		t.Errorf("normalized: got %+v, want %+v", got, want)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	root := t.TempDir()
	in := Settings{
		Theme:          "system",
		FontSize:       17,
		LineHeight:     1.7,
		PageWidth:      720,
		Typewriter:     true,
		ParagraphFocus: true,
	}
	if err := in.Save(root); err != nil {
		t.Fatal(err)
	}
	got := Load(root)
	if !reflect.DeepEqual(got, in.Normalize()) {
		t.Errorf("round trip: got %+v, want %+v", got, in)
	}
}

func TestSaveIsIdempotent(t *testing.T) {
	root := t.TempDir()
	in := Settings{Theme: "dark", FontSize: 15.5, LineHeight: 1.62, PageWidth: 820}
	if err := in.Save(root); err != nil {
		t.Fatal(err)
	}
	first, err := os.ReadFile(Path(root))
	if err != nil {
		t.Fatal(err)
	}
	if err := in.Save(root); err != nil {
		t.Fatal(err)
	}
	second, err := os.ReadFile(Path(root))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Errorf("idempotent save changed bytes:\nfirst:\n%s\nsecond:\n%s", first, second)
	}
	if filepath.Base(filepath.Dir(Path(root))) != ".gedit" {
		t.Errorf("settings should live in .gedit: %s", Path(root))
	}
}

func TestRetentionFieldsRoundTrip(t *testing.T) {
	root := t.TempDir()
	s := Default()
	s.VersionRetention = 30
	s.VersionMinIntervalSec = 300
	s.TrashRetentionDays = 7
	if err := s.Save(root); err != nil {
		t.Fatal(err)
	}
	got := Load(root)
	if got.VersionRetention != 30 || got.VersionMinIntervalSec != 300 || got.TrashRetentionDays != 7 {
		t.Fatalf("round trip = %+v", got)
	}
	s.TrashRetentionDays = 99
	if n := s.Normalize().TrashRetentionDays; n != DefaultTrashDays {
		t.Fatalf("clamp trash days = %d", n)
	}
	s.VersionRetention = 1
	if n := s.Normalize().VersionRetention; n != DefaultVersionRetention {
		t.Fatalf("clamp retention = %d", n)
	}
}
