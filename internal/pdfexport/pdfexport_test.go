package pdfexport

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gexiaosen/gedit/internal/export"
)

func setEnv(t *testing.T, key, value string) {
	t.Helper()
	old, ok := os.LookupEnv(key)
	if err := os.Setenv(key, value); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if ok {
			os.Setenv(key, old)
		} else {
			os.Unsetenv(key)
		}
	})
}

// isolatedEnv empties PATH and clears GEDIT_PDF_ENGINE so the test controls
// exactly which converter (if any) is visible.
func isolatedEnv(t *testing.T) {
	t.Helper()
	setEnv(t, "PATH", t.TempDir())
	setEnv(t, "GEDIT_PDF_ENGINE", "")
}

func writeFakeEngine(t *testing.T, dir, name, script string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

const dummyPDF = "%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\ntrailer << /Size 1 >>\n%%EOF\n"

func TestPrintCSSInjection(t *testing.T) {
	base := export.MarkdownToHTML("# 标题", "标题")
	if strings.Contains(base, "@page") || strings.Contains(base, "print-color-adjust") {
		t.Fatal("plain HTML export must not carry print-only CSS")
	}
	printHTML := withPrintCSS(base)
	for _, want := range []string{
		"@page { size: A4",
		"print-color-adjust: exact",
		"-webkit-print-color-adjust: exact",
	} {
		if !strings.Contains(printHTML, want) {
			t.Fatalf("print HTML missing %q", want)
		}
	}
}

func TestRenderNoConverter(t *testing.T) {
	// 本机若装了 Chromium / Chrome / WeasyPrint / Pandoc（含 /Applications 下的
	// 应用包），转换器探测会成功，这个「无转换器」场景就不成立；此时跳过而不是
	// 假装失败，诊断文案由 TestRenderConverterMissingIsDiagnostic 覆盖。
	if c, err := findConverter(); err == nil {
		t.Skipf("本机已装 PDF 引擎 %s，跳过无转换器场景", c.name)
	}
	isolatedEnv(t)
	_, err := Render("<html><body>x</body></html>")
	if err == nil {
		t.Fatal("expected a diagnostic error when no converter exists")
	}
	diagnostic := false
	for _, want := range []string{"PDF", "Chromium", "WeasyPrint", "Pandoc"} {
		if strings.Contains(err.Error(), want) {
			diagnostic = true
		}
	}
	if !diagnostic {
		t.Fatalf("error is not diagnostic: %v", err)
	}
	t.Log(err)
}

func TestRenderEnvEngineMissing(t *testing.T) {
	isolatedEnv(t)
	setEnv(t, "GEDIT_PDF_ENGINE", "/nonexistent/gedit-pdf-fake")
	_, err := Render("<html><body>x</body></html>")
	if err == nil {
		t.Fatal("expected error for a missing GEDIT_PDF_ENGINE executable")
	}
	if !strings.Contains(err.Error(), "GEDIT_PDF_ENGINE") {
		t.Fatalf("error should name the env var: %v", err)
	}
}

func TestExportWithFakeEngine(t *testing.T) {
	isolatedEnv(t)
	bin := t.TempDir()
	// Named weasyprint so kindOf classifies it as a weasyprint-style engine:
	// argv[1] is the HTML file, argv[2] the PDF file to write.
	script := "#!/bin/sh\nprintf '%s' '" + strings.ReplaceAll(dummyPDF, "'", "'\\''") + "' > \"$2\"\n"
	engine := writeFakeEngine(t, bin, "weasyprint", script)
	setEnv(t, "GEDIT_PDF_ENGINE", engine)

	outDir := t.TempDir()
	out := filepath.Join(outDir, "note.pdf")
	n, err := Export("<html><body>中文测试</body></html>", out)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("output is not a PDF: %q", data[:20])
	}
	if int64(len(data)) != n {
		t.Fatalf("Export size = %d, file size %d", n, len(data))
	}
	// A successful export leaves only the target file behind.
	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "note.pdf" {
		t.Fatalf("stray files left next to target: %v", entries)
	}
}

func TestConverterFailureLeavesNoFile(t *testing.T) {
	isolatedEnv(t)
	bin := t.TempDir()
	engine := writeFakeEngine(t, bin, "chromium-fail", "#!/bin/sh\nexit 1\n")
	setEnv(t, "GEDIT_PDF_ENGINE", engine)

	outDir := t.TempDir()
	out := filepath.Join(outDir, "broken.pdf")
	if _, err := Export("<html><body>x</body></html>", out); err == nil {
		t.Fatal("expected converter failure to surface as an error")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("partial PDF left behind: %v", err)
	}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("stray temp files left next to target: %v", entries)
	}
}

var pageRe = regexp.MustCompile(`/Type\s*/Pages?\b`)

// pageCount counts /Type /Page objects, subtracting the /Pages tree root.
func pageCount(data []byte) int {
	pages := 0
	for _, m := range pageRe.FindAllString(string(data), -1) {
		if !strings.Contains(m, "Pages") {
			pages++
		}
	}
	return pages
}

func TestExportRealPDF(t *testing.T) {
	if _, err := findConverter(); err != nil {
		t.Skipf("no PDF converter on this machine: %v", err)
	}
	md := "# 中文标题分页测试\n\n" +
		strings.Repeat("这是一段用于撑高页面、验证长文档可以分页的正文段落。Gedit 导出 PDF 时中文不应显示为方框或乱码。\n\n", 60)
	html := export.MarkdownToHTML(md, "中文标题分页测试")

	out := filepath.Join(t.TempDir(), "long.pdf")
	n, err := Export(html, out)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("real conversion output lacks %%PDF- header: %q", data[:20])
	}
	if len(data) <= 1024 {
		t.Fatalf("PDF too small (%d bytes), converter likely failed silently", len(data))
	}
	if int64(len(data)) != n {
		t.Fatalf("Export size = %d, file size %d", n, len(data))
	}
	if pages := pageCount(data); pages < 1 {
		t.Fatalf("PDF reports no page objects: %d", pages)
	}
	t.Logf("PDF %s: %d bytes, %d page objects", out, n, pageCount(data))
}
