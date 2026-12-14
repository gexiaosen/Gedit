package safety

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
	"time"
)

func TestRecoverTempsRemovesOnlyOldTempFiles(t *testing.T) {
	root := t.TempDir()
	now := time.Now()

	layout := map[string]time.Duration{
		".note.md.tmp-100":     -2 * time.Hour,
		"sub/.draft.tmp-101":   -2 * time.Hour,
		".fresh.md.tmp-102":    -time.Minute,
		".gedit/inner.tmp-103": -2 * time.Hour,
		".trash/old.tmp-104":   -2 * time.Hour,
		"plain.md":             -2 * time.Hour,
		".hidden.md":           -2 * time.Hour,
		"sub/notes.tmp-105.md": -2 * time.Hour,
	}
	for rel, age := range layout {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("MkdirAll %s: %v", rel, err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatalf("WriteFile %s: %v", rel, err)
		}
		mtime := now.Add(age)
		if err := os.Chtimes(p, mtime, mtime); err != nil {
			t.Fatalf("Chtimes %s: %v", rel, err)
		}
	}

	removed, err := RecoverTemps(root, time.Hour, now)
	if err != nil {
		t.Fatalf("RecoverTemps: %v", err)
	}
	var got []string
	for _, p := range removed {
		rel, err := filepath.Rel(root, p)
		if err != nil {
			t.Fatalf("Rel: %v", err)
		}
		got = append(got, filepath.ToSlash(rel))
	}
	sort.Strings(got)
	want := []string{".note.md.tmp-100", "sub/.draft.tmp-101"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("removed = %v, want %v", got, want)
	}

	kept := []string{
		".fresh.md.tmp-102",
		".gedit/inner.tmp-103",
		".trash/old.tmp-104",
		"plain.md",
		".hidden.md",
		"sub/notes.tmp-105.md",
	}
	for _, rel := range kept {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Errorf("kept %s missing: %v", rel, err)
		}
	}
}

// TestRecoverTempsCleansWritingLeftovers reproduces P2-4: a crash between the
// snapshot temp file and its rename leaves a `.snap.writing` behind under
// `.gedit/versions`; startup recovery must remove it like any other temp,
// while snapshots, the lock and anything younger than the cutoff survive.
func TestRecoverTempsCleansWritingLeftovers(t *testing.T) {
	root := t.TempDir()
	now := time.Now()

	layout := map[string]time.Duration{
		".gedit/versions/abc/123.snap.writing": -2 * time.Hour,
		".gedit/versions/abc/124.snap.writing": -time.Minute,
		".gedit/versions/abc/123.snap":         -2 * time.Hour,
		".gedit/lock":                          -2 * time.Hour,
		".gedit/props.writing":                 -2 * time.Hour,
	}
	for rel, age := range layout {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("MkdirAll %s: %v", rel, err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatalf("WriteFile %s: %v", rel, err)
		}
		mtime := now.Add(age)
		if err := os.Chtimes(p, mtime, mtime); err != nil {
			t.Fatalf("Chtimes %s: %v", rel, err)
		}
	}

	removed, err := RecoverTemps(root, time.Hour, now)
	if err != nil {
		t.Fatalf("RecoverTemps: %v", err)
	}
	var got []string
	for _, p := range removed {
		rel, err := filepath.Rel(root, p)
		if err != nil {
			t.Fatalf("Rel: %v", err)
		}
		got = append(got, filepath.ToSlash(rel))
	}
	sort.Strings(got)
	want := []string{".gedit/props.writing", ".gedit/versions/abc/123.snap.writing"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("removed = %v, want %v", got, want)
	}

	kept := []string{
		".gedit/versions/abc/124.snap.writing",
		".gedit/versions/abc/123.snap",
		".gedit/lock",
	}
	for _, rel := range kept {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Errorf("kept %s missing: %v", rel, err)
		}
	}
}
