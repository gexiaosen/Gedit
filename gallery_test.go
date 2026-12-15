package main

// Screenshot acceptance for the component gallery and the two migrated
// controls. The gallery shots go to screenshots/gallery/; the migration
// comparison shots go to screenshots/gallery/migration/.

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/ui/components"
)

// saveGalleryShot writes one tester frame to screenshots/gallery/<name>.
func saveGalleryShot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := filepath.Join("screenshots", "gallery", filepath.Dir(name))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join("screenshots", "gallery", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// TestGalleryScreenshots renders the gallery in light and dark, top and
// middle frame each. The middle frame hides the first sections through
// gallerySectionOffset, a test-only knob the app itself keeps at zero.
func TestGalleryScreenshots(t *testing.T) {
	a := newApp(t.TempDir())
	a.galleryOpen = true

	shots := []struct {
		dark   bool
		middle bool
		name   string
	}{
		{false, false, "light-top.png"},
		{false, true, "light-mid.png"},
		{true, false, "dark-top.png"},
		{true, true, "dark-mid.png"},
	}
	for _, s := range shots {
		a.galleryTheme = 0
		if s.dark {
			a.galleryTheme = 1
		}
		a.gallerySectionOffset = 0
		if s.middle {
			a.gallerySectionOffset = 8
		}
		tt := ui.NewTester(a.view, 1280, 1600)
		saveGalleryShot(t, tt, s.name)
	}
}

// TestGalleryFilter checks that the search box hides sections that do not
// match the query and keeps the matching one.
func TestGalleryFilter(t *testing.T) {
	a := newApp(t.TempDir())
	a.galleryOpen = true
	a.galleryQuery = "骨架"

	tt := ui.NewTester(a.view, 1000, 700)
	texts := tt.Texts()
	if !slices.Contains(texts, "加载骨架") {
		t.Fatalf("filtered section missing; texts: %v", texts)
	}
	if slices.Contains(texts, "按钮") {
		t.Fatalf("non-matching section still visible; texts: %v", texts)
	}
}

// TestMigrationComparisonShots renders the original markup beside the migrated
// component for the two hand-migrated spots, so a visual parity check has a
// side-by-side record. The left half reproduces the HEAD markup; the right
// half uses components.EmptyState and components.IconButton.
func TestMigrationComparisonShots(t *testing.T) {
	// 1. Sidebar empty state: original column + texts on the left, EmptyState
	// on the right.
	empty := ui.NewTester(func(c *ui.Context) {
		th := c.Theme()
		ui.Row(c).Gap(24).Padding(20).Children(func() {
			ui.Column(c).Grow(1).Gap(6).Children(func() {
				ui.Text(c, "迁移前").FontSize(11).TextColor(th.TextMuted)
				ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, "这个文件夹还没有文档").FontSize(13).TextColor(th.TextMuted)
					ui.Text(c, "支持 .md、.markdown 和 .xml").FontSize(11).TextColor(th.TextMuted)
				})
			})
			ui.Column(c).Grow(1).Gap(6).Children(func() {
				ui.Text(c, "迁移后").FontSize(11).TextColor(th.TextMuted)
				components.EmptyState(c, components.EmptyStateOptions{
					Title:  "这个文件夹还没有文档",
					Detail: "支持 .md、.markdown 和 .xml",
				})
			})
		})
	}, 900, 360)
	saveGalleryShot(t, empty, "migration/empty-state-before-after.png")

	// 2. Top bar back / forward icon buttons: original square Buttons on the
	// left, IconButton on the right; both disabled as on a fresh history.
	nav := ui.NewTester(func(c *ui.Context) {
		th := c.Theme()
		ui.Row(c).Gap(24).Padding(20).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, "迁移前").FontSize(11).TextColor(th.TextMuted)
				ui.Row(c).Gap(8).Children(func() {
					origBack := ui.Button(c, "←").Label("后退").Tooltip("后退").FontSize(12).Width(24).Height(22).Padding(0, 0).Disabled(true)
					origFwd := ui.Button(c, "→").Label("前进").Tooltip("前进").FontSize(12).Width(24).Height(22).Padding(0, 0).Disabled(true)
					_ = origBack
					_ = origFwd
				})
			})
			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, "迁移后").FontSize(11).TextColor(th.TextMuted)
				ui.Row(c).Gap(8).Children(func() {
					components.IconButton(c, components.IconButtonOptions{Glyph: "←", Label: "后退", Tooltip: "后退", Disabled: true})
					components.IconButton(c, components.IconButtonOptions{Glyph: "→", Label: "前进", Tooltip: "前进", Disabled: true})
				})
			})
		})
	}, 900, 220)
	saveGalleryShot(t, nav, "migration/back-forward-before-after.png")
}
