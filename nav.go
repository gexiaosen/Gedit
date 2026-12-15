package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/gexiaosen/gedit/internal/emoji"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/recent"
)

// ---- Table of contents (TOC) ----

// tocMarkers are the standalone lines that mark where an in-document table
// of contents goes: the Markdown [TOC] convention, the HTML comment Quiet
// and Typora share, and the marker Gedit's own DocxXML <toc/> element emits
// when it converts to Markdown.
var tocMarkers = []string{"[TOC]", "<!-- toc -->", "<!-- gedit:toc 目录块 -->"}

func isTOCMarker(line string) bool {
	t := strings.TrimSpace(line)
	for _, m := range tocMarkers {
		if t == m {
			return true
		}
	}
	return false
}

// splitTOC separates src at the first standalone TOC marker line. The
// marker itself is dropped: the GUI substitutes its own TOC block there. A
// source without a marker returns src as the prefix and no marker found.
func splitTOC(src string) (before, after string, found bool) {
	lines := strings.Split(src, "\n")
	for i, l := range lines {
		if isTOCMarker(l) {
			return strings.Join(lines[:i], "\n"), strings.Join(lines[i+1:], "\n"), true
		}
	}
	return src, "", false
}

// tocMarkerPresent reports whether the current document asks for a TOC: a
// Markdown marker in the shown body, or a <toc/> element in the DocxXML
// source. The rich text readers cannot host an inline TOC block, so this
// drives the plain-text fallback note there.
func (a *app) tocMarkerPresent() bool {
	if _, _, found := splitTOC(a.shown); found {
		return true
	}
	if a.kind == library.DocxXML && strings.Contains(a.content, "<toc") {
		return true
	}
	return false
}

// markdownColumn renders one Markdown slice; an empty slice draws nothing so
// a TOC split at the document start or end leaves no blank paragraph.
func (a *app) markdownColumn(c *ui.Context, text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	// A05: the text emoji style renders known glyphs as :shortcode: at render
	// time; the document bytes themselves are never rewritten.
	text = emoji.RenderText(a.prefs.EmojiStyle, text)
	markdown.View(c, text, &a.md)
}

// tocBlock renders the in-document outline at the marker position. Headings
// come from the shared outline extraction the outline pane and the CLI
// outline command use, so the three never disagree. A click jumps to the
// heading the same way the outline pane does.
func (a *app) tocBlock(c *ui.Context) {
	t := c.Theme()
	items := a.outlineItems()
	ui.Column(c).WidthPercent(100).Gap(2).Padding(8, 12).Radius(8).Background(bannerColor(t)).Children(func() {
		ui.Text(c, i18n.T("nav.tocTitle")).FontSize(12.5).Bold().TextColor(t.TextMuted).Padding(6, 0)
		if len(items) == 0 {
			ui.Text(c, i18n.T("nav.tocEmpty")).FontSize(11).TextColor(t.TextMuted).Padding(6, 4)
			return
		}
		for _, it := range items {
			it := it
			row := ui.Row(c).WidthPercent(100).Padding(4, 6).Radius(5).Gap(6)
			row.PaddingLeft(6 + float32(it.Level-1)*12)
			if row.Hovered() {
				row.Background(t.SurfaceHover)
			}
			if row.Clicked() {
				a.jumpToOutline(it)
			}
			row.Children(func() {
				switch {
				case it.Level == 1:
					ui.Text(c, it.Text).FontSize(12.5).Bold().MaxLines(2)
				case it.Level == 2:
					ui.Text(c, it.Text).FontSize(12).MaxLines(2)
				case it.Level == 3:
					ui.Text(c, it.Text).FontSize(11.5).TextColor(t.TextMuted).MaxLines(2)
				default:
					ui.Text(c, it.Text).FontSize(11).TextColor(t.TextMuted).MaxLines(2)
				}
			})
		}
	})
}

// tocFallbackNote replaces an inline TOC the active reader cannot host: the
// structured rich text editors keep their own paragraph model and have no
// place for a generated outline block. The note stays readable instead of
// dropping the marker silently or crashing.
func (a *app) tocFallbackNote(c *ui.Context) {
	if !a.tocMarkerPresent() {
		return
	}
	t := c.Theme()
	ui.Row(c).WidthPercent(100).Padding(10, 12).Radius(6).Background(bannerColor(t)).Children(func() {
		ui.Text(c, i18n.T("nav.tocUnavailable")).FontSize(11.5).TextColor(t.TextMuted)
	})
}

// ---- Child pages ----

// childFiles returns the current document's child pages: the documents that
// link back here. They share the incoming-link computation the backlink pane
// uses, so "子页面" and "反向链接" never list different sets. The prefs
// switch hides the block and the sidebar expansion without dropping links.
func (a *app) childFiles() []library.File {
	if !a.prefs.ChildPages {
		return nil
	}
	out := make([]library.File, 0, len(a.backlinks))
	for _, b := range a.backlinks {
		out = append(out, b.File)
	}
	return out
}

func (a *app) hasChildDoc(path string) bool {
	return path == a.openPath && len(a.childFiles()) > 0
}

// childPages renders the "子页面" block at the end of the reading pane. The
// block keeps the new-child action even when there are no children yet; the
// prefs switch hides both the block and the sidebar expansion.
func (a *app) childPages(c *ui.Context) {
	if !a.prefs.ChildPages || a.openPath == "" {
		return
	}
	children := a.childFiles()
	t := c.Theme()
	ui.Column(c).WidthPercent(100).Gap(6).Padding(18, 0, 0, 0).Children(func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
			ui.Text(c, i18n.T("nav.childPagesTitle")).FontSize(12.5).Bold().TextColor(t.TextMuted).Padding(6, 0).Grow(1)
			if add := ui.Button(c, i18n.T("nav.newChild")).Label(i18n.T("nav.newChild")).FontSize(11).Height(22).Padding(6, 0); add.Clicked() {
				a.newChildDoc()
			}
		})
		for _, f := range children {
			f := f
			row := ui.Row(c).WidthPercent(100).Padding(6, 8).Radius(6).Gap(8)
			if row.Hovered() {
				row.Background(t.SurfaceHover)
			}
			if row.Clicked() {
				a.open(f)
			}
			row.Children(func() {
				ui.Row(c).Width(20).Height(20).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconDoc).FontSize(14.5).TextColor(t.TextMuted)
				})
				ui.Column(c).Grow(1).Gap(1).Children(func() {
					ui.Text(c, f.Title).FontSize(12.5).MaxLines(1)
					ui.Text(c, f.Rel).FontSize(10).TextColor(t.TextMuted).MaxLines(1)
				})
			})
		}
	})
}

// toggleDocChildren expands or collapses the lazy child-page rows under the
// current document's sidebar node. The child set is the already computed
// backlink list, so expanding reads no extra files from disk.
func (a *app) toggleDocChildren(path string) {
	if a.docExpanded == nil {
		a.docExpanded = map[string]bool{}
	}
	a.docExpanded[path] = !a.docExpanded[path]
	a.rebuildRows()
	if i := a.rowForPath(path); i >= 0 {
		a.selected = i
	}
}

// ---- Recent documents palette ----

// recentEntry resolves a stored recent entry against the open library and
// the filesystem. A same-library entry resolves through the scanner; an
// entry from another library resolves by its absolute path.
func (a *app) recentEntry(e recent.Entry) (library.File, bool) {
	if strings.EqualFold(filepath.Clean(e.Library), filepath.Clean(a.root)) {
		if f, ok := a.fileByRel(e.Path); ok {
			return f, true
		}
	}
	if _, err := os.Stat(e.AbsPath()); err == nil {
		return library.File{}, true
	}
	return library.File{}, false
}

func (a *app) recentDetail(e recent.Entry, now time.Time, exists bool) string {
	lib := filepath.Base(e.Library)
	if strings.EqualFold(filepath.Clean(e.Library), filepath.Clean(a.root)) {
		lib = a.rootName()
	}
	detail := lib + " · " + e.Path + " · " + recent.RelativeTime(e.OpenedAt, now)
	if !exists {
		detail += i18n.T("nav.missingSuffix")
	}
	return detail
}

// recentPaletteItems lists the stored recent documents for the palette.
// Missing documents are disabled and marked in the detail; the palette's own
// disabled state keeps the click from opening a vanished page.
func (a *app) recentPaletteItems() []command.Item {
	now := time.Now()
	items := make([]command.Item, 0, len(a.recentStore.Entries))
	for _, e := range a.recentStore.Entries {
		_, exists := a.recentEntry(e)
		items = append(items, command.Item{
			ID:       "recent:" + e.ID,
			Title:    e.Title,
			Detail:   a.recentDetail(e, now, exists),
			Keywords: e.Path + " " + e.Title,
			Disabled: !exists,
		})
	}
	return items
}

// openRecentEntry opens a recent entry: inside the current library it opens
// the scanned document directly; another library switches to that root and
// opens the remembered relative path once the boot finishes.
func (a *app) openRecentEntry(id string) {
	for _, e := range a.recentStore.Entries {
		if e.ID != id {
			continue
		}
		if strings.EqualFold(filepath.Clean(e.Library), filepath.Clean(a.root)) {
			if f, ok := a.fileByRel(e.Path); ok {
				a.open(f)
			}
			return
		}
		a.pendingOpenRel = e.Path
		a.switchLibrary(e.Library)
		return
	}
}
