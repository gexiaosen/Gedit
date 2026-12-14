package docmove

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func existsSet(paths ...string) func(string) bool {
	set := map[string]bool{}
	for _, p := range paths {
		set[p] = true
	}
	return func(p string) bool { return set[p] }
}

func TestResolveKeepsNameWhenTargetFree(t *testing.T) {
	root := "/notes"
	src := "/notes/项目/a.md"
	dst := "/notes/归档"
	res, err := Resolve(root, src, dst, existsSet())
	if err != nil {
		t.Fatal(err)
	}
	if res.Dest != "/notes/归档/a.md" || res.Renamed {
		t.Fatalf("result = %+v", res)
	}
}

func TestResolveRenamesOnFirstConflict(t *testing.T) {
	root := "/notes"
	src := "/notes/a.md"
	dst := "/notes/归档"
	res, err := Resolve(root, src, dst, existsSet("/notes/归档/a.md"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Dest != "/notes/归档/a 2.md" || !res.Renamed {
		t.Fatalf("result = %+v", res)
	}
}

func TestResolveRenamesThroughConflictChain(t *testing.T) {
	root := "/notes"
	src := "/notes/a.md"
	dst := "/notes/归档"
	res, err := Resolve(root, src, dst, existsSet(
		"/notes/归档/a.md",
		"/notes/归档/a 2.md",
		"/notes/归档/a 3.md",
	))
	if err != nil {
		t.Fatal(err)
	}
	if res.Dest != "/notes/归档/a 4.md" || !res.Renamed {
		t.Fatalf("result = %+v", res)
	}
}

func TestResolvePreservesExtension(t *testing.T) {
	root := "/notes"
	src := "/notes/a.xml"
	dst := "/notes/归档"
	res, err := Resolve(root, src, dst, existsSet("/notes/归档/a.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Ext(res.Dest) != ".xml" {
		t.Fatalf("dest = %s", res.Dest)
	}
}

func TestResolveRejectsSameFolder(t *testing.T) {
	root := "/notes"
	src := "/notes/子/a.md"
	_, err := Resolve(root, src, "/notes/子", existsSet())
	if !errors.Is(err, ErrSameFolder) {
		t.Fatalf("err = %v", err)
	}
}

func TestResolveRejectsEscapeOutsideRoot(t *testing.T) {
	root := "/notes"
	cases := [][2]string{
		{"/notes/a.md", "/etc"},
		{"/notes/a.md", "/notes/../escape"},
		{"/etc/a.md", "/notes/归档"},
	}
	for _, c := range cases {
		if _, err := Resolve(root, c[0], c[1], existsSet()); !errors.Is(err, ErrOutsideRoot) {
			t.Fatalf("(%s -> %s) err = %v", c[0], c[1], err)
		}
	}
}

func TestMoveRefusesOverwriteAndLeavesSourceAlone(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.md")
	dst := filepath.Join(dir, "归档", "b.md")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("src"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Move(src, dst); !errors.Is(err, os.ErrExist) {
		t.Fatalf("err = %v", err)
	}
	got, _ := os.ReadFile(src)
	if string(got) != "src" {
		t.Error("source was moved despite the overwrite guard")
	}
	got, _ = os.ReadFile(dst)
	if string(got) != "keep" {
		t.Error("destination was overwritten")
	}
}

func TestMoveRenameOnFreeDestination(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.md")
	dst := filepath.Join(dir, "归档", "b.md")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("src"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Move(src, dst); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(src); !errors.Is(err, os.ErrNotExist) {
		t.Error("source still exists")
	}
	got, _ := os.ReadFile(dst)
	if string(got) != "src" {
		t.Error("destination content missing")
	}
}
