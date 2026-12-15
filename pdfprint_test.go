package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gexiaosen/gedit/internal/library"
)

func writePrintTestDoc(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWritePDFHandlerStatusAndFile(t *testing.T) {
	root := t.TempDir()
	writePrintTestDoc(t, root, "note.md", "# 中文 PDF 处理\n\n正文段落，含 **粗体** 与 `代码`。\n")
	a := newApp(root)
	f := testFileRel(t, a, "note.md")
	a.open(f)

	out := filepath.Join(t.TempDir(), "note.pdf")
	a.writePDF(f.Rel, out)
	if strings.Contains(a.opErr, "未找到 PDF 转换器") {
		t.Skipf("no PDF converter on this machine: %s", a.opErr)
	}
	if a.opErr != "" {
		t.Fatalf("opErr = %s", a.opErr)
	}
	if !strings.HasPrefix(a.status, "已导出 PDF") {
		t.Fatalf("status = %q", a.status)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("handler output is not a PDF: %q", data[:16])
	}
	if len(data) <= 1024 {
		t.Fatalf("PDF too small: %d bytes", len(data))
	}
}

func TestPrintScratchHTML(t *testing.T) {
	root := t.TempDir()
	writePrintTestDoc(t, root, "note.md", "# 打印临时 HTML\n\n正文内容。\n")
	a := newApp(root)
	a.open(testFileRel(t, a, "note.md"))

	path, dir, err := a.writeScratchHTML()
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	for _, want := range []string{"<!doctype html>", "<h1>打印临时 HTML</h1>", "正文内容。"} {
		if !strings.Contains(html, want) {
			t.Fatalf("scratch HTML missing %q", want)
		}
	}
	if strings.Contains(html, "@page") {
		t.Fatal("print scratch HTML must not carry the PDF-only print CSS")
	}
}

func testFileRel(t *testing.T, a *app, rel string) library.File {
	t.Helper()
	for _, ff := range a.lib.Files {
		if ff.Rel == rel {
			return ff
		}
	}
	t.Fatalf("%s not scanned: %+v", rel, a.lib.Files)
	return library.File{}
}
