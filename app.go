package main

import (
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/attachclean"
	"github.com/gexiaosen/gedit/internal/autostart"
	"github.com/gexiaosen/gedit/internal/comment"
	"github.com/gexiaosen/gedit/internal/ctheme"
	"github.com/gexiaosen/gedit/internal/datatable"
	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/emoji"
	"github.com/gexiaosen/gedit/internal/export"
	"github.com/gexiaosen/gedit/internal/fontprefs"
	"github.com/gexiaosen/gedit/internal/htmlpaste"
	"github.com/gexiaosen/gedit/internal/htmltext"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/keymap"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/libraryroots"
	"github.com/gexiaosen/gedit/internal/prefs"
	"github.com/gexiaosen/gedit/internal/recent"
	"github.com/gexiaosen/gedit/internal/richmeta"
	"github.com/gexiaosen/gedit/internal/safety"
	"github.com/gexiaosen/gedit/internal/session"
	"github.com/gexiaosen/gedit/internal/spell"
	"github.com/gexiaosen/gedit/internal/ui/components"
	"github.com/gexiaosen/gedit/internal/vim"
)

// app is the state of the window: the library, the chosen file, and the
// text the reading pane shows.
type app struct {
	root      string
	bootAt    time.Time
	metrics   bool
	firstDraw bool
	lib       library.Result
	visible   []library.File
	tree      []*treeNode
	rows      []treeRow
	expanded  map[string]bool
	fileCount int
	query     string

	// Search switches the sidebar from the folder tree to all-library
	// results when the field has text. The tree stays as it was so clearing
	// the query returns to the same place.
	searchHits     []searchHit
	searchSelected int
	searchList     ui.ListState
	searchDocs     map[string]searchDoc

	selected int
	openPath string
	title    string
	rel      string
	content  string
	shown    string
	kind     library.Kind
	err      string
	status   string

	// Markdown editing: the body without its front matter, the rich text
	// document the editor owns, and the file it will be written back to.
	// The source editor is the lossless path for syntax the rich model
	// does not carry.
	editing       bool
	mdSource      bool
	mdCodeEditing bool
	mdEditor      *editor.State
	mdSeen        uint64
	mdFocus       bool
	findOpen      bool
	findQuery     string
	findReplace   string
	findFocus     bool
	findErr       string
	findRegex     bool
	rt            *richtext.Document
	rtTheme       *richtext.Theme
	frontmatter   string
	codeLangs     []string
	mdTableMetas  []richmeta.Table
	mdCodeMetas   []richmeta.Code
	mdImageMetas  []richmeta.Image
	remoteOnce    map[string]bool
	outlineOpen   bool
	outlineWidth  float32
	backlinks     []backlink

	dirty       bool
	saveErr     string
	saveVersion int
	saveTimer   *time.Timer
	savedAt     time.Time
	saveMu      sync.Mutex
	opErr       string
	fontStatus  string

	// File operations use the selected tree row as their target. Rename
	// and delete are confirmed in modals so a stray click cannot move a
	// document out of the library.
	renameOpen  bool
	renamePath  string
	renameName  string
	renameIsDir bool
	renameErr   string
	deleteOpen  bool
	deletePath  string
	deleteName  string
	deleteIsDir bool
	deleteErr   string

	// The trash is a view of the library's own .trash, with the original
	// path kept in an index beside the deleted items.
	trashOpen  bool
	trashItems []trashEntry
	trashNote  string
	trashErr   string
	purgeOpen  bool
	purgeAll   bool
	purgePath  string
	purgeTrash string
	purgeName  string
	purgeErr   string

	// Component gallery (⌘⇧G): the overlay, its search box, local theme
	// choice and the little state the example controls keep across frames.
	galleryOpen          bool
	galleryQuery         string
	galleryTheme         int
	gallerySectionOffset int
	gallerySeg           int
	galleryTab           int
	galleryOn            bool
	galleryChecked       bool
	galleryStatus        string
	galleryName          string
	galleryBio           string
	galleryFixed         string
	galleryIconQuery     string
	galleryPopoverOpen   bool
	galleryModalOpen     bool

	// DocxXML pages show a structured preview, or the source on request.
	// Simple pages edit as rich text; other pages edit as source, with
	// every write validated first.
	xmlSource     bool
	xmlEditing    bool
	xmlEditor     *editor.State
	xmlSeen       uint64
	xmlRich       *richtext.Document
	xmlStructured bool
	xmlTitleXML   string
	xmlPropsXML   string
	xmlPreLangs   []string
	xmlPreMetas   []docxml.PreMeta
	xmlExtras     []docxml.Extra
	xmlRaw        []docxml.RawBlock
	focusRich     bool
	// lastReminderCheck throttles the B10 background reminder scan to roughly
	// once a minute; the scan itself stays session-deduplicated.
	lastReminderCheck time.Time

	// DataTable (CSV) document: dt is the loaded model. The edit, selection,
	// sort and filter state here is transient; the CSV and the metadata JSON
	// under .gedit/datatable are what survive a restart.
	dt           *datatable.Table
	dtSortCol    int
	dtSortDesc   bool
	dtFilter     string
	dtEditRow    int
	dtEditCol    int
	dtSelRow     int
	dtSelCol     int
	dtEditDraft  string
	dtEditErr    string
	dtSource     bool
	dtFieldsOpen bool
	dtReloadNote string
	dtSize       int64
	dtModTime    time.Time
	dtNewName    string
	dtNewType    string

	// DataTable v2: the active view working copy and transient board,
	// calendar and form state. View definitions persist in the metadata
	// JSON; the CSV keeps raw values only.
	dtWorking     datatable.ViewMeta
	dtViewPick    string
	dtCollapsed   map[string]bool
	dtCalMonth    time.Time
	dtCalSel      string
	dtFormIdx     int
	dtLocateKey   string
	dtRelCache    map[string]*datatable.Table
	fenceCache    map[string]fenceTableEntry
	dtFilterDraft map[string]string
	// v3: lazily prepared view for the virtualized flat table, the discovered
	// Obsidian `.base` external views, the active base name, and the list
	// state backing the on-demand row window.
	dtPrepared *datatable.PreparedView
	dtBases    []*datatable.BaseDef
	dtBasePick string
	dtList     ui.ListState

	imageCache map[string]ui.ImageSource
	tabs       []string
	pinned     map[string]bool
	hist       *session.History
	nav        bool
	// sessionLoaded gates saving until the persisted session has been
	// restored, so the first scan's auto-open cannot overwrite it.
	sessionLoaded bool

	// Search switches: a regular expression instead of words, and pinyin
	// matching for Chinese text. searchErr holds a compile failure for the
	// sidebar to show; a bad query must not panic.
	searchRegex  bool
	searchPinyin bool
	searchErr    string

	// Focus mode hides the sidebar, outline and every header control but the
	// title and the exit button. The image viewer overlays the reading pane.
	focus       bool
	viewerOpen  bool
	viewerPaths []string
	viewerIndex int

	// Version history: a modal list of the current document's snapshots, a
	// read-only overlay preview of one snapshot, and the snapshot pending a
	// restore confirmation.
	versionsOpen        bool
	versionItems        []safety.Version
	versionPreview      string
	versionPreviewTitle string
	versionTarget       safety.Version
	versionAsk          bool

	// undo stacks the reversible file operations (create, rename, delete,
	// restore) so the last one can be undone without touching document text.
	undo *safety.Undo

	// Quick open, the command palette and the shortcut sheet share one
	// palette widget; recent holds the last documents opened, as paths
	// relative to the library root, newest first.
	palette       paletteState
	shortcutsOpen bool
	recent        []string

	// recentStore persists the last opened documents across libraries;
	// docExpanded lazily expands child pages under a sidebar document node;
	// pendingOpenRel remembers a relative path to open after switching to
	// another library from the recent palette.
	recentStore    *recent.Store
	docExpanded    map[string]bool
	pendingOpenRel string

	// Snapshot labels and the trash retention window live in the same
	// settings file as the appearance preferences.
	versionNameOpen   bool
	versionNameTarget safety.Version
	versionName       string

	sidebar float32
	theme   *ui.Theme
	md      markdown.Options
	list    ui.ListState
	win     *mygo.Window

	// Appearance and typography preferences persist to
	// <library>/.gedit/settings.json; they never touch documents or version
	// snapshots. themeChoice and pageChoice mirror themeChoices/pageWidthChoices
	// for the Segmented controls; appearanceDirty rebuilds derived themes.
	prefs            prefs.Settings
	langFlag         string
	themeChoice      int
	pageChoice       int
	lastBuiltinTheme string
	appearanceDirty  bool
	focusPara        int
	typePara         int
	typeVersion      uint64
	srcTypeLine      int
	srcTypeVersion   uint64
	appearanceOpen   bool
	// Editor-behavior and zoom mirrors for the appearance panel; the saved
	// values live in a.prefs. zoomHintUntil fades the transient zoom pill.
	autoSaveChoice int
	tabWidthChoice int
	zoomHintUntil  time.Time
	// Save-as-template dialog state (P08).
	templateOpen    bool
	templateName    string
	templateErr     string
	templateExisted bool
	// Document properties, the information popover and the active outline
	// pane tab. The property panel edits the Markdown front matter line by
	// line through the props setters; other front matter keys keep their order.
	propsOpen    bool
	propsTags    string
	propsAliases string
	propsIcon    string
	propsCover   string
	propsErr     string
	infoOpen     bool
	// importMenuOpen and exportMenuOpen are the bound open state of the two
	// menu buttons; nil-free so the QA hooks can open them for headless shots.
	importMenuOpen bool
	exportMenuOpen bool
	outlineTab     int

	// Comments: review threads for the current document. DocxXML threads live
	// in the page's <comments> block; Markdown threads live in a sidecar JSON
	// beside the note. commentDrafts holds the pending reply per thread.
	commentOpen       bool
	commentWidth      float32
	commentThreads    []*comment.Thread
	commentFilter     int
	commentDrafts     map[string]*string
	commentEditDrafts map[string]*string
	commentEditing    map[string]bool
	commentNewText    string
	commentPending    string
	commentWhole      bool
	commentAnchor     *comment.Anchor
	commentResolved   map[string]comment.Resolved
	commentDocSig     string
	commentDeleteOpen bool
	commentDeleteID   string
	commentErr        string

	// Multi-library switching, document pins and sidebar drag-move are wired
	// in roots.go, pins.go and dragmove.go; the fields below back those files.
	rootsList libraryroots.State
	rootsOpen bool
	docPins   map[string]time.Time
	lock      *safety.Lock
	dropRel   string
	dropRoot  string

	// H02: budgetHintShown records that the one-time over-budget status
	// hint has already been offered this session; the config is never
	// changed automatically.
	budgetHintShown bool

	// E05 search filters: comma-separated tag list, parent folder and time
	// window. They apply beside the query text, in the GUI filter bar and the
	// CLI `gedit search --tag/--folder/--since`.
	searchTagText string
	searchFolder  string
	searchSince   string

	// F02 caches a lazily scanned mounted root; the active root keeps its scan
	// in a.lib/a.tree and is never stored here.
	rootScans map[string]*rootScan

	// F05 drag-and-drop feedback: hoverRel is the folder the pointer has sat
	// on; hoverSince starts the 500 ms auto-expand timer; dropReject marks an
	// illegal target (self, descendant, read-only) with the reject style.
	hoverRel   string
	hoverSince time.Time
	dropReject bool

	// F02 root rename popover state: renameRootPath is the root currently
	// renamed; renameRootDraft mirrors the input while it is being edited.
	renameRootPath  string
	renameRootDraft string

	// Spellcheck and Vim transient state is wired in spell_vim.go: the spell
	// checker cache and suggestion menu, and the Vim mode machine.
	spellRoot        string
	spellEngine      *spell.Checker
	spellCacheText   string
	spellCacheIssues []spell.Issue
	spellVersion     int
	spellMenuOpen    bool
	spellSel         int
	spellSuggest     []string
	vimMachine       vim.Machine
	vimCmdOpen       bool
	vimCmd           string
	spellLangChoice  int

	// Z08 shortcut registry and Z03/A03/A05 per-library auxiliary stores.
	// They persist beside settings.json and are rebuilt when the root switches.
	keymapStore    *keymap.Store
	fontStore      *fontprefs.Store
	emojiStore     *emoji.Store
	shortcutsQuery string
	shortcutEditID string
	shortcutInput  string
	shortcutMsg    string
	// A05 emoji picker transient state.
	emojiPickerOpen  bool
	emojiQuery       string
	emojiCategory    string
	emojiStyleChoice int

	// B16 fence-language picker transient state; fenceSeq counts datatable /
	// fence hooks in render order so inline edits can target their own fence.
	fenceSeq       int
	fenceLangOpen  bool
	fenceLangDraft string

	// Split pane, secondary top-level windows and the quick-note overlay are
	// wired in windows.go. The split pane and every secondary window keep
	// their own tabs and active document through paneState; the library lock
	// is shared once through lockGuard and released only when the last window
	// closes.
	splitOn          bool
	splitVertical    bool
	splitRatio       float32
	splitFocus       int
	splitPane        paneState
	windows          []*topWindow
	pendingWindows   []session.WindowRecord
	quickNoteOpen    bool
	quickDraft       string
	quickAttachments []string
	noteStatus       string
	globalShortcutOK bool
	urlRel           string
	tray             *mygo.Tray
	nextWinID        int
	lockGuard        lockGuard

	// Agent/MCP panel: the state and all panel UI live in agentpanel.go;
	// app.go keeps only this embedded field, the toggle button and the
	// split placement through mainSplit.
	agent agentPanelState

	// 未使用附件清理面板的临时状态；扫描与移动逻辑在 internal/attachclean。
	toolsOpen  bool
	attachOpen bool
	attachPlan *attachclean.Plan
	attachRun  *attachclean.TrashRun
	attachMsg  string
	attachErr  string

	// 库外单文件窗口不参与库锁，也不进入 lockGuard；仅保持引用不被回收。
	extWindows []*extDoc

	// F03 folder page: the open folder, its sorted visible items, and the
	// virtual list/grid state backing the card and list layouts. Layout and
	// sort persist through the preferences.
	folderRel   string
	folderOpen  bool
	folderItems []library.File
	folderSel   int
	folderGrid  ui.GridState
	folderList  ui.ListState
	wordCache   map[string]int

	// F09 HTML read-only view: htmlSource switches between extracted text and
	// the raw, monospace source. The document is never editable or savable.
	htmlSource bool

	// A02 custom CSS theme: the parsed overlay and its load error are cached
	// until the theme name changes or the user hits "reload". themeCodeBG,
	// themeMonoFont and themeBodyScale are the overlay values that have no
	// direct ui.Theme field.
	themeCacheName  string
	themeCache      *ctheme.Theme
	themeLoadErr    string
	themeCodeBG     ui.Color
	themeHasCodeBG  bool
	themeMonoFont   string
	themeBodyScale  float64
	themeReloadTick int

	// W07 login-launch registration; the manager is built once at boot and
	// reconciled against the persisted preference on the real launch path.
	autostartMgr *autostart.Manager
}

func newApp(root string) *app {
	a := &app{
		root:           root,
		bootAt:         bootAt,
		metrics:        os.Getenv("GEDIT_METRICS") != "",
		expanded:       map[string]bool{},
		selected:       -1,
		sidebar:        276,
		searchSelected: -1,
		outlineWidth:   230,
		commentWidth:   280,
		docPins:        map[string]time.Time{},
	}
	// The current root is recorded in the recent-libraries list in memory;
	// the list is persisted again when another library is opened or chosen.
	a.rootsList = libraryroots.Mount(libraryroots.Load(libraryroots.DefaultPath()), root, "")
	store := recent.Load(recent.DefaultPath())
	a.recentStore = &store
	a.bootLibrary()
	a.agent.init(root)
	a.autostartMgr = autostart.Default()
	return a
}

func (a *app) reload(query string) {
	if !a.saveNow() {
		return
	}
	scanStart := time.Now()
	res, err := library.Scan(a.root)
	if a.metrics {
		log.Printf("metrics: scan %s", time.Since(scanStart))
	}
	if err != nil {
		a.err = err.Error()
		a.visible = nil
		a.tree = nil
		a.rows = nil
		a.fileCount = 0
		a.selected = -1
		return
	}
	a.err = ""
	a.trashOpen = false
	a.lib = res
	a.tree = buildTree(res, a.root)
	a.query = query
	a.filter()
	a.selected = a.firstFileRow()
	a.tabs = nil
	a.openPath = ""
	if i := firstMarkdown(a.visible); i >= 0 {
		a.open(a.visible[i])
	}
}

// sessionState serialises the open tabs (with their pinned flag) and the
// active document for the session file: record 0 is the primary window
// (main pane, split pane and split layout), and each following record is a
// secondary top-level window. The legacy Tabs/Active/Recent fields mirror
// record 0 for older builds.
func (a *app) sessionState() session.State {
	rec := session.WindowRecord{
		SplitOn:       a.splitOn,
		SplitVertical: a.splitVertical,
		SplitRatio:    a.splitRatio,
		Split:         paneRecord(&a.splitPane),
	}
	for _, p := range a.tabs {
		rec.Main.Tabs = append(rec.Main.Tabs, session.Tab{Path: p, Pinned: a.pinned[p]})
	}
	rec.Main.Active = a.openPath
	for _, rel := range a.recent {
		if f, ok := a.fileByRel(rel); ok {
			rec.Main.Recent = append(rec.Main.Recent, f.Path)
		}
	}
	st := session.State{Windows: []session.WindowRecord{rec}}
	for _, w := range a.windows {
		st.Windows = append(st.Windows, session.WindowRecord{
			Main: paneRecord(&w.pane), ID: w.id, X: w.x, Y: w.y, Width: w.w, Height: w.h,
		})
	}
	st.Tabs, st.Active, st.Recent = rec.Main.Tabs, rec.Main.Active, rec.Main.Recent
	return st
}

// saveSession writes the current tabs and active path to .gedit/session.json
// under the library root. Failures are ignored: the session is a convenience,
// never something that blocks opening a document.
func (a *app) saveSession() {
	if !a.sessionLoaded || a.root == "" {
		return
	}
	_ = session.Save(a.root, a.sessionState())
}

// restoreSession loads the persisted windows, drops tabs whose file is gone
// through Validate, and reopens the active document of each pane when it
// differs from the page the scan opened first. Secondary window records are
// kept in pendingWindows and turned into native windows once the primary
// window exists.
func (a *app) restoreSession() {
	st, err := session.Load(a.root)
	if err != nil {
		return
	}
	st = st.Validate(func(path string) bool { _, ok := a.fileAt(path); return ok })
	recs := st.Windows
	if len(recs) == 0 {
		recs = st.Normalize()
	}
	rec0 := recs[0]

	a.tabs = nil
	a.pinned = map[string]bool{}
	a.recent = nil
	for _, p := range rec0.Main.Recent {
		if f, ok := a.fileAt(p); ok {
			a.recent = append(a.recent, f.Rel)
		}
	}
	for _, t := range rec0.Main.Tabs {
		a.tabs = append(a.tabs, t.Path)
		if t.Pinned {
			a.pinned[t.Path] = true
		}
	}
	if rec0.Main.Active != "" && rec0.Main.Active != a.openPath {
		if f, ok := a.fileAt(rec0.Main.Active); ok {
			a.nav = true
			a.open(f)
			a.nav = false
		}
	}

	a.splitOn = rec0.SplitOn
	a.splitVertical = rec0.SplitVertical
	a.splitRatio = rec0.SplitRatio
	a.clampRatio()
	a.splitPane = newPaneState(0)
	a.applyPaneRecord(&a.splitPane, rec0.Split, func(path string) { _ = a.openInPane(&a.splitPane, path) })

	a.pendingWindows = recs[1:]
}

// navigateBack and navigateForward walk the history without pushing the
// destination onto the stack again.
func (a *app) navigateBack()    { a.navigate(a.hist.Back()) }
func (a *app) navigateForward() { a.navigate(a.hist.Forward()) }

func (a *app) navigate(path string, ok bool) {
	if !ok || path == "" {
		return
	}
	f, ok := a.fileAt(path)
	if !ok {
		return
	}
	a.nav = true
	a.open(f)
	a.nav = false
}

func firstMarkdown(files []library.File) int {
	for i, f := range files {
		if f.Kind == library.Markdown {
			return i
		}
	}
	if len(files) > 0 {
		return 0
	}
	return -1
}

func (a *app) filter() {
	a.visible = library.Filter(a.lib.Files, a.query)
	a.rebuildRows()
	if i := a.rowForPath(a.openPath); i >= 0 {
		a.selected = i
	} else {
		a.selected = a.firstFileRow()
	}
	if a.searching() {
		a.search()
	} else {
		a.searchHits = nil
		a.searchSelected = -1
		a.searchErr = ""
	}
}

func (a *app) openSelected() {
	if a.selected < 0 || a.selected >= len(a.rows) {
		return
	}
	r := a.rows[a.selected]
	if r.header != "" {
		return
	}
	if r.node.dir {
		return
	}
	if r.node.file.Path == a.openPath && sameRootPath(r.rootPath, a.root) {
		return
	}
	a.openRow(r)
}

func (a *app) open(f library.File) {
	openStart := time.Now()
	defer func() {
		if a.metrics {
			log.Printf("metrics: open %s %s", time.Since(openStart), f.Rel)
		}
	}()
	a.trashOpen = false
	if f.Path == a.openPath {
		return
	}
	if !a.saveNow() {
		return
	}
	a.openPath = f.Path
	a.addTab(f.Path)
	a.noteRecent(f.Rel)
	a.recentStore.Add(f.Title, a.root, f.Rel, time.Now())
	_ = recent.Save(recent.DefaultPath(), *a.recentStore)
	a.docExpanded = map[string]bool{}
	if !a.nav {
		a.hist.Visit(f.Path)
	}
	a.saveSession()
	a.saveVersion++
	a.title = f.Title
	a.rel = f.Rel
	a.kind = f.Kind
	a.htmlSource = false
	a.folderOpen = false
	a.err = ""
	a.editing = false
	a.mdSource = false
	a.mdCodeEditing = false
	a.mdEditor = nil
	a.mdSeen = 0
	a.mdFocus = false
	a.findOpen = false
	a.findQuery = ""
	a.findReplace = ""
	a.findFocus = false
	a.findErr = ""
	a.xmlSource = false
	a.xmlEditing = false
	a.xmlEditor = nil
	a.xmlRich = nil
	a.xmlStructured = false
	a.xmlTitleXML = ""
	a.xmlPropsXML = ""
	a.xmlPreLangs = nil
	a.xmlPreMetas = nil
	a.xmlExtras = nil
	a.xmlRaw = nil
	a.mdTableMetas = nil
	a.mdCodeMetas = nil
	a.mdImageMetas = nil
	a.remoteOnce = nil
	mdTableProps.open = false
	imgProps.open = false
	imgProps.at = nil
	imgProps.meta = nil
	calloutProps.open = false
	calloutProps.meta = nil
	codeProps.open = false
	codeProps.blockIdx = 0
	specialProps.open = false
	specialProps.meta = nil
	specialProps.at = nil
	a.dirty = false
	a.saveErr = ""
	a.savedAt = time.Time{}
	a.rt = nil
	a.frontmatter = ""
	a.shown = ""
	a.backlinks = nil
	a.propsOpen = false
	a.propsErr = ""
	a.infoOpen = false
	a.outlineTab = 0
	a.commentOpen = false
	a.commentFilter = 0
	a.commentDrafts = map[string]*string{}
	a.commentEditDrafts = map[string]*string{}
	a.commentEditing = map[string]bool{}
	a.commentNewText = ""
	a.commentPending = ""
	a.commentWhole = false
	a.commentAnchor = nil
	a.commentResolved = nil
	a.commentDocSig = ""
	a.commentDeleteOpen = false
	a.commentDeleteID = ""
	a.commentErr = ""
	a.commentThreads = nil

	a.fenceSeq = 0
	a.fenceLangOpen = false
	a.fenceLangDraft = ""
	fenceEdit = fenceEditState{}

	a.dt = nil
	a.dtSortCol, a.dtSortDesc = -1, false
	a.dtFilter = ""
	a.dtEditRow, a.dtEditCol = -1, -1
	a.dtSelRow, a.dtSelCol = -1, -1
	a.dtEditDraft, a.dtEditErr = "", ""
	a.dtSource = false
	a.dtFieldsOpen = false
	a.dtReloadNote = ""
	a.dtNewName = ""
	a.dtNewType = tableTypeLabel(datatable.TypeText)
	a.dtWorking = datatable.ViewMeta{}
	a.dtViewPick = ""
	a.dtCollapsed = map[string]bool{}
	a.dtCalMonth = time.Time{}
	a.dtCalSel = ""
	a.dtFormIdx = 0
	a.dtLocateKey = ""
	a.dtRelCache = nil
	a.dtFilterDraft = map[string]string{}
	a.dtPrepared = nil
	a.dtBases = nil
	a.dtBasePick = ""

	a.revealPath(f.Rel)
	a.rebuildRows()
	if i := a.rowForPath(f.Path); i >= 0 {
		a.selected = i
	}
	data, err := os.ReadFile(f.Path)
	if err != nil {
		a.err = err.Error()
		a.content = ""
		a.shown = ""
		return
	}
	a.content = string(data)
	a.shown = a.content

	switch f.Kind {
	case library.Markdown:
		a.buildMarkdown(f.Path)
		a.mdEditor = &editor.State{
			Buffer:     editor.NewBuffer(a.content),
			Font:       ui.Font{Size: 13},
			LineHeight: 1.55,
			SoftWrap:   true,
			TabSize:    2,
			Indent:     editor.IndentSpaces,
			Label:      "Markdown 源码",
		}
		a.mdEditor.Buffer.SetLanguage(editor.LanguageFor("note.md"))
		a.styleSourceEditor(a.mdEditor)
		a.applyEditorBehavior(a.mdEditor)
		a.mdSeen = a.mdEditor.Buffer.Version()
	case library.DocxXML:
		a.xmlEditor = &editor.State{
			Buffer:     editor.NewBuffer(a.content),
			Font:       ui.Font{Size: 13},
			LineHeight: 1.55,
			SoftWrap:   true,
			TabSize:    2,
			Indent:     editor.IndentSpaces,
			Label:      "DocxXML 源码",
		}
		a.xmlEditor.Buffer.SetLanguage(editor.LanguageFor("page.xml"))
		a.styleSourceEditor(a.xmlEditor)
		a.applyEditorBehavior(a.xmlEditor)
		a.xmlSeen = a.xmlEditor.Buffer.Version()
		a.buildRichXML(a.content)
		doc, err := docxml.ToMarkdown(a.content)
		if err != nil {
			a.err = i18n.T("app.xmlParseFailed", map[string]any{"Error": err.Error()})
			a.shown = a.content
			a.xmlSource = true
		} else {
			a.title = firstNonEmpty(doc.Title, f.Title)
			a.shown = doc.Markdown
		}
		a.md = markdown.Options{
			Theme:     a.markdownTheme(),
			WrapCode:  false,
			LoadImage: safeImages(a.root),
			OnLink:    a.openDocLinkURL,
			Code:      a.codeHooks(),
		}
	case library.DataTable:
		t, err := datatable.Open(a.root, f.Rel)
		if err != nil {
			a.err = i18n.T("app.dtOpenFailed", map[string]any{"Error": err.Error()})
			a.shown = a.content
			a.recordDiskSig(f.Path)
			break
		}
		a.dt = t
		a.dtSortCol = t.DefaultSortColumn()
		a.dtSortDesc = t.DefaultSortDesc()
		a.initDtViewState(t)
		a.dtPrepared = nil
		a.dtBases = datatable.DiscoverBases(a.root)
		a.recordDiskSig(f.Path)
	case library.HTML:
		// Read-only: keep the raw bytes for the source toggle, but show the
		// de-tagged plain text first. No editor state is created, so nothing
		// on this path can write the file back.
		a.shown = htmltext.Extract(a.content)
		a.recordDiskSig(f.Path)
	}
	a.commentThreads = a.loadComments(f)
	a.backlinks = a.findBacklinks(f)
	a.status = fmt.Sprintf("%s · %s", f.Kind.String(), sizeText(f.Size))
}

// splitFrontmatter keeps a leading YAML block out of the rich text,
// because the editor has no paragraph for it. It is put back on save.
func splitFrontmatter(src string) (body, front string) {
	if !strings.HasPrefix(src, "---") {
		return src, ""
	}
	start := len("---")
	if start < len(src) && src[start] == '\n' {
		start++
	} else if start+1 < len(src) && src[start] == '\r' && src[start+1] == '\n' {
		start += 2
	} else {
		return src, ""
	}
	rest := src[start:]
	for i := 0; i < len(rest); {
		lineEnd := strings.IndexByte(rest[i:], '\n')
		if lineEnd < 0 {
			break
		}
		lineEnd += i
		line := strings.TrimSuffix(rest[i:lineEnd], "\r")
		if line == "---" || line == "..." {
			return rest[lineEnd+1:], src[:start+lineEnd+1]
		}
		i = lineEnd + 1
	}
	return src, ""
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func (a *app) markdownBody() string {
	if a.rt == nil {
		return ""
	}
	return a.rt.Text().Markdown()
}

// buildMarkdown parses the body for the rich editor and preview. Front
// matter and code fence languages are kept outside the rich model.
func (a *app) buildMarkdown(path string) {
	body, front := splitFrontmatter(a.content)
	a.frontmatter = front
	a.codeLangs = codeFenceLanguages(body)
	a.mdTableMetas, a.mdCodeMetas, a.mdImageMetas = scanMarkdownMetas(body)
	a.rt = richtext.NewDocument(richtext.ParseMarkdown(body))
	a.rt.SetSelection(0, 0)
	a.attachMarkdownImageMetas(a.rt, a.mdImageMetas)
	a.loadRichImages(a.rt, path)
	a.md = markdown.Options{
		Theme:      a.markdownTheme(),
		WrapCode:   false,
		LoadImage:  safeImages(filepath.Dir(path)),
		Extensions: 0,
		Code:       a.codeHooks(),
	}
	a.md.EnableFrontmatter()
}

func (a *app) outputMarkdown() string {
	body := restoreFenceLanguages(a.markdownBody(), a.codeLangs)
	images := imageMetasFromDoc(a.rt)
	body = injectMarkdownMetas(body, a.mdTableMetas, a.mdCodeMetas, images)
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	if a.frontmatter == "" {
		return body
	}
	front := a.frontmatter
	if !strings.HasSuffix(front, "\n") {
		front += "\n"
	}
	return front + body
}

// safeImages wraps the framework's file image loader. A picture that decodes
// to a typed nil (a damaged file, an SVG the parser gave up on) looks
// non-nil to the markdown renderer, which then reads its size and panics;
// turning it into an ordinary failure lets the renderer draw its placeholder
// instead of taking the window down with it.
func safeImages(dir string) func(url string) (ui.ImageSource, error) {
	load := markdown.FileImages(dir)
	return func(url string) (ui.ImageSource, error) {
		src, err := load(url)
		if err != nil {
			return nil, err
		}
		if b, ok := src.(*ui.Bitmap); ok && b == nil {
			return nil, os.ErrInvalid
		}
		if v, ok := src.(*ui.SVG); ok && v == nil {
			return nil, os.ErrInvalid
		}
		if src == nil {
			return nil, os.ErrNotExist
		}
		return src, nil
	}
}

// codeFenceLanguages records the language of each fenced block in a
// Markdown source, in order. The rich text model has no place for it,
// so it is put back when the text is written.
func codeFenceLanguages(src string) []string {
	var langs []string
	inFence := false
	for _, line := range strings.Split(src, "\n") {
		trimmed := strings.TrimSpace(line)
		if !inFence && (strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")) {
			fence := trimmed[:3]
			lang := strings.TrimSpace(strings.TrimPrefix(trimmed, fence))
			// A closing fence has nothing after it. At the start of the
			// scan there is no open block, so this is an opener.
			langs = append(langs, lang)
			inFence = true
		} else if inFence && strings.HasPrefix(trimmed, "```") {
			inFence = false
		}
	}
	return langs
}

func restoreFenceLanguages(src string, langs []string) string {
	var b strings.Builder
	inFence := false
	index := 0
	for _, line := range strings.SplitAfter(src, "\n") {
		trimmed := strings.TrimSpace(line)
		if !inFence && (strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")) {
			lang := ""
			if index < len(langs) {
				lang = langs[index]
			}
			b.WriteString("```")
			b.WriteString(lang)
			if strings.HasSuffix(line, "\n") {
				b.WriteString("\n")
			}
			inFence = true
			index++
			continue
		}
		if inFence && strings.HasPrefix(trimmed, "```") {
			b.WriteString("```")
			if strings.HasSuffix(line, "\n") {
				b.WriteString("\n")
			}
			inFence = false
			continue
		}
		b.WriteString(line)
	}
	return b.String()
}

// buildRichXML makes the structured editor's document from source.
// Pages with blocks it cannot round trip stay in the source editor.
func (a *app) buildRichXML(src string) bool {
	rich, err := docxml.ToRichText(src)
	if err != nil {
		a.xmlRich = nil
		a.xmlStructured = false
		a.xmlRaw = nil
		return false
	}
	a.xmlRich = richtext.NewDocument(rich.Text)
	a.xmlRich.SetSelection(0, 0)
	a.loadRichImages(a.xmlRich, a.openPath)
	a.xmlStructured = true
	a.xmlTitleXML = rich.TitleXML
	a.xmlPropsXML = rich.PropertiesXML
	a.xmlPreLangs = rich.PreLangs
	a.xmlPreMetas = rich.PreMetas
	a.xmlExtras = rich.Extras
	a.xmlRaw = rich.Raw
	return true
}

func (a *app) xmlCurrentText() (string, error) {
	if a.xmlEditing && a.xmlStructured && a.xmlRich != nil {
		text, err := docxml.FromRichTextRaw(a.xmlRich.Text(), a.xmlTitleXML, a.xmlPropsXML, a.xmlPreLangs, a.xmlPreMetas, a.xmlRaw, a.xmlExtras)
		if err != nil {
			return "", err
		}
		if err := a.validateWrite(text); err != nil {
			return "", err
		}
		return text, nil
	}
	if a.xmlEditor == nil {
		return a.content, nil
	}
	text := a.xmlEditor.Buffer.String()
	if err := a.validateWrite(text); err != nil {
		return "", err
	}
	return text, nil
}

func (a *app) markDirty() {
	switch a.kind {
	case library.Markdown:
		a.markMarkdownDirty()
	case library.DocxXML:
		a.markXMLDirty()
	case library.DataTable:
		a.markDataTableDirty()
	}
}

func (a *app) markDataTableDirty() {
	if a.kind != library.DataTable || a.dt == nil || a.openPath == "" {
		return
	}
	a.scheduleSave()
}

func (a *app) markMarkdownDirty() {
	if a.kind != library.Markdown || a.openPath == "" {
		return
	}
	a.scheduleSave()
}

func (a *app) markXMLDirty() {
	if a.kind != library.DocxXML || !a.xmlEditing || a.openPath == "" {
		return
	}
	a.scheduleSave()
}

// scheduleSave marks the page dirty and waits for a pause in typing before
// serialising it. The serialisation is deferred to the timer: a million
// character markdown document must not be turned into one string on every
// keystroke. The version rises on each edit so an older write cannot apply
// itself over newer text.
func (a *app) scheduleSave() {
	a.dirty = true
	a.saveErr = ""
	a.saveVersion++
	version := a.saveVersion
	path := a.openPath
	if a.saveTimer != nil {
		a.saveTimer.Stop()
	}
	delay := time.Duration(a.prefs.AutoSaveMs) * time.Millisecond
	if delay <= 0 {
		delay = prefs.DefaultAutoSaveMs * time.Millisecond
	}
	a.saveTimer = time.AfterFunc(delay, func() {
		a.flushSave(version, path)
	})
}

// zoomBy steps the body-only zoom one 0.1 step up or down, clamped by the
// prefs normalizer; resetZoom returns it to 1.0. Both persist and raise the
// transient zoom hint, which fades after two seconds.
func (a *app) zoomBy(dir int) {
	if dir > 0 {
		a.prefs.BodyZoom = prefs.ZoomIn(a.prefs.BodyZoom)
	} else {
		a.prefs.BodyZoom = prefs.ZoomOut(a.prefs.BodyZoom)
	}
	a.commitAppearance()
	a.zoomHintUntil = time.Now().Add(2 * time.Second)
}

func (a *app) resetZoom() {
	a.prefs.BodyZoom = prefs.DefaultZoom
	a.commitAppearance()
	a.zoomHintUntil = time.Now().Add(2 * time.Second)
}

// srcInput chains the Vim source-editor hook with the editor-behavior
// hooks: smart punctuation replacement and the optional plain newline. The
// rich text editor has no per-key hook, so those switches apply to the
// source editors only (see docs/EDITING-OPTIONS.md).
func (a *app) srcInput(st *editor.State) func(ui.InputEvent) bool {
	return func(ev ui.InputEvent) bool {
		a.trackVimIME(ev)
		if a.vimSrcInput(ev) {
			return true
		}
		if ev.Kind == ui.InputText {
			if ev.Text == "/" && slashAtLineStart(st) {
				a.openPalette(paletteInsert)
				return true
			}
			if ev.Text == "`" && autoFenceCode(st) {
				a.fenceLangOpen = true
				a.fenceLangDraft = ""
				return true
			}
			if ev.Text == " " && autoFormatSpace(st) {
				return true
			}
		}
		if ev.Kind == ui.InputKeyDown && ev.Mods&ui.Cmd != 0 {
			switch ev.Key {
			case ui.KeyB:
				if wrapSelection(st, wrapMarkers["bold"]) {
					return true
				}
			case ui.KeyI:
				if wrapSelection(st, wrapMarkers["italic"]) {
					return true
				}
			}
		}
		if ev.Kind == ui.InputKeyDown && ev.Key == ui.KeyV && ev.Mods&ui.Cmd != 0 && a.pasteSourceHTML(st) {
			return true
		}
		if a.prefs.SmartPunctuation && ev.Kind == ui.InputText && a.replaceSmartPunct(st, ev.Text) {
			return true
		}
		if ev.Kind == ui.InputText && a.prefs.CJKSpacing && ev.Text != "" && a.insertCJKSpaced(st, ev.Text) {
			return true
		}
		if ev.Kind == ui.InputKeyDown && ev.Key == ui.KeyEnter {
			if a.prefs.AutoCalculate && a.calcSourceLine(st) {
				return true
			}
			if !a.prefs.CodeWrapIndent {
				st.Insert("\n")
				return true
			}
		}
		return false
	}
}

// replaceSmartPunct turns a second hyphen into an em dash and straight
// quotes into curly quotes at the caret. It reports whether it consumed the
// typed text; an unrecognized rune falls through to the editor untouched.
func (a *app) replaceSmartPunct(st *editor.State, text string) bool {
	if text == "" || utf8.RuneCountInString(text) != 1 {
		return false
	}
	caret := st.Cursor()
	prev := ""
	if caret > 0 {
		prev = st.Buffer.Slice(caret-1, caret)
	}
	switch text {
	case "-":
		if prev == "-" {
			st.Select(caret-1, caret)
			st.Insert("—")
			return true
		}
	case `"`:
		st.Insert(curlyQuote(prev, "“", "”"))
		return true
	case "'":
		if r, _ := utf8.DecodeLastRuneInString(prev); unicode.IsLetter(r) || unicode.IsDigit(r) {
			return false
		}
		st.Insert(curlyQuote(prev, "‘", "’"))
		return true
	}
	return false
}

// curlyQuote picks the opening quote when the caret follows whitespace or an
// opening bracket, and the closing quote otherwise.
func curlyQuote(prev, open, close string) string {
	if prev == "" || strings.ContainsAny(prev, " \t\n([{「【") {
		return open
	}
	return close
}

// pastePlainInto replaces the rich selection with the clipboard's plain text
// when the paste-as-plain preference is on. It reports whether it consumed
// the paste; ⌘⇧V (pasteAndMatchStyle) keeps its rich clipboard handling.
func (a *app) pastePlainInto(doc *richtext.Document) bool {
	if doc == nil || !a.prefs.PastePlainText {
		return false
	}
	data, err := mygo.Clipboard.Read(transfer.Text)
	if err != nil {
		return false
	}
	b, err := data.Read(transfer.Text)
	if err != nil || len(b) == 0 {
		return false
	}
	plain := strings.ReplaceAll(string(b), "\r\n", "\n")
	plain = strings.TrimSuffix(plain, "\n")
	if plain == "" {
		return false
	}
	doc.Edit(func(e *richtext.Edit) {
		anchor, caret := e.Selection()
		e.Replace(anchor, caret, richtext.NewText(plain))
	})
	a.markDirty()
	return true
}

// clipboardHTML returns the HTML representation on the clipboard, when the
// source copied something rich instead of plain text.
func clipboardHTML() string {
	b, err := mygo.Clipboard.ReadFormat(transfer.HTML)
	if err != nil || len(b) == 0 {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// pasteRichHTML parses clipboard HTML into the richtext model and replaces
// the selection with it. It reports whether it consumed the paste; an empty
// HTML payload falls through to the editor's own plain-text paste.
func (a *app) pasteRichHTML(doc *richtext.Document) bool {
	if doc == nil {
		return false
	}
	html := clipboardHTML()
	if html == "" {
		return false
	}
	parsed, _ := htmlpaste.Richtext(html)
	if parsed.String() == "" {
		return false
	}
	doc.Edit(func(e *richtext.Edit) {
		anchor, caret := e.Selection()
		e.Replace(anchor, caret, parsed)
	})
	a.markDirty()
	return true
}

// pasteSourceHTML converts clipboard HTML into the source editor's own
// language: DocxXML fragments for the XML source editor, Markdown for the
// Markdown source editor, and inserts the fragment at the caret.
func (a *app) pasteSourceHTML(st *editor.State) bool {
	h := clipboardHTML()
	if h == "" {
		return false
	}
	var frag string
	if st == a.xmlEditor {
		frag, _ = htmlpaste.DocxXML(h)
	} else {
		frag, _ = htmlpaste.Markdown(h)
	}
	frag = strings.TrimSpace(frag)
	if frag == "" {
		return false
	}
	st.Insert(frag)
	a.markDirty()
	return true
}

// zoomHintOverlay draws the transient body-zoom pill: it stays out of the
// layout, has no backdrop, and disappears two seconds after the last zoom
// shortcut or panel reset.
func (a *app) zoomHintOverlay(c *ui.Context) {
	if time.Now().After(a.zoomHintUntil) {
		return
	}
	ui.Overlay(c, func() {
		ui.Row(c).Absolute().Left(0).Top(0).WidthPercent(100).HeightPercent(100).
			Justify(ui.Center).AlignItems(ui.End).Children(func() {
			ui.Row(c).Padding(10, 14, 34, 10).Radius(8).Background(c.Theme().Surface).Children(func() {
				ui.Text(c, i18n.T("zoom.hint", map[string]any{"Zoom": int(math.Round(a.prefs.BodyZoom * 100))})).
					FontSize(12).TextColor(c.Theme().Text)
			})
		})
	})
}

func (a *app) flushSave(version int, path string) {
	if a.win != nil {
		a.win.Update(func() { a.flushSaveUI(version, path) })
		return
	}
	a.flushSaveUI(version, path)
}

func (a *app) flushSaveUI(version int, path string) {
	if version != a.saveVersion || path != a.openPath || !a.dirty {
		return
	}
	if a.checkExternalChange() {
		return
	}
	start := time.Now()
	text, err := a.saveText()
	if a.metrics {
		log.Printf("metrics: serialize %d chars in %v", len(text), time.Since(start))
	}
	if err != nil {
		a.saveErr = err.Error()
		return
	}
	go a.write(version, path, text)
}

func (a *app) write(version int, path, text string) {
	start := time.Now()
	err := a.validateWrite(text)
	if err != nil {
		a.saveDone(version, text, err)
		return
	}
	a.saveMu.Lock()
	a.snapshotBeforeWrite(path, text)
	err = writeFileAtomic(path, text)
	a.saveMu.Unlock()
	if err == nil {
		a.persistTableBackend()
	}
	if a.metrics {
		log.Printf("metrics: write %d chars in %v", len(text), time.Since(start))
	}
	a.saveDone(version, text, err)
}

// snapshotBeforeWrite keeps the on-disk content just before it is replaced.
// The read and the snapshot happen under saveMu so two saves cannot interleave
// a stale snapshot. A missing file or a snapshot failure only logs: history
// must never block saving a document.
func (a *app) snapshotBeforeWrite(path, text string) {
	if a.root == "" {
		return
	}
	rel, err := filepath.Rel(a.root, path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return
	}
	rel = filepath.ToSlash(rel)
	old, err := os.ReadFile(path)
	if err != nil {
		return
	}
	if string(old) == text {
		return
	}
	if a.snapshotTooSoon(rel) {
		return
	}
	if _, err := (safety.Store{Root: a.root}).SnapshotPolicy(rel, old, a.snapshotPolicy()); err != nil {
		log.Printf("snapshot %s: %v", rel, err)
	}
}

// recordDiskSig remembers the size and modification time of the open CSV
// so an edit made outside Gedit can be noticed on the next save.
func (a *app) recordDiskSig(path string) {
	info, err := os.Stat(path)
	if err != nil {
		a.dtSize, a.dtModTime = 0, time.Time{}
		return
	}
	a.dtSize, a.dtModTime = info.Size(), info.ModTime()
}

// checkExternalChange reloads the CSV from disk when it changed outside
// Gedit: the CSV stays the source of truth, so on conflict the on-disk
// content wins and pending in-memory edits are dropped. It reports whether
// it reloaded.
func (a *app) checkExternalChange() bool {
	if a.kind != library.DataTable || a.openPath == "" || a.dt == nil {
		return false
	}
	info, err := os.Stat(a.openPath)
	if err != nil {
		return false
	}
	if info.ModTime().Equal(a.dtModTime) && info.Size() == a.dtSize {
		return false
	}
	if t, err := datatable.Open(a.root, a.rel); err == nil {
		a.dt = t
		a.dirty = false
		if a.saveTimer != nil {
			a.saveTimer.Stop()
		}
		a.dtSortCol = t.DefaultSortColumn()
		a.dtSortDesc = t.DefaultSortDesc()
		a.initDtViewState(t)
		a.dtEditRow, a.dtEditCol = -1, -1
		a.dtSelRow, a.dtSelCol = -1, -1
		a.dtEditDraft, a.dtEditErr = "", ""
		a.dtReloadNote = i18n.T("app.dtReloaded")
		if s, serr := t.SerializeCSV(); serr == nil {
			a.content = s
		}
	}
	a.recordDiskSig(a.openPath)
	return true
}

// validateWrite keeps a broken DocxXML source out of the library. An
// empty page is allowed: it is a page being written.
func (a *app) validateWrite(text string) error {
	if a.kind != library.DocxXML {
		return nil
	}
	if strings.TrimSpace(text) == "" {
		return nil
	}
	if _, err := docxml.Parse(text); err != nil {
		return fmt.Errorf("XML 语法错误：%w", err)
	}
	return nil
}

func (a *app) saveDone(version int, text string, err error) {
	update := func() {
		if version != a.saveVersion {
			return
		}
		if err != nil {
			a.saveErr = err.Error()
			return
		}
		a.applySaved(text)
	}
	if a.win != nil {
		a.win.Update(update)
	} else {
		update()
	}
}

func (a *app) applySaved(text string) {
	a.dirty = false
	a.savedAt = time.Now()
	a.saveErr = ""
	a.content = text
	a.status = fmt.Sprintf("%s · %s", a.kind.String(), sizeText(int64(len(text))))
	switch a.kind {
	case library.Markdown:
		if a.mdCodeEditing {
			if a.mdEditor != nil {
				a.mdEditor.Buffer.MarkSaved()
			}
		} else if a.mdEditor != nil {
			a.mdEditor.Buffer.Reset(text)
			a.mdSeen = a.mdEditor.Buffer.Version()
		}
		if a.mdSource || a.mdCodeEditing {
			a.shown = text
		}
	case library.DocxXML:
		if a.xmlStructured && a.xmlRich != nil {
			if a.xmlEditor != nil {
				a.xmlEditor.Buffer.Reset(text)
				a.xmlSeen = a.xmlEditor.Buffer.Version()
			}
		} else if a.xmlEditor != nil {
			a.xmlEditor.Buffer.MarkSaved()
		}
		a.refreshXML(text)
		if !a.xmlStructured {
			a.buildRichXML(text)
		}
	case library.DataTable:
		a.recordDiskSig(a.openPath)
		a.dtReloadNote = ""
	}
}

func (a *app) refreshXML(text string) {
	doc, err := docxml.ToMarkdown(text)
	if err != nil {
		a.err = i18n.T("app.xmlParseFailed", map[string]any{"Error": err.Error()})
		a.shown = text
		return
	}
	a.err = ""
	a.title = firstNonEmpty(doc.Title, a.title)
	a.shown = doc.Markdown
}

func (a *app) saveText() (string, error) {
	switch a.kind {
	case library.Markdown:
		if a.mdCodeEditing {
			if a.mdEditor == nil {
				return "", fmt.Errorf("Markdown 源码编辑器未就绪")
			}
			return a.mdEditor.Buffer.String(), nil
		}
		return a.outputMarkdown(), nil
	case library.DocxXML:
		text, err := a.xmlCurrentText()
		if err != nil {
			return "", err
		}
		return comment.InjectXML(text, a.commentThreads)
	case library.DataTable:
		if a.dt == nil {
			return "", fmt.Errorf("数据表未就绪")
		}
		return a.dt.SerializeCSV()
	default:
		return "", fmt.Errorf("此文件不支持编辑")
	}
}

// saveNow writes at once, as before switching pages or leaving the
// editor. It reports whether the page may be left: a broken XML source
// or a failed write keeps it open.
func (a *app) saveNow() bool {
	if a.openPath == "" || !a.dirty {
		return true
	}
	if a.checkExternalChange() {
		return true
	}
	text, err := a.saveText()
	if err != nil {
		a.saveErr = err.Error()
		return false
	}
	if a.saveTimer != nil {
		a.saveTimer.Stop()
	}
	a.saveVersion++
	a.saveMu.Lock()
	a.snapshotBeforeWrite(a.openPath, text)
	err = writeFileAtomic(a.openPath, text)
	a.saveMu.Unlock()
	if err != nil {
		a.saveErr = err.Error()
		return false
	}
	a.persistTableBackend()
	a.applySaved(text)
	return true
}

// persistTableBackend hands a just-saved data table to its configured row
// backend. The CSV backend is a no-op here: the CSV was written by the
// generic saver and the metadata by SaveMeta.
func (a *app) persistTableBackend() {
	if a.kind == library.DataTable && a.dt != nil && a.rel != "" {
		_ = datatable.PersistBackend(a.root, a.rel, a.dt)
	}
}

// openVersions lists the snapshots of the current document in an app modal.
func (a *app) openVersions() {
	if a.rel == "" {
		return
	}
	items, err := (safety.Store{Root: a.root}).Versions(a.rel)
	if err != nil {
		a.opErr = i18n.T("app.historyLoadFailed", map[string]any{"Error": err.Error()})
		return
	}
	a.versionItems = items
	a.versionPreview = ""
	a.versionPreviewTitle = ""
	a.versionTarget = safety.Version{}
	a.versionAsk = false
	a.versionsOpen = true
}

// previewVersion reads one snapshot into the read-only overlay preview.
func (a *app) previewVersion(v safety.Version) {
	data, err := (safety.Store{Root: a.root}).Read(v)
	if err != nil {
		a.opErr = i18n.T("app.snapshotReadFailed", map[string]any{"Error": err.Error()})
		return
	}
	a.versionPreview = string(data)
	a.versionPreviewTitle = v.At.Local().Format("2006-01-02 15:04:05")
}

// confirmRestoreVersion asks once before overwriting the current document,
// then restores the snapshot through restoreVersion.
func (a *app) confirmRestoreVersion(v safety.Version) {
	a.versionTarget = v
	a.versionAsk = true
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Type:               mygo.MessageQuestion,
		Title:              i18n.T("versions.restoreTitle"),
		Message:            i18n.T("app.restoreConfirmMessage"),
		Buttons:            []string{i18n.T("ext.cancel"), i18n.T("tr.restore")},
		DestructiveButtons: []int{1},
		DefaultButton:      0,
		CancelButton:       0,
	})
	a.versionAsk = false
	if err != nil {
		a.opErr = i18n.T("app.confirmFailed", map[string]any{"Error": err.Error()})
		return
	}
	if res.Button != 1 {
		return
	}
	a.restoreVersion(v)
}

// confirmDeleteVersion asks once before permanently removing a snapshot,
// then deletes it through deleteVersion.
func (a *app) confirmDeleteVersion(v safety.Version) {
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Type:               mygo.MessageQuestion,
		Title:              i18n.T("versions.deleteTitle"),
		Message:            i18n.T("versions.deleteConfirm"),
		Buttons:            []string{i18n.T("ext.cancel"), i18n.T("versions.delete")},
		DestructiveButtons: []int{1},
		DefaultButton:      0,
		CancelButton:       0,
	})
	if err != nil {
		a.opErr = i18n.T("app.confirmFailed", map[string]any{"Error": err.Error()})
		return
	}
	if res.Button == 1 {
		a.deleteVersion(v)
	}
}

// restoreVersion snapshots the current content, writes the snapshot back to
// the open document, and reloads the page so every editor reflects it.
func (a *app) restoreVersion(v safety.Version) {
	// Unsaved edits are part of "the current content" too: save them
	// first so the snapshot below keeps them, not just what is on disk.
	if !a.saveNow() {
		a.opErr = i18n.T("app.restoreSaveFailed")
		return
	}
	data, err := (safety.Store{Root: a.root}).Read(v)
	if err != nil {
		a.opErr = i18n.T("app.snapshotReadFailed", map[string]any{"Error": err.Error()})
		return
	}
	if old, err := os.ReadFile(a.openPath); err == nil && string(old) != string(data) {
		if _, err := (safety.Store{Root: a.root}).SnapshotPolicy(a.rel, old, a.snapshotPolicy()); err != nil {
			log.Printf("snapshot before restore %s: %v", a.rel, err)
		}
	}
	if err := writeFileAtomic(a.openPath, string(data)); err != nil {
		a.opErr = i18n.T("app.restoreFailed", map[string]any{"Error": err.Error()})
		return
	}
	if a.saveTimer != nil {
		a.saveTimer.Stop()
	}
	a.dirty = false
	a.versionsOpen = false
	a.versionAsk = false
	a.versionPreview = ""
	a.versionPreviewTitle = ""
	f, ok := a.fileAt(a.openPath)
	if ok {
		// open() early-returns when the path already matches; clear it so
		// the restored file is read back from disk.
		a.openPath = ""
		a.open(f)
	} else {
		a.reload("")
	}
	a.status = i18n.T("versions.restored", map[string]any{"Time": v.At.Local().Format("2006-01-02 15:04:05")})
}

// deleteVersion permanently removes one snapshot from history. The document
// itself and the other snapshots stay untouched; the versions modal refreshes.
func (a *app) deleteVersion(v safety.Version) {
	if err := (safety.Store{Root: a.root}).Delete(a.rel, v); err != nil {
		a.opErr = i18n.T("hk.deleteFailed", map[string]any{"Error": err.Error()})
		return
	}
	a.openVersions()
}

// versionPreviewOverlay shows one snapshot read-only; a click on the dimmed
// backdrop or Escape closes it.
func (a *app) versionPreviewOverlay(c *ui.Context) {
	ui.Overlay(c, func() {
		backdrop := ui.Row(c).Absolute().Left(0).Top(0).WidthPercent(100).HeightPercent(100).
			Background(ui.RGBA(0, 0, 0, 0.55))
		if backdrop.Clicked() {
			a.versionPreview = ""
			a.versionPreviewTitle = ""
		}
		ui.Row(c).Absolute().Left(0).Top(0).WidthPercent(100).HeightPercent(100).
			Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Column(c).WidthPercent(90).MaxWidth(800).HeightPercent(80).Gap(12).Children(func() {
				ui.Row(c).WidthPercent(100).Justify(ui.SpaceBetween).Children(func() {
					ui.Text(c, a.versionPreviewTitle).FontSize(15).Bold()
					if ui.Button(c, i18n.T("ac.close")).Clicked() {
						a.versionPreview = ""
						a.versionPreviewTitle = ""
					}
				})
				ui.Scroll(c).Grow(1).Children(func() {
					ui.Text(c, a.versionPreview).Font("monospace").FontSize(12).LineHeight(1.5).Selectable()
				})
			})
		})
	})
}

// versionsModal lists the retained snapshots of the current document, each
// with a read-only preview and a restore action.
func (a *app) versionsModal(c *ui.Context) {
	if !a.versionsOpen {
		return
	}
	ui.Modal(c, &a.versionsOpen, func() {
		ui.Column(c).Width(480).Gap(10).Children(func() {
			ui.Text(c, i18n.T("versions.title")).FontSize(15).Bold()
			if len(a.versionItems) == 0 {
				ui.Text(c, i18n.T("versions.empty")).FontSize(12).TextColor(c.Theme().TextMuted)
			} else {
				ui.Scroll(c).Height(320).Children(func() {
					for _, v := range a.versionItems {
						v := v
						ui.Row(c).WidthPercent(100).Padding(8, 8).Gap(10).Radius(6).Children(func() {
							ui.Column(c).Grow(1).Gap(1).Children(func() {
								label := v.At.Local().Format("2006-01-02 15:04:05")
								if v.Name != "" {
									label = v.Name + " · " + label
								}
								ui.Text(c, label).FontSize(12.5).MaxLines(1)
								ui.Text(c, sizeText(v.Size)).FontSize(10.5).TextColor(c.Theme().TextMuted)
							})
							if ui.Button(c, i18n.T("versions.view")).Clicked() {
								a.previewVersion(v)
							}
							if ui.Button(c, i18n.T("versions.rename")).Clicked() {
								a.versionNameTarget = v
								a.versionName = v.Name
								a.versionNameOpen = true
							}
							if ui.Button(c, i18n.T("versions.saveAs")).Clicked() {
								a.saveVersionAs(v)
							}
							if ui.Button(c, i18n.T("versions.delete")).Clicked() {
								a.confirmDeleteVersion(v)
							}
							if ui.Button(c, i18n.T("tr.restore")).Clicked() {
								a.confirmRestoreVersion(v)
							}
						})
					}
				})
			}
			ui.Row(c).WidthPercent(100).Justify(ui.End).Children(func() {
				if ui.Button(c, i18n.T("ac.close")).Clicked() {
					a.versionsOpen = false
				}
			})
		})
	})
}

// writeFileAtomic writes beside the file and renames it into place, so a
// crash leaves either the old page or the new one, never half of either.
func writeFileAtomic(path, text string) error {
	return safety.WriteFileAtomic(path, []byte(text))
}

func sizeText(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}

func quietTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = ui.Hex("#f5f5f5")
	t.Surface = ui.Hex("#ffffff")
	t.SurfaceHover = ui.Hex("#ededed")
	t.SurfacePressed = ui.Hex("#e5e5e5")
	t.Border = ui.Hex("#e5e5e5")
	t.Text = ui.Hex("#0a0a0a")
	t.TextMuted = ui.Hex("#5f5f5f")
	t.Accent = ui.Hex("#171717")
	t.AccentHover = ui.Hex("#262626")
	t.AccentPressed = ui.Hex("#404040")
	t.AccentText = ui.Hex("#ffffff")
	t.Selection = ui.RGBA(23, 23, 23, 0.18)
	t.Focus = ui.RGBA(23, 23, 23, 0.35)
	t.Radius = 8
	t.Spacing = 4
	t.FocusRingWidth = 1
	t.FocusRingOffset = 2
	return t
}

func (a *app) view(c *ui.Context) {
	if a.metrics && !a.firstDraw {
		a.firstDraw = true
		log.Printf("metrics: first frame %s", time.Since(a.bootAt))
	}
	a.syncAppearance()
	a.syncVim()
	c.SetTheme(a.theme)
	t := c.Theme()
	if c.Shortcut(ui.Cmd, ui.KeyF) {
		a.toggleFind()
	}
	if c.Shortcut(0, ui.KeyF2) {
		a.openSpellMenu()
	}
	if a.dt != nil {
		a.dtHandleKeys(c)
	}
	if c.Shortcut(ui.Cmd, ui.KeyZ) {
		a.requestUndo()
	}
	if c.Shortcut(ui.Cmd, ui.KeyEqual) {
		a.zoomBy(1)
	}
	if c.Shortcut(ui.Cmd, ui.KeyMinus) {
		a.zoomBy(-1)
	}
	if c.Shortcut(ui.Cmd, ui.Key0) {
		a.resetZoom()
	}
	if !c.FocusTakesText() {
		switch {
		case c.Shortcut(ui.Cmd, ui.KeyBackslash):
			a.toggleSplit()
		case c.Shortcut(ui.Cmd, ui.Key1):
			a.focusPane(0)
		case c.Shortcut(ui.Cmd, ui.Key2):
			a.focusPane(1)
		case c.Shortcut(ui.Cmd, ui.KeyN):
			a.openNewWindow("")
		case c.Shortcut(ui.Cmd|ui.Shift, ui.KeyN):
			a.toggleQuickNote()
		}
	}
	if c.Shortcut(0, ui.KeyEscape) {
		switch {
		case a.quickNoteOpen:
			a.quickNoteOpen = false
		case a.viewerOpen:
			a.viewerOpen = false
		case a.versionPreview != "":
			a.versionPreview = ""
			a.versionPreviewTitle = ""
		case a.agent.open:
			a.agent.open = false
		case a.focus:
			a.focus = false
		case a.galleryOpen:
			a.galleryOpen = false
		}
	}

	// The gallery owns the whole window while open; it keeps the command
	// palette reachable but hides the editor, sidebar and toolbars behind it.
	if a.galleryOpen {
		a.galleryView(c)
		a.paletteOverlay(c)
		return
	}

	root := ui.Column(c).Fill().Background(t.Background)
	if i18n.IsRTL(i18n.Active()) {
		root = root.Direction(ui.RightToLeft)
	}
	root.Children(func() {
		if a.focus {
			a.focusHeader(c)
			a.readingPaneBody(c)
			return
		}
		a.topbar(c)
		a.mainSplit(c)
	})
	if a.viewerOpen {
		a.imageViewer(c)
	}
	if a.versionPreview != "" {
		a.versionPreviewOverlay(c)
	}
	a.dialogs(c)
	a.paletteOverlay(c)
	a.spellOverlay(c)
	a.emojiOverlay(c)
	a.fenceLangOverlay(c)
	a.zoomHintOverlay(c)
	if a.quickNoteOpen {
		a.quickNoteOverlay(c)
	}
	if a.attachOpen {
		a.attachOverlay(c)
	}
}

// requestUndo routes ⌘Z: the active rich editor keeps its own undo history,
// so its own document undoes first and the file-operation stack is left
// alone; only when no rich editor is focused does the shortcut undo the last
// file operation. It reports whether a rich editor consumed the shortcut.
func (a *app) requestUndo() bool {
	if d := a.activeRichDoc(); d != nil {
		d.Undo()
		// Undo rewrites the buffer only: without this the revert never
		// reaches disk, and closing the window puts the undone text back.
		a.markDirty()
		return true
	}
	if a.canUndoFileOp() {
		a.undoLastFileOp()
	}
	return false
}

// canUndoFileOp reports whether ⌘Z should undo the last file operation. It
// stays out of the way while a rich editor or a source editor has the focus,
// or while an app modal is open; there the shortcut belongs to the editor.
func (a *app) canUndoFileOp() bool {
	if a.activeRichDoc() != nil || a.mdCodeEditing || a.xmlSource {
		return false
	}
	if a.xmlEditing && !a.xmlStructured {
		return false
	}
	return !a.anyModalOpen()
}

func (a *app) anyModalOpen() bool {
	return a.renameOpen || a.deleteOpen || a.purgeOpen || a.versionsOpen || a.versionAsk ||
		a.propsOpen || a.commentDeleteOpen
}

// focusHeader is the slim header focus mode keeps: the title and the exit
// button only; the sidebar, outline and editing controls stay hidden.
func (a *app) focusHeader(c *ui.Context) {
	ui.Row(c).Height(56).Padding(0, 24).Gap(10).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			title := a.title
			if title == "" {
				title = "Gedit"
			}
			ui.Text(c, title).FontSize(16).Bold().MaxLines(1)
		})
		if ui.Button(c, i18n.T("app.exitFocus")).Clicked() {
			a.focus = false
		}
	})
}

func (a *app) topbar(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Height(56).PaddingX(16).Gap(10).Children(func() {
		ui.Column(c).Gap(2).Children(func() {
			ui.Text(c, "Gedit").FontSize(14).Bold()
			ui.Text(c, a.root).FontSize(11).TextColor(t.TextMuted).MaxLines(1)
		})
		ui.Row(c).Grow(1)
		if a.err != "" {
			ui.Text(c, a.err).FontSize(11.5).TextColor(t.Danger).MaxLines(2).MaxWidth(280)
		}
		a.importMenu(c)
		tools := ui.Button(c, i18n.T("app.menuTools"))
		if tools.Clicked() {
			a.toolsOpen = !a.toolsOpen
		}
		ui.Popover(c, tools, &a.toolsOpen, func() {
			ui.Column(c).Padding(8).Gap(4).Children(func() {
				if ui.Button(c, i18n.T("app.tools.openExternal")).Clicked() {
					a.toolsOpen = false
					a.pickExternalFile()
				}
				if ui.Button(c, i18n.T("app.tools.cleanAttachments")).Clicked() {
					a.toolsOpen = false
					a.openAttachClean()
				}
			})
		})
		if ui.Button(c, i18n.T("app.menuOpenFolder")).Clicked() {
			a.pickFolder()
		}
		if ui.Button(c, i18n.T("ac.refresh")).Clicked() {
			a.reload(a.query)
		}
		if ui.Button(c, i18n.T("app.menuAgent")).Clicked() {
			a.agent.open = !a.agent.open
		}
		appearance := ui.Button(c, i18n.T("app.menuAppearance"))
		if appearance.Clicked() {
			a.appearanceOpen = !a.appearanceOpen
		}
		ui.Popover(c, appearance, &a.appearanceOpen, func() {
			a.appearancePanel(c)
		})
		a.featuresMenu(c)
	})
}

func (a *app) pickFolder() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:       i18n.T("app.openFolderTitle"),
		DefaultPath: a.root,
		ButtonLabel: i18n.T("app.openButton"),
		Directory:   true,
	})
	if err != nil {
		a.err = err.Error()
		return
	}
	if len(paths) == 0 {
		return
	}
	a.switchLibrary(paths[0])
}

// exportHTML writes the current document to a standalone HTML file chosen in
// the save panel. Cancelling the panel leaves the library untouched.
func (a *app) exportHTML() {
	if a.rel != "" {
		a.exportFile(a.rel)
	}
}

func (a *app) exportFile(rel string) {
	if rel == "" {
		return
	}
	def := filepath.Join(a.root, strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))+".html")
	out, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: i18n.T("app.exportHTMLTitle"), DefaultPath: def})
	if err != nil {
		a.opErr = i18n.T("dp.exportFailed", map[string]any{"Error": err.Error()})
		return
	}
	if out == "" {
		return
	}
	if err := export.ExportHTML(a.root, rel, out); err != nil {
		a.opErr = i18n.T("dp.exportFailed", map[string]any{"Error": err.Error()})
		return
	}
	a.status = i18n.T("app.exportedHTML")
}

func (a *app) sidebarView(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Background).Padding(8, 14, 8, 14).Gap(8).Children(func() {
		a.dropRel = ""
		a.librarySelector(c)
		search := ui.SearchField(c, &a.query).Label(i18n.T("app.searchLabel")).Placeholder(i18n.T("app.searchLabel"))
		if search.Changed() {
			a.queryChanged()
		}
		if search.Submitted() {
			a.openFirstSearchHit()
		}
		ui.Row(c).PaddingX(0).Children(func() {
			count := i18n.T("app.countDocs", map[string]any{"Count": a.fileCount})
			if a.searching() {
				count = i18n.T("app.countResults", map[string]any{"Count": len(a.searchHits)})
			}
			ui.Text(c, count).FontSize(11).TextColor(t.TextMuted).Grow(1)
			re := ui.Button(c, ".*").Label(i18n.T("app.searchRegex")).Tooltip(i18n.T("app.searchRegex")).FontSize(11).Width(24).Height(22).Padding(0, 0)
			if a.searchRegex {
				re.Background(rowSelected(t))
			}
			if re.Clicked() {
				a.toggleSearchRegex()
			}
			py := ui.Button(c, "拼").Label(i18n.T("app.searchPinyin")).Tooltip(i18n.T("app.searchPinyin")).FontSize(11).Width(24).Height(22).Padding(0, 0)
			if a.searchPinyin {
				py.Background(rowSelected(t))
			}
			if py.Clicked() {
				a.toggleSearchPinyin()
			}
			if a.canUndoMove() {
				if ub := ui.Button(c, i18n.T("drag.undoMove")).Label(i18n.T("drag.undoMove")).FontSize(11).Height(22).Padding(6, 0); ub.Clicked() {
					a.undoLastFileOp()
				}
			}
			add := ui.Button(c, "＋").Label(i18n.T("app.newDoc")).Tooltip(i18n.T("app.newDoc")).FontSize(13).Width(24).Height(22).Padding(0, 0)
			add.PopoverMenuButton(a.newMenu)
		})
		if a.searchErr != "" {
			ui.Text(c, a.searchErr).FontSize(10.5).TextColor(t.Danger).MaxLines(2)
		}
		if a.opErr != "" {
			ui.Text(c, a.opErr).FontSize(10.5).TextColor(t.Danger).MaxLines(2)
		}
		if a.searching() {
			a.searchSidebar(c)
		} else if len(a.rows) == 0 {
			components.EmptyState(c, components.EmptyStateOptions{
				Title:  i18n.T("app.emptyFolderTitle"),
				Detail: i18n.T("app.emptyFolderDetail"),
			})
		} else {
			rows := a.rows
			a.setupListDrag()
			a.list.Selected = &a.selected
			a.list.Key = func(i int) any { return rows[i].key() }
			a.list.Label = func(i int) string { return rows[i].title() }
			target := ui.Column(c).Grow(1)
			target.Children(func() {
				list := ui.List(c, &a.list, len(rows), func(i int) {
					a.treeRow(c, rows[i], i)
				}).Grow(1)
				if list.Changed() {
					a.openSelected()
				}
			})
			if v, ok := ui.Drop[dragDoc](target); ok {
				a.moveDocTo(v, a.root, "")
			}
			if v, ok := ui.Drop[dragFolder](target); ok {
				a.moveFolderTo(v, a.root, "")
			}
		}
		a.trashFooter(c)
	})
}

func (a *app) trashFooter(c *ui.Context) {
	t := c.Theme()
	row := ui.Row(c).Height(30).Padding(6, 6).Gap(6).Radius(6).WidthPercent(100)
	if a.trashOpen {
		row.Background(rowSelected(t))
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	if row.Clicked() {
		a.openTrash()
	}
	row.Children(func() {
		ui.Row(c).Width(20).Height(20).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconTrash).FontSize(14.5).TextColor(t.TextMuted)
		})
		ui.Text(c, i18n.T("app.trashLabel")).FontSize(12.5).Grow(1)
		if len(a.trashItems) > 0 {
			ui.Text(c, fmt.Sprintf("%d", len(a.trashItems))).FontSize(10.5).TextColor(t.TextMuted)
		}
	})
}

func (a *app) treeRow(c *ui.Context, r treeRow, i int) {
	t := c.Theme()
	if r.header != "" {
		ui.Row(c).Height(24).PaddingLeft(6).Children(func() {
			ui.Text(c, r.header).FontSize(10.5).Bold().TextColor(t.TextMuted)
		})
		return
	}
	row := ui.Row(c).
		Height(30).
		PaddingLeft(6.0 + float32(r.depth)*14.0).
		PaddingRight(6).
		Gap(6).
		Radius(6).
		WidthPercent(100)
	switch {
	case i == a.selected:
		row.Background(rowSelected(t))
	case r.node.dir && a.dropMatches(r.node) && a.dropReject:
		row.Background(t.Danger)
	case r.node.dir && a.dropMatches(r.node):
		row.Background(t.SurfaceHover)
	case row.Hovered():
		row.Background(t.SurfaceHover)
	}
	if row.RowClicked() {
		a.selected = i
		if r.node.dir {
			a.toggleFolder(r.node.rel)
			a.openFolder(r.node.rel)
		} else if a.hasChildDoc(r.node.file.Path) {
			a.toggleDocChildren(r.node.file.Path)
		} else {
			a.openRow(r)
		}
	}
	if r.node.dir {
		a.dropFolderRow(row, r.node)
	} else {
		a.dropDocRow(row)
	}
	row.ContextMenu(func(m *ui.Menu) { a.fileMenu(m, r.node) })
	row.Children(func() {
		box := ui.Row(c).Width(20).Height(20).AlignItems(ui.Center).Gap(1)
		if r.node.dir {
			open := a.expanded[r.node.rel] || a.query != ""
			if r.node.hasChildren() {
				rotate := float32(0)
				if open {
					rotate = 90
				}
				box.Children(func() {
					ui.Icon(c, iconChevron).FontSize(9).TextColor(t.TextMuted).Rotate(rotate)
					ui.Icon(c, iconFolder).FontSize(14.5).TextColor(t.TextMuted)
				})
			} else {
				box.Children(func() {
					ui.Icon(c, iconFolder).FontSize(14.5).TextColor(t.TextMuted)
				})
			}
		} else if r.pinned {
			box.Children(func() {
				ui.Icon(c, iconPin).FontSize(14.5).TextColor(t.TextMuted)
			})
		} else if a.hasChildDoc(r.node.file.Path) {
			open := a.docExpanded[r.node.file.Path]
			rotate := float32(0)
			if open {
				rotate = 90
			}
			box.Children(func() {
				ui.Icon(c, iconChevron).FontSize(9).TextColor(t.TextMuted).Rotate(rotate)
				ui.Icon(c, iconDoc).FontSize(14.5).TextColor(t.TextMuted)
			})
		} else {
			icon := iconDoc
			if r.node.file.Kind == library.DataTable {
				icon = iconTable
			}
			box.Children(func() {
				ui.Icon(c, icon).FontSize(14.5).TextColor(t.TextMuted)
			})
		}
		ui.Text(c, r.title()).FontSize(12.5).MaxLines(1).Grow(1)
		if !r.node.dir && r.node.file.Kind == library.Unsupported {
			ui.Text(c, i18n.T("app.docUnsupported")).FontSize(9.5).TextColor(t.TextMuted)
		}
		if i == a.selected || row.Hovered() {
			more := ui.Button(c, "⋯").Label(i18n.T("app.more")).Tooltip(i18n.T("app.more")).FontSize(12).Width(22).Height(22).Padding(0, 0)
			more.PopoverMenuButton(func(m *ui.Menu) { a.fileMenu(m, r.node) })
		}
	})
}

func (a *app) readingPane(c *ui.Context) {
	if a.commentOpen && !a.focus && !a.trashOpen && a.openPath != "" && (a.kind == library.Markdown || a.kind == library.DocxXML) {
		ui.Split(c, &a.commentWidth, func() {
			a.readingPaneBody(c)
		}, func() {
			a.commentPanel(c)
		}).SplitSecond().SplitGap(0).SplitReset(280).SplitLimits(ui.SplitLimits{
			FirstMin: 430, SecondMin: 220, SecondMax: 360,
		}).Fill()
		return
	}
	if a.outlinePaneVisible() && !a.focus && !a.trashOpen && a.openPath != "" && (a.kind == library.Markdown || a.kind == library.DocxXML) {
		body := func() { a.readingPaneBody(c) }
		pane := func() { a.outlinePane(c) }
		if a.prefs.OutlineSide == "left" {
			ui.Split(c, &a.outlineWidth, pane, body).SplitSecond().SplitGap(0).SplitReset(230).SplitLimits(ui.SplitLimits{
				FirstMin: 180, SecondMin: 430, SecondMax: 1200,
			}).Fill()
		} else {
			ui.Split(c, &a.outlineWidth, body, pane).SplitSecond().SplitGap(0).SplitReset(230).SplitLimits(ui.SplitLimits{
				FirstMin: 430, SecondMin: 180, SecondMax: 340,
			}).Fill()
		}
		return
	}
	a.readingPaneBody(c)
}

// readingPaneBody lays out the primary pane, and when the split is on,
// wraps it and the second pane in a draggable divider. The divider's share
// is a percentage kept on splitRatio and persisted to the session.
func (a *app) readingPaneBody(c *ui.Context) {
	if a.splitOn {
		a.clampRatio()
		first := func() { a.readingPanePrimary(c) }
		second := func() { a.paneView(c, &a.splitPane, paneSplit) }
		if a.splitVertical {
			ui.SplitVerticalPercent(c, &a.splitRatio, first, second).SplitGap(0).Fill()
		} else {
			ui.SplitPercent(c, &a.splitRatio, first, second).SplitGap(0).Fill()
		}
		return
	}
	a.readingPanePrimary(c)
}

func (a *app) readingPanePrimary(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Surface).Shadow(-1, 0, 12, 0, ui.RGBA(0, 0, 0, 0.06)).Children(func() {
		if a.trashOpen {
			a.trashHeader(c)
			a.trashPane(c)
			return
		}
		if a.folderOpen {
			a.folderPage(c)
			return
		}
		if !a.focus {
			a.documentHeader(c)
			a.spellBar(c)
			a.vimCmdRow(c)
			if a.openPath != "" && len(a.tabs) > 1 {
				a.tabBar(c)
			}
		}
		if a.openPath == "" {
			a.emptyPane(c)
			return
		}
		switch a.kind {
		case library.DataTable:
			a.datatableView(c)
			return
		case library.HTML:
			a.htmlView(c)
			return
		case library.Markdown:
			a.renderCover(c)
			if a.editing {
				a.markdownEditor(c)
				return
			}
			if a.mdCodeEditing || a.mdSource {
				a.markdownSourceView(c, a.mdCodeEditing)
				return
			}
			if a.rt != nil && (len(a.shown) > largeMarkdown || a.hasRichImages()) {
				a.markdownLargeReader(c)
				return
			}
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Row(c).WidthPercent(100).Justify(ui.Center).Children(func() {
					ui.Column(c).WidthPercent(100).MaxWidth(a.contentMax(800)).Padding(42, 52).Gap(14).Children(func() {
						before, after, found := splitTOC(a.shown)
						a.markdownColumn(c, before)
						if found {
							a.tocBlock(c)
						}
						a.markdownColumn(c, after)
						a.childPages(c)
					})
				})
			})
		case library.DocxXML:
			if a.xmlEditing {
				if a.xmlStructured && a.xmlRich != nil {
					a.docxRichEditor(c)
				} else {
					a.docxEditorView(c)
				}
				return
			}
			if a.xmlSource {
				ui.Scroll(c).Grow(1).Children(func() {
					ui.Row(c).WidthPercent(100).Justify(ui.Center).Children(func() {
						ui.Column(c).WidthPercent(100).MaxWidth(a.contentMax(900)).Padding(28, 42).Gap(14).Children(func() {
							ui.Row(c).Padding(10, 12).Radius(6).Background(bannerColor(t)).Children(func() {
								ui.Text(c, i18n.T("app.xmlSourceHint")).FontSize(12).TextColor(t.TextMuted)
							})
							ui.Text(c, a.content).Font("monospace").FontSize(12).LineHeight(1.5).Selectable()
						})
					})
				})
				return
			}
			if len(a.shown) > largeMarkdown && a.xmlRich != nil {
				a.docxRichReader(c)
				return
			}
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Row(c).WidthPercent(100).Justify(ui.Center).Children(func() {
					ui.Column(c).WidthPercent(100).MaxWidth(a.contentMax(800)).Padding(42, 52).Children(func() {
						if a.err != "" {
							ui.Row(c).Padding(10, 12).Radius(6).Background(semDangerTint(t)).Children(func() {
								ui.Text(c, a.err).FontSize(12).TextColor(semDanger(t))
							})
						}
						before, after, found := splitTOC(a.shown)
						if !found && strings.Contains(a.content, "<toc") {
							// DocxXML keeps its <toc/> placeholder in the
							// converted Markdown; the app substitutes the real
							// outline block after the body instead.
							found = true
						}
						a.markdownColumn(c, before)
						if found {
							a.tocBlock(c)
						}
						a.markdownColumn(c, after)
						a.childPages(c)
					})
				})
			})
		default:
			a.emptyPane(c)
		}
	})
}

func (a *app) docxRichReader(c *ui.Context) {
	a.checkReminders()
	ui.Column(c).Grow(1).Children(func() {
		ui.Row(c).Grow(1).WidthPercent(100).Justify(ui.Center).Children(func() {
			ui.Column(c).WidthPercent(100).MaxWidth(a.contentMax(800)).Fill().Padding(42, 52).Gap(10).Children(func() {
				a.tocFallbackNote(c)
				richtext.EditorBase(c, a.xmlRich, richtext.EditorOptions{
					Theme:    a.rtTheme,
					Font:     a.editorFont(),
					ReadOnly: true,
					Label:    "DocxXML 正文",
					OnLink:   a.openDocLinkURL,
				}).Fill()
				a.childPages(c)
			})
		})
	})
}

func (a *app) docxRichEditor(c *ui.Context) {
	if a.xmlRich == nil {
		return
	}
	t := c.Theme()
	ui.Column(c).Grow(1).Children(func() {
		a.findBar(c)
		a.richBlockBar(c)
		a.checkReminders()
		ui.Row(c).WidthPercent(100).Padding(12, 52, 0, 52).Children(func() {
			ui.Row(c).Padding(8, 10).Radius(6).Background(bannerColor(t)).Children(func() {
				ui.Text(c, i18n.T("app.richStructuredHint")).FontSize(11.5).TextColor(t.TextMuted)
			})
		})
		ui.Row(c).Grow(1).WidthPercent(100).Justify(ui.Center).Children(func() {
			ui.Column(c).WidthPercent(100).MaxWidth(a.contentMax(800)).Fill().Padding(38, 52).Children(func() {
				ed := richtext.EditorBase(c, a.xmlRich, richtext.EditorOptions{
					Theme:        a.rtTheme,
					Font:         a.editorFont(),
					Placeholder:  i18n.T("app.placeholderWrite"),
					Label:        "DocxXML 正文",
					Spans:        a.spanHook,
					SpansVersion: a.focusPara + a.spellVersion,
					OnLink:       a.openDocLinkURL,
					OnCommand: func(name string) bool {
						if name != "paste" {
							return false
						}
						return a.pastePlainInto(a.xmlRich) || a.pasteRichHTML(a.xmlRich)
					},
					OnKey: func(key ui.Key, mods ui.Modifiers) bool {
						return a.vimTakeKey(key, mods)
					},
				}).Fill()
				if a.focusRich {
					ed.AutoFocus()
					a.focusRich = false
				}
				if ed.Changed() {
					a.markXMLDirty()
				}
			})
		})
	})
}

func (a *app) docxEditorView(c *ui.Context) {
	if a.xmlEditor == nil {
		return
	}
	ui.Column(c).Grow(1).Children(func() {
		ui.Row(c).WidthPercent(100).Padding(10, 28, 0, 28).Gap(6).Children(func() {
			ui.Text(c, i18n.T("app.xmlEditHint")).FontSize(11.5).TextColor(c.Theme().TextMuted)
			btn := ui.Button(c, i18n.T("app.tableBtn")).Label(i18n.T("app.tableBtn")).Tooltip(i18n.T("app.tableTooltip")).FontSize(12)
			btn.PopoverMenuButton(func(m *ui.Menu) {
				if m.Item(i18n.T("table.mergeCells")).Disabled(!a.xmlTableReady()).Chosen() {
					a.xmlTableMerge()
				}
				if m.Item(i18n.T("table.splitCells")).Disabled(!a.xmlTableReady()).Chosen() {
					a.xmlTableSplit()
				}
				m.Separator()
				if m.Item(i18n.T("table.colWidthPlus")).Disabled(!a.xmlTableReady()).Chosen() {
					a.xmlTableColWidth(20)
				}
				if m.Item(i18n.T("table.colWidthMinus")).Disabled(!a.xmlTableReady()).Chosen() {
					a.xmlTableColWidth(-20)
				}
			})
		})
		ui.Row(c).Grow(1).WidthPercent(100).Padding(0, 20, 0, 20).Children(func() {
			ui.Column(c).WidthPercent(100).MaxWidth(a.contentMax(1040)).Fill().Children(func() {
				editor.View(c, a.xmlEditor).Fill()
			})
			a.xmlEditor.OnInput = a.srcInput(a.xmlEditor)
			a.applySpellDiagnostics(a.xmlEditor)
		})
	})
	if v := a.xmlEditor.Buffer.Version(); v != a.xmlSeen {
		a.xmlSeen = v
		a.markXMLDirty()
	}
}

func (a *app) activeRichDoc() *richtext.Document {
	if a.kind == library.Markdown && a.editing {
		return a.rt
	}
	if a.kind == library.DocxXML && a.xmlEditing && a.xmlStructured {
		return a.xmlRich
	}
	return nil
}

// applyTableOp edits the Markdown table under the caret: a row or column is
// inserted or deleted in place. Outside a table it only reports so; DocxXML
// structured editing has no table model and never reaches this path.
func (a *app) applyTableOp(op tableOp) {
	if a.kind != library.Markdown || a.rt == nil {
		a.status = i18n.T("table.noTable")
		return
	}
	caret, _ := a.rt.Selection()
	next, caret2, ok := editTable(a.rt.Text(), caret, op)
	if !ok {
		a.status = i18n.T("table.noTable")
		return
	}
	a.rt.Edit(func(e *richtext.Edit) {
		e.Replace(0, e.Text().Len(), next)
		e.Select(caret2, caret2)
	})
	a.markDirty()
	switch op {
	case tableRowBelow:
		a.status = i18n.T("table.rowInserted")
	case tableRowDelete:
		a.status = i18n.T("table.rowDeleted")
	case tableColumnRight:
		a.status = i18n.T("table.colInserted")
	case tableColumnDelete:
		a.status = i18n.T("table.colDeleted")
	}
}

func (a *app) toggleFind() {
	if a.activeRichDoc() == nil {
		return
	}
	a.findOpen = !a.findOpen
	a.findErr = ""
	if a.findOpen {
		a.findFocus = true
	}
}

func findRunes(text, query []rune, start int, forward bool) int {
	n := len(query)
	if n == 0 || len(text) < n {
		return -1
	}
	if start > len(text)-n {
		start = len(text) - n
	}
	if start < 0 {
		start = 0
	}
	if forward {
		for i := start; i+n <= len(text); i++ {
			if strings.EqualFold(string(text[i:i+n]), string(query)) {
				return i
			}
		}
		return -1
	}
	for i := start; i >= 0; i-- {
		if i+n <= len(text) && strings.EqualFold(string(text[i:i+n]), string(query)) {
			return i
		}
	}
	return -1
}

func (a *app) findNext(forward bool) {
	doc := a.activeRichDoc()
	if doc == nil || a.findQuery == "" {
		return
	}
	if a.findRegex {
		a.findNextRegex(doc, forward)
		return
	}
	text := []rune(doc.Text().String())
	query := []rune(a.findQuery)
	anchor, caret := doc.Selection()
	start := caret
	if !forward {
		start = anchor - len(query)
	}
	at := findRunes(text, query, start, forward)
	if at < 0 {
		if forward {
			at = findRunes(text, query, 0, true)
		} else {
			at = findRunes(text, query, len(text)-len(query), false)
		}
	}
	if at < 0 {
		a.findErr = i18n.T("app.noMatch")
		return
	}
	a.findErr = ""
	doc.SetSelection(at, at+len(query))
}

func (a *app) replaceFind() {
	doc := a.activeRichDoc()
	if doc == nil || a.findQuery == "" {
		return
	}
	if a.findRegex {
		a.replaceFindRegex(doc)
		return
	}
	anchor, caret := doc.Selection()
	chars := []rune(doc.Text().String())
	if len(chars[anchor:caret]) != len([]rune(a.findQuery)) || !strings.EqualFold(string(chars[anchor:caret]), a.findQuery) {
		a.findNext(true)
		anchor, caret = doc.Selection()
	}
	if anchor == caret {
		return
	}
	attr := doc.TypingAttributes()
	doc.Edit(func(e *richtext.Edit) {
		e.ReplaceString(anchor, caret, a.findReplace, attr)
		e.Select(anchor, anchor+len([]rune(a.findReplace)))
	})
	a.markDirty()
	a.findErr = ""
}

// compileFindRegex parses the find query case-insensitively. A syntax error
// goes to findErr instead of panicking, matching the plain-text path.
func (a *app) compileFindRegex() (*regexp.Regexp, bool) {
	re, err := regexp.Compile("(?i)" + a.findQuery)
	if err != nil {
		a.findErr = i18n.T("app.regexError", map[string]any{"Error": err.Error()})
		return nil, false
	}
	a.findErr = ""
	return re, true
}

// runeByteOffsets maps a rune index in full to its byte offset, so a regex
// match (byte ranges) can be selected in the rich text (rune ranges).
func runeByteOffsets(full string) []int {
	runes := []rune(full)
	off := make([]int, len(runes)+1)
	for i, r := range runes {
		off[i+1] = off[i] + utf8.RuneLen(r)
	}
	return off
}

func (a *app) findNextRegex(doc *richtext.Document, forward bool) {
	re, ok := a.compileFindRegex()
	if !ok {
		return
	}
	full := doc.Text().String()
	if full == "" {
		a.findErr = i18n.T("app.noMatch")
		return
	}
	matches := re.FindAllStringIndex(full, -1)
	if len(matches) == 0 {
		a.findErr = i18n.T("app.noMatch")
		return
	}
	anchor, caret := doc.Selection()
	off := runeByteOffsets(full)
	byteAt := func(r int) int {
		switch {
		case r < 0:
			return 0
		case r >= len(off):
			return len(full)
		default:
			return off[r]
		}
	}
	pick := -1
	if forward {
		caretByte := byteAt(caret)
		for i, m := range matches {
			if m[0] >= caretByte {
				pick = i
				break
			}
		}
		if pick < 0 {
			pick = 0
		}
	} else {
		anchorByte := byteAt(anchor)
		for i := len(matches) - 1; i >= 0; i-- {
			if matches[i][1] <= anchorByte {
				pick = i
				break
			}
		}
		if pick < 0 {
			pick = len(matches) - 1
		}
	}
	m := matches[pick]
	lo := utf8.RuneCountInString(full[:m[0]])
	hi := utf8.RuneCountInString(full[:m[1]])
	doc.SetSelection(lo, hi)
}

// replaceFindRegex replaces the match currently selected with the replacement,
// applied to the selected range only. When the selection is not a match it
// finds the next one first.
func (a *app) replaceFindRegex(doc *richtext.Document) {
	re, ok := a.compileFindRegex()
	if !ok {
		return
	}
	anchor, caret := doc.Selection()
	selected := string([]rune(doc.Text().String())[anchor:caret])
	if selected == "" || !re.MatchString(selected) {
		a.findNext(true)
		anchor, caret = doc.Selection()
		selected = string([]rune(doc.Text().String())[anchor:caret])
	}
	if anchor == caret {
		return
	}
	replacement := re.ReplaceAllString(selected, a.findReplace)
	attr := doc.TypingAttributes()
	doc.Edit(func(e *richtext.Edit) {
		e.ReplaceString(anchor, caret, replacement, attr)
		e.Select(anchor, anchor+len([]rune(replacement)))
	})
	a.markDirty()
	a.findErr = ""
}

func (a *app) findBar(c *ui.Context) {
	if !a.findOpen {
		return
	}
	t := c.Theme()
	ui.Row(c).WidthPercent(100).Padding(10, 52, 0, 52).Gap(6).Children(func() {
		q := ui.SearchField(c, &a.findQuery).Placeholder(i18n.T("app.findPlaceholder")).Width(180)
		if a.findFocus {
			q.Focus()
			a.findFocus = false
		}
		if q.Changed() {
			a.findNext(true)
		}
		reBtn := ui.Button(c, ".*").Label(i18n.T("app.findRegexLabel")).Tooltip(i18n.T("app.findRegexLabel")).FontSize(11).Width(24).Height(22).Padding(0, 0)
		if a.findRegex {
			reBtn.Background(rowSelected(t))
		}
		if reBtn.Clicked() {
			a.findRegex = !a.findRegex
			a.findErr = ""
		}
		if ui.Button(c, i18n.T("app.findPrevious")).Clicked() {
			a.findNext(false)
		}
		if ui.Button(c, i18n.T("app.findNext")).Clicked() {
			a.findNext(true)
		}
		ui.SearchField(c, &a.findReplace).Placeholder(i18n.T("app.replacePlaceholder")).Width(160)
		if ui.Button(c, i18n.T("app.findReplace")).Clicked() {
			a.replaceFind()
		}
		if ui.Button(c, i18n.T("ac.close")).Clicked() {
			a.findOpen = false
		}
		if a.findErr != "" {
			ui.Text(c, a.findErr).FontSize(10.5).TextColor(t.Danger)
		} else if a.findQuery != "" {
			ui.Text(c, i18n.T("app.findInputHint")).FontSize(10.5).TextColor(t.TextMuted)
		}
	})
}

func (a *app) markdownSourceView(c *ui.Context, editing bool) {
	if a.mdEditor == nil {
		return
	}
	t := c.Theme()
	a.mdEditor.ReadOnly = !editing
	ui.Column(c).Grow(1).Children(func() {
		ui.Row(c).WidthPercent(100).Padding(12, 52, 0, 52).Children(func() {
			ui.Row(c).Padding(8, 10).Radius(6).Background(bannerColor(t)).Children(func() {
				label := i18n.T("app.mdSourceReadonly")
				if editing {
					label = i18n.T("app.mdSourceEditing")
				}
				ui.Text(c, label).FontSize(11.5).TextColor(t.TextMuted)
				if editing {
					ui.Text(c, i18n.T("md.alignHint")).FontSize(11.5).TextColor(t.TextMuted)
				}
			})
		})
		ui.Row(c).Grow(1).WidthPercent(100).Justify(ui.Center).Children(func() {
			ui.Column(c).WidthPercent(100).MaxWidth(a.contentMax(920)).Fill().Padding(20, 40).Children(func() {
				ed := editor.View(c, a.mdEditor).Grow(1).FillWidth()
				a.mdEditor.OnInput = a.srcInput(a.mdEditor)
				a.applySpellDiagnostics(a.mdEditor)
				if editing {
					if a.mdFocus {
						ed.AutoFocus()
						a.mdFocus = false
					}
					if v := a.mdEditor.Buffer.Version(); v != a.mdSeen {
						a.mdSeen = v
						a.markDirty()
					}
				}
			})
		})
	})
}

// largeMarkdown is where a page is long enough that the markdown reader's
// whole-document layout would stall the first scroll. The rich text view
// lays out paragraphs around the viewport instead.
const largeMarkdown = 200 << 10

func (a *app) markdownLargeReader(c *ui.Context) {
	ui.Column(c).Grow(1).Children(func() {
		ui.Row(c).Grow(1).WidthPercent(100).Justify(ui.Center).Children(func() {
			ui.Column(c).WidthPercent(100).MaxWidth(a.contentMax(800)).Fill().Padding(42, 52).Gap(10).Children(func() {
				a.tocFallbackNote(c)
				richtext.EditorBase(c, a.rt, richtext.EditorOptions{
					Theme:    a.rtTheme,
					Font:     a.editorFont(),
					ReadOnly: true,
					Label:    "Markdown 正文",
				}).Fill()
				a.childPages(c)
			})
		})
	})
}

func (a *app) markdownEditor(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Grow(1).Children(func() {
		ui.Row(c).WidthPercent(100).Padding(10, 52, 0, 52).Gap(6).Children(func() {
			if ui.Button(c, i18n.T("app.pasteImage")).Clicked() {
				a.pasteClipboardImage()
			}
			if ui.Button(c, i18n.T("app.insertTable")).Clicked() {
				a.insertTable()
			}
			table := ui.Button(c, "表格…").Label(i18n.T("app.tableBtn")).Tooltip(i18n.T("app.tableMenuTooltip")).FontSize(12)
			table.PopoverMenuButton(func(m *ui.Menu) {
				if m.Item(i18n.T("table.rowBelow")).Chosen() {
					a.applyTableOp(tableRowBelow)
				}
				if m.Item(i18n.T("table.rowDelete")).Chosen() {
					a.applyTableOp(tableRowDelete)
				}
				if m.Item(i18n.T("table.colRight")).Chosen() {
					a.applyTableOp(tableColumnRight)
				}
				if m.Item(i18n.T("table.colDelete")).Chosen() {
					a.applyTableOp(tableColumnDelete)
				}
				m.Separator()
				if m.Item(i18n.T("table.convertToDataTable")).Chosen() {
					a.convertTableToDataTable()
				}
			})
		})
		a.mdTablePropsButton(c)
		a.imagePropsButton(c)
		a.findBar(c)
		if a.frontmatter != "" {
			ui.Row(c).WidthPercent(100).Padding(18, 52, 0, 52).Children(func() {
				ui.Row(c).Padding(8, 10).Radius(6).Background(bannerColor(t)).Children(func() {
					ui.Text(c, i18n.T("app.frontMatterHint")).FontSize(11.5).TextColor(t.TextMuted)
				})
			})
		}
		ui.Row(c).Grow(1).WidthPercent(100).Justify(ui.Center).Children(func() {
			ui.Column(c).WidthPercent(100).MaxWidth(a.contentMax(800)).Fill().Padding(38, 52).Children(func() {
				if a.rt == nil {
					a.rt = richtext.NewDocument(richtext.NewText(""))
				}
				ed := richtext.EditorBase(c, a.rt, richtext.EditorOptions{
					Theme:        a.rtTheme,
					Font:         a.editorFont(),
					Placeholder:  i18n.T("app.placeholderWrite"),
					Label:        "Markdown 正文",
					Spans:        a.spanHook,
					SpansVersion: a.focusPara + a.spellVersion,
					OnCommand: func(name string) bool {
						if name == "paste" && a.pastePlainInto(a.rt) {
							return true
						}
						if name == "paste" && a.pasteRichHTML(a.rt) {
							return true
						}
						if name == "paste" && a.pasteClipboardImage() {
							return true
						}
						return false
					},
					OnKey: func(key ui.Key, mods ui.Modifiers) bool {
						if a.vimTakeKey(key, mods) {
							return true
						}
						if key == ui.KeyV && mods&ui.Cmd != 0 && a.pasteClipboardImage() {
							return true
						}
						return false
					},
				}).Fill()
				if a.focusRich {
					ed.AutoFocus()
					a.focusRich = false
				}
				if ed.Changed() {
					a.markDirty()
				}
			})
		})
	})
}

func (a *app) toggleEdit() {
	switch a.kind {
	case library.Markdown:
		if a.editing || a.mdCodeEditing {
			if !a.saveNow() {
				return
			}
			a.editing = false
			a.mdCodeEditing = false
			a.findOpen = false
			a.shown = a.content
			if a.mdSource {
				return
			}
			a.buildMarkdown(a.openPath)
		} else if a.mdSource {
			if a.mdEditor == nil {
				return
			}
			a.mdEditor.Buffer.Reset(a.content)
			a.mdSeen = a.mdEditor.Buffer.Version()
			a.mdEditor.ReadOnly = false
			a.mdCodeEditing = true
			a.mdFocus = true
		} else {
			if a.rt == nil {
				return
			}
			a.rt.SetSelection(0, 0)
			a.editing = true
			a.focusRich = true
		}
	case library.DocxXML:
		if a.xmlEditing {
			if !a.saveNow() {
				return
			}
			a.xmlEditing = false
			a.xmlSource = false
			a.findOpen = false
			a.refreshXML(a.content)
		} else {
			a.buildRichXML(a.content)
			if a.xmlStructured && a.xmlRich != nil {
				a.xmlRich.SetSelection(0, 0)
				a.focusRich = true
			}
			a.xmlEditing = true
			a.xmlSource = false
		}
	}
}

func (a *app) toggleMarkdownSource() {
	if a.kind != library.Markdown || a.openPath == "" {
		return
	}
	if a.editing || a.mdCodeEditing {
		if !a.saveNow() {
			return
		}
		a.editing = false
		a.mdCodeEditing = false
	}
	a.mdSource = !a.mdSource
	if a.mdSource {
		a.shown = a.content
		if a.mdEditor != nil {
			a.mdEditor.Buffer.Reset(a.content)
			a.mdSeen = a.mdEditor.Buffer.Version()
			a.mdEditor.ReadOnly = true
		}
		return
	}
	a.buildMarkdown(a.openPath)
	a.shown = a.content
	if a.mdEditor != nil {
		a.mdEditor.Buffer.Reset(a.content)
		a.mdSeen = a.mdEditor.Buffer.Version()
		a.mdEditor.ReadOnly = true
	}
}

func (a *app) stateLabel() string {
	switch a.kind {
	case library.Markdown:
		if a.editing || a.mdCodeEditing {
			if a.saveErr != "" {
				return i18n.T("state.saveFailed")
			}
			if a.dirty {
				return i18n.T("state.unsaved")
			}
			if a.mdCodeEditing {
				return i18n.T("state.sourceEditingSaved")
			}
			return i18n.T("state.editingSaved")
		}
		if a.saveErr != "" {
			return i18n.T("state.saveFailed")
		}
		if a.mdSource {
			return i18n.T("dt.source")
		}
		return i18n.T("state.editable")
	case library.DocxXML:
		if a.xmlEditing {
			if a.saveErr != "" {
				return i18n.T("state.saveFailed")
			}
			if a.dirty {
				return i18n.T("state.unsaved")
			}
			if a.xmlStructured {
				return i18n.T("state.structuredEditingSaved")
			}
			return i18n.T("state.sourceEditingSaved")
		}
		if a.saveErr != "" {
			return i18n.T("state.saveFailed")
		}
		if a.xmlSource {
			return i18n.T("dt.source")
		}
		if a.xmlStructured {
			return i18n.T("state.structuredReading")
		}
		return i18n.T("state.reading")
	case library.DataTable:
		if a.saveErr != "" {
			return i18n.T("state.saveFailed")
		}
		if a.dirty {
			return i18n.T("state.unsaved")
		}
		if a.dtSource {
			return i18n.T("dt.source")
		}
		return i18n.T("state.dtSaved")
	default:
		return i18n.T("ap.badgeReadonly")
	}
}

func (a *app) documentHeader(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Height(58).Padding(0, 24).Children(func() {
		if a.openPath != "" {
			back := components.IconButton(c, components.IconButtonOptions{Glyph: "←", Label: i18n.T("palette.cmd.back"), Tooltip: i18n.T("palette.cmd.back"), Disabled: !a.hist.CanBack()})
			if back.Clicked() {
				a.navigateBack()
			}
			fwd := components.IconButton(c, components.IconButtonOptions{Glyph: "→", Label: i18n.T("palette.cmd.forward"), Tooltip: i18n.T("palette.cmd.forward"), Disabled: !a.hist.CanForward()})
			if fwd.Clicked() {
				a.navigateForward()
			}
		}
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			a.headerTitleAndTags(c)
		})
		if a.openPath == "" {
			return
		}
		if a.opErr != "" {
			ui.Text(c, a.opErr).FontSize(10.5).TextColor(t.Danger).MaxLines(2)
		} else if a.status != "" {
			ui.Text(c, a.status).FontSize(10.5).TextColor(t.TextMuted)
		}
		if a.dirty {
			if ui.Button(c, i18n.T("app.btnSave")).Clicked() {
				a.saveNow()
			}
		}
		if a.kind == library.Markdown || a.kind == library.DocxXML {
			label := i18n.T("ext.outlineTitle")
			if a.outlineOpen {
				label = i18n.T("app.outlineCollapse")
			}
			if ui.Button(c, label).Clicked() {
				a.toggleOutlineVisible()
			}
			open, solved, orphan := a.commentCounts()
			badge := ui.Button(c, i18n.T("cm.badge", map[string]any{"Open": open}))
			badge.Tooltip(i18n.T("cm.summary", map[string]any{"Open": open, "Solved": solved, "Orphan": orphan}))
			if badge.Clicked() {
				a.toggleComments()
			}
			a.insertDocLinkMenu(c)
		}
		if a.openPath != "" && (a.kind == library.Markdown || a.kind == library.DocxXML) {
			if ui.Button(c, i18n.T("ap.tabHistory")).Clicked() {
				a.openVersions()
			}
			a.exportMenu(c)
			a.infoButton(c)
		}
		splitLabel := i18n.T("split.toggle")
		if a.splitOn {
			splitLabel = i18n.T("split.close")
		}
		if ui.Button(c, splitLabel).Tooltip(i18n.T("split.tooltip")).Clicked() {
			a.toggleSplit()
		}
		if a.splitOn {
			orient := i18n.T("split.orientStacked")
			if a.splitVertical {
				orient = i18n.T("split.orientSide")
			}
			if ui.Button(c, orient).Tooltip(i18n.T("split.orientTooltip")).Clicked() {
				a.toggleSplitOrientation()
			}
		}
		if ui.Button(c, i18n.T("app.btnFocus")).Clicked() {
			a.focus = true
		}
		if a.kind == library.HTML {
			// The HTML view is read-only: no edit or save control appears.
			// The only toggle switches between extracted text and raw source.
			label := i18n.T("html.viewSource")
			if a.htmlSource {
				label = i18n.T("html.reading")
			}
			if ui.Button(c, label).Clicked() {
				a.htmlSource = !a.htmlSource
			}
			ui.Text(c, i18n.T("html.readonlyReason")).FontSize(10.5).TextColor(t.TextMuted).MaxWidth(220)
		}
		if len(a.imagePaths()) > 0 {
			if ui.Button(c, i18n.T("app.btnImage")).Clicked() {
				a.openViewer()
			}
		}
		switch a.kind {
		case library.Markdown:
			label := i18n.T("app.edit")
			if a.editing || a.mdCodeEditing {
				label = i18n.T("app.done")
			}
			if ui.Button(c, label).Clicked() {
				a.toggleEdit()
			}
			if !a.editing && !a.mdCodeEditing {
				sourceLabel := i18n.T("dt.source")
				if a.mdSource {
					sourceLabel = i18n.T("state.reading")
				}
				if ui.Button(c, sourceLabel).Clicked() {
					a.toggleMarkdownSource()
				}
			}
		case library.DocxXML:
			label := i18n.T("app.edit")
			if a.xmlEditing {
				label = i18n.T("app.done")
			}
			if ui.Button(c, label).Clicked() {
				a.toggleEdit()
			}
			if !a.xmlEditing {
				sourceLabel := i18n.T("dt.source")
				if a.xmlSource {
					sourceLabel = i18n.T("state.reading")
				}
				if ui.Button(c, sourceLabel).Clicked() {
					a.xmlSource = !a.xmlSource
				}
			}
		}
		color := t.TextMuted
		if a.saveErr != "" {
			color = t.Danger
		}
		ui.Text(c, a.stateLabel()).FontSize(10.5).TextColor(color).Padding(3, 8).Radius(5).Background(chipColor(t))
		if vimLabel := a.vimLabel(); vimLabel != "" {
			ui.Text(c, vimLabel).Font("monospace").FontSize(10.5).TextColor(t.TextMuted).Padding(3, 8).Radius(5).Background(chipColor(t))
		}
	})
}

func (a *app) emptyPane(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Text(c, "Gedit").FontSize(28).Bold()
		ui.Text(c, i18n.T("app.subtitle")).FontSize(13).TextColor(t.TextMuted)
		ui.Text(c, i18n.T("app.welcomeHint")).FontSize(12).TextColor(t.TextMuted)
	})
}

func kindShort(k library.Kind) string {
	switch k {
	case library.Markdown:
		return "MD"
	case library.DocxXML:
		return "XML"
	case library.DataTable:
		return "CSV"
	default:
		return i18n.T("app.docUnsupported")
	}
}

var (
	mdImageRe = regexp.MustCompile(`!\[[^\]]*\]\(\s*([^)\s]+)`)
	xmlPathRe = regexp.MustCompile(`path="([^"]+)"`)
)

// imagePaths collects the local images the current document references:
// Markdown ![alt](path) and DocxXML path="..." attributes. Remote and data
// URLs are left to a later loader, and duplicates are removed.
func (a *app) imagePaths() []string {
	if a.openPath == "" {
		return nil
	}
	var re *regexp.Regexp
	switch a.kind {
	case library.Markdown:
		re = mdImageRe
	case library.DocxXML:
		re = xmlPathRe
	default:
		return nil
	}
	matches := re.FindAllStringSubmatch(a.content, -1)
	seen := map[string]bool{}
	var out []string
	for _, m := range matches {
		raw := strings.TrimSpace(m[1])
		if raw == "" || strings.Contains(raw, "://") || strings.HasPrefix(raw, "data:") {
			continue
		}
		path, ok := a.localImagePath(a.openPath, raw)
		if !ok || seen[path] {
			continue
		}
		seen[path] = true
		out = append(out, path)
	}
	return out
}

// imageSource decodes an image file through the shared cache, the same way
// the rich editor loads its attachments.
func (a *app) imageSource(path string) (ui.ImageSource, bool) {
	if a.imageCache == nil {
		a.imageCache = map[string]ui.ImageSource{}
	}
	if img, ok := a.imageCache[path]; ok {
		return img, true
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	img, err := ui.DecodeImage(data)
	if err != nil {
		return nil, false
	}
	a.imageCache[path] = img
	return img, true
}

func (a *app) openViewer() {
	paths := a.imagePaths()
	if len(paths) == 0 {
		return
	}
	a.viewerPaths = paths
	a.viewerIndex = 0
	a.viewerOpen = true
}

// imageViewer overlays a dimmed window with the chosen image centered and a
// row of clickable thumbnails below it. A click on the dimmed backdrop closes
// the viewer; Escape closes it too.
func (a *app) imageViewer(c *ui.Context) {
	if len(a.viewerPaths) == 0 {
		return
	}
	if a.viewerIndex >= len(a.viewerPaths) {
		a.viewerIndex = 0
	}
	ui.Overlay(c, func() {
		backdrop := ui.Row(c).Absolute().Left(0).Top(0).WidthPercent(100).HeightPercent(100).
			Background(ui.RGBA(0, 0, 0, 0.55))
		if backdrop.Clicked() {
			a.viewerOpen = false
		}
		ui.Row(c).Absolute().Left(0).Top(0).WidthPercent(100).HeightPercent(100).
			Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(12).Children(func() {
				if src, ok := a.imageSource(a.viewerPaths[a.viewerIndex]); ok {
					iw, ih := ui.ImageSize(src)
					vw, vh := c.Size()
					scale := float32(1)
					if iw > 0 && ih > 0 {
						if s := vw * 0.8 / iw; s < scale {
							scale = s
						}
						if s := vh * 0.8 / ih; s < scale {
							scale = s
						}
					}
					ui.Image(c, src).Size(iw*scale, ih*scale)
				}
				ui.Row(c).Gap(8).Children(func() {
					for i, p := range a.viewerPaths {
						src, ok := a.imageSource(p)
						if !ok {
							continue
						}
						w, h := ui.ImageSize(src)
						const thumbH = 48
						th := float32(thumbH)
						tw := th
						if w > 0 && h > 0 {
							tw = th * w / h
						}
						box := ui.Row(c).Size(tw, th).Radius(6).Padding(2)
						if i == a.viewerIndex {
							box.Background(rowSelected(a.theme))
						} else if box.Hovered() {
							box.Background(c.Theme().SurfaceHover)
						}
						if box.Clicked() {
							a.viewerIndex = i
						}
						box.Children(func() {
							ui.Image(c, src).Size(tw-4, th-4)
						})
					}
				})
			})
		})
	})
}
