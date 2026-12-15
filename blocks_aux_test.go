package main

// Unit coverage for the auxiliary-block input layer: the shared insert list
// behind the palette and the slash menu, the soft prefix formatter, and the
// fence hook registration. Block storage / round-trip coverage lives in
// internal/docxml/aux_test.go.

import (
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func TestFormatPrefix(t *testing.T) {
	cases := []struct {
		marker string
		want   string
		ok     bool
	}{
		{"#", "# ", true},
		{"##", "## ", true},
		{"######", "###### ", true},
		{"-", "- ", true},
		{"*", "- ", true},
		{"[]", "- [ ] ", true},
		{"[ ]", "- [ ] ", true},
		{"1.", "1. ", true},
		{">", "> ", true},
		{"", "", false},
		{"#x", "", false},
		{"- [ ] done", "", false},
	}
	for _, c := range cases {
		got, ok := FormatPrefix(c.marker)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("FormatPrefix(%q) = %q, %v; want %q, %v", c.marker, got, ok, c.want, c.ok)
		}
	}
}

func TestIsLoneFence(t *testing.T) {
	cases := map[string]bool{
		"```":     true,
		"~~~":     true,
		" ```":    true,
		"```   ":  true,
		"```go":   false,
		"~~~js":   false,
		"x```":    false,
		"``` ```": false,
		"":        false,
	}
	for line, want := range cases {
		if got := IsLoneFence(line); got != want {
			t.Errorf("IsLoneFence(%q) = %v, want %v", line, got, want)
		}
	}
}

func TestAutoFenceCode(t *testing.T) {
	t.Run("lone fence becomes skeleton", func(t *testing.T) {
		st := &editor.State{Buffer: editor.NewBuffer("```")}
		st.Select(3, 3)
		if !autoFenceCode(st) {
			t.Fatal("autoFenceCode = false, want true")
		}
		if got := st.Buffer.String(); got != "```\n\n```" {
			t.Errorf("buffer = %q, want %q", got, "```\n\n```")
		}
		if st.Cursor() != 4 {
			t.Errorf("cursor = %d, want 4 (between fences)", st.Cursor())
		}
	})
	t.Run("text after marker stays untouched", func(t *testing.T) {
		st := &editor.State{Buffer: editor.NewBuffer("```go")}
		st.Select(3, 3)
		if autoFenceCode(st) {
			t.Fatal("autoFenceCode = true, want false")
		}
		if got := st.Buffer.String(); got != "```go" {
			t.Errorf("buffer changed to %q", got)
		}
	})
	t.Run("empty caret stays untouched", func(t *testing.T) {
		st := &editor.State{Buffer: editor.NewBuffer("")}
		if autoFenceCode(st) {
			t.Fatal("autoFenceCode = true, want false on empty line")
		}
	})
}

func TestInsertCatalogSharedWithPalette(t *testing.T) {
	root := t.TempDir()
	a := newApp(root)

	insert := a.insertItems()
	if len(insert) != len(insertCatalog()) {
		t.Fatalf("insert items %d, catalog %d", len(insert), len(insertCatalog()))
	}
	seen := map[string]bool{}
	for _, it := range insert {
		if seen[it.ID] {
			t.Errorf("duplicate insert id %s", it.ID)
		}
		seen[it.ID] = true
		if it.Title == "" || it.Keywords == "" {
			t.Errorf("insert item %s missing title/keywords", it.ID)
		}
	}

	// The command palette must list the exact same insert items: there is one
	// shared list, not a palette copy and a slash-menu copy.
	commands := a.commandItems()
	inCommand := map[string]bool{}
	for _, it := range commands {
		inCommand[it.ID] = true
	}
	for id := range seen {
		if !inCommand[id] {
			t.Errorf("insert item %s missing from palette command list", id)
		}
	}
	// No second copy: each block: id appears exactly once in the palette list.
	count := map[string]int{}
	for _, it := range commands {
		count[it.ID]++
	}
	for id, n := range count {
		if n > 1 {
			t.Errorf("command id %s listed %d times", id, n)
		}
	}
}

func TestAuxHooksRegistered(t *testing.T) {
	root := t.TempDir()
	a := newApp(root)
	hooks := a.codeHooks()
	for _, lang := range []string{"query", "sub-page-list", "datatable"} {
		if _, ok := hooks[lang]; !ok {
			t.Errorf("missing fence hook %q", lang)
		}
	}
}

func TestInsertUnknownKindNoPanic(t *testing.T) {
	root := t.TempDir()
	a := newApp(root)
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("unknown insert kind panicked: %v", r)
		}
	}()
	if a.runInsert("does-not-exist") {
		t.Error("unknown kind must report false")
	}
}
