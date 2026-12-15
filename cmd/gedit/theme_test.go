package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestThemeCLI(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".gedit", "themes")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "warm.css"), []byte("--bg: #112233;"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer

	if code := run([]string{"--json", "-L", root, "theme", "list"}, &out, &errBuf); code != 0 {
		t.Fatalf("list exit = %d err=%s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), `"name":"warm"`) || strings.Contains(out.String(), `"active":true`) {
		t.Fatalf("list payload = %s", out.String())
	}
	out.Reset()
	if code := run([]string{"--json", "-L", root, "theme", "apply", "warm"}, &out, &errBuf); code != 0 {
		t.Fatalf("apply exit = %d err=%s", code, errBuf.String())
	}
	out.Reset()
	if code := run([]string{"--json", "-L", root, "theme", "list"}, &out, &errBuf); code != 0 {
		t.Fatalf("list after apply exit = %d", code)
	}
	if !strings.Contains(out.String(), `"active":true`) {
		t.Fatalf("active flag missing after apply: %s", out.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"--json", "-L", root, "theme", "apply", "missing"}, &out, &errBuf); code == 0 {
		t.Fatal("applying a missing theme must fail with exit 1")
	}
	if code := run([]string{"-L", root, "theme", "apply", "none"}, &out, &errBuf); code != 0 {
		t.Fatalf("clear theme exit = %d", code)
	}
	out.Reset()
	if code := run([]string{"-L", root, "theme", "path"}, &out, &errBuf); code != 0 {
		t.Fatalf("theme path exit = %d", code)
	}
	if !strings.Contains(out.String(), filepath.Join(".gedit", "themes")) {
		t.Fatalf("theme path output = %s", out.String())
	}
}
