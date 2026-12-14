package main

import "github.com/egoist/mygo/ui"

// darkTheme extends the restrained quiet light theme into a neutral dark
// appearance: a near-black window, a slightly lighter paper, muted borders,
// and a light-on-dark accent. It deliberately keeps the same low-contrast,
// uncolored feel as quietTheme; there are no accent hues.
func darkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Dark = true
	t.Background = ui.Hex("#1a1a1a")
	t.Surface = ui.Hex("#202020")
	t.SurfaceHover = ui.Hex("#262626")
	t.SurfacePressed = ui.Hex("#2c2c2c")
	t.Border = ui.Hex("#383838")
	t.Text = ui.Hex("#e8e8e8")
	t.TextMuted = ui.Hex("#a6a6a6")
	t.Accent = ui.Hex("#e5e5e5")
	t.AccentHover = ui.Hex("#efefef")
	t.AccentPressed = ui.Hex("#f5f5f5")
	t.AccentText = ui.Hex("#171717")
	t.Selection = ui.RGBA(255, 255, 255, 0.16)
	t.Focus = ui.RGBA(255, 255, 255, 0.30)
	t.Inverse = ui.Hex("#f5f5f5")
	t.InverseText = ui.Hex("#1a1a1a")
	t.Radius = 8
	t.Spacing = 4
	t.FocusRingWidth = 1
	t.FocusRingOffset = 2
	return t
}
