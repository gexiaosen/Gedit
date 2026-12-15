package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/safety"
	trashpkg "github.com/gexiaosen/gedit/internal/trash"
)

// trashMeta is the side information for an item in .trash. The storage shape
// and index rules live in internal/trash; this alias keeps the GUI code on the
// same type.
type trashMeta = trashpkg.Entry

type trashEntry struct {
	Path     string
	Trash    string
	Name     string
	Original string
	Dir      bool
	Deleted  time.Time
}

func trashIndexPath(root string) string {
	return trashpkg.IndexPath(root)
}

func loadTrashIndex(root string) map[string]trashMeta {
	out := map[string]trashMeta{}
	for _, e := range trashpkg.Load(root) {
		out[e.TrashName] = e
	}
	return out
}

func saveTrashIndex(root string, metas map[string]trashMeta) error {
	entries := make([]trashMeta, 0, len(metas))
	for _, m := range metas {
		entries = append(entries, m)
	}
	return trashpkg.Save(root, entries)
}

func saveTrashMeta(root string, m trashMeta) error {
	return trashpkg.Add(root, m)
}

func dropTrashMeta(root, trashName string) {
	_ = trashpkg.Remove(root, trashName)
}

// legacyTrashName strips the timestamp prefix a8 wrote before the index:
// 20261214-141817-Meeting.md becomes Meeting.md.
func legacyTrashName(base string) string {
	return trashpkg.LegacyName(base)
}

func (a *app) refreshTrash() {
	a.trashItems = nil
	dir := filepath.Join(a.root, ".trash")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	metas := loadTrashIndex(a.root)
	for _, d := range entries {
		if d.Name() == "index.json" || strings.HasPrefix(d.Name(), ".") {
			continue
		}
		info, err := d.Info()
		if err != nil {
			continue
		}
		base := d.Name()
		m, ok := metas[base]
		if !ok {
			m = trashMeta{TrashName: base, Name: legacyTrashName(base), DeletedAt: info.ModTime()}
		}
		a.trashItems = append(a.trashItems, trashEntry{
			Path:     filepath.Join(dir, base),
			Trash:    base,
			Name:     m.Name,
			Original: m.Original,
			Dir:      d.IsDir() || m.Dir,
			Deleted:  m.DeletedAt,
		})
	}
	sort.SliceStable(a.trashItems, func(i, j int) bool {
		return a.trashItems[i].Deleted.After(a.trashItems[j].Deleted)
	})
}

func (a *app) openTrash() {
	if a.openPath != "" {
		_ = a.saveNow()
	}
	a.refreshTrash()
	a.trashOpen = true
	a.trashNote = ""
	a.trashErr = ""
}

func (a *app) trashLabel(e trashEntry) string {
	if e.Original != "" {
		return filepath.ToSlash(e.Original)
	}
	return i18n.T("tr.rootName")
}

// restoreEntry moves one trash entry back into the library and returns its
// final library path. It is shared by the trash pane and the undo stack, so an
// undone delete lands exactly where restoreTrash would put it.
func (a *app) restoreEntry(e trashEntry) (string, error) {
	ent := trashpkg.Entry{
		TrashName: e.Trash,
		Name:      e.Name,
		Original:  e.Original,
		Dir:       e.Dir,
		DeletedAt: e.Deleted,
	}
	rel, err := trashpkg.Restore(a.root, ent)
	if err != nil {
		return "", err
	}
	return filepath.Join(a.root, filepath.FromSlash(rel)), nil
}

func (a *app) restoreTrash(e trashEntry) {
	target, err := a.restoreEntry(e)
	if err != nil {
		a.trashErr = i18n.T("trash.restoreFailed", map[string]any{"Error": err.Error()})
		return
	}
	a.undo.Push(safety.UndoEntry{Kind: safety.KindRestore, From: target, To: e.Path, At: time.Now()})
	a.trashErr = ""
	a.trashNote = i18n.T("trash.restoredNote", map[string]any{"Name": e.Name})
	a.refreshTrash()
	a.rescan()
	if !e.Dir {
		a.selected = a.rowForPath(target)
	}
}

func (a *app) askPurge(e trashEntry) {
	a.purgeOpen = true
	a.purgeAll = false
	a.purgePath = e.Path
	a.purgeTrash = e.Trash
	a.purgeName = e.Name
	a.purgeErr = ""
}

func (a *app) askPurgeAll() {
	a.purgeOpen = true
	a.purgeAll = true
	a.purgePath = ""
	a.purgeTrash = ""
	a.purgeName = ""
	a.purgeErr = ""
}

func (a *app) applyPurge() {
	if a.purgeAll {
		if err := trashpkg.PurgeAll(a.root); err != nil {
			a.purgeErr = i18n.T("trash.purgeAllFailed", map[string]any{"Error": err.Error()})
			return
		}
	} else {
		if err := trashpkg.Purge(a.root, a.purgeTrash); err != nil {
			a.purgeErr = i18n.T("trash.purgeFailed", map[string]any{"Error": err.Error()})
			return
		}
	}
	a.purgeOpen = false
	a.purgeErr = ""
	a.trashNote = ""
	a.refreshTrash()
	a.rescan()
}

func trashTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04")
}

func (a *app) trashHeader(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Height(58).Padding(0, 24).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, i18n.T("app.trashLabel")).FontSize(16).Bold()
			note := i18n.T("tr.note", map[string]any{"Count": len(a.trashItems)})
			if a.prefs.TrashRetentionDays > 0 {
				note = i18n.T("tr.noteExpired", map[string]any{"Count": len(a.trashItems), "Days": a.prefs.TrashRetentionDays})
			}
			ui.Text(c, note).FontSize(11).TextColor(t.TextMuted)
		})
		keep := i18n.T("tr.keepForever")
		if a.prefs.TrashRetentionDays > 0 {
			keep = i18n.T("tr.keepDays", map[string]any{"Days": a.prefs.TrashRetentionDays})
		}
		ret := ui.Button(c, keep).Label(i18n.T("tr.keepLabel"))
		ret.PopoverMenuButton(a.trashRetentionMenu)
		if len(a.trashItems) > 0 {
			if ui.Button(c, i18n.T("tr.emptyAll")).Clicked() {
				a.askPurgeAll()
			}
		}
	})
}

func (a *app) trashPane(c *ui.Context) {
	t := c.Theme()
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Row(c).WidthPercent(100).Justify(ui.Center).Children(func() {
			ui.Column(c).WidthPercent(100).MaxWidth(800).Padding(42, 52).Gap(6).Children(func() {
				if a.trashErr != "" {
					ui.Text(c, a.trashErr).FontSize(11).TextColor(t.Danger)
				}
				if a.trashNote != "" {
					ui.Text(c, a.trashNote).FontSize(11).TextColor(t.TextMuted)
				}
				if len(a.trashItems) == 0 {
					ui.Column(c).Grow(1).Padding(60, 0).Justify(ui.Center).AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Text(c, i18n.T("tr.empty")).FontSize(14).TextColor(t.TextMuted)
					})
					return
				}
				for _, e := range a.trashItems {
					e := e
					row := ui.Row(c).WidthPercent(100).Padding(8, 8).Gap(10).Radius(6)
					if row.Hovered() {
						row.Background(t.SurfaceHover)
					}
					row.Children(func() {
						box := ui.Row(c).Width(20).Height(20).AlignItems(ui.Center)
						if e.Dir {
							box.Children(func() { ui.Icon(c, iconFolder).FontSize(15).TextColor(t.TextMuted) })
						} else {
							box.Children(func() { ui.Icon(c, iconDoc).FontSize(15).TextColor(t.TextMuted) })
						}
						ui.Column(c).Grow(1).Gap(1).Children(func() {
							ui.Text(c, e.Name).FontSize(12.5).MaxLines(1)
							meta := a.trashLabel(e)
							if !e.Deleted.IsZero() {
								meta += " · " + trashTime(e.Deleted)
							}
							ui.Text(c, meta).FontSize(10.5).TextColor(t.TextMuted).MaxLines(1)
						})
						if ui.Button(c, i18n.T("tr.restore")).Clicked() {
							a.restoreTrash(e)
						}
						if ui.Button(c, i18n.T("tr.purge")).Clicked() {
							a.askPurge(e)
						}
					})
				}
			})
		})
	})
}
