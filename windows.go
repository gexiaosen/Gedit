package main

// Split panes and secondary top-level windows share one library, one lock
// and the appearance preferences; each keeps its own tabs, active document
// and navigation history. The primary pane keeps the rich editor state on
// app itself; secondary panes are read-only viewers, so a second document
// on screen never races the primary editor's undo history.

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/inbox"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/safety"
	"github.com/gexiaosen/gedit/internal/session"
)

// splitRatio bounds the first pane's share of the reading area, in percent.
const (
	splitMinRatio = 25
	splitMaxRatio = 75
)

// paneState is the independent document context of one split pane or one
// secondary window: its tabs, active document, history and a snapshot of
// what it shows. Runtime-only view state (scroll offset, caret) stays in the
// widget; what survives a restart goes through session.PaneRecord.
type paneState struct {
	id       int
	tabs     []string
	pinned   map[string]bool
	active   string
	hist     *session.History
	title    string
	rel      string
	content  string
	shown    string
	kind     library.Kind
	editing  bool
	mdSource bool
	dirty    bool
	scrollY  float32
}

// topWindow is a secondary native window: its mygo handle and the pane that
// fills it. The primary window's state lives on app directly.
type topWindow struct {
	id         int
	win        *mygo.Window
	pane       paneState
	x, y, w, h int
}

// lockGuard shares one acquired library lock across every open window. The
// second window must not call Acquire again (that would fail with
// ErrLocked); the lock is released only when the last window closes.
type lockGuard struct {
	mu       sync.Mutex
	lock     *safety.Lock
	windows  int
	released bool
}

func (g *lockGuard) attach(l *safety.Lock) {
	g.lock = l
	g.windows = 1
}

func (g *lockGuard) add() {
	g.mu.Lock()
	g.windows++
	g.mu.Unlock()
}

func (g *lockGuard) close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.windows--
	if g.windows <= 0 && !g.released && g.lock != nil {
		g.released = true
		_ = g.lock.Release()
	}
}

// locked reports whether the guard still holds the library lock. Tests use
// it to prove a closed secondary window does not release a lock the primary
// window still needs.
func (g *lockGuard) locked() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.lock != nil && !g.released
}

func newPaneState(id int) paneState {
	return paneState{id: id, pinned: map[string]bool{}, hist: session.NewHistory()}
}

func (p *paneState) addTab(path string) {
	if path == "" {
		return
	}
	for _, t := range p.tabs {
		if t == path {
			return
		}
	}
	p.tabs = append(p.tabs, path)
}

func (p *paneState) removeTab(path string) {
	out := p.tabs[:0]
	for _, t := range p.tabs {
		if t != path {
			out = append(out, t)
		}
	}
	p.tabs = out
	delete(p.pinned, path)
}

// paneRecord serializes one pane for the session file.
func paneRecord(p *paneState) session.PaneRecord {
	rec := session.PaneRecord{Active: p.active}
	for _, t := range p.tabs {
		rec.Tabs = append(rec.Tabs, session.Tab{Path: t, Pinned: p.pinned[t]})
	}
	return rec
}

// applyPaneRecord restores tabs and the active document of one pane. The
// open callback resolves a persisted path against the current scan; a missing
// document is skipped rather than blocking the rest.
func (a *app) applyPaneRecord(p *paneState, rec session.PaneRecord, open func(string)) {
	p.tabs = nil
	p.pinned = map[string]bool{}
	for _, t := range rec.Tabs {
		p.tabs = append(p.tabs, t.Path)
		if t.Pinned {
			p.pinned[t.Path] = true
		}
	}
	if rec.Active != "" {
		open(rec.Active)
	}
}

// resetWindowState drops split, secondary-window and quick-note state when
// switching to another library, so per-library state never leaks across roots.
func (a *app) resetWindowState() {
	a.splitOn = false
	a.splitVertical = false
	a.splitRatio = 50
	a.splitFocus = 0
	a.splitPane = newPaneState(0)
	a.windows = nil
	a.pendingWindows = nil
	a.quickNoteOpen = false
	a.quickDraft = ""
	a.noteStatus = ""
}

// --- Split pane -----------------------------------------------------------

// toggleSplit opens the second pane, or closes it. Closing keeps the second
// pane's tabs and active document in memory so reopening restores them.
func (a *app) toggleSplit() {
	a.splitOn = !a.splitOn
	if a.splitOn {
		if a.splitRatio <= 0 {
			a.splitRatio = 50
		}
		if a.splitPane.active == "" {
			a.openBestInPane(&a.splitPane)
		}
		a.splitFocus = 1
	}
	a.saveSession()
}

// closeSplit closes the second pane from its header button.
func (a *app) closeSplit() {
	a.splitOn = false
	a.splitFocus = 0
	a.saveSession()
}

// toggleSplitOrientation switches between side-by-side and stacked panes.
func (a *app) toggleSplitOrientation() {
	a.splitVertical = !a.splitVertical
	a.saveSession()
}

// focusPane moves keyboard focus to pane 0 (main) or 1 (second). Focusing
// the second pane opens the split when it is closed.
func (a *app) focusPane(i int) {
	if i == 1 && !a.splitOn {
		a.toggleSplit()
	}
	a.splitFocus = i
}

// clampRatio keeps the divider inside its bounds after a drag or restore.
func (a *app) clampRatio() {
	if a.splitRatio < splitMinRatio {
		a.splitRatio = splitMinRatio
	}
	if a.splitRatio > splitMaxRatio {
		a.splitRatio = splitMaxRatio
	}
}

// openBestInPane opens the first scanned document in a pane that has none,
// preferring Markdown, as the cold start does for the main pane.
func (a *app) openBestInPane(p *paneState) {
	for _, f := range a.visible {
		if f.Kind == library.Markdown {
			_ = a.openInPane(p, f.Path)
			return
		}
	}
	for _, f := range a.visible {
		_ = a.openInPane(p, f.Path)
		return
	}
}

// openInPane loads one document into a secondary pane as a read-only
// snapshot. It records the tab and visits the pane's own history, so the
// pane keeps an independent navigation trail even though the editor itself
// stays on the main pane.
func (a *app) openInPane(p *paneState, path string) bool {
	f, ok := a.fileAt(path)
	if !ok {
		return false
	}
	if f.Path == p.active {
		return true
	}
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return false
	}
	p.active = f.Path
	p.title = f.Title
	p.rel = f.Rel
	p.kind = f.Kind
	p.content = string(data)
	p.shown = p.content
	p.editing = false
	p.dirty = false
	p.mdSource = f.Kind != library.Markdown
	p.addTab(f.Path)
	p.hist.Visit(f.Path)
	a.saveSession()
	return true
}

// togglePaneEdit switches a split/secondary pane between its read-only
// preview and an independent source editor. The pane keeps its own buffer,
// so editing it never touches the main editor's undo history.
func (a *app) togglePaneEdit(p *paneState) {
	p.editing = !p.editing
	p.dirty = false
}

// savePaneDoc writes the pane's source buffer back to its document through an
// atomic temp-file rename. A failure keeps the buffer in the pane and
// surfaces the error in the status line; the on-disk document is untouched.
func (a *app) savePaneDoc(p *paneState) {
	f, ok := a.fileAt(p.active)
	if !ok {
		return
	}
	if err := safety.WriteFileAtomic(f.Path, []byte(p.content)); err != nil {
		a.opErr = i18n.T("win.paneSaveFailed", map[string]any{"Error": err.Error()})
		return
	}
	p.shown = p.content
	p.dirty = false
	p.editing = false
	a.saveSession()
}

// paneTabClicked switches the pane's active document to one of its tabs.
func (a *app) paneTabClicked(p *paneState, path string) {
	_ = a.openInPane(p, path)
}

// paneCloseTab removes a tab from a secondary pane and falls back to its
// neighbour, as the main pane's closeTab does.
func (a *app) paneCloseTab(p *paneState, path string) {
	wasActive := path == p.active
	p.removeTab(path)
	if !wasActive {
		a.saveSession()
		return
	}
	if len(p.tabs) > 0 {
		_ = a.openInPane(p, p.tabs[0])
		return
	}
	p.active = ""
	p.title = ""
	p.rel = ""
	p.content = ""
	p.shown = ""
	p.kind = library.Unsupported
	a.saveSession()
}

// --- Secondary top-level windows ------------------------------------------

// openNewWindow opens a native window over the same library. When rel names
// a scanned document it opens there; otherwise the window starts empty. The
// window shares the app's library lock through the guard: it never acquires
// its own.
func (a *app) openNewWindow(rel string) *topWindow {
	return a.openNewWindowRecord(rel, nil)
}

// openNewWindowRecord opens a secondary window and restores its persisted id,
// position and size from a session record. The id keeps the window's StateKey
// stable across restarts so the native shell also remembers its frame.
func (a *app) openNewWindowRecord(rel string, rec *session.WindowRecord) *topWindow {
	a.nextWinID++
	id := a.nextWinID
	x, y, ww, wh := 700, 60, 820, 640
	if rec != nil {
		if rec.ID > 0 {
			id = rec.ID
			if id > a.nextWinID {
				a.nextWinID = id
			}
		}
		if rec.Width > 0 {
			ww = rec.Width
		}
		if rec.Height > 0 {
			wh = rec.Height
		}
		if rec.X != 0 {
			x = rec.X
		}
		if rec.Y != 0 {
			y = rec.Y
		}
	}
	w := &topWindow{id: id, x: x, y: y, w: ww, h: wh, pane: newPaneState(id)}
	a.windows = append(a.windows, w)
	a.lockGuard.add()

	if rel != "" {
		if f, ok := a.fileByRel(rel); ok {
			_ = a.openInPane(&w.pane, f.Path)
		}
	} else if rec != nil && rec.Main.Active != "" {
		a.applyPaneRecord(&w.pane, rec.Main, func(path string) { _ = a.openInPane(&w.pane, path) })
	}

	if a.win != nil {
		w.win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "Gedit — " + filepath.Base(a.root),
			Width:           ww,
			Height:          wh,
			X:               x,
			Y:               y,
			MinWidth:        640,
			MinHeight:       480,
			StateKey:        fmt.Sprintf("window-%d", w.id),
			BackgroundColor: "#f5f5f5",
			Content:         ui.View(func(c *ui.Context) { a.secondaryWindow(c, w) }),
		})
		if w.win != nil {
			w.win.OnClose(func(*mygo.CloseEvent) { a.closeTopWindow(w) })
		}
	}
	a.saveSession()
	return w
}

// closeTopWindow drops a closing secondary window and releases the shared
// lock only when it was the last open window.
func (a *app) closeTopWindow(w *topWindow) {
	for i, x := range a.windows {
		if x == w {
			a.windows = append(a.windows[:i:i], a.windows[i+1:]...)
			break
		}
	}
	a.lockGuard.close()
	a.saveSession()
}

// closePrimaryWindow is the primary window's OnClose handler: it saves the
// open document (done by the caller before this hook) and counts the window
// out of the shared lock guard.
func (a *app) closePrimaryWindow() {
	a.lockGuard.close()
	// Without a tray icon nothing can bring a window back, so a process that
	// stayed alive would be invisible and unclosable. Quit with the last
	// window; with a tray the app keeps running for the quick note.
	if a.tray == nil && len(a.windows) == 0 {
		mygo.App.Quit()
	}
}

// focusPrimary brings the primary window forward from the tray menu.
func (a *app) focusPrimary() {
	if a.win != nil {
		a.win.Focus()
	}
}

// paneMode says whether a pane renders inside the primary window's split or
// fills a secondary native window.
type paneMode int

const (
	paneSplit paneMode = iota
	paneWindow
)

// secondaryWindow is the content of a secondary native window.
func (a *app) secondaryWindow(c *ui.Context, w *topWindow) {
	t := c.Theme()
	root := ui.Column(c).Fill().Background(t.Background)
	if i18n.IsRTL(i18n.Active()) {
		root = root.Direction(ui.RightToLeft)
	}
	root.Children(func() {
		ui.Row(c).Height(48).PaddingX(16).Gap(10).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "Gedit · "+i18n.T("win.titleSuffix", map[string]any{"ID": w.id})).FontSize(14).Bold()
				ui.Text(c, a.root).FontSize(11).TextColor(t.TextMuted).MaxLines(1)
			})
			if ui.Button(c, i18n.T("palette.cmd.quicknote")).Clicked() {
				a.openQuickNote()
			}
		})
		a.paneView(c, &w.pane, paneWindow)
	})
}

// paneTabRow draws the tabs of a secondary pane.
func (a *app) paneTabRow(c *ui.Context, p *paneState) {
	t := c.Theme()
	ui.Row(c).Height(30).Padding(0, 16).Gap(4).Children(func() {
		for _, path := range p.tabs {
			f, ok := a.fileAt(path)
			if !ok {
				continue
			}
			active := path == p.active
			bg := ui.RGBA(0, 0, 0, 0)
			fg := t.TextMuted
			if active {
				bg = rowSelected(t)
				fg = t.Text
			}
			tab := ui.Row(c).Height(24).Padding(0, 8).Gap(5).Radius(6).Background(bg)
			tab.Children(func() {
				if ui.Box(c).Padding(0, 2).Children(func() {
					ui.Text(c, tabTitle(f, path)).FontSize(12).TextColor(fg).MaxLines(1)
				}).Clicked() {
					a.paneTabClicked(p, path)
				}
				if ui.Box(c).Width(14).Height(20).Children(func() {
					ui.Text(c, "×").FontSize(12).TextColor(t.TextMuted)
				}).Clicked() {
					a.paneCloseTab(p, path)
				}
			})
		}
	})
}

// paneView renders a secondary pane: its header, tabs and a read-only copy of
// the document it shows.
func (a *app) paneView(c *ui.Context, p *paneState, mode paneMode) {
	t := c.Theme()
	focused := mode == paneSplit && a.splitFocus == 1
	ui.Column(c).Fill().Background(t.Surface).Shadow(-1, 0, 12, 0, ui.RGBA(0, 0, 0, 0.06)).Children(func() {
		ui.Row(c).Height(44).Padding(0, 16).Gap(8).Children(func() {
			if mode == paneSplit {
				if ui.Button(c, "×").Label(i18n.T("win.closeSplit")).Tooltip(i18n.T("win.closeSplit")).FontSize(12).Width(22).Height(22).Padding(0, 0).Clicked() {
					a.closeSplit()
				}
			}
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				title := p.title
				if title == "" {
					title = "Gedit"
				}
				ui.Text(c, title).FontSize(13).Bold().MaxLines(1)
				if p.rel != "" {
					ui.Text(c, p.rel).FontSize(10.5).TextColor(t.TextMuted).MaxLines(1)
				}
			})
			if p.kind == library.Markdown || p.kind == library.DocxXML {
				if p.editing {
					if ui.Button(c, i18n.T("win.paneSave")).Clicked() {
						a.savePaneDoc(p)
					}
				} else if ui.Button(c, i18n.T("win.paneEdit")).Clicked() {
					a.togglePaneEdit(p)
				}
			}
			chip := i18n.T("win.chipSecond")
			if mode == paneWindow {
				chip = i18n.T("win.chipWindow")
			}
			if focused {
				chip = i18n.T("win.chipFocusSecond")
			}
			ui.Text(c, chip).FontSize(10).TextColor(t.TextMuted).Padding(3, 8).Radius(5).Background(chipColor(t))
		})
		if len(p.tabs) > 1 {
			a.paneTabRow(c, p)
		}
		if p.active == "" {
			ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, i18n.T("win.emptyDoc")).FontSize(13).TextColor(t.TextMuted)
				ui.Text(c, i18n.T("win.emptyDocHint")).FontSize(11).TextColor(t.TextMuted)
			})
			return
		}
		switch p.kind {
		case library.Markdown:
			if p.editing {
				ui.Scroll(c).Grow(1).Children(func() {
					ui.Row(c).WidthPercent(100).Justify(ui.Center).Children(func() {
						ui.Column(c).WidthPercent(100).MaxWidth(a.contentMax(800)).Padding(20, 28).Children(func() {
							ui.TextArea(c, &p.content).FillWidth()
						})
					})
				})
			} else {
				ui.Scroll(c).Grow(1).Children(func() {
					ui.Row(c).WidthPercent(100).Justify(ui.Center).Children(func() {
						ui.Column(c).WidthPercent(100).MaxWidth(a.contentMax(800)).Padding(28, 40).Children(func() {
							markdown.View(c, p.shown, &a.md)
						})
					})
				})
			}
		case library.DocxXML:
			if p.editing {
				ui.Scroll(c).Grow(1).Children(func() {
					ui.Row(c).WidthPercent(100).Justify(ui.Center).Children(func() {
						ui.Column(c).WidthPercent(100).MaxWidth(a.contentMax(900)).Padding(20, 28).Children(func() {
							ui.TextArea(c, &p.content).FillWidth()
						})
					})
				})
			} else {
				ui.Scroll(c).Grow(1).Children(func() {
					ui.Row(c).WidthPercent(100).Justify(ui.Center).Children(func() {
						ui.Column(c).WidthPercent(100).MaxWidth(a.contentMax(900)).Padding(28, 40).Gap(14).Children(func() {
							ui.Text(c, p.shown).Font("monospace").FontSize(12).LineHeight(1.5).Selectable()
						})
					})
				})
			}
		default:
			ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				ui.Text(c, i18n.T("win.unsupportedInMain")).FontSize(12).TextColor(t.TextMuted)
			})
		}
	})
}

// --- Quick note -----------------------------------------------------------

// toggleQuickNote shows or hides the quick note overlay. Hiding keeps the
// unsubmitted draft for the next ⌘⇧N.
func (a *app) toggleQuickNote() {
	a.quickNoteOpen = !a.quickNoteOpen
	if a.quickNoteOpen {
		a.noteStatus = ""
	}
}

// openQuickNote shows the quick note overlay from the tray, menu or palette.
func (a *app) openQuickNote() {
	a.quickNoteOpen = true
	a.noteStatus = ""
}

// submitQuickNote writes one note. With an empty name template it appends to
// the shared inbox; a template writes a dated/sequenced note file into the
// configured folder. A failure keeps the draft and any attachments so text
// is not lost.
func (a *app) submitQuickNote(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	now := time.Now()
	var saved string
	var err error
	if tmpl := strings.TrimSpace(a.prefs.NoteTemplate); tmpl != "" {
		dir := filepath.Join(a.root, filepath.FromSlash(a.prefs.NoteFolder))
		seq := inbox.NextSeq(dir, now.Format("20060102"))
		var name string
		if name, err = inbox.ResolveName(tmpl, now, seq, quickNoteTitle(text)); err == nil {
			saved, err = inbox.WriteNote(a.root, a.prefs.NoteFolder, name, text, now)
		}
	} else {
		saved, err = inbox.Append(a.root, text, now)
	}
	if err != nil {
		a.noteStatus = i18n.T("win.noteSaveFailed", map[string]any{"Error": err.Error()})
		return
	}
	if a.prefs.NoteClearAttachments {
		a.quickAttachments = nil
	}
	a.quickDraft = ""
	_ = saved
	a.noteStatus = i18n.T("win.noteSaved")
	a.quickNoteOpen = false
}

// quickNoteTitle derives a file-name-safe title candidate from the note's
// first line; the placeholder {title} uses it, falling back to "note".
func quickNoteTitle(text string) string {
	line := strings.SplitN(strings.TrimSpace(text), "\n", 1)[0]
	line = strings.TrimPrefix(strings.TrimSpace(line), "- ")
	if r := []rune(line); len(r) > 24 {
		line = string(r[:24])
	}
	return strings.TrimSpace(line)
}

// quickNoteOverlay is the floating quick-note panel. It sits above the
// document without taking over the editor: closing it keeps the draft, and
// submitting one note leaves the current document's edit state untouched.
func (a *app) quickNoteOverlay(c *ui.Context) {
	t := c.Theme()
	ui.Overlay(c, func() {
		backdrop := ui.Row(c).Absolute().Left(0).Top(0).WidthPercent(100).HeightPercent(100).
			Background(ui.RGBA(0, 0, 0, 0.4))
		if backdrop.Clicked() {
			a.quickNoteOpen = false
		}
		ui.Row(c).Absolute().Left(0).Top(0).WidthPercent(100).HeightPercent(100).
			Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Column(c).WidthPercent(90).MaxWidth(520).Gap(12).Padding(20).Radius(12).
				Background(t.Surface).Children(func() {
				ui.Row(c).WidthPercent(100).Justify(ui.SpaceBetween).Children(func() {
					ui.Text(c, i18n.T("palette.cmd.quicknote")).FontSize(15).Bold()
					ui.Text(c, i18n.T("win.noteAppendix", map[string]any{"File": inbox.FileName})).FontSize(11).TextColor(t.TextMuted)
				})
				ui.TextArea(c, &a.quickDraft).Height(80).FillWidth()
				if !a.globalShortcutOK {
					ui.Text(c, i18n.T("note.shortcutUnavailable")).FontSize(10.5).TextColor(t.TextMuted).MaxLines(2)
				}
				if a.noteStatus != "" {
					ui.Text(c, a.noteStatus).FontSize(11).TextColor(t.TextMuted)
				}
				ui.Row(c).WidthPercent(100).Justify(ui.End).Gap(8).Children(func() {
					if ui.Button(c, i18n.T("ext.cancel")).Clicked() {
						a.quickNoteOpen = false
					}
					if ui.Button(c, i18n.T("win.record")).Clicked() {
						a.submitQuickNote(a.quickDraft)
					}
				})
			})
		})
	})
	// TextArea has no submit callback: an Enter inserts a newline, which this
	// frame poll folds into a one-line submission. The rest stays as draft.
	if i := strings.IndexByte(a.quickDraft, '\n'); i >= 0 {
		line := strings.TrimSpace(a.quickDraft[:i])
		rest := strings.TrimSpace(a.quickDraft[i+1:])
		a.quickDraft = rest
		if line != "" {
			a.submitQuickNote(line)
		}
	}
}

// applyWindowQAHooks reaches the split, secondary-window, quick-note and
// shortcut-sheet states from environment variables, so headless screenshots
// and tests can exercise them without automating native menus or keys.
func (a *app) applyWindowQAHooks() {
	if os.Getenv("GEDIT_SPLIT") == "1" {
		a.splitOn = true
		if v := os.Getenv("GEDIT_SPLIT_RATIO"); v != "" {
			if n, err := strconv.ParseFloat(v, 32); err == nil {
				a.splitRatio = float32(n)
			}
		}
		a.clampRatio()
		if os.Getenv("GEDIT_SPLIT_VERT") == "1" {
			a.splitVertical = true
		}
		if name := os.Getenv("GEDIT_OPEN2"); name != "" {
			if f, ok := a.fileByRel(name); ok {
				_ = a.openInPane(&a.splitPane, f.Path)
			}
		}
		if a.splitPane.active == "" {
			a.openBestInPane(&a.splitPane)
		}
	}
	if os.Getenv("GEDIT_WINDOW2") == "1" {
		a.openNewWindow(os.Getenv("GEDIT_OPEN2"))
	}
	if os.Getenv("GEDIT_QUICKNOTE") == "1" {
		a.quickNoteOpen = true
		a.quickDraft = os.Getenv("GEDIT_QUICKNOTE_TEXT")
	}
	if os.Getenv("GEDIT_SHORTCUTS") == "1" {
		a.shortcutsOpen = true
	}
}

// setupTrayAndShortcuts adds the tray icon menu and registers the global
// quick-note accelerator. Neither is required: when the backend lacks tray
// or global-shortcut support, the in-app palette entries and ⌘⇧N binding
// stay, and the failure is logged rather than aborting startup.
func (a *app) setupTrayAndShortcuts() {
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: i18n.T("menu.openPrimary"), Click: func(*mygo.MenuItem, *mygo.Window) { a.focusPrimary() }},
		{Label: i18n.T("menu.newQuickNote"), Accelerator: "CmdOrCtrl+Shift+N", Click: func(*mygo.MenuItem, *mygo.Window) { a.openQuickNote() }},
		{Role: mygo.RoleQuit, Label: i18n.T("menu.quit"), Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	})
	if tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "gedit",
		ToolTip: "Gedit",
		Menu:    menu,
	}); err == nil {
		a.tray = tray
	} else {
		log.Printf("tray unavailable: %v (using in-app entries)", err)
	}
	a.globalShortcutOK = true
	if err := mygo.GlobalShortcut.Register("CmdOrCtrl+Shift+N", func() { a.openQuickNote() }); err != nil {
		a.globalShortcutOK = false
		log.Printf("global shortcut unavailable: %v (in-app ⌘⇧N kept)", err)
	}
}
