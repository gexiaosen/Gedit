package main

import "github.com/egoist/mygo/ui"

// Semantic palette accessors.
//
// The theme already carries concrete colors (Surface, Border, Text, …);
// these wrappers are the single place UI code asks for a role rather than a
// literal hex. A new surface, border or text emphasis should go through one
// of them so a future theme only has to change the theme construction.
//
// surfaceAlt is the secondary neutral face: an inset panel, chip or code
// block that sits one step off the primary surface. dangerTint is the subtle
// tinted surface behind an inline error or warning note, with danger text
// still drawn in semDanger.
func semSurface(t *ui.Theme) ui.Color    { return t.Surface }
func semSurfaceAlt(t *ui.Theme) ui.Color { return t.SurfacePressed }
func semBorder(t *ui.Theme) ui.Color     { return t.Border }
func semText(t *ui.Theme) ui.Color       { return t.Text }
func semTextMuted(t *ui.Theme) ui.Color  { return t.TextMuted }
func semAccent(t *ui.Theme) ui.Color     { return t.Accent }
func semOnAccent(t *ui.Theme) ui.Color   { return t.AccentText }
func semDanger(t *ui.Theme) ui.Color     { return t.Danger }
func semDangerTint(t *ui.Theme) ui.Color { return t.Danger.Alpha(0.12) }
