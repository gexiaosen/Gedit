package main

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/appurl"
	"github.com/gexiaosen/gedit/internal/crash"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/prefs"
	"github.com/gexiaosen/gedit/internal/safety"
)

var bootAt = time.Now()

func main() {
	langFlag := langFromArgs(os.Args)
	i18n.SetActive(i18n.ResolveEnv(langFlag, ""))
	// A gedit://doc/<rel>?library=<id> link wins over the positional file
	// scan. A parse failure is fatal with an explicit error rather than an
	// empty window, so a broken OS association never looks like a blank app.
	pendingURLRel := ""
	for _, arg := range os.Args[1:] {
		if appurl.IsAppURL(arg) {
			act, err := appurl.Parse(arg)
			if err != nil {
				log.Fatalf("gedit: 无法解析链接: %v", err)
			}
			if act.Library != "" {
				os.Setenv("GEDIT_LIBRARY", act.Library)
			}
			pendingURLRel = act.Rel
			break
		}
	}
	if ext := externalTarget(); ext != "" {
		runExternal(langFlag, ext)
		return
	}
	root, err := initialRoot()
	if err != nil {
		log.Fatal(err)
	}
	// Global panic recovery (Z02): record the crash locally (upload only if
	// enabled + endpoint configured), show a one-shot notice, then exit 1.
	defer crash.RecoverGUI(root, nil)
	safety.MigrateMetaDir(root)
	// One window per library: a second instance would fight the first
	// over the same pages and their saves.
	lock, err := safety.Acquire(root, os.Getpid(), time.Now())
	if err != nil {
		if errors.Is(err, safety.ErrLocked) {
			log.Fatal("这个库已经在另一个 Gedit 窗口中打开：", root)
		}
		log.Printf("warning: library lock: %v", err)
	}
	// Leftover temp files are what a crash in the middle of a save leaves
	// behind; they belong to no page and only clutter the library.
	if gone, err := safety.RecoverTemps(root, 10*time.Minute, time.Now()); err != nil {
		log.Printf("warning: recover temp files: %v", err)
	} else if len(gone) > 0 {
		log.Printf("recovered %d leftover temp files", len(gone))
	}
	a := newApp(root)
	a.langFlag = langFlag
	// newApp's bootLibrary ran before langFlag was assigned; resolve the
	// locale again so an explicit --lang flag wins over preferences/env.
	i18n.SetActive(i18n.ResolveEnv(a.langFlag, a.prefs.Language))
	if pendingURLRel != "" {
		a.urlRel = pendingURLRel
		for _, f := range a.visible {
			if f.Rel == a.urlRel {
				a.open(f)
				break
			}
		}
	}
	// Reconcile the login-launch registration with the persisted preference.
	// Tests and headless hooks set GEDIT_NO_AUTOSTART to skip real writes.
	if os.Getenv("GEDIT_NO_AUTOSTART") == "" {
		a.reconcileAutostart()
	}
	if lock != nil {
		a.lock = lock
	}
	// The lock is shared by every open window through the guard; secondary
	// windows never acquire their own, so the second window does not fail
	// with ErrLocked. It is released only when the last window closes.
	a.lockGuard.attach(lock)
	// Test hook: open a page by name and optionally start its editor,
	// so the installed build can be checked without clicking the list.
	if name := os.Getenv("GEDIT_OPEN"); name != "" {
		for _, f := range a.visible {
			if f.Rel == name {
				a.open(f)
				break
			}
		}
	}
	// v3 test hooks: open a folder as a read-only virtual table, apply an
	// external `.base` view, and scroll the prepared list to a target row.
	if rel := os.Getenv("GEDIT_OPEN_DIR"); rel != "" {
		a.openFolderTable(rel)
	}
	if v := os.Getenv("GEDIT_DT_BASE"); v != "" && a.dt != nil {
		for _, b := range a.dtBases {
			if b.Name == v {
				a.dtWorking = b.ExternalView()
				a.dtBasePick = v
				a.dtViewPick = "外部 · " + v
				break
			}
		}
	}
	if n := os.Getenv("GEDIT_DT_SCROLL"); n != "" && a.dt != nil {
		if row, err := strconv.Atoi(n); err == nil {
			a.dtList.ScrollTo(row, ui.Start)
		}
	}
	// GEDIT_OPEN2 opens the second split pane or secondary window; it is
	// applied once the primary window exists, in applyWindowQAHooks.
	if os.Getenv("GEDIT_TRASH") == "1" {
		a.openTrash()
	}
	if os.Getenv("GEDIT_OUTLINE") == "1" {
		a.outlineOpen = true
	}
	if os.Getenv("GEDIT_RICH") == "1" && a.kind == library.Markdown {
		a.toggleEdit()
	}
	// QA hooks for the save-as-template dialog, the editing-options panel and
	// a fixed body zoom, so headless screenshots can reach those states.
	if os.Getenv("GEDIT_TEMPLATE") == "1" {
		a.saveAsTemplate()
	}
	if os.Getenv("GEDIT_SETTINGS") == "1" {
		a.appearanceOpen = true
	}
	if z := os.Getenv("GEDIT_BODY_ZOOM"); z != "" {
		if v, err := strconv.ParseFloat(strings.TrimSpace(z), 64); err == nil {
			a.prefs.BodyZoom = prefs.NormalizeZoom(v)
			a.commitAppearance()
		}
	}
	// Test hook: render the open document straight to a PDF file, skipping
	// the save panel, so headless GUI verification can exercise the real
	// export path without automating the native dialog.
	if p := os.Getenv("GEDIT_PDF_OUT"); p != "" && a.rel != "" {
		a.writePDF(a.rel, p)
	}
	if os.Getenv("GEDIT_EDIT") == "1" {
		switch a.kind {
		case library.Markdown:
			if a.mdEditor != nil {
				a.mdSource = true
				a.mdCodeEditing = true
				a.mdEditor.Buffer.Reset(a.content)
				a.mdEditor.ReadOnly = false
				a.mdFocus = true
			}
		case library.DocxXML:
			a.buildRichXML(a.content)
			a.xmlEditing = true
			a.xmlSource = false
			a.focusRich = a.xmlStructured
		}
	}
	if os.Getenv("GEDIT_COMMENTS") == "1" {
		a.commentOpen = true
	}
	if v := os.Getenv("GEDIT_COMMENT_FILTER"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			a.commentFilter = n
		}
	}
	if text := os.Getenv("GEDIT_ADD_COMMENT"); text != "" {
		a.commentWhole = true
		a.commentNewText = text
		a.submitNewComment()
	}
	if text := os.Getenv("GEDIT_ADD_REPLY"); text != "" && len(a.commentThreads) > 0 {
		id := a.commentThreads[0].ID
		*a.replyDraft(id) = text
		a.submitReply(id)
	}
	if os.Getenv("GEDIT_SOLVE") == "1" && len(a.commentThreads) > 0 {
		a.toggleSolve(a.commentThreads[0])
	}
	if os.Getenv("GEDIT_TABLE_FIELDS") == "1" && a.kind == library.DataTable {
		a.dtFieldsOpen = true
	}
	if os.Getenv("GEDIT_TABLE_EDIT") == "1" && a.kind == library.DataTable && a.dt != nil && len(a.dt.Rows) > 0 {
		a.dtEditRow, a.dtEditCol = 0, 0
	}
	if v := os.Getenv("GEDIT_DT_VIEW"); v != "" && a.kind == library.DataTable && a.dt != nil {
		if saved, ok := a.dt.ViewByName(v); ok {
			a.dtWorking = saved
			a.dtViewPick = v
		}
	}
	// Visual-review hooks: open the same panels and menus a pointer or
	// keyboard shortcut would, without touching an edit or persistence path.
	if os.Getenv("GEDIT_PROPS") == "1" {
		a.openPropsPanel()
	}
	if os.Getenv("GEDIT_INFO") == "1" {
		a.infoOpen = true
	}
	if v := os.Getenv("GEDIT_PALETTE"); v == "commands" {
		a.openPalette(paletteCommands)
	} else if v != "" {
		a.openPalette(paletteQuick)
	}
	if os.Getenv("GEDIT_SNAPSHOT") == "1" && a.rel != "" {
		st := safety.Store{Root: a.root}
		_, _ = st.Snapshot(a.rel, []byte("初稿正文，用于历史版本预览。"), 20)
		_, _ = st.Snapshot(a.rel, []byte("修订正文，用于历史版本预览。"), 20)
	}
	if os.Getenv("GEDIT_VERSIONS") == "1" {
		a.openVersions()
	}
	if v := os.Getenv("GEDIT_OUTLINE_TAB"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			a.outlineTab = n
		}
	}
	if os.Getenv("GEDIT_IMPORT_MENU") == "1" {
		a.importMenuOpen = true
	}
	if os.Getenv("GEDIT_EXPORT_MENU") == "1" {
		a.exportMenuOpen = true
	}
	if os.Getenv("GEDIT_DT_SOURCE") == "1" {
		a.dtSource = true
	}
	if os.Getenv("GEDIT_IMAGE") == "1" {
		a.openViewer()
	}
	if q := os.Getenv("GEDIT_QUERY"); q != "" {
		a.query = q
		a.queryChanged()
	}
	// Test hooks: reach the multi-library, pinning and drag-move states for
	// headless verification without automating native dialogs or pointer drags.
	if p := os.Getenv("GEDIT_QA_LIBRARY"); p != "" {
		a.switchLibrary(p)
	}
	if rel := os.Getenv("GEDIT_QA_PIN"); rel != "" {
		if f, ok := a.fileByRel(rel); ok {
			a.toggleDocPin(f)
		}
	}
	if mv := os.Getenv("GEDIT_QA_MOVE"); mv != "" {
		if i := strings.Index(mv, ":"); i >= 0 {
			srcRel, dstRel := mv[:i], mv[i+1:]
			if f, ok := a.fileByRel(srcRel); ok {
				dstDir := a.root
				if dstRel != "" {
					dstDir = filepath.Join(a.root, filepath.FromSlash(dstRel))
				}
				a.moveDocTo(dragDoc{path: f.Path, rel: f.Rel}, dstDir, dstRel)
			}
		}
	}
	if os.Getenv("GEDIT_QA_ROOTS_OPEN") == "1" {
		a.rootsOpen = true
	}
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "Gedit",
			Width:           1120,
			Height:          760,
			MinWidth:        900,
			MinHeight:       560,
			StateKey:        "main",
			BackgroundColor: "#f5f5f5",
			Content:         ui.View(a.view),
		})
		if a.win != nil {
			a.win.OnFileDrop(func(e *mygo.FileDropEvent) { a.dropFiles(e.Paths) })
			a.win.SetTitle("Gedit — " + filepath.Base(a.root))
			a.win.OnClose(func(*mygo.CloseEvent) {
				a.saveNow()
				a.closePrimaryWindow()
			})
		}
		// Reopen the secondary windows persisted in the session.
		for _, rec := range a.pendingWindows {
			w := a.openNewWindowRecord("", &rec)
			_ = w
		}
		a.pendingWindows = nil
		a.setupTrayAndShortcuts()
		a.applyWindowQAHooks()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	if a.lock != nil {
		_ = a.lock.Release()
	}
}

// langFromArgs extracts the --lang <locale> override from argv, leaving all
// other flags to the external-file detection below.
func langFromArgs(argv []string) string {
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		switch {
		case a == "--lang" && i+1 < len(argv):
			return argv[i+1]
		case strings.HasPrefix(a, "--lang="):
			return strings.TrimPrefix(a, "--lang=")
		}
	}
	return ""
}

// externalTarget resolves a document path passed on the command line (or the
// GEDIT_OPEN_FILE test hook) that sits outside any library. The library
// selector wins over a bare path so existing library test hooks keep working.
func externalTarget() string {
	if os.Getenv("GEDIT_LIBRARY") != "" {
		return ""
	}
	return externalTargetFromArgs(os.Args, os.Getenv("GEDIT_OPEN_FILE"))
}

// externalTargetFromArgs is the testable half of externalTarget: it inspects
// argv (program name first) and the GEDIT_OPEN_FILE hook, returning the
// outside-library document to open, or an empty string.
func externalTargetFromArgs(argv []string, envFile string) string {
	if envFile != "" && supportedExternalFile(envFile) {
		return envFile
	}
	args := argv[1:]
	var positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--open":
			if i+1 < len(args) {
				i++
				positional = append(positional, args[i])
			}
		case strings.HasPrefix(a, "--open="):
			positional = append(positional, strings.TrimPrefix(a, "--open="))
		case a == "--library" || a == "-L":
			i++
		case strings.HasPrefix(a, "--library="), a == "--json":
			// 库选择器与全局开关不参与文件识别。
		default:
			positional = append(positional, a)
		}
	}
	for _, p := range positional {
		if supportedExternalFile(p) {
			return p
		}
	}
	return ""
}

// runExternal opens a single outside-library document in an independent
// window: no library scan, no library lock, no shared session state.
func runExternal(langFlag, path string) {
	i18n.SetActive(i18n.ResolveEnv(langFlag, ""))
	ext, err := newExtDoc(path)
	if err != nil {
		log.Fatal(err)
	}
	mygo.App.WhenReady(func() {
		ext.win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "Gedit · " + ext.name,
			Width:           1120,
			Height:          760,
			MinWidth:        900,
			MinHeight:       560,
			StateKey:        "external",
			BackgroundColor: "#f5f5f5",
			Content:         ui.View(ext.view),
		})
		if ext.win != nil {
			ext.win.SetTitle("Gedit · " + ext.name)
			ext.win.OnFileDrop(func(e *mygo.FileDropEvent) {
				for _, p := range e.Paths {
					ext.openFile(p)
				}
			})
			ext.win.OnClose(ext.onClose)
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func initialRoot() (string, error) {
	if p := os.Getenv("GEDIT_LIBRARY"); p != "" {
		return p, nil
	}
	// The CLI names the library with --library/-L; accept the same spelling
	// here so a command carried over from the CLI does not turn "-library"
	// into a folder path. A bare positional path still wins.
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case (a == "--library" || a == "-library" || a == "-L") && i+1 < len(args):
			if p := args[i+1]; p != "" {
				return p, nil
			}
		case strings.HasPrefix(a, "--library="):
			if p := strings.TrimPrefix(a, "--library="); p != "" {
				return p, nil
			}
		}
	}
	for _, a := range args {
		if a != "" && !strings.HasPrefix(a, "-") {
			return a, nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	candidates := []string{
		filepath.Join(home, "Documents", "Gedit"),
		filepath.Join(home, "Documents", "Quiet Notes"),
		filepath.Join(home, "Documents", "Quiet.md"),
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			return p, nil
		}
	}
	docs := filepath.Join(home, "Documents")
	if info, err := os.Stat(docs); err == nil && info.IsDir() {
		return docs, nil
	}
	return home, nil
}
