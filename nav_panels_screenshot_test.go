package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/comment"
	"github.com/gexiaosen/gedit/internal/library"
)

// TestNavPanelsScreenshots renders one real window per F02 / F05 / E05 / E08 /
// E10 / P10 / R01 change and saves the PNG under testdata/screenshots. It is
// meant to run under Xvfb :103 with XDG_RUNTIME_DIR=/tmp/xdg103; the tester
// itself renders headless, but the fixed sample library paths below match the
// release setup.
func TestNavPanelsScreenshots(t *testing.T) {
	libA := "/tmp/lib103"
	libB := "/tmp/lib103b"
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

	// F02: two mounted top-level folders side by side in the sidebar.
	a.mountRoot(libB, "外部库")
	a.rebuildRows()
	shot(t, a, "nav-roots-multi.png")

	// F05: a completed move leaves the undo-move button in the sidebar.
	var src library.File
	for _, f := range a.lib.Files {
		if f.Kind == library.Markdown {
			src = f
			break
		}
	}
	archive := filepath.Join(libA, "归档")
	_ = os.MkdirAll(archive, 0o755)
	a.moveDocTo(dragDoc{path: src.Path, rel: src.Rel}, archive, "归档")
	shot(t, a, "nav-drag-undo.png")

	// E05: filter bar plus per-row tags / folder / relative-time meta line.
	a.query = "笔记"
	a.searchSince = "7"
	a.search()
	shot(t, a, "nav-search-filters.png")

	// E08: child document panel with the new-child action.
	var parent library.File
	for _, f := range a.lib.Files {
		if f.Kind == library.Markdown {
			parent = f
			break
		}
	}
	a.openFileByPath(parent.Path)
	a.newChildDoc()
	shot(t, a, "nav-child-panel.png")

	// E10: outline pane on the left, persisted side restored from prefs.
	a.prefs.OutlineSide = "left"
	a.outlineOpen = true
	shot(t, a, "nav-outline-left.png")

	// P10: property panel block visibility switches.
	a.propsOpen = true
	shot(t, a, "nav-panel-blocks.png")

	// R01: range-comment thread with closed-loop actions and reactions.
	a.propsOpen = false
	th := &comment.Thread{
		ID:    "t-range",
		Quote: "第一段正文 … 第二段补充",
		Anchor: &comment.Anchor{
			BlockIndex:  0,
			RangeStart:  0,
			RangeEnd:    4,
			StartBlock:  0,
			EndBlock:    1,
			StartOffset: 0,
			EndOffset:   6,
			QuoteHash:   comment.HashQuote("第一段正文 第二段补充"),
		},
		Replies:   []comment.Reply{{ID: "r1", Author: "我", At: time.Now().Unix(), Text: "这里需要确认措辞"}},
		Reactions: []comment.Reaction{{Emoji: "👍", Who: "我"}},
	}
	a.commentThreads = append(a.commentThreads, th)
	a.commentOpen = true
	shot(t, a, "nav-comment-range.png")
}

func shot(t *testing.T, a *app, name string) {
	t.Helper()
	tt := ui.NewTester(a.view, 1280, 800)
	saveScreenshot(t, tt, name)
}
