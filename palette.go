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
	switch {
	case c.Shortcut(ui.Cmd, ui.KeyP):
		a.openPalette(paletteQuick)
	case c.Shortcut(ui.Cmd, ui.KeyK):
		a.openPalette(paletteCommands)
	case c.Shortcut(ui.Cmd, ui.KeySlash):
		a.shortcutsOpen = true
	case c.Shortcut(ui.Cmd|ui.Shift, ui.KeyG):
		a.galleryOpen = true
	}
}

func (a *app) openPalette(mode paletteMode) {
	a.palette.mode = mode
	a.palette.state.Query = ""
	a.palette.state.Open = true
	a.palette.state.Label = "快速打开"
	a.palette.state.Placeholder = "搜索文档标题或路径"
	switch mode {
	case paletteCommands:
		a.palette.state.Label = "命令"
		a.palette.state.Placeholder = "搜索命令"
	case paletteRecent:
		a.palette.state.Label = "最近浏览"
		a.palette.state.Placeholder = "最近打开的文档"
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
		{ID: "cmd:quick", Title: "快速打开文档", Detail: "按标题或路径搜索整个库", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyP}},
		{ID: "cmd:new", Title: "新建文档", Detail: "在当前文件夹新建 Markdown"},
		{ID: "cmd:newfolder", Title: "新建文件夹"},
		{ID: "cmd:open", Title: "打开文件夹…"},
		{ID: "cmd:import", Title: "导入 Markdown 文件夹…"},
		{ID: "cmd:refresh", Title: "刷新库"},
		{ID: "cmd:save", Title: "保存", Shortcut: st, Disabled: !a.dirty},
		{ID: "cmd:find", Title: "查找与替换", Shortcut: st},
		{ID: "cmd:edit", Title: "编辑 / 完成", Disabled: a.openPath == ""},
		{ID: "cmd:source", Title: "源码 / 阅读", Disabled: a.openPath == ""},
		{ID: "cmd:outline", Title: "显示 / 收起大纲", Disabled: a.openPath == ""},
		{ID: "cmd:recent", Title: "最近浏览", Detail: "跨库查看最近打开的文档"},
		{ID: "cmd:childpages", Title: "子页面列表", Detail: "显示或隐藏文档末尾的子页面区块"},
		{ID: "cmd:versions", Title: "历史版本", Disabled: a.openPath == ""},
		{ID: "cmd:export", Title: "导出 HTML", Disabled: a.openPath == ""},
		{ID: "cmd:focus", Title: "专注模式"},
		{ID: "cmd:trash", Title: "回收站"},
		{ID: "cmd:close", Title: "关闭当前标签", Disabled: a.openPath == ""},
		{ID: "cmd:newwindow", Title: "新建窗口", Detail: "同一库的独立窗口", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyN}},
		{ID: "cmd:split", Title: "切换分屏", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyBackslash}},
		{ID: "cmd:note", Title: "快速笔记", Detail: "追加一行到 收件箱.md", Shortcut: command.Shortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyN}},
		{ID: "cmd:spell", Title: "拼写建议", Detail: "查看疑似拼写错误与修正建议"},
		{ID: "cmd:vim", Title: "切换 Vim 键位", Detail: "Normal / Insert / Visual 模式"},
		{ID: "cmd:back", Title: "后退", Disabled: !a.hist.CanBack()},
		{ID: "cmd:forward", Title: "前进", Disabled: !a.hist.CanForward()},
		{ID: "cmd:shortcuts", Title: "快捷键一览", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeySlash}},
		{ID: "cmd:gallery", Title: "组件画廊", Detail: "查看按钮、输入框、弹层等组件与状态", Shortcut: command.Shortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyG}},
	}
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
	}
	if a.shortcutsOpen {
		a.shortcutsSheet(c)
	}
}

// runCommand performs one palette action.
func (a *app) runCommand(id string) {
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
		a.outlineOpen = !a.outlineOpen
	case "recent":
		a.openPalette(paletteRecent)
	case "childpages":
		a.prefs.ChildPages = !a.prefs.ChildPages
		a.commitAppearance()
	case "versions":
		a.openVersions()
	case "export":
		a.exportHTML()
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

// shortcutRow is one line of the shortcut sheet.
type shortcutRow struct{ keys, what string }

// shortcutRows is the sheet's content: the bindings the app really handles.
func shortcutRows() []shortcutRow {
	return []shortcutRow{
		{"⌘P", "快速打开文档"},
		{"⌘K", "命令面板"},
		{"⌘/", "快捷键一览"},
		{"⌘⇧G", "组件画廊"},
		{"⌘F", "查找与替换（富文本、源码）"},
		{"⌘Z", "撤销编辑，或撤销最近一次文件操作"},
		{"Esc", "关闭弹层；专注模式下退出专注"},
		{"⌘S", "立即保存当前文档"},
		{"⌘\\", "切换分屏"},
		{"⌘1 / ⌘2", "聚焦主栏 / 第二栏"},
		{"⌘N", "新建窗口"},
		{"⌘⇧N", "快速笔记"},
		{"F2", "拼写建议 / 修正菜单"},
		{"Vim", "Normal / Insert / Visual 模式（外观设置中开启）"},
	}
}

// shortcutsSheet is a read-only list of the keys the app handles. Quiet lets
// every key be rebound; that needs a keymap layer, so this sheet documents
// the bindings instead of pretending to edit them.
func (a *app) shortcutsSheet(c *ui.Context) {
	t := c.Theme()
	ui.Modal(c, &a.shortcutsOpen, func() {
		ui.Column(c).Width(460).Gap(10).Children(func() {
			ui.Text(c, "快捷键").FontSize(15).Bold()
			for _, row := range shortcutRows() {
				row := row
				ui.Row(c).WidthPercent(100).Gap(12).Children(func() {
					ui.Text(c, row.keys).Font("monospace").FontSize(12).Width(70)
					ui.Text(c, row.what).FontSize(12.5).Grow(1).TextColor(t.Text)
				})
			}
			ui.Text(c, "中文输入法与系统快捷键优先于以上绑定。").FontSize(11).TextColor(t.TextMuted)
			ui.Row(c).WidthPercent(100).Justify(ui.End).Children(func() {
				if ui.Button(c, "关闭").Clicked() {
					a.shortcutsOpen = false
				}
			})
		})
	})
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
