package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/htmltext"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/safety"
)

// Folder page sort columns, kept stable so the persisted preference survives
// a rename or refactor.
const (
	folderSortName     = "name"
	folderSortModified = "modified"
	folderSortSize     = "size"
	folderSortTags     = "tags"
)

func folderInRel(rel, dir string) bool {
	if dir == "" {
		return true
	}
	return rel == dir || strings.HasPrefix(rel, dir+"/")
}

// sortFolderFiles returns a stable copy of in ordered by sortKey. The model
// is pure: the folder page, its benchmark and the tests all share it.
func sortFolderFiles(in []library.File, sortKey string, desc bool) []library.File {
	out := append([]library.File(nil), in...)
	less := func(i, j int) bool {
		x, y := out[i], out[j]
		switch sortKey {
		case folderSortModified:
			return x.ModTime.Before(y.ModTime)
		case folderSortSize:
			if x.Size != y.Size {
				return x.Size < y.Size
			}
		case folderSortTags:
			tx, ty := strings.Join(x.Aliases, ","), strings.Join(y.Aliases, ",")
			if tx != ty {
				return tx < ty
			}
		default: // name
			xt, yt := strings.ToLower(x.Title), strings.ToLower(y.Title)
			if xt != yt {
				return xt < yt
			}
		}
		return strings.ToLower(x.Name) < strings.ToLower(y.Name)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if desc {
			return less(j, i)
		}
		return less(i, j)
	})
	return out
}

// folderModel filters the scanned library down to the open folder and sorts
// the result by the persisted layout preference.
func (a *app) folderModel() []library.File {
	var out []library.File
	for _, f := range a.lib.Files {
		if folderInRel(f.Rel, a.folderRel) {
			out = append(out, f)
		}
	}
	return sortFolderFiles(out, a.prefs.FolderSort, a.prefs.FolderSortDesc)
}

// openFolder switches the main area to the folder page for rel (the library
// root when rel is empty). It leaves the sidebar tree and its expansion
// state untouched.
func (a *app) openFolder(rel string) {
	a.folderRel = rel
	a.folderOpen = true
	a.folderSel = -1
	a.folderItems = a.folderModel()
}

func (a *app) setFolderSort(col string) {
	if a.prefs.FolderSort == col {
		a.prefs.FolderSortDesc = !a.prefs.FolderSortDesc
	} else {
		a.prefs.FolderSort = col
		a.prefs.FolderSortDesc = false
	}
	a.commitAppearance()
	a.folderItems = a.folderModel()
}

func (a *app) setFolderLayout(layout string) {
	a.prefs.FolderLayout = layout
	a.commitAppearance()
	a.folderItems = a.folderModel()
}

// htmltextCount strips the lightweight Markdown decoration a card should not
// count, then counts the readable characters.
func htmltextCount(src string) int {
	strip := strings.NewReplacer("#", "", "*", "", "`", "", "[", "", "]", "", "(", "", ")", "", "-", "")
	return htmltext.Count(strip.Replace(src))
}

func (a *app) folderNode(f library.File) *treeNode {
	return &treeNode{name: f.Title, rel: f.Rel, path: f.Path, file: f}
}

// docWordCount returns the readable character count for a card, cached per
// path. It reads only the headTextLimit bytes, so a large library never
// blocks the folder page over its full body.
func (a *app) docWordCount(f library.File) int {
	if n, ok := a.wordCache[f.Path]; ok {
		return n
	}
	data, err := readHeadLimit(f.Path, headTextLimit)
	n := 0
	if err == nil {
		src := string(data)
		if f.Kind == library.Markdown {
			body, _ := splitFrontmatter(src)
			src = body
		}
		n = htmltextCount(src)
	}
	if a.wordCache == nil {
		a.wordCache = map[string]int{}
	}
	a.wordCache[f.Path] = n
	return n
}

func (a *app) folderPage(c *ui.Context) {
	t := c.Theme()
	a.folderItems = a.folderModel()
	items := a.folderItems
	a.folderList = listState(t)
	a.folderList.Selected = &a.folderSel
	a.folderList.Key = func(i int) any { return items[i].Path }
	a.folderList.Label = func(i int) string { return items[i].Title }

	ui.Column(c).Fill().Background(t.Surface).Children(func() {
		a.folderHeader(c, len(items))
		if len(items) == 0 {
			a.folderEmpty(c)
			return
		}
		if a.prefs.FolderLayout == "card" {
			a.folderCards(c, items)
		} else {
			a.folderListPane(c, items)
		}
	})
}

func (a *app) folderHeader(c *ui.Context, count int) {
	t := c.Theme()
	ui.Row(c).Height(56).Padding(0, 24).Gap(10).Children(func() {
		// Breadcrumb: the library root and each folder segment open their own
		// folder page; the current segment stays plain.
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			if ui.Button(c, a.rootName()).Label(i18n.T("folder.breadcrumbRoot")).Clicked() {
				a.openFolder("")
			}
			segs := strings.Split(a.folderRel, "/")
			for k, seg := range segs {
				if seg == "" {
					continue
				}
				prefix := strings.Join(segs[:k+1], "/")
				ui.Text(c, "/").TextColor(t.TextMuted)
				if prefix == a.folderRel {
					ui.Text(c, seg).FontSize(13).Bold()
				} else if ui.Button(c, seg).Clicked() {
					a.openFolder(prefix)
				}
			}
		})
		ui.Row(c).Grow(1)
		ui.Text(c, i18n.T("folder.count", map[string]any{"Count": count})).FontSize(11.5).TextColor(t.TextMuted)
		layout := 0
		if a.prefs.FolderLayout == "card" {
			layout = 1
		}
		seg := ui.Segmented(c, &layout, i18n.T("folder.layoutList"), i18n.T("folder.layoutCard")).FillEqually()
		if seg.Changed() {
			if layout == 1 {
				a.setFolderLayout("card")
			} else {
				a.setFolderLayout("list")
			}
		}
	})
}

func (a *app) folderEmpty(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Text(c, i18n.T("folder.emptyTitle")).FontSize(13).TextColor(t.TextMuted)
		ui.Text(c, i18n.T("folder.emptyDetail")).FontSize(11).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, i18n.T("folder.newDoc")).Clicked() {
				a.newDocumentIn(a.folderRel)
			}
			a.importMenu(c)
		})
	})
}

func (a *app) folderCards(c *ui.Context, items []library.File) {
	a.folderGrid.Selected = &a.folderSel
	a.folderGrid.Key = func(i int) any { return items[i].Path }
	a.folderGrid.Label = func(i int) string { return items[i].Title }
	grid := ui.GridView(c, &a.folderGrid, len(items), 220, 152, func(i int) {
		a.folderCard(c, items[i], i)
	}).Grow(1)
	if grid.Changed() && a.folderSel >= 0 && a.folderSel < len(items) {
		a.open(items[a.folderSel])
	}
}

func (a *app) folderCard(c *ui.Context, f library.File, i int) {
	t := c.Theme()
	card := ui.Column(c).Padding(12).Gap(6).Radius(8).WidthPercent(100)
	if i == a.folderSel {
		card.Border(1.5, t.Accent)
	} else if card.Hovered() {
		card.Background(t.SurfaceHover)
	}
	if card.RowClicked() {
		a.folderSel = i
		a.open(f)
	}
	card.ContextMenu(func(m *ui.Menu) { a.fileMenu(m, a.folderNode(f)) })
	card.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, folderFileIcon(f)).FontSize(14).TextColor(t.TextMuted)
			ui.Text(c, f.Title).FontSize(13).Bold().MaxLines(2).Grow(1)
		})
		ui.Row(c).Gap(10).Children(func() {
			ui.Text(c, i18n.FormatDateTime(f.ModTime, i18n.Active())).FontSize(10.5).TextColor(t.TextMuted)
			ui.Text(c, sizeText(f.Size)).FontSize(10.5).TextColor(t.TextMuted)
			ui.Text(c, i18n.T("folder.words", map[string]any{"Count": a.docWordCount(f)})).FontSize(10.5).TextColor(t.TextMuted)
		})
	})
}

func folderFileIcon(f library.File) *ui.SVG {
	switch f.Kind {
	case library.DataTable:
		return iconTable
	case library.HTML:
		return iconDoc
	default:
		return iconDoc
	}
}

func (a *app) folderListPane(c *ui.Context, items []library.File) {
	a.folderListHeader(c)
	list := ui.List(c, &a.folderList, len(items), func(i int) {
		a.folderRow(c, items[i], i)
	}).Grow(1)
	if list.Changed() && a.folderSel >= 0 && a.folderSel < len(items) {
		a.open(items[a.folderSel])
	}
}

func (a *app) folderListHeader(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Height(28).Padding(6, 12).Gap(8).Children(func() {
		a.folderSortCell(c, folderSortName, i18n.T("folder.colName"), 1, true)
		a.folderSortCell(c, folderSortModified, i18n.T("folder.colModified"), 150, false)
		a.folderSortCell(c, folderSortSize, i18n.T("folder.colSize"), 100, false)
		a.folderSortCell(c, folderSortTags, i18n.T("folder.colTags"), 160, false)
	})
	_ = t
}

func (a *app) folderSortCell(c *ui.Context, col, label string, width float32, grow bool) {
	t := c.Theme()
	text := label
	if a.prefs.FolderSort == col {
		if a.prefs.FolderSortDesc {
			text += " ↓"
		} else {
			text += " ↑"
		}
	}
	cell := ui.Button(c, text).FontSize(11).TextColor(t.TextMuted)
	if grow {
		cell.Grow(1)
	} else {
		cell.Width(width)
	}
	if cell.Clicked() {
		a.setFolderSort(col)
	}
}

func (a *app) folderRow(c *ui.Context, f library.File, i int) {
	t := c.Theme()
	row := ui.Row(c).Height(32).Padding(6, 12).Gap(8).Radius(6).WidthPercent(100)
	switch {
	case i == a.folderSel:
		row.Background(rowSelected(t))
	case row.Hovered():
		row.Background(t.SurfaceHover)
	}
	if row.RowClicked() {
		a.folderSel = i
		a.open(f)
	}
	row.ContextMenu(func(m *ui.Menu) { a.fileMenu(m, a.folderNode(f)) })
	row.Children(func() {
		ui.Row(c).Width(20).Height(20).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, folderFileIcon(f)).FontSize(14).TextColor(t.TextMuted)
		})
		ui.Text(c, f.Title).FontSize(12.5).MaxLines(1).Grow(1)
		ui.Text(c, i18n.FormatDateTime(f.ModTime, i18n.Active())).FontSize(11).TextColor(t.TextMuted).Width(150)
		ui.Text(c, sizeText(f.Size)).FontSize(11).TextColor(t.TextMuted).Width(100)
		ui.Text(c, strings.Join(f.Aliases, ", ")).FontSize(11).TextColor(t.TextMuted).Width(160).MaxLines(1)
	})
}

// newDocumentIn creates a Markdown note inside dirRel (the library root when
// empty), mirrors the existing newDocument flow, and stays inside that folder
// for the rename/undo bookkeeping.
func (a *app) newDocumentIn(dirRel string) {
	if !a.saveNow() {
		return
	}
	dir := a.root
	if dirRel != "" {
		dir = filepath.Join(a.root, filepath.FromSlash(dirRel))
		_ = os.MkdirAll(dir, 0o755)
	}
	p := uniqueFile(dir, "未命名", ".md")
	if err := createExclusive(p, nil); err != nil {
		a.opErr = "新建文档失败：" + err.Error()
		return
	}
	a.undo.Push(safety.UndoEntry{Kind: safety.KindCreate, From: p, At: time.Now()})
	a.opErr = ""
	if !a.rescan() {
		return
	}
	a.openFileByPath(p)
	a.selectPath(p)
	a.editing = true
	a.focusRich = true
	a.startRenamePath(p, false, filepath.Base(p))
}
