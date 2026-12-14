package libraryroots

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path string, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadMissingReturnsEmpty(t *testing.T) {
	st := Load(filepath.Join(t.TempDir(), "nope.json"))
	if len(st.Roots) != 0 {
		t.Fatalf("roots = %v", st.Roots)
	}
}

func TestLoadCorruptJSONFallsBackToEmpty(t *testing.T) {
	p := filepath.Join(t.TempDir(), "roots.json")
	writeFile(t, p, "{not json")
	st := Load(p)
	if len(st.Roots) != 0 {
		t.Fatalf("roots = %v", st.Roots)
	}
}

func TestLoadCleansEmptyAndDuplicateEntries(t *testing.T) {
	p := filepath.Join(t.TempDir(), "roots.json")
	writeFile(t, p, `{"roots":[
		{"path":"","name":"空"},
		{"path":"/notes/a"},
		{"path":"/Notes/A","name":"重复"},
		{"path":"/notes/b","pinned":true}
	]}`)
	st := Load(p)
	if len(st.Roots) != 2 {
		t.Fatalf("roots = %v", st.Roots)
	}
	if !st.Roots[0].Pinned {
		t.Errorf("pinned root should sort first: %v", st.Roots)
	}
}

func TestAddKeepsOldLibrariesAndMovesNewestFirst(t *testing.T) {
	st := State{Roots: []Root{{Path: "/old"}, {Path: "/mid", Pinned: true, Name: "中"}}}
	st = Add(st, "/new", "")
	st = Add(st, "/old", "")
	if len(st.Roots) != 3 {
		t.Fatalf("roots = %v", st.Roots)
	}
	if st.Roots[0].Path != "/mid" {
		t.Errorf("pinned entry should sort first: %v", st.Roots)
	}
	if st.Roots[1].Path != "/old" || st.Roots[2].Path != "/new" {
		t.Errorf("unpinned entries should keep MRU order: %v", st.Roots)
	}
	var mid *Root
	for i := range st.Roots {
		if st.Roots[i].Path == "/mid" {
			mid = &st.Roots[i]
		}
	}
	if mid == nil || !mid.Pinned || mid.Name != "中" {
		t.Errorf("existing entry lost flag or name: %+v", mid)
	}
}

func TestAddPreservesPinnedWhenReopened(t *testing.T) {
	st := State{Roots: []Root{{Path: "/notes", Pinned: true, Name: "笔记"}}}
	st = Add(st, "/notes", "")
	if len(st.Roots) != 1 || !st.Roots[0].Pinned || st.Roots[0].Name != "笔记" {
		t.Fatalf("entry = %+v", st.Roots)
	}
}

func TestTogglePinnedFlipsMarker(t *testing.T) {
	st := State{Roots: []Root{{Path: "/notes"}}}
	st = TogglePinned(st, "/notes")
	if !st.Roots[0].Pinned {
		t.Fatal("pinned should be true")
	}
	st = TogglePinned(st, "/notes")
	if st.Roots[0].Pinned {
		t.Fatal("pinned should be false")
	}
}

func TestSaveIsAtomicAndRoundTrips(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "nested", "roots.json")
	in := State{Roots: []Root{
		{Path: "/notes", Name: "笔记", Pinned: true},
		{Path: "/docs"},
	}}
	if err := Save(p, in); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var raw State
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("saved file is not valid JSON: %v", err)
	}
	got := Load(p)
	if len(got.Roots) != 2 {
		t.Fatalf("round trip = %v", got.Roots)
	}
	if got.Roots[0].Name != "笔记" || !got.Roots[0].Pinned {
		t.Fatalf("root = %+v", got.Roots[0])
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Errorf("temporary file left behind: %s", e.Name())
		}
	}
}

func TestDisplayFallsBackToBaseName(t *testing.T) {
	if got := Display(Root{Path: "/home/eason/notes"}); got != "notes" {
		t.Errorf("Display = %q", got)
	}
	if got := Display(Root{Path: "/home/eason/notes", Name: "我的笔记"}); got != "我的笔记" {
		t.Errorf("Display = %q", got)
	}
}
