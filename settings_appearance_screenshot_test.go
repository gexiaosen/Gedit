package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/vim"
)

// TestSettingsAppearanceScreenshots renders the Z06–Z10/A02/A03/A05 surfaces
// to testdata/screenshots. Like the other screenshot tests it is skipped
// unless GEDIT_WRITE_SHOTS=1; the CI gate runs the headless unit tests only.
func TestSettingsAppearanceScreenshots(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the settings/appearance screenshots")
	}
	root := os.Getenv("GEDIT_LIBRARY_ROOT")
	if root == "" {
		root = t.TempDir()
	}
	note := `# 设置与外观演示

The qick brown fox jumps over the lazy dog. Another misspeling word here.

Markdown, Go, API, XML and camelCase are not flagged.

计算示例：1+2= 也会在源码编辑器回车时求值。
`
	if err := os.WriteFile(filepath.Join(root, "外观演示.md"), []byte(note), 0o644); err != nil {
		t.Fatal(err)
	}
	themeDir := filepath.Join(root, ".gedit", "themes")
	if err := os.MkdirAll(themeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	night := `/*
 * Name: Night Owl
 * Author: Eason
 * Version: 1.2.0
 */
:root { --bg: #1e1e2e; --text: #e4e4ef; --code-bg: #151522; }
[data-theme="dark"] { --bg: #0b0b12; --text: #f0f0f8; }
`
	if err := os.WriteFile(filepath.Join(themeDir, "night.css"), []byte(night), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "night.dark.css"),
		[]byte(`:root { --bg: #000000; --text: #ffffff; }`), 0o644); err != nil {
		t.Fatal(err)
	}

	a := newApp(root)
	var doc library.File
	found := false
	for _, f := range a.lib.Files {
		if strings.Contains(f.Name, "外观演示") || strings.Contains(f.Rel, "外观演示") {
			doc = f
			found = true
			break
		}
	}
	if !found {
		for _, f := range a.lib.Files {
			doc = f
			found = true
			break
		}
	}
	if !found || doc.Path == "" {
		t.Fatal("sample note not scanned")
	}
	a.open(doc)
	a.editing = true
	a.prefs.SpellCheck = true
	a.prefs.SpellLangFrontMatter = true
	a.prefs.CJKSpacing = true
	a.prefs.AutoCalculate = true
	a.prefs.VimKeys = true
	a.prefs.EmojiStyle = "text"
	a.emojiStyleChoice = 1
	a.fontStore.AddFavorite("Noto Sans SC")
	a.fontStore.NoteRecent("JetBrains Mono")
	_ = a.fontStore.Save()

	// Z06: spell wavy marks in the source editor, hover suggestions wired.
	tt := ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "z06-spell-marks.png")

	// Z07: Vim Visual mode stays on top of the spell marks; the two do not
	// remove each other's markers.
	a.vimMachine.Mode = vim.Visual
	tt = ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "z07-vim-experience.png")
	a.vimMachine.Mode = vim.Normal

	// Z08: shortcut registry sheet with search, edit / clear / reset rows.
	a.shortcutsOpen = true
	tt = ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "z08-shortcuts.png")
	a.shortcutsOpen = false

	// Z09: behavior switches with their source / rich / both range labels.
	a.appearanceOpen = true
	tt = ui.NewTester(a.view, 1120, 2300)
	saveScreenshot(t, tt, "z09-behavior-switches.png")

	// Z10: paragraph gap and heading scale sliders over the live preview.
	tt = ui.NewTester(a.view, 1120, 2300)
	saveScreenshot(t, tt, "z10-typography-preview.png")

	// A02: theme list with display name, author, version and dark variant.
	tt = ui.NewTester(a.view, 1120, 2300)
	saveScreenshot(t, tt, "a02-themes-list.png")

	// A03: font selectors with favorites and recent families.
	tt = ui.NewTester(a.view, 1120, 2300)
	saveScreenshot(t, tt, "a03-fonts-favorites.png")

	// A05: emoji picker with search, categories and recent row.
	a.appearanceOpen = false
	a.emojiPickerOpen = true
	tt = ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "a05-emoji-picker.png")
}
