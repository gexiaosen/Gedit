package main

import (
	"fmt"
	"strconv"

	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
)

// This file wires the DocxXML source editor to the structured table model:
// merge/split and column-width commands run through docxml.TableModel and
// write colspan/rowspan/<colgroup> back into the source XML. The caret picks
// the cell under it; a caret outside any cell falls back to the first cell.

func (a *app) xmlTableReady() bool {
	return a.kind == library.DocxXML && a.xmlEditing && !a.xmlStructured && a.xmlEditor != nil
}

func (a *app) xmlTableApply(fn func(*docxml.TableModel) error) {
	if !a.xmlTableReady() {
		return
	}
	src := a.xmlEditor.Buffer.String()
	out, err := docxml.ApplyTableEdit(src, int64(a.xmlEditor.Cursor()), fn)
	if err != nil {
		a.status = "表格操作失败：" + err.Error()
		return
	}
	a.xmlEditor.Buffer.Reset(out)
	a.markXMLDirty()
}

func (a *app) xmlTableMerge() {
	a.xmlTableApply(func(m *docxml.TableModel) error {
		r, c, ok := m.CellAtOffset(int64(a.xmlEditor.Cursor()))
		if !ok {
			r, c = 0, 0
		}
		r2 := min(r+1, m.Rows()-1)
		c2 := min(c+1, m.Cols()-1)
		if r2 == r && c2 == c {
			return fmt.Errorf("没有可合并的相邻单元格")
		}
		return m.MergeCells(r, c, r2, c2)
	})
	a.status = i18n.T("xmltable.merged")
}

func (a *app) xmlTableSplit() {
	a.xmlTableApply(func(m *docxml.TableModel) error {
		r, c, ok := m.CellAtOffset(int64(a.xmlEditor.Cursor()))
		if !ok {
			r, c = 0, 0
		}
		return m.SplitCell(r, c)
	})
	a.status = i18n.T("xmltable.split")
}

func (a *app) xmlTableColWidth(delta int) {
	a.xmlTableApply(func(m *docxml.TableModel) error {
		_, c, ok := m.CellAtOffset(int64(a.xmlEditor.Cursor()))
		if !ok {
			c = 0
		}
		w := 120
		if widths := m.ColWidths(); c < len(widths) && widths[c] != "" {
			fmt.Sscanf(widths[c], "%d", &w)
		}
		w += delta
		if w < 20 {
			w = 20
		}
		if w > 600 {
			w = 600
		}
		return m.SetColWidth(c, strconv.Itoa(w))
	})
}
