package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/library"
)

// TestGFMTableScreenshots captures the two GFM table degradation scenes: the
// table menu with the export-to-data-table and unsupported-column-width
// entries, and the data table view after conversion.
func TestGFMTableScreenshots(t *testing.T) {
	root := t.TempDir()
	src := "| 姓名 | 城市 |\n| --- | --- |\n| 张三 | 上海\\|浦东 |\n|  | 北京 |\n"
	doc := filepath.Join(root, "演示.md")
	if err := os.WriteFile(doc, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	f, ok := fileNamed(a, "演示.md")
	if !ok {
		t.Fatalf("document not scanned: %+v", a.lib.Files)
	}
	a.open(f)
	a.editing = true

	// 1. Table menu (popover opened by its toolbar button).
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Advance(20 * time.Millisecond)
	if err := tt.Click("表格"); err != nil {
		t.Logf("popover click (non-fatal): %v", err)
	}
	tt.Advance(20 * time.Millisecond)
	saveScreenshot(t, tt, "gfm-table-menu.png")

	// 2. After conversion: the exported CSV data table opens in this window.
	a.convertTableToDataTable()
	tt = ui.NewTester(a.view, 1120, 760)
	tt.Advance(20 * time.Millisecond)
	saveScreenshot(t, tt, "gfm-converted-datatable.png")
}

// TestSpellTehSuggestionScreenshot captures the suggestion menu for a reported
// capitalized near-miss; the first candidate should be "the".
func TestSpellTehSuggestionScreenshot(t *testing.T) {
	root := t.TempDir()
	src := "# 拼写\n\nTeh teh dogg recieve adn.\n"
	doc := filepath.Join(root, "拼写.md")
	if err := os.WriteFile(doc, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	f, ok := fileNamed(a, "拼写.md")
	if !ok {
		t.Fatalf("document not scanned: %+v", a.lib.Files)
	}
	a.open(f)
	a.editing = true
	a.prefs.SpellCheck = true

	a.openSpellMenu()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Advance(20 * time.Millisecond)
	saveScreenshot(t, tt, "spell-suggestion-teh.png")
}

func fileNamed(a *app, name string) (library.File, bool) {
	for _, ff := range a.lib.Files {
		if ff.Name == name {
			return ff, true
		}
	}
	return library.File{}, false
}
