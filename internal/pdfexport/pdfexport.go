// Package pdfexport turns a standalone exported HTML document into a PDF.
// The converter is discovered from PATH (or GEDIT_PDF_ENGINE) and driven
// through os/exec; the package adds no third-party dependency. Output is
// written atomically: a failed conversion leaves no partial PDF behind, and
// every temporary directory used during conversion is removed on return.
package pdfexport

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// convertTimeout caps how long one converter run may take. A hung headless
// browser is killed rather than left to block the export.
const convertTimeout = 60 * time.Second

// converter describes a resolved PDF engine.
type converter struct {
	name string
	path string
	kind string // chromium | weasyprint | pandoc
}

// candidate is one engine to probe: either a PATH lookup name or an absolute
// executable path (used for packaged apps on macOS).
type candidate struct {
	name string
	path string
}

// candidates lists engines in the preferred order. The list deliberately
// keeps PATH names and well-known app bundle paths explicit; nothing here is
// a hard-coded resolution that skips PATH.
func candidates() []candidate {
	list := []candidate{
		{name: "chromium"},
		{name: "chromium-browser"},
		{name: "google-chrome"},
		{name: "google-chrome-stable"},
		{path: "/Applications/Chromium.app/Contents/MacOS/Chromium"},
		{path: "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"},
		{name: "weasyprint"},
		{name: "pandoc"},
	}
	if runtime.GOOS == "windows" {
		list = append(list, candidate{name: "chrome"})
	}
	return list
}

// findConverter resolves the engine to use. GEDIT_PDF_ENGINE wins when set;
// otherwise candidates are probed in order. The returned error is written
// into the UI status bar, so it explains what to install.
func findConverter() (*converter, error) {
	if env := strings.TrimSpace(os.Getenv("GEDIT_PDF_ENGINE")); env != "" {
		p, err := exec.LookPath(env)
		if err != nil {
			return nil, fmt.Errorf("PDF 引擎不可用：环境变量 GEDIT_PDF_ENGINE=%q 未找到可执行文件", env)
		}
		return &converter{name: env, path: p, kind: kindOf(env)}, nil
	}
	for _, c := range candidates() {
		p, err := resolve(c)
		if err != nil {
			continue
		}
		return &converter{name: c.displayName(), path: p, kind: kindOf(p)}, nil
	}
	return nil, errors.New("未找到 PDF 转换器：请安装 Chromium / Google Chrome、WeasyPrint 或 Pandoc（也可设置环境变量 GEDIT_PDF_ENGINE 指向转换器可执行文件）")
}

func resolve(c candidate) (string, error) {
	if c.path != "" {
		if info, err := os.Stat(c.path); err == nil && !info.IsDir() {
			return c.path, nil
		}
		return "", os.ErrNotExist
	}
	return exec.LookPath(c.name)
}

func (c candidate) displayName() string {
	if c.name != "" {
		return c.name
	}
	return filepath.Base(c.path)
}

// kindOf classifies an executable path so the right command line is built.
func kindOf(bin string) string {
	base := strings.ToLower(filepath.Base(bin))
	switch {
	case strings.Contains(base, "weasy"):
		return "weasyprint"
	case strings.Contains(base, "pandoc"):
		return "pandoc"
	default:
		// chromium, chromium-browser, google-chrome, chrome and the macOS
		// app bundles all speak the headless print-to-pdf interface.
		return "chromium"
	}
}

// command builds the converter command. workDir holds the temporary profile
// and input/output files for this run.
func (e *converter) command(ctx context.Context, workDir, htmlPath, pdfPath string) *exec.Cmd {
	switch e.kind {
	case "weasyprint":
		return exec.CommandContext(ctx, e.path, htmlPath, pdfPath)
	case "pandoc":
		return exec.CommandContext(ctx, e.path, htmlPath, "-o", pdfPath)
	default:
		args := []string{
			"--headless=new",
			"--disable-gpu",
			"--no-sandbox",
			"--disable-dev-shm-usage",
			"--no-first-run",
			"--no-pdf-header-footer",
			"--user-data-dir=" + filepath.Join(workDir, "profile"),
			"--print-to-pdf=" + pdfPath,
			"file://" + htmlPath,
		}
		return exec.CommandContext(ctx, e.path, args...)
	}
}

// printStyle is injected into the exported HTML only for PDF/print output.
// It keeps background colors in print and sets page margins; the plain HTML
// export is untouched.
const printStyle = `<style>
@page { size: A4; margin: 16mm 15mm; }
html, body { background: #ffffff; -webkit-print-color-adjust: exact; print-color-adjust: exact; }
main { min-height: 0; max-width: none; padding: 0; background: #ffffff; }
</style>`

// withPrintCSS returns a copy of html with the print-only stylesheet added
// before </head> (or before </body>, or at the end as a last resort).
func withPrintCSS(html string) string {
	if i := strings.Index(html, "</head>"); i >= 0 {
		return html[:i] + printStyle + html[i:]
	}
	if i := strings.Index(html, "</body>"); i >= 0 {
		return html[:i] + printStyle + html[i:]
	}
	return html + printStyle
}

// Render converts the exported HTML document to PDF bytes. The converter
// runs in a private temporary directory that is removed before Render
// returns; a failure produces no file outside that scratch directory.
func Render(html string) ([]byte, error) {
	eng, err := findConverter()
	if err != nil {
		return nil, err
	}
	workDir, err := os.MkdirTemp("", "gedit-pdf-")
	if err != nil {
		return nil, fmt.Errorf("PDF 导出失败：无法创建临时目录：%v", err)
	}
	defer os.RemoveAll(workDir)

	htmlPath := filepath.Join(workDir, "document.html")
	pdfPath := filepath.Join(workDir, "document.pdf")
	if err := os.WriteFile(htmlPath, []byte(withPrintCSS(html)), 0o644); err != nil {
		return nil, fmt.Errorf("PDF 导出失败：无法写入临时 HTML：%v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), convertTimeout)
	defer cancel()
	cmd := eng.command(ctx, workDir, htmlPath, pdfPath)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("PDF 导出超时（超过 %s），已终止转换器进程", convertTimeout)
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("PDF 转换器 %s 失败：%s", eng.name, truncate(msg, 300))
	}

	data, err := os.ReadFile(pdfPath)
	if err != nil {
		return nil, fmt.Errorf("PDF 转换器未生成输出文件：%v", err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return nil, errors.New("PDF 转换器未生成有效的 PDF 文件（缺少 %PDF- 文件头）")
	}
	return data, nil
}

// Export renders html to PDF and writes it to out atomically: the PDF lands
// in a temporary file next to out and is renamed into place only after the
// converter succeeded. It returns the number of bytes written. A failed run
// leaves neither a partial PDF nor a stray temporary file next to out.
func Export(html, out string) (int64, error) {
	data, err := Render(html)
	if err != nil {
		return 0, err
	}
	dir := filepath.Dir(out)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, fmt.Errorf("PDF 导出失败：无法创建目录 %s：%v", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".gedit-pdf-*")
	if err != nil {
		return 0, fmt.Errorf("PDF 导出失败：无法创建临时文件：%v", err)
	}
	tmpName := tmp.Name()
	renamed := false
	defer func() {
		if !renamed {
			os.Remove(tmpName)
		}
	}()
	if err := os.Chmod(tmpName, 0o644); err != nil {
		tmp.Close()
		return 0, fmt.Errorf("PDF 导出失败：%v", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return 0, fmt.Errorf("PDF 导出失败：写入临时文件：%v", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return 0, fmt.Errorf("PDF 导出失败：刷新临时文件：%v", err)
	}
	if err := tmp.Close(); err != nil {
		return 0, fmt.Errorf("PDF 导出失败：关闭临时文件：%v", err)
	}
	if err := os.Rename(tmpName, out); err != nil {
		return 0, fmt.Errorf("PDF 导出失败：替换目标文件：%v", err)
	}
	renamed = true
	return int64(len(data)), nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
