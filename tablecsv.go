package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/datatable"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/safety"
)

// gfmTableRecords turns the table's paragraphs into CSV header and body
// records. Escaped GFM pipes return to plain pipes, and empty cells stay as
// empty records so the CSV keeps the original column count.
func gfmTableRecords(paras []tablePara) (header []string, rows [][]string, csvText string) {
	if len(paras) == 0 {
		return nil, nil, ""
	}
	header = make([]string, len(paras[0].cells))
	for i, c := range paras[0].cells {
		header[i] = unescapeCell(c)
	}
	width := len(header)
	for _, p := range paras[1:] {
		rec := make([]string, width)
		for i := 0; i < width; i++ {
			if i < len(p.cells) {
				rec[i] = unescapeCell(p.cells[i])
			}
		}
		rows = append(rows, rec)
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write(header)
	for _, r := range rows {
		_ = w.Write(r)
	}
	w.Flush()
	return header, rows, buf.String()
}

// unescapeCell reverses cellMarkdown's pipe escaping and trims cell padding.
func unescapeCell(c string) string {
	c = strings.TrimSpace(c)
	return strings.ReplaceAll(c, `\|`, "|")
}

// convertedTableComment renders the Markdown comment left beside the original
// GFM table after it has been exported to a data table.
func convertedTableComment(csvName string) string {
	return i18n.T("table.convertedComment", map[string]any{"Name": csvName})
}

// convertTableToDataTable exports the GFM table under the caret to a CSV data
// table beside the current document, opens it in the current window, and
// leaves an undoable hint comment next to the original table. GFM has no
// merged-cell or column-width syntax, so the data table is the supported exit
// for both features.
func (a *app) convertTableToDataTable() {
	if a.kind != library.Markdown || a.rt == nil {
		a.status = i18n.T("table.noTable")
		return
	}
	caret, _ := a.rt.Selection()
	info, ok := tableAt(a.rt.Text(), caret)
	if !ok {
		a.status = i18n.T("table.noTable")
		return
	}
	paras := tableParas(a.rt.Text(), info)
	_, _, csvText := gfmTableRecords(paras)
	if csvText == "" {
		a.status = i18n.T("table.noTable")
		return
	}
	dir := filepath.Dir(a.openPath)
	base := strings.TrimSuffix(filepath.Base(a.openPath), filepath.Ext(a.openPath))
	if base == "" {
		base = "table"
	}
	csvAbs := uniqueCSVPath(filepath.Join(dir, base+".csv"))
	csvName := filepath.Base(csvAbs)
	if err := safety.WriteFileAtomic(csvAbs, []byte(csvText)); err != nil {
		a.status = i18n.T("table.csvFailed")
		return
	}
	comment := convertedTableComment(csvName)
	t := a.rt.Text()
	next := t.ReplaceString(info.end, info.end, "\n"+comment, richtext.Attributes{})
	a.rt.Edit(func(e *richtext.Edit) {
		e.Replace(0, e.Text().Len(), next)
		e.Select(info.start, info.start)
	})
	a.markDirty()
	a.rescan()
	a.openFileByPath(csvAbs)
}

// tableColWidthUnsupported reports the GFM column-width limitation through
// the status bar. The menu entry itself stays visible so the explanation is
// reachable; a disabled item cannot send its chosen action.
func (a *app) tableColWidthUnsupported() {
	a.status = i18n.T("table.colWidthUnsupported")
}

// dtAutoFitWidths estimates each visible column width from its header and
// rows, writes the widths into the persisted metadata, and invalidates the
// prepared view. It never changes the CSV rows or the existing view semantics.
func (a *app) dtAutoFitWidths() {
	if a.dt == nil || a.dt.ReadOnly() {
		return
	}
	header := make([]string, len(a.dt.Fields))
	for i, f := range a.dt.Fields {
		header[i] = f.Name
	}
	widths := datatable.SuggestColumnWidths(header, a.dt.Rows)
	for i, w := range widths {
		a.dt.SetColumnWidth(i, w)
	}
	a.persistTableMeta()
	a.invalidatePrepared()
	a.status = i18n.T("dt.autoWidth")
}

// uniqueCSVPath appends -2, -3, … to a CSV path that already exists so the
// export never overwrites a data table the user kept.
func uniqueCSVPath(p string) string {
	if _, err := os.Stat(p); err != nil {
		return p
	}
	ext := filepath.Ext(p)
	base := strings.TrimSuffix(p, ext)
	for i := 2; ; i++ {
		q := fmt.Sprintf("%s-%d%s", base, i, ext)
		if _, err := os.Stat(q); err != nil {
			return q
		}
	}
}
