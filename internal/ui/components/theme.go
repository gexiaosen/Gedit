package components

import "github.com/egoist/mygo/ui"

// This file mirrors the semantic color layer the app keeps in
// theme_semantic.go, but stays self-contained: components read the theme
// through these roles instead of importing package main. A new face, border
// or text emphasis should go through one of the helpers here.

// Theme is a thin alias of ui.Theme so the helpers read naturally.
type Theme = ui.Theme

// Surface returns the primary neutral face: buttons, cards and inputs sit on
// it one step above the window background.
func Surface(t *ui.Theme) ui.Color { return t.Surface }

// SurfaceAlt is the secondary neutral face: an inset panel, chip, code block
// or skeleton bar that sits one step off the primary surface.
func SurfaceAlt(t *ui.Theme) ui.Color { return t.SurfacePressed }

// Border is the hairline around controls and cards.
func Border(t *ui.Theme) ui.Color { return t.Border }

// Text is the primary text color.
func Text(t *ui.Theme) ui.Color { return t.Text }

// Muted is the secondary text color for subtitles, placeholders and hints.
func Muted(t *ui.Theme) ui.Color { return t.TextMuted }

// Accent is the emphasized fill: primary buttons, selected controls.
func Accent(t *ui.Theme) ui.Color { return t.Accent }

// OnAccent is the text drawn on Accent.
func OnAccent(t *ui.Theme) ui.Color { return t.AccentText }

// Danger is the destructive / error foreground color.
func Danger(t *ui.Theme) ui.Color { return t.Danger }

// DangerTint is the subtle tinted surface behind an inline error or warning
// note; the danger text itself stays Danger.
func DangerTint(t *ui.Theme) ui.Color { return t.Danger.Alpha(0.12) }

// Space converts a grid multiple into DIPs using the theme spacing unit.
// The app's spacing grid is 4 DIPs: Space(1)=4, Space(1.5)=6, Space(2)=8.
func Space(t *ui.Theme, n float32) float32 { return t.Space(n) }

// Radius returns the corner radius shared by controls and cards.
func Radius(t *ui.Theme) float32 { return t.Radius }

// InputPadding returns the vertical / horizontal padding an input field uses,
// matching the text input in the framework's quiet theme.
func InputPadding(t *ui.Theme) (vertical, horizontal float32) {
	return t.Space(1.5), t.Space(2.5)
}

// ButtonPadding returns the padding a standard button uses, matching the
// framework's quiet button look.
func ButtonPadding(t *ui.Theme) (vertical, horizontal float32) {
	return t.Space(1.5), t.Space(3.5)
}
