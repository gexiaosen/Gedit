package main

import "github.com/egoist/mygo/ui"

// Built-in theme identifiers shared by the preferences, the appearance
// panel and the code-token palettes. "system" resolves against the desktop
// appearance at runtime; the other four are the fixed built-ins.
const (
	themeLight    = "light"
	themeDark     = "dark"
	themePaper    = "paper"
	themeMidnight = "midnight"
	themeSystem   = "system"
)

// paperTheme is the warm paper appearance: an off-white cream background,
// deep brown ink, warm gray borders and an ochre accent. It keeps the quiet
// low-contrast structure of the neutral light theme but reads as printed
// paper rather than a flat gray window.
func paperTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Dark = false
	t.Background = ui.Hex("#faf7f2")
	t.Surface = ui.Hex("#fffdfa")
	t.SurfaceHover = ui.Hex("#f4eee5")
	t.SurfacePressed = ui.Hex("#ece4d8")
	t.Border = ui.Hex("#ddd2c4")
	t.Text = ui.Hex("#2b2622")
	t.TextMuted = ui.Hex("#7c7063")
	t.Accent = ui.Hex("#9c5a30")
	t.AccentHover = ui.Hex("#b26a3a")
	t.AccentPressed = ui.Hex("#8a4f27")
	t.AccentText = ui.Hex("#fff8f1")
	t.Selection = ui.RGBA(156, 90, 48, 0.18)
	t.Focus = ui.RGBA(156, 90, 48, 0.32)
	t.Danger = ui.Hex("#b3372f")
	t.Inverse = ui.Hex("#2b2622")
	t.InverseText = ui.Hex("#faf7f2")
	t.Radius = 8
	t.Spacing = 4
	t.FocusRingWidth = 1
	t.FocusRingOffset = 2
	return t
}

// midnightTheme is the deep blue night appearance: a slate near-black
// background, cool off-white text, slate borders and a cyan-blue accent.
// Unlike the neutral dark theme it carries a cool blue cast instead of
// gray, so code and chrome stay legible after long evening sessions.
func midnightTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Dark = true
	t.Background = ui.Hex("#12161d")
	t.Surface = ui.Hex("#181f27")
	t.SurfaceHover = ui.Hex("#212a34")
	t.SurfacePressed = ui.Hex("#232c37")
	t.Border = ui.Hex("#2a3441")
	t.Text = ui.Hex("#e6edf7")
	t.TextMuted = ui.Hex("#93a1b3")
	t.Accent = ui.Hex("#45a9c9")
	t.AccentHover = ui.Hex("#5ab8d6")
	t.AccentPressed = ui.Hex("#3b97b5")
	t.AccentText = ui.Hex("#0d141a")
	t.Selection = ui.RGBA(69, 169, 201, 0.20)
	t.Focus = ui.RGBA(69, 169, 201, 0.35)
	t.Danger = ui.Hex("#e06c75")
	t.Inverse = ui.Hex("#e6edf7")
	t.InverseText = ui.Hex("#12161d")
	t.Radius = 8
	t.Spacing = 4
	t.FocusRingWidth = 1
	t.FocusRingOffset = 2
	return t
}

// themeForID builds the window theme for a normalized preference value.
// "system" follows the desktop appearance; an unknown value falls back to
// the quiet light theme, matching prefs normalization.
func themeForID(id string) *ui.Theme {
	switch id {
	case themeDark:
		return darkTheme()
	case themePaper:
		return paperTheme()
	case themeMidnight:
		return midnightTheme()
	case themeSystem:
		if systemIsDark() {
			return darkTheme()
		}
		return quietTheme()
	default:
		return quietTheme()
	}
}

// themeKey resolves a preference value to one of the four built-in palette
// keys (light, dark, paper, midnight), so token colors and swatches have a
// concrete theme even when the preference is "system".
func themeKey(id string) string {
	switch id {
	case themeDark, themePaper, themeMidnight:
		return id
	case themeSystem:
		if systemIsDark() {
			return themeDark
		}
		return themeLight
	default:
		return themeLight
	}
}
