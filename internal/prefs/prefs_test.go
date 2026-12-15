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
		HighlightFollowTheme:  true,
		VersionRetention:      DefaultVersionRetention,
		VersionMinIntervalSec: 0,
		TrashRetentionDays:    DefaultTrashDays,
		SpellLang:             DefaultSpellLang,
		ChildPages:            true,
		AutoSaveMs:            DefaultAutoSaveMs,
		SmartPunctuation:      false,
		TabWidth:              DefaultTabWidth,
		SoftWrap:              DefaultSoftWrap,
		PastePlainText:        false,
		AutoPair:              DefaultAutoPair,
		CodeWrapIndent:        DefaultCodeIndent,
		BodyZoom:              DefaultZoom,
		RemoteImages:          true,
		OutlineVisible:        true,
		OutlineSide:           "right",
		PanelWidth:            true,
		PanelReading:          true,
		PanelBacklinks:        true,
		PanelOutline:          true,
		PanelInfoRow:          true,
		ParagraphGap:          DefaultParagraphGap,
		HeadingScale:          DefaultHeadingScale,
		EmojiStyle:            DefaultEmojiStyle,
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
	bad := Settings{
		Theme: "neon", FontSize: 99, LineHeight: 0.5, PageWidth: 300, Typewriter: true,
		SoftWrap: true, AutoPair: true, CodeWrapIndent: true, BodyZoom: DefaultZoom,
	}
	if err := bad.Save(root); err != nil {
		t.Fatal(err)
	}
	got := Load(root)
	want := Default()
	want.Typewriter = true
	// Booleans pass through normalization like Typewriter and ParagraphFocus;
	// a missing JSON key keeps the default true, an explicit false persists.
	want.HighlightFollowTheme = false
	want.ChildPages = false
	want.RemoteImages = false
	// Explicit zero panel/outline booleans persist through normalization,
	// matching ChildPages and HighlightFollowTheme above.
	want.OutlineVisible = false
	want.PanelWidth = false
	want.PanelReading = false
	want.PanelBacklinks = false
	want.PanelOutline = false
	want.PanelInfoRow = false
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

func TestZoomNormalizeStepAndRoundTrip(t *testing.T) {
	// Clamp the bounds and snap to the 0.1 step; an illegal value falls back
	// to the unscaled 1.0 default.
	for in, want := range map[float64]float64{
		0.5:  MinZoom,
		2.4:  MaxZoom,
		1.27: 1.3,
		1.04: 1.0,
		-1:   MinZoom,
	} {
		if got := NormalizeZoom(in); got != want {
			t.Errorf("NormalizeZoom(%v) = %v, want %v", in, got, want)
		}
	}
	if ZoomIn(MaxZoom) != MaxZoom {
		t.Errorf("ZoomIn should clamp at %v", MaxZoom)
	}
	if ZoomOut(MinZoom) != MinZoom {
		t.Errorf("ZoomOut should clamp at %v", MinZoom)
	}
	if ZoomIn(1.0) != 1.1 || ZoomOut(1.0) != 0.9 {
		t.Errorf("step = %v / %v", ZoomIn(1.0), ZoomOut(1.0))
	}

	root := t.TempDir()
	s := Default()
	s.BodyZoom = 1.3
	if err := s.Save(root); err != nil {
		t.Fatal(err)
	}
	got := Load(root)
	if got.BodyZoom != 1.3 {
		t.Errorf("zoom round trip = %v, want 1.3", got.BodyZoom)
	}
}

func TestEditorBehaviorPrefsClampAndRoundTrip(t *testing.T) {
	root := t.TempDir()
	in := Settings{
		AutoSaveMs:       1500,
		SmartPunctuation: true,
		TabWidth:         4,
		SoftWrap:         false,
		PastePlainText:   true,
		AutoPair:         false,
		CodeWrapIndent:   false,
	}
	if err := in.Save(root); err != nil {
		t.Fatal(err)
	}
	got := Load(root)
	if got.AutoSaveMs != 1500 || got.SmartPunctuation != true || got.TabWidth != 4 ||
		got.SoftWrap != false || got.PastePlainText != true || got.AutoPair != false ||
		got.CodeWrapIndent != false {
		t.Fatalf("behavior round trip = %+v", got)
	}

	// Illegal values fall back to the factory defaults: an old settings.json
	// without these keys keeps the old behavior.
	writeSettings(t, root, `{"autoSaveMs": 999, "tabWidth": 3, "bodyZoom": 9, "autoPair": false}`)
	got = Load(root)
	if got.AutoSaveMs != DefaultAutoSaveMs || got.TabWidth != DefaultTabWidth || got.BodyZoom != MaxZoom {
		t.Errorf("clamp = %+v", got)
	}
	if got.AutoPair != false {
		t.Errorf("explicit autoPair=false should persist, got %+v", got)
	}
}

func TestThemeLegalSetAndLegacyValues(t *testing.T) {
	// Legacy settings.json values keep working; the two new built-in themes
	// are accepted; anything unknown falls back to the default light theme.
	for _, v := range []string{"light", "dark", "system", "paper", "midnight"} {
		if got := NormalizedTheme(v); got != v {
			t.Errorf("theme %q kept = %q", v, got)
		}
	}
	for _, v := range []string{"", "sepia", "neon", "DARK"} {
		if got := NormalizedTheme(v); got != DefaultTheme {
			t.Errorf("theme %q fallback = %q, want %q", v, got, DefaultTheme)
		}
	}
}

func TestFontFieldsRoundTripAndIllegalFallback(t *testing.T) {
	root := t.TempDir()
	in := Settings{
		Theme:                "paper",
		UIFont:               "Noto Sans",
		BodyFont:             "Source Han Serif SC",
		MonoFont:             "JetBrains Mono",
		HighlightFollowTheme: false,
	}
	if err := in.Save(root); err != nil {
		t.Fatal(err)
	}
	got := Load(root)
	if got.UIFont != "Noto Sans" || got.BodyFont != "Source Han Serif SC" || got.MonoFont != "JetBrains Mono" {
		t.Errorf("font round trip = %+v", got)
	}
	if got.HighlightFollowTheme {
		t.Errorf("highlight follow should persist false, got %+v", got)
	}

	// Unknown families fall back to "" (follow system); an old settings.json
	// without the new keys keeps the defaults.
	writeSettings(t, root, `{"uiFont": ";;;", "bodyFont": "", "monoFont": "Fake Mono", "highlightFollowTheme": false}`)
	got = Load(root)
	if got.UIFont != "" || got.MonoFont != "" {
		t.Errorf("illegal font fallback = %+v", got)
	}
	if got.BodyFont != "" || got.HighlightFollowTheme != false {
		t.Errorf("kept value lost = %+v", got)
	}

	writeSettings(t, root, `{"theme": "midnight"}`)
	got = Load(root)
	if got.UIFont != "" || got.BodyFont != "" || got.MonoFont != "" || !got.HighlightFollowTheme {
		t.Errorf("legacy defaults = %+v", got)
	}
}
