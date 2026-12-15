package libraryroots

import "testing"

func TestMountAppendsNewAndKeepsExistingPosition(t *testing.T) {
	st := State{Roots: []Root{{Path: "/a", Name: "甲"}, {Path: "/b", Pinned: true}}}
	st = Mount(st, "/c", "丙")
	st = Mount(st, "/b", "改名")
	if len(st.Roots) != 3 {
		t.Fatalf("roots = %v", st.Roots)
	}
	// Pinned favorites sort ahead of unpinned ones; within each group the
	// mounted order is stable.
	if st.Roots[0].Path != "/b" || st.Roots[1].Path != "/a" || st.Roots[2].Path != "/c" {
		t.Errorf("order = %v", st.Roots)
	}
	if st.Roots[0].Name != "改名" || !st.Roots[0].Pinned {
		t.Errorf("existing entry lost flag/name: %+v", st.Roots[0])
	}
}

func TestUnmountRemovesOnlyTarget(t *testing.T) {
	st := State{Roots: []Root{{Path: "/a"}, {Path: "/b"}, {Path: "/c"}}}
	st = Unmount(st, "/b")
	if len(st.Roots) != 2 || st.Roots[0].Path != "/a" || st.Roots[1].Path != "/c" {
		t.Fatalf("roots = %v", st.Roots)
	}
	if st = Unmount(st, "/missing"); len(st.Roots) != 2 {
		t.Fatalf("missing root should be ignored: %v", st.Roots)
	}
}

func TestRenameSetsAndClearsDisplayName(t *testing.T) {
	st := State{Roots: []Root{{Path: "/a", Name: "旧"}}}
	st = Rename(st, "/a", "新")
	if st.Roots[0].Name != "新" {
		t.Fatalf("name = %q", st.Roots[0].Name)
	}
	st = Rename(st, "/a", "")
	if st.Roots[0].Name != "" {
		t.Fatalf("cleared name = %q", st.Roots[0].Name)
	}
}

func TestMoveReordersAndIgnoresOutOfRange(t *testing.T) {
	st := State{Roots: []Root{{Path: "/a"}, {Path: "/b"}, {Path: "/c"}}}
	st = Move(st, 0, 2)
	if st.Roots[0].Path != "/b" || st.Roots[1].Path != "/c" || st.Roots[2].Path != "/a" {
		t.Errorf("move forward = %v", st.Roots)
	}
	st = Move(st, 2, 0)
	if st.Roots[0].Path != "/a" || st.Roots[1].Path != "/b" || st.Roots[2].Path != "/c" {
		t.Errorf("move back = %v", st.Roots)
	}
	before := len(st.Roots)
	if st = Move(st, -1, 0); len(st.Roots) != before {
		t.Fatal("negative index must be ignored")
	}
	if st = Move(st, 3, 0); len(st.Roots) != before {
		t.Fatal("out-of-range index must be ignored")
	}
	if i := Index(st, "/b"); i != 1 {
		t.Errorf("Index = %d", i)
	}
	if i := Index(st, "/missing"); i != -1 {
		t.Errorf("missing Index = %d", i)
	}
}

// TestLegacySingleLibraryLoadsAsOneMountedRoot guards the migration promise:
// an old settings file carrying one recent library must deserialize as one
// mounted root without dropping its name or pinned flag.
func TestLegacySingleLibraryLoadsAsOneMountedRoot(t *testing.T) {
	old := `{"roots":[{"path":"/home/eason/Notes","name":"笔记","pinned":true}]}`
	p := t.TempDir() + "/roots.json"
	writeFile(t, p, old)
	st := Load(p)
	if len(st.Roots) != 1 {
		t.Fatalf("roots = %v", st.Roots)
	}
	r := st.Roots[0]
	if r.Path != "/home/eason/Notes" || r.Name != "笔记" || !r.Pinned {
		t.Fatalf("entry = %+v", r)
	}
}
