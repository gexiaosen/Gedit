package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/eason/gedit/internal/safety"
)

// trashMeta is the side information for an item in .trash: what it was
// called, where it came from, and whether it was a folder. It lives in
// .trash/index.json beside the items, not inside the library's document
// tree, so it cannot be mistaken for a page.
type trashMeta struct {
	TrashName string    `json:"trash_name"`
	Name      string    `json:"name"`
	Original  string    `json:"original"`
	Dir       bool      `json:"dir"`
	DeletedAt time.Time `json:"deleted_at"`
}

type trashEntry struct {
	Path     string
	Trash    string
	Name     string
	Original string
	Dir      bool
	Deleted  time.Time
}

func trashIndexPath(root string) string {
	return filepath.Join(root, ".trash", "index.json")
}

func loadTrashIndex(root string) map[string]trashMeta {
	out := map[string]trashMeta{}
	data, err := os.ReadFile(trashIndexPath(root))
	if err != nil {
		return out
	}
	var metas []trashMeta
	if json.Unmarshal(data, &metas) != nil {
		return out
	}
	for _, m := range metas {
		if m.TrashName != "" {
			out[m.TrashName] = m
		}
	}
	return out
}

func saveTrashIndex(root string, metas map[string]trashMeta) error {
	if len(metas) == 0 {
		_ = os.Remove(trashIndexPath(root))
		return nil
	}
	list := make([]trashMeta, 0, len(metas))
	for _, m := range metas {
		list = append(list, m)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].TrashName < list[j].TrashName })
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(trashIndexPath(root), string(data)+"\n")
}

func saveTrashMeta(root string, m trashMeta) error {
	metas := loadTrashIndex(root)
	metas[m.TrashName] = m
	return saveTrashIndex(root, metas)
}

func dropTrashMeta(root, trashName string) {
	metas := loadTrashIndex(root)
	delete(metas, trashName)
	_ = saveTrashIndex(root, metas)
}

// legacyTrashName strips the timestamp prefix a8 wrote before the index:
// 20261214-141817-Meeting.md becomes Meeting.md.
func legacyTrashName(base string) string {
	if len(base) > 16 && base[8] == '-' && base[15] == '-' {
		return base[16:]
	}
	return base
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
	return "库根目录"
}

// restoreEntry moves one trash entry back into the library and returns its
// final library path. It is shared by the trash pane and the undo stack, so an
// undone delete lands exactly where restoreTrash would put it.
func (a *app) restoreEntry(e trashEntry) (string, error) {
	orig := filepath.Clean(filepath.FromSlash(e.Original))
	if e.Original == "" || orig == "." || filepath.IsAbs(orig) || orig == ".." || strings.HasPrefix(orig, ".."+string(filepath.Separator)) {
		orig = e.Name
	}
	target := filepath.Join(a.root, orig)
	if e.Dir {
		if _, err := os.Lstat(target); err == nil {
			target = uniqueDir(filepath.Dir(target), filepath.Base(target))
		}
	} else {
		if _, err := os.Lstat(target); err == nil {
			base := strings.TrimSuffix(filepath.Base(target), filepath.Ext(target))
			target = uniqueFile(filepath.Dir(target), base, filepath.Ext(target))
		}
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(e.Path, target); err != nil {
		return "", err
	}
	dropTrashMeta(a.root, e.Trash)
	return target, nil
}

func (a *app) restoreTrash(e trashEntry) {
	target, err := a.restoreEntry(e)
	if err != nil {
		a.trashErr = "恢复失败：" + err.Error()
		return
	}
	a.undo.Push(safety.UndoEntry{Kind: safety.KindRestore, From: target, To: e.Path, At: time.Now()})
	a.trashErr = ""
	a.trashNote = "已恢复 " + e.Name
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
		dir := filepath.Join(a.root, ".trash")
		entries, err := os.ReadDir(dir)
		if err != nil {
			a.purgeErr = "清空失败：" + err.Error()
			return
		}
		for _, d := range entries {
			if d.Name() == "index.json" {
				continue
			}
			if err := os.RemoveAll(filepath.Join(dir, d.Name())); err != nil {
				a.purgeErr = "清空失败：" + err.Error()
				return
			}
		}
		_ = os.Remove(trashIndexPath(a.root))
	} else {
		if err := os.RemoveAll(a.purgePath); err != nil {
			a.purgeErr = "删除失败：" + err.Error()
			return
		}
		dropTrashMeta(a.root, a.purgeTrash)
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
			ui.Text(c, "回收站").FontSize(16).Bold()
			ui.Text(c, fmt.Sprintf("%d 项 · 删除的文档和文件夹会保留在回收站", len(a.trashItems))).FontSize(11).TextColor(t.TextMuted)
		})
		if len(a.trashItems) > 0 {
			if ui.Button(c, "清空回收站").Clicked() {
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
						ui.Text(c, "回收站是空的").FontSize(14).TextColor(t.TextMuted)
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
						if ui.Button(c, "恢复").Clicked() {
							a.restoreTrash(e)
						}
						if ui.Button(c, "彻底删除").Clicked() {
							a.askPurge(e)
						}
					})
				}
			})
		})
	})
}
