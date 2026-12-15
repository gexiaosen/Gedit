package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/gexiaosen/gedit/internal/export"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/pdfexport"
)

// exportPDF renders the current document to a PDF chosen in the save panel.
// Cancelling the panel leaves the library and any existing file untouched.
func (a *app) exportPDF() {
	if a.rel != "" {
		a.exportPDFTo(a.rel)
	}
}

func (a *app) exportPDFTo(rel string) {
	if rel == "" {
		return
	}
	def := filepath.Join(a.root, strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))+".pdf")
	out, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: "导出 PDF", DefaultPath: def})
	if err != nil {
		a.opErr = "PDF 导出失败：" + err.Error()
		return
	}
	if out == "" {
		return
	}
	a.writePDF(rel, out)
}

// writePDF renders the document to HTML and exports it to out atomically. It
// is shared by the menu handler and the test-only GEDIT_PDF_OUT hook.
func (a *app) writePDF(rel, out string) {
	html, err := export.RenderHTML(a.root, rel)
	if err != nil {
		a.opErr = "PDF 导出失败：" + err.Error()
		return
	}
	n, err := pdfexport.Export(html, out)
	if err != nil {
		a.opErr = "PDF 导出失败：" + err.Error()
		return
	}
	a.status = fmt.Sprintf("已导出 PDF · %s", sizeText(n))
}

// printDocument exports the current document to a scratch HTML file and
// opens it in the system default application, where the user prints from the
// application's own print dialog.
func (a *app) printDocument() {
	if a.rel == "" {
		return
	}
	path, dir, err := a.writeScratchHTML()
	if err != nil {
		a.opErr = "打印失败：" + err.Error()
		return
	}
	if err := mygo.Shell.OpenPath(path); err != nil {
		os.RemoveAll(dir)
		a.opErr = "打印失败：无法打开默认程序：" + err.Error()
		return
	}
	a.status = i18n.T("pdf.printReady")
}

// writeScratchHTML exports the open document to a scratch HTML file and
// returns the file path together with its directory. On failure the scratch
// directory is already cleaned up; on success the caller owns the cleanup.
func (a *app) writeScratchHTML() (string, string, error) {
	html, err := export.RenderHTML(a.root, a.rel)
	if err != nil {
		return "", "", err
	}
	dir, err := os.MkdirTemp("", "gedit-print-")
	if err != nil {
		return "", "", err
	}
	stem := strings.TrimSuffix(filepath.Base(a.rel), filepath.Ext(a.rel))
	if stem == "" || stem == "." {
		stem = "document"
	}
	path := filepath.Join(dir, stem+".html")
	if err := os.WriteFile(path, []byte(html), 0o644); err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	return path, dir, nil
}
