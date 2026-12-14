package pins

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, root, name, data string) string {
	t.Helper()
	dir := filepath.Join(root, ".gedit")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadMissingReturnsEmpty(t *testing.T) {
	st := Load(t.TempDir())
	if len(st.Pins) != 0 {
		t.Fatalf("pins = %v", st.Pins)
	}
}

func TestLoadCorruptJSONFallsBackToEmpty(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "pins.json", "{broken")
	st := Load(root)
	if len(st.Pins) != 0 {
		t.Fatalf("pins = %v", st.Pins)
	}
}

func TestValidateDropsMissingDocuments(t *testing.T) {
	st := State{Pins: []Entry{
		{Rel: "kept.md", At: 2},
		{Rel: "gone.md", At: 1},
	}}
	got := st.Validate(func(rel string) bool { return rel == "kept.md" })
	if len(got.Pins) != 1 || got.Pins[0].Rel != "kept.md" {
		t.Fatalf("pins = %v", got.Pins)
	}
}

func TestToggleAddsThenRemovesAndPersists(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	st, err := Toggle(root, "笔记/a.md", now)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Has("笔记/a.md") {
		t.Fatal("pin should exist after toggle on")
	}
	// The saved file is valid JSON and stores the relative path.
	data, _ := os.ReadFile(Path(root))
	var raw State
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("saved pins are not JSON: %v", err)
	}
	if raw.Pins[0].Rel != "笔记/a.md" {
		t.Fatalf("rel = %q", raw.Pins[0].Rel)
	}
	st, err = Toggle(root, "笔记/a.md", now)
	if err != nil {
		t.Fatal(err)
	}
	if st.Has("笔记/a.md") {
		t.Fatal("pin should be gone after toggle off")
	}
	if len(Load(root).Pins) != 0 {
		t.Fatal("removed pin should not survive reload")
	}
}

func TestOrderedSortsByPinTime(t *testing.T) {
	st := State{Pins: []Entry{{Rel: "b.md", At: 30}, {Rel: "a.md", At: 10}, {Rel: "c.md", At: 20}}}
	got := st.Ordered()
	if got[0].Rel != "a.md" || got[1].Rel != "c.md" || got[2].Rel != "b.md" {
		t.Fatalf("order = %v", got)
	}
}

func TestSaveNormalizesEscapingAndDuplicates(t *testing.T) {
	root := t.TempDir()
	st := State{Pins: []Entry{
		{Rel: "../escape.md", At: 1},
		{Rel: "dup.md", At: 2},
		{Rel: "dup.md", At: 3},
		{Rel: "ok.md", At: 4},
	}}
	if err := Save(root, st); err != nil {
		t.Fatal(err)
	}
	got := Load(root)
	if len(got.Pins) != 2 {
		t.Fatalf("pins = %v", got.Pins)
	}
	rels := map[string]bool{}
	for _, e := range got.Pins {
		rels[e.Rel] = true
	}
	if !rels["dup.md"] || !rels["ok.md"] || rels["../escape.md"] {
		t.Fatalf("pins = %v", got.Pins)
	}
	entries, _ := os.ReadDir(Dir(root))
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Errorf("temporary file left behind: %s", e.Name())
		}
	}
}

func TestRenameRelKeepsPinTime(t *testing.T) {
	root := t.TempDir()
	if _, err := Toggle(root, "old/a.md", time.Unix(0, 123)); err != nil {
		t.Fatal(err)
	}
	st, err := RenameRel(root, "old/a.md", "new/a.md")
	if err != nil {
		t.Fatal(err)
	}
	if !st.Has("new/a.md") || st.Has("old/a.md") {
		t.Fatalf("pins = %v", st.Pins)
	}
	if st.Pins[0].At != 123 {
		t.Fatalf("At = %d, want 123", st.Pins[0].At)
	}
	if !Load(root).Has("new/a.md") {
		t.Fatal("renamed pin should survive reload")
	}
}

func TestRenameRelIgnoresUnpinnedDocument(t *testing.T) {
	root := t.TempDir()
	st, err := RenameRel(root, "absent.md", "moved.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Pins) != 0 {
		t.Fatalf("pins = %v", st.Pins)
	}
}
