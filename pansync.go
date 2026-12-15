package main

// P10 / E10: outline pane and property-panel block visibility persist to the
// per-library settings file. The helpers keep the transient app fields and
// the persisted Settings in one place, so every toggle site saves through the
// same normalization and atomic write.

// applyPanePrefs restores the outline visibility from settings after a boot
// or a library switch. The outline side is read directly from prefs by the
// split layout; it has no transient mirror.
func (a *app) applyPanePrefs() {
	a.outlineOpen = a.prefs.OutlineVisible
}

// toggleOutlineVisible flips the outline pane and persists the choice.
func (a *app) toggleOutlineVisible() {
	a.prefs.OutlineVisible = !a.prefs.OutlineVisible
	a.outlineOpen = a.prefs.OutlineVisible
	a.savePanePrefs()
}

// toggleOutlineSide moves the outline pane to the other side of the reading
// pane and persists the choice.
func (a *app) toggleOutlineSide() {
	if a.prefs.OutlineSide == "left" {
		a.prefs.OutlineSide = "right"
	} else {
		a.prefs.OutlineSide = "left"
	}
	a.savePanePrefs()
}

// panelBlock identifies one property-panel block in the P10 settings section.
type panelBlock string

const (
	panelWidth     panelBlock = "width"
	panelReading   panelBlock = "reading"
	panelBacklinks panelBlock = "backlinks"
	panelOutline   panelBlock = "outline"
	panelInfoRow   panelBlock = "infoRow"
)

// panelShown reports whether the block is visible.
func (a *app) panelShown(b panelBlock) bool {
	switch b {
	case panelWidth:
		return a.prefs.PanelWidth
	case panelReading:
		return a.prefs.PanelReading
	case panelBacklinks:
		return a.prefs.PanelBacklinks
	case panelOutline:
		return a.prefs.PanelOutline
	case panelInfoRow:
		return a.prefs.PanelInfoRow
	}
	return true
}

// togglePanelBlock flips one block's visibility and persists the settings.
func (a *app) togglePanelBlock(b panelBlock) {
	switch b {
	case panelWidth:
		a.prefs.PanelWidth = !a.prefs.PanelWidth
	case panelReading:
		a.prefs.PanelReading = !a.prefs.PanelReading
	case panelBacklinks:
		a.prefs.PanelBacklinks = !a.prefs.PanelBacklinks
	case panelOutline:
		a.prefs.PanelOutline = !a.prefs.PanelOutline
	case panelInfoRow:
		a.prefs.PanelInfoRow = !a.prefs.PanelInfoRow
	}
	a.savePanePrefs()
}

// savePanePrefs normalizes and writes the settings atomically. A write failure
// is left to the next toggle; the transient UI state already reflects the
// choice, matching the other appearance panels.
func (a *app) savePanePrefs() {
	a.prefs = a.prefs.Normalize()
	_ = a.prefs.Save(a.root)
}

// outlinePaneVisible combines the E10 master switch with the P10 outline
// block switch, so hiding the block in the property panel hides the pane even
// when the master switch is still on.
func (a *app) outlinePaneVisible() bool {
	return a.outlineOpen && a.prefs.PanelOutline
}
