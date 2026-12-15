package main

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
)

// addTab records a document as an open tab. The active tab is openPath;
// no separate index is kept, so a tab's state is the current page.
func (a *app) addTab(path string) {
	if path == "" {
		return
	}
	for _, p := range a.tabs {
		if p == path {
			return
		}
	}
	a.tabs = append(a.tabs, path)
}

func (a *app) removeTab(path string) {
	out := a.tabs[:0]
	for _, p := range a.tabs {
		if p != path {
			out = append(out, p)
		}
	}
	a.tabs = out
	delete(a.pinned, path)
}

// togglePin fixes a tab in place or releases it, then persists the session.
func (a *app) togglePin(path string) {
	if a.pinned[path] {
		delete(a.pinned, path)
	} else {
		a.pinned[path] = true
	}
	a.saveSession()
}

// orderedTabPaths returns the tabs for display: pinned first, then the rest
// in their open order, as the tab bar draws them.
func (a *app) orderedTabPaths() []string {
	var out []string
	for _, t := range a.sessionState().Ordered() {
		out = append(out, t.Path)
	}
	return out
}

func (a *app) fileAt(path string) (library.File, bool) {
	for _, f := range a.lib.Files {
		if f.Path == path {
			return f, true
		}
	}
	return library.File{}, false
}

func (a *app) openTab(path string) {
	if path == "" || path == a.openPath {
		return
	}
	f, ok := a.fileAt(path)
	if !ok {
		a.removeTab(path)
		return
	}
	a.open(f)
}

func (a *app) closeTab(path string) {
	if path == a.openPath {
		if !a.saveNow() {
			return
		}
	}
	wasActive := path == a.openPath
	idx := 0
	for i, p := range a.tabs {
		if p == path {
			idx = i
			break
		}
	}
	a.removeTab(path)
	a.saveSession()
	if !wasActive {
		return
	}
	if len(a.tabs) == 0 {
		a.clearOpen()
		return
	}
	// The tab list is in insertion order. Pick the neighbour to the left,
	// or the first one when the closed tab was first.
	if idx >= len(a.tabs) {
		idx = len(a.tabs) - 1
	}
	if idx > 0 {
		idx--
	}
	if f, ok := a.fileAt(a.tabs[idx]); ok {
		a.open(f)
	}
}

func tabTitle(f library.File, path string) string {
	t := strings.TrimSpace(f.Title)
	if t == "" {
		t = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	r := []rune(t)
	if len(r) > 18 {
		return string(r[:18]) + "…"
	}
	return t
}

func (a *app) tabBar(c *ui.Context) {
	if len(a.tabs) < 2 {
		return
	}
	t := c.Theme()
	ui.Row(c).Height(34).WidthPercent(100).Padding(0, 24).Children(func() {
		ui.ScrollHorizontal(c).Grow(1).Children(func() {
			ui.Row(c).Gap(4).Children(func() {
				for _, tabState := range a.sessionState().Ordered() {
					path := tabState.Path
					f, ok := a.fileAt(path)
					if !ok {
						continue
					}
					active := path == a.openPath
					bg := ui.RGBA(0, 0, 0, 0)
					fg := t.TextMuted
					if active {
						bg = rowSelected(t)
						fg = t.Text
					}
					tab := ui.Row(c).Height(28).Padding(0, 8).Gap(5).Radius(6).Background(bg)
					tab.Children(func() {
						if ui.Box(c).Padding(0, 2).Children(func() {
							ui.Text(c, tabTitle(f, path)).FontSize(12).TextColor(fg).MaxLines(1)
						}).Clicked() {
							a.openTab(path)
						}
						tooltip := i18n.T("tabs.pin")
						glyph := "○"
						if tabState.Pinned {
							tooltip = i18n.T("tabs.unpin")
							glyph = "●"
						}
						if ui.Box(c).Width(14).Height(24).Tooltip(tooltip).Children(func() {
							ui.Text(c, glyph).FontSize(10).TextColor(t.TextMuted)
						}).Clicked() {
							a.togglePin(path)
						}
						if ui.Box(c).Width(14).Height(24).Children(func() {
							ui.Text(c, "×").FontSize(12).TextColor(t.TextMuted)
						}).Clicked() {
							a.closeTab(path)
						}
					})
				}
			})
		})
	})
}
