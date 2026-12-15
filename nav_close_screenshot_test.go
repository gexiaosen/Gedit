package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/datatable"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/safety"
)

// TestNavCloseScreenshots renders the F05 cross-root move, the H02 budget hint,
// the T03 kanban drag lanes and the T03 gantt drag bars. It is skipped unless
// GEDIT_WRITE_SHOTS=1; run under Xvfb :113 with XDG_RUNTIME_DIR=/tmp/xdg113 and
// the sample library copied to /tmp/lib113, matching the release setup.
func TestNavCloseScreenshots(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the F05/H02/T03 screenshots")
	}
	// Isolate the editor-wide roots record so the second app's sidebar only
	// shows its own library in the board / gantt screenshots.
	_ = os.Setenv("XDG_CONFIG_HOME", "/tmp/xdg113/conf")
	_ = os.MkdirAll("/tmp/xdg113/conf", 0o755)

	libA := "/tmp/lib113"
	libB := "/tmp/lib113b"
	_ = os.RemoveAll(libA)
	if err := os.MkdirAll(libA, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("cp", "-r", "testdata/sample-library/.", libA+"/").CombinedOutput(); err != nil {
		t.Fatalf("cp sample library: %v\n%s", err, out)
	}
	_ = os.RemoveAll(libB)
	if err := os.MkdirAll(libB, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(libB, "外部笔记.md"), []byte("# 外部库笔记\n\n关键词 命中\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := newApp(libA)
	a.mountRoot(libB, "外部库")
	a.rebuildRows()

	// F05: drag a document from the active root into a folder mounted under
	// the second root; the undo-move button stays available in the sidebar.
	var src library.File
	for _, f := range a.lib.Files {
		if f.Kind == library.Markdown {
			src = f
			break
		}
	}
	inbox := filepath.Join(libB, "收件箱")
	_ = os.MkdirAll(inbox, 0o755)
	a.moveDocTo(dragDoc{path: src.Path, rel: src.Rel, root: libA}, inbox, "收件箱")
	shot(t, a, "f05-cross-root.png")

	// H02: one oversized background snapshot pushes history past the suggested
	// budget; the status bar offers the hint once, without changing config.
	if _, err := (safety.Store{Root: libA}).SnapshotPolicy("hint.md", make([]byte, 33<<20), safety.Policy{Retain: 5}); err != nil {
		t.Fatal(err)
	}
	a.budgetHintShown = false
	a.maybeBudgetHint()
	shot(t, a, "h02-budget-hint.png")

	// T03: kanban lanes (cards are drag sources) and gantt bars (center and
	// edge drag zones) render in their views.
	root := t.TempDir()
	rel := "任务.csv"
	writeSeedFile(t, root, rel, strings.Join([]string{
		"任务,状态,标签,开始,结束,完成",
		"首页改版,进行中,后端|前端,2026-12-01,2026-12-03,true",
		"接口联调,已完成,独立,2026-12-05,,false",
		"评审会议,进行中,前端,2026-12-09,2026-12-10,true",
	}, "\n")+"\n")

	meta := &datatable.Meta{Fields: []datatable.FieldMeta{
		{Name: "任务", Type: "text"},
		{Name: "状态", Type: "select", Options: []string{"进行中", "已完成"}},
		{Name: "标签", Type: "multiselect", Options: []string{"后端", "前端", "独立"}},
		{Name: "开始", Type: "date"},
		{Name: "结束", Type: "date"},
		{Name: "完成", Type: "checkbox"},
	}, Views: []datatable.ViewMeta{
		{ID: "board", Name: "看板", Type: datatable.ViewBoard, BoardField: "状态"},
		{ID: "gantt", Name: "甘特", Type: datatable.ViewGantt, GanttStart: "开始", GanttEnd: "结束"},
	}}
	if err := datatable.SaveMeta(root, rel, meta); err != nil {
		t.Fatal(err)
	}

	b := newApp(root)
	for _, r := range b.rootsList.Roots {
		if !sameRootPath(r.Path, b.root) {
			b.unmountRoot(r.Path)
		}
	}
	openSeedDoc(t, b, rel)
	if b.dt == nil {
		t.Fatal("datatable did not open")
	}

	if v, ok := b.dt.ViewByName("看板"); ok {
		b.dtWorking, b.dtViewPick = v, "看板"
		b.invalidatePrepared()
	}
	saveScreenshot(t, ui.NewTester(b.view, 1200, 800), "t03-board-drag.png")

	if v, ok := b.dt.ViewByName("甘特"); ok {
		b.dtWorking, b.dtViewPick = v, "甘特"
		b.invalidatePrepared()
	}
	saveScreenshot(t, ui.NewTester(b.view, 1200, 800), "t03-gantt-drag.png")
}
