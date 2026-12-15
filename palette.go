package main

// Quick open (⌘P), the command palette (⌘K) and the shortcut sheet (⌘/).
//
// Quiet opens a search dialog from ⌘J and lists the recent documents first;
// here the same idea is one palette: empty query lists the documents opened
// most recently, typing filters every document in the library by title and
// path. The command palette is the same widget over the app's actions, which
// keeps the keyboard paths in one place instead of a menu bar per feature.

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/importer"
	"github.com/gexiaosen/gedit/internal/library"
)

// paletteMode is which item set the palette shows.
type paletteMode int

const (
	paletteClosed paletteMode = iota
	paletteQuick
	paletteCommands
	paletteRecent
	paletteInsert
)

// paletteState is the app-owned half of the two palettes. The command
// package keeps the widget's own state; these fields remember which item set
// was open so the same widget can serve both.
type paletteState struct {
	state command.State
	mode  paletteMode
}

// recentCap bounds the recently opened list. Quiet keeps 20; the same order
// of magnitude is plenty for the palette's first screen.
const recentCap = 20

// noteRecent moves rel to the front of the recently opened list.
func (a *app) noteRecent(rel string) {
	if rel == "" {
		return
	}
	out := make([]string, 0, recentCap)
	out = append(out, rel)
	for _, r := range a.recent {
		if r != rel && len(out) < recentCap {
			out = append(out, r)
		}
	}
	a.recent = out
}

// paletteKeys opens the palettes from the keyboard and closes the shortcut
// sheet. Text fields keep their keys: ⌘P inside the editor belongs to the
// platform's print dialog on a Mac, and typing "p" must never open a palette.
func (a *app) paletteKeys(c *ui.Context) {
	if a.shortcutsOpen && c.Shortcut(0, ui.KeyEscape) {
		a.shortcutsOpen = false
	}
	if c.FocusTakesText() {
		return
	}
	// Registry-backed shortcuts (Z08): customized or cleared bindings resolve
	// here; commands without a persisted shortcut keep their factory binding.
	if a.matchRegistry(c) {
		return
	}
	switch {
	case c.Shortcut(ui.Cmd, ui.KeyN):
		a.openNewWindow(a.rel)
	case c.Shortcut(ui.Cmd|ui.Shift, ui.KeyG):
		a.galleryOpen = true
	}
}

func (a *app) openPalette(mode paletteMode) {
	a.palette.mode = mode
	a.palette.state.Query = ""
	a.palette.state.Open = true
	a.palette.state.Label = i18n.T("palette.quickLabel")
	a.palette.state.Placeholder = i18n.T("palette.quickPlaceholder")
	switch mode {
	case paletteCommands:
		a.palette.state.Label = i18n.T("ap.addCommandLabel")
		a.palette.state.Placeholder = i18n.T("palette.commandsPlaceholder")
	case paletteRecent:
		a.palette.state.Label = i18n.T("palette.recentLabel")
		a.palette.state.Placeholder = i18n.T("palette.recentPlaceholder")
	case paletteInsert:
		a.palette.state.Label = i18n.T("slash.label")
		a.palette.state.Placeholder = i18n.T("slash.placeholder")
	}
}

// quickItems lists the recent documents first, then every other document.
// The palette ranks exact and prefix matches ahead of loose ones, so the
// recent block only decides ties while the query is empty.
func (a *app) quickItems() []command.Item {
	byRel := make(map[string]library.File, len(a.lib.Files))
	for _, f := range a.lib.Files {
		byRel[f.Rel] = f
	}
	items := make([]command.Item, 0, len(a.lib.Files))
	seen := make(map[string]bool, len(a.lib.Files))
	for _, rel := range a.recent {
		f, ok := byRel[rel]
		if !ok || seen[rel] {
			continue
		}
		seen[rel] = true
		items = append(items, command.Item{
			ID:       "doc:" + f.Path,
			Title:    f.Title,
			Detail:   "最近 · " + f.Rel,
			Keywords: f.Rel + " " + strings.TrimSuffix(f.Name, f.Ext),
		})
	}
	files := make([]library.File, 0, len(a.lib.Files))
	for _, f := range a.lib.Files {
		if !seen[f.Rel] {
			files = append(files, f)
		}
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].Rel < files[j].Rel })
	for _, f := range files {
		detail := f.Rel
		if f.Kind == library.Unsupported {
			detail += " · 不支持"
		}
		items = append(items, command.Item{
			ID:       "doc:" + f.Path,
			Title:    f.Title,
			Detail:   detail,
			Keywords: f.Rel + " " + strings.TrimSuffix(f.Name, f.Ext),
		})
	}
	return items
}

// commandItems is every action the palette offers. The shortcuts shown are
// the ones paletteKeys and view handle; the palette only draws them.
func (a *app) commandItems() []command.Item {
	st := command.Shortcut{Mods: ui.Cmd}
	items := []command.Item{
		{ID: "cmd:quick", Title: i18n.T("palette.cmd.quick"), Detail: i18n.T("palette.cmd.quickDetail"), Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyP}},
		{ID: "cmd:new", Title: i18n.T("palette.cmd.new"), Detail: i18n.T("palette.cmd.newDetail")},
		{ID: "cmd:newfolder", Title: i18n.T("menu.newFolder")},
		{ID: "cmd:open", Title: i18n.T("app.menuOpenFolder")},
		{ID: "cmd:import", Title: i18n.T("palette.cmd.importfolder")},
		{ID: "cmd:refresh", Title: i18n.T("palette.cmd.refresh")},
		{ID: "cmd:save", Title: i18n.T("app.btnSave"), Shortcut: st, Disabled: !a.dirty},
		{ID: "cmd:find", Title: i18n.T("palette.cmd.find"), Shortcut: st},
		{ID: "cmd:edit", Title: i18n.T("palette.cmd.edit"), Disabled: a.openPath == ""},
		{ID: "cmd:source", Title: i18n.T("palette.cmd.source"), Disabled: a.openPath == ""},
		{ID: "cmd:outline", Title: i18n.T("palette.cmd.outline"), Disabled: a.openPath == ""},
		{ID: "cmd:outlineSide", Title: i18n.T("pal.outlineSide"), Disabled: a.openPath == ""},
		{ID: "cmd:recent", Title: i18n.T("palette.recentLabel"), Detail: i18n.T("palette.cmd.recentDetail")},
		{ID: "cmd:childpages", Title: i18n.T("palette.cmd.childpages"), Detail: i18n.T("palette.cmd.childpagesDetail")},
		{ID: "cmd:versions", Title: i18n.T("versions.title"), Disabled: a.openPath == ""},
		{ID: "cmd:export", Title: i18n.T("dp.exportHTML"), Disabled: a.openPath == ""},
		{ID: "cmd:template", Title: i18n.T("tpl.dialogTitle"), Disabled: a.openPath == ""},
		{ID: "cmd:focus", Title: i18n.T("palette.cmd.focus")},
		{ID: "cmd:trash", Title: i18n.T("app.trashLabel")},
		{ID: "cmd:close", Title: i18n.T("palette.cmd.closeTab"), Disabled: a.openPath == ""},
		{ID: "cmd:newwindow", Title: i18n.T("palette.cmd.newwindow"), Detail: i18n.T("palette.cmd.newwindowDetail"), Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyN}},
		{ID: "cmd:split", Title: i18n.T("palette.cmd.split"), Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyBackslash}},
		{ID: "cmd:note", Title: i18n.T("palette.cmd.quicknote"), Detail: i18n.T("palette.cmd.quicknoteDetail"), Shortcut: command.Shortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyN}},
		{ID: "cmd:spell", Title: i18n.T("palette.cmd.spell"), Detail: i18n.T("palette.cmd.spellDetail")},
		{ID: "cmd:vim", Title: i18n.T("palette.cmd.vim"), Detail: i18n.T("palette.cmd.vimDetail")},
		{ID: "cmd:back", Title: i18n.T("palette.cmd.back"), Disabled: !a.hist.CanBack()},
		{ID: "cmd:forward", Title: i18n.T("palette.cmd.forward"), Disabled: !a.hist.CanForward()},
		{ID: "cmd:shortcuts", Title: i18n.T("palette.cmd.shortcuts"), Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeySlash}},
		{ID: "cmd:gallery", Title: i18n.T("gal.title"), Detail: i18n.T("palette.cmd.galleryDetail"), Shortcut: command.Shortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyG}},
	}
	// The insert-catalog items are the shared list behind both the command
	// palette and the "/" slash menu; do not keep a second copy here.
	items = append(items, a.insertItems()...)
	return items
}

// paletteOverlay builds the palettes every frame and dispatches the choice.
func (a *app) paletteOverlay(c *ui.Context) {
	a.paletteKeys(c)
	switch a.palette.mode {
	case paletteQuick:
		if id, ok := command.Palette(c, &a.palette.state, a.quickItems()); ok {
			a.palette.mode = paletteClosed
			if path, found := strings.CutPrefix(id, "doc:"); found {
				if f, ok := a.fileAt(path); ok {
					a.open(f)
				}
			}
		} else if !a.palette.state.Open {
			a.palette.mode = paletteClosed
		}
	case paletteCommands:
		if id, ok := command.Palette(c, &a.palette.state, a.commandItems()); ok {
			a.palette.mode = paletteClosed
			a.runCommand(strings.TrimPrefix(id, "cmd:"))
		} else if !a.palette.state.Open {
			a.palette.mode = paletteClosed
		}
	case paletteRecent:
		if id, ok := command.Palette(c, &a.palette.state, a.recentPaletteItems()); ok {
			a.palette.mode = paletteClosed
			if rid, found := strings.CutPrefix(id, "recent:"); found {
				a.openRecentEntry(rid)
			}
		} else if !a.palette.state.Open {
			a.palette.mode = paletteClosed
		}
	case paletteInsert:
		if id, ok := command.Palette(c, &a.palette.state, a.insertItems()); ok {
			a.palette.mode = paletteClosed
			a.runCommand(strings.TrimPrefix(id, "block:"))
		} else if !a.palette.state.Open {
			a.palette.mode = paletteClosed
		}
	}
	if a.shortcutsOpen {
		a.shortcutsSheet(c)
	}
}

// runCommand performs one palette action.
func (a *app) runCommand(id string) {
	if kind, found := strings.CutPrefix(id, "block:"); found {
		a.runInsert(kind)
		return
	}
	switch id {
	case "quick":
		a.openPalette(paletteQuick)
	case "new":
		a.newDocument()
	case "newfolder":
		a.newFolder()
	case "open":
		a.pickFolder()
	case "import":
		a.importSource(importer.SourceGeneric)
	case "refresh":
		a.reload(a.query)
	case "save":
		a.saveNow()
	case "find":
		a.toggleFind()
	case "edit":
		a.toggleEdit()
	case "source":
		if a.kind == library.Markdown {
			a.toggleMarkdownSource()
		} else {
			a.xmlSource = !a.xmlSource
		}
	case "outline":
		a.toggleOutlineVisible()
	case "outlineSide":
		a.toggleOutlineSide()
	case "recent":
		a.openPalette(paletteRecent)
	case "childpages":
		a.prefs.ChildPages = !a.prefs.ChildPages
		a.commitAppearance()
	case "versions":
		a.openVersions()
	case "export":
		a.exportHTML()
	case "template":
		a.saveAsTemplate()
	case "focus":
		a.focus = true
	case "trash":
		a.openTrash()
	case "close":
		a.closeTab(a.openPath)
	case "newwindow":
		a.openNewWindow("")
	case "split":
		a.toggleSplit()
	case "note":
		a.openQuickNote()
	case "spell":
		a.openSpellMenu()
	case "vim":
		a.prefs.VimKeys = !a.prefs.VimKeys
		a.commitAppearance()
	case "back":
		a.navigateBack()
	case "forward":
		a.navigateForward()
	case "shortcuts":
		a.shortcutsOpen = true
	case "gallery":
		a.galleryOpen = true
	}
}

// shortcutsSheet is backed by the Z08 registry; the editable sheet lives in
// shortcuts.go. The palette overlay keeps calling this wrapper.
func (a *app) shortcutsSheet(c *ui.Context) {
	a.shortcutSheet(c)
}

// recentTitles names the recently opened documents for the empty pane, so a
// cold start offers a way back into the library without the sidebar.
func (a *app) recentTitles() []string {
	out := make([]string, 0, len(a.recent))
	for _, rel := range a.recent {
		out = append(out, filepath.Base(rel))
	}
	return out
}

// fileByRel finds a scanned document by its path relative to the root.
func (a *app) fileByRel(rel string) (library.File, bool) {
	for _, f := range a.lib.Files {
		if f.Rel == rel {
			return f, true
		}
	}
	return library.File{}, false
}
