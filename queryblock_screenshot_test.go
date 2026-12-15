package main

// Screenshot evidence for the embedded ```query block: the read-only result
// table with its "N 行 · 来源 …" caption. Like the other shot tests it is
// skipped unless GEDIT_WRITE_SHOTS=1, and opens on a copied sample library.

import (
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func copySampleLibraryShot(t *testing.T, dst string) {
	t.Helper()
	src := filepath.Join("testdata", "sample-library")
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := copyTreeShot(s, d); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := copyFileShot(s, d); err != nil {
			t.Fatal(err)
		}
	}
}

func copyTreeShot(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := copyTreeShot(s, d); err != nil {
				return err
			}
			continue
		}
		if err := copyFileShot(s, d); err != nil {
			return err
		}
	}
	return nil
}

func copyFileShot(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func TestWriteQueryBlockShot(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the query-block screenshot")
	}
	root := t.TempDir()
	copySampleLibraryShot(t, root)

	report := "查询概览.md"
	body := "# 项目概览\n\n" +
		"```query\n" +
		"table: 项目清单.csv\n" +
		"filter: 状态 = 进行中\n" +
		"columns: 项目, 负责人, 预算\n" +
		"sort: 预算 desc\n" +
		"limit: 5\n" +
		"```\n"
	if err := os.WriteFile(filepath.Join(root, report), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	a := newApp(root)
	for _, f := range a.visible {
		if f.Rel == report {
			a.open(f)
			break
		}
	}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Advance(20 * time.Millisecond)
	img := tt.Image()
	if err := os.MkdirAll(filepath.Join("testdata", "screenshots"), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join("testdata", "screenshots", "sqlite-query-block.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote testdata/screenshots/sqlite-query-block.png")
}
