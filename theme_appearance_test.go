package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// TestBuiltinThemesSemanticColors checks every built-in theme fills the
// semantic roles the UI asks for: no role may resolve to a zero color.
func TestBuiltinThemesSemanticColors(t *testing.T) {
	for _, key := range builtinThemes {
		th := themeForID(key)
		roles := map[string]ui.Color{
			"surface":    semSurface(th),
			"surfaceAlt": semSurfaceAlt(th),
			"border":     semBorder(th),
			"text":       semText(th),
			"textMuted":  semTextMuted(th),
			"accent":     semAccent(th),
			"onAccent":   semOnAccent(th),
			"danger":     semDanger(th),
			"dangerTint": semDangerTint(th),
		}
		for name, c := range roles {
			if c == (ui.Color{}) {
				t.Errorf("theme %s: semantic role %s is empty", key, name)
			}
		}
	}
}

// primaryTokenKinds are the syntax roles the token palette must color for
// every theme: keyword, type, function, number, string, comment, punctuation.
var primaryTokenKinds = []editor.TokenKind{
	editor.TokenKeyword,
	editor.TokenType,
	editor.TokenFunction,
	editor.TokenNumber,
	editor.TokenString,
	editor.TokenComment,
	editor.TokenPunctuation,
}

// TestCodeTokenMappingComplete checks the seven primary token roles are
// colored for every built-in theme, and that the neutral fallback scheme
// (highlight does not follow the theme) keeps the same mapping.
func TestCodeTokenMappingComplete(t *testing.T) {
	for _, key := range builtinThemes {
		th := themeForID(key)
		ct := codeTheme(th, key, true)
		for _, k := range primaryTokenKinds {
			if ct.Tokens[k].Color == (ui.Color{}) {
				t.Errorf("theme %s: token %v has no color", key, k)
			}
		}
	}
	neutral := codeTheme(themeForID(themeMidnight), themeMidnight, false)
	for _, k := range primaryTokenKinds {
		if neutral.Tokens[k].Color == (ui.Color{}) {
			t.Errorf("neutral fallback: token %v has no color", k)
		}
	}
}

// TestThemeKeyResolution maps every stored preference to a concrete built-in
// palette key; unknown values resolve to light. The "system" preference is
// resolved against the desktop only while the app event loop runs, so it is
// not exercised here: mygo's Theme.IsDark waits on the main loop outside Run.
func TestThemeKeyResolution(t *testing.T) {
	want := map[string]string{
		themeLight:    themeLight,
		themeDark:     themeDark,
		themePaper:    themePaper,
		themeMidnight: themeMidnight,
	}
	for stored, key := range want {
		if got := themeKey(stored); got != key {
			t.Errorf("themeKey(%q) = %q, want %q", stored, got, key)
		}
	}
	if k := themeKey("sepia"); k != themeLight {
		t.Errorf("unknown theme key = %q, want light", k)
	}
}

func TestFontDisplayRoundTrip(t *testing.T) {
	if got := fontFromDisplay(systemFontLabel()); got != "" {
		t.Errorf("system label = %q, want empty family", got)
	}
	if got := fontFromDisplay("JetBrains Mono"); got != "JetBrains Mono" {
		t.Errorf("mono family round trip = %q", got)
	}
	if got := fontFromDisplay("Not a Real Font"); got != "" {
		t.Errorf("unknown family = %q, want empty fallback", got)
	}
	if got := fontDisplay(""); got != systemFontLabel() {
		t.Errorf("empty family display = %q", got)
	}
}
