package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/vim"
)

// spellVimSample contains two misspellings (qick, misspeling) alongside
// words the checker must skip: common technical terms, an all-caps
// abbreviation, and a camelCase identifier.
const spellVimSample = `# 拼写与 Vim 演示

The qick brown fox jumps over the lazy dog.

Another misspeling word sits on this line.

Markdown, Go, API, XML, JSON and camelCase are not flagged.
`

func writeSpellVimSample(t *testing.T, root string) {
	t.Helper()
	p := filepath.Join(root, "演示.md")
	if err := os.WriteFile(p, []byte(spellVimSample), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestSpellVimScreenshots drives the enabled spell checker and Vim machine
// through the headless tester and saves the acceptance screenshots: the
// wavy underline with status bar, the suggestion menu, the user dictionary
// row after adding a word, and the Normal / Insert / Visual status chips.
func TestSpellVimScreenshots(t *testing.T) {
	root := t.TempDir()
	writeSpellVimSample(t, root)
	a := newApp(root)

	var f library.File
	for _, ff := range a.lib.Files {
		if ff.Name == "演示.md" {
			f = ff
		}
	}
	if f.Path == "" {
		t.Fatalf("sample file not scanned: %+v", a.lib.Files)
	}
	a.open(f)
	a.editing = true
	a.prefs.SpellCheck = true

	// 1. Wavy underline plus the spell status bar.
	tt := ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "spell-underline.png")

	// 2. Suggestion menu with candidates for the selected misspelling.
	a.openSpellMenu()
	tt = ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "spell-suggestions.png")

	// 3. Add the selected word to the user dictionary; the menu keeps open
	// and lists the saved user words.
	a.addSelectedToDictionary()
	tt = ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "spell-dictionary.png")

	// 4-6. Vim status chips for Normal, Insert and Visual. Close the spell
	// menu first so the editor and status chip are unobstructed.
	a.spellMenuOpen = false
	a.prefs.VimKeys = true
	a.vimMachine.Mode = vim.Normal
	tt = ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "vim-normal.png")

	a.vimMachine.Mode = vim.Insert
	tt = ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "vim-insert.png")

	a.vimMachine.Mode = vim.Visual
	tt = ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "vim-visual.png")
}
