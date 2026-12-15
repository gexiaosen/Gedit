package main

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/emoji"
	"github.com/gexiaosen/gedit/internal/fontprefs"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/keymap"
	"github.com/gexiaosen/gedit/internal/libraryroots"
	"github.com/gexiaosen/gedit/internal/pins"
	"github.com/gexiaosen/gedit/internal/prefs"
	"github.com/gexiaosen/gedit/internal/safety"
	"github.com/gexiaosen/gedit/internal/session"
)

// bootLibrary reloads everything tied to the current root: appearance
// preferences, the scan, the restored session, the document pins and the
// trash view. It runs once at start and again after switching to another
// library, so per-library state never leaks across roots.
func (a *app) bootLibrary() {
	a.prefs = prefs.Load(a.root)
	a.keymapStore = keymap.New(a.root)
	a.fontStore = fontprefs.New(a.root)
	a.emojiStore = emoji.NewStore(a.root)
	a.shortcutsQuery = ""
	a.shortcutEditID = ""
	a.shortcutInput = ""
	a.shortcutMsg = ""
	a.emojiPickerOpen = false
	a.emojiQuery = ""
	a.emojiCategory = ""
	if a.prefs.EmojiStyle == prefs.EmojiStyleText {
		a.emojiStyleChoice = 1
	}
	a.themeCacheName = ""
	a.themeCache = nil
	a.themeLoadErr = ""
	a.resetOverlayExtras()
	i18n.SetActive(i18n.ResolveEnv(a.langFlag, a.prefs.Language))
	a.themeChoice = themeIndex(a.prefs.Theme)
	a.pageChoice = pageWidthIndex(a.prefs.PageWidth)
	a.lastBuiltinTheme = builtinOrDefault(a.prefs.Theme)
	a.theme = a.resolveTheme()
	a.list = listState(a.theme)
	a.searchList = listState(a.theme)
	a.rtTheme = a.richtextTheme()
	a.hist = session.NewHistory()
	a.undo = &safety.Undo{}
	a.expanded = map[string]bool{}
	a.recent = nil
	a.pinned = map[string]bool{}
	a.docPins = map[string]time.Time{}
	// Spellcheck and Vim transient state does not survive a library switch.
	a.spellEngine = nil
	a.spellCacheText = ""
	a.spellCacheIssues = nil
	a.spellMenuOpen = false
	a.spellSel = 0
	a.spellSuggest = nil
	a.vimMachine.Reset()
	a.vimCmdOpen = false
	a.vimCmd = ""
	a.spellLangChoice = spellLangIndex(a.prefs.SpellLang)
	a.autoSaveChoice = autoSaveIndex(a.prefs.AutoSaveMs)
	a.tabWidthChoice = tabWidthIndex(a.prefs.TabWidth)
	a.opErr = ""
	a.err = ""
	a.status = ""
	a.query = ""
	a.sessionLoaded = false
	a.resetWindowState()
	a.reload("")

	// Drop pinned notes whose file is gone (deleted or moved outside), and
	// rewrite the cleaned list only when an entry was actually dropped, so a
	// clean library does not gain a pins file just by being opened.
	raw := pins.Load(a.root)
	st := raw.Validate(func(rel string) bool {
		_, ok := a.fileByRel(rel)
		return ok
	})
	if len(st.Pins) != len(raw.Pins) {
		if err := pins.Save(a.root, st); err != nil {
			log.Printf("pins cleanup: %v", err)
		}
	}
	a.docPins = map[string]time.Time{}
	for _, e := range st.Ordered() {
		a.docPins[e.Rel] = time.Unix(0, e.At)
	}
	a.filter()

	a.restoreSession()
	if a.pendingOpenRel != "" {
		if f, ok := a.fileByRel(a.pendingOpenRel); ok {
			a.nav = true
			a.open(f)
			a.nav = false
		}
		a.pendingOpenRel = ""
	}
	a.sessionLoaded = true
	a.purgeExpiredTrash()
	a.refreshTrash()
}

// rootName returns the label for the current library: its custom name when
// one is set, otherwise the base directory name.
func (a *app) rootName() string {
	if cur := a.currentRootEntry(); cur != nil {
		return libraryroots.Display(*cur)
	}
	return filepath.Base(a.root)
}

func (a *app) currentRootEntry() *libraryroots.Root {
	for i := range a.rootsList.Roots {
		if strings.EqualFold(filepath.Clean(a.rootsList.Roots[i].Path), filepath.Clean(a.root)) {
			return &a.rootsList.Roots[i]
		}
	}
	return nil
}

// switchLibrary saves the current library's session, takes the new library's
// single-instance lock, and boots the new root. The old lock is released only
// after the new one is held; if the new root is already open elsewhere the
// old library stays active and a Chinese message explains why.
func (a *app) switchLibrary(newRoot string) {
	newRoot = filepath.Clean(strings.TrimSpace(newRoot))
	if newRoot == "" || newRoot == a.root {
		a.rootsOpen = false
		return
	}
	if !a.saveNow() {
		a.opErr = "当前文档尚未保存"
		return
	}
	a.saveSession()

	lock, err := safety.Acquire(newRoot, os.Getpid(), time.Now())
	if err != nil {
		if errors.Is(err, safety.ErrLocked) {
			a.opErr = "这个库已经在另一个 Gedit 窗口中打开：" + newRoot
		} else {
			a.opErr = "切换库失败：" + err.Error()
		}
		return
	}
	if a.lock != nil {
		_ = a.lock.Release()
	}
	a.lock = lock

	a.root = newRoot
	a.rootsList = libraryroots.Add(a.rootsList, newRoot, "")
	if err := libraryroots.Save(libraryroots.DefaultPath(), a.rootsList); err != nil {
		log.Printf("library roots save: %v", err)
	}
	a.rootsOpen = false
	a.dropRel = ""
	a.bootLibrary()
	if a.win != nil {
		a.win.SetTitle("Gedit — " + filepath.Base(newRoot))
	}
}

// librarySelector draws the sidebar top switch bar: the current library name
// opens a popover with the other recent libraries, an entry to open a new
// folder, and the favorite toggle for the current library.
func (a *app) librarySelector(c *ui.Context) {
	sel := ui.Button(c, a.rootName()).Label(i18n.T("roots.switchLabel")).Tooltip(i18n.T("roots.switchTooltip")).
		WidthPercent(100).Height(30).Padding(8, 0)
	if sel.Clicked() {
		a.rootsOpen = !a.rootsOpen
	}
	ui.Popover(c, sel, &a.rootsOpen, func() {
		ui.Column(c).Width(250).Padding(6).Gap(2).Children(func() {
			for _, r := range a.rootsList.Roots {
				label := libraryroots.Display(r)
				if strings.EqualFold(filepath.Clean(r.Path), filepath.Clean(a.root)) {
					label = "• " + label
				}
				if ui.Button(c, label).Clicked() {
					a.switchLibrary(r.Path)
				}
			}
			if ui.Button(c, i18n.T("app.menuOpenFolder")).Clicked() {
				a.rootsOpen = false
				a.pickFolder()
			}
			if cur := a.currentRootEntry(); cur != nil {
				label := i18n.T("roots.pin")
				if cur.Pinned {
					label = i18n.T("roots.unpin")
				}
				if ui.Button(c, label).Clicked() {
					a.rootsList = libraryroots.TogglePinned(a.rootsList, a.root)
					_ = libraryroots.Save(libraryroots.DefaultPath(), a.rootsList)
				}
			}
		})
	})
}
