package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/richmeta"
)

// mdTableProps keeps the Markdown table-property popover draft. The edited
// metadata lives in app.mdTableMetas, aligned to the caret table's zero-based
// group index; the GFM rows themselves stay byte for byte.
var mdTableProps = struct {
	open    bool
	caption string
	widths  string
	bg      string
	valign  string
	idx     int
	row     int
	col     int
}{}

// caretMarkdownTable returns the table under the caret, its group index among
// the document's tables, and whether the caret is inside a table at all.
func (a *app) caretMarkdownTable() (tableInfo, int, bool) {
	if a.kind != library.Markdown || a.rt == nil {
		return tableInfo{}, 0, false
	}
	_, caret := a.rt.Selection()
	info, ok := tableAt(a.rt.Text(), caret)
	if !ok {
		return tableInfo{}, 0, false
	}
	return info, tableGroupIndex(a.rt.Text(), info.start), true
}

func tableGroupIndex(text richtext.Text, start int) int {
	idx := 0
	for pStart, p := range text.Paragraphs() {
		if pStart >= start {
			break
		}
		if p.Style.Row == richtext.HeaderRow {
			idx++
		}
	}
	return idx
}

// mdTableMeta grows the metadata slice to idx and returns the table record.
func (a *app) mdTableMeta(idx int) *richmeta.Table {
	for len(a.mdTableMetas) <= idx {
		a.mdTableMetas = append(a.mdTableMetas, richmeta.Table{})
	}
	return &a.mdTableMetas[idx]
}

// mdTablePropsButton opens the caption / header / column-width / cell
// background and vertical-alignment popover for the caret Markdown table.
func (a *app) mdTablePropsButton(c *ui.Context) {
	info, idx, ok := a.caretMarkdownTable()
	disabled := !ok
	btn := ui.Button(c, i18n.T("rb.tableProps")).
		Label(i18n.T("rb.tableProps")).
		Tooltip(i18n.T("rb.tablePropsTooltip")).
		FontSize(12).
		Disabled(disabled)
	if btn.Clicked() && ok {
		tm := a.mdTableMeta(idx)
		mdTableProps.idx = idx
		mdTableProps.row = info.row
		mdTableProps.col = info.col
		mdTableProps.caption = tm.Caption
		mdTableProps.widths = strings.Join(tm.Cols, ",")
		if cell, exists := tm.Cells[richmeta.CellKey(info.row, info.col)]; exists {
			mdTableProps.bg = cell.Bg
			mdTableProps.valign = cell.VAlign
		} else {
			mdTableProps.bg = ""
			mdTableProps.valign = ""
		}
		mdTableProps.open = !mdTableProps.open
	}
	ui.Popover(c, btn, &mdTableProps.open, func() {
		ui.Column(c).Padding(12).Gap(8).Children(func() {
			ui.Text(c, i18n.T("rb.tableCaption")).FontSize(11.5).TextColor(c.Theme().TextMuted)
			ui.TextInput(c, &mdTableProps.caption)

			tm := a.mdTableMeta(mdTableProps.idx)
			headerOn := tm.Header == nil || *tm.Header
			headerLabel := i18n.T("rb.tableHeader") + ": "
			if headerOn {
				headerLabel += i18n.T("rb.stateOn")
			} else {
				headerLabel += i18n.T("rb.stateOff")
			}
			if ui.Button(c, headerLabel).FontSize(11).Clicked() {
				v := !headerOn
				tm.Header = richmeta.BoolPtr(v)
				a.markDirty()
			}

			ui.Text(c, i18n.T("rb.tableColWidths")).FontSize(11.5).TextColor(c.Theme().TextMuted)
			ui.TextInput(c, &mdTableProps.widths)

			ui.Text(c, i18n.T("rb.cellBg")).FontSize(11.5).TextColor(c.Theme().TextMuted)
			ui.Row(c).Gap(6).Children(func() {
				if ui.Button(c, i18n.T("rb.bgNone")).FontSize(11).Clicked() {
					mdTableProps.bg = ""
				}
				for _, name := range bgColorNames {
					if ui.Button(c, name).FontSize(11).Clicked() {
						mdTableProps.bg = name
					}
				}
			})

			ui.Text(c, i18n.T("rb.cellVAlign")).FontSize(11.5).TextColor(c.Theme().TextMuted)
			ui.Row(c).Gap(6).Children(func() {
				for _, va := range []struct{ label, value string }{
					{i18n.T("rb.valignTop"), "top"},
					{i18n.T("rb.valignMiddle"), "middle"},
					{i18n.T("rb.valignBottom"), "bottom"},
				} {
					if ui.Button(c, va.label).FontSize(11).Clicked() {
						mdTableProps.valign = va.value
					}
				}
			})
		})
	})

	if mdTableProps.open && mdTableProps.idx >= 0 {
		tm := a.mdTableMeta(mdTableProps.idx)
		tm.Caption = richmeta.SanitizeFreeText(mdTableProps.caption)
		tm.Cols = splitWidths(mdTableProps.widths)
		key := richmeta.CellKey(mdTableProps.row, mdTableProps.col)
		cell := tm.Cells[key]
		cell.Bg = mdTableProps.bg
		cell.VAlign = richmeta.NormalizeVAlign(mdTableProps.valign)
		if tm.Cells == nil {
			tm.Cells = map[string]richmeta.TableCellMeta{}
		}
		if cell.Bg == "" && cell.VAlign == "" {
			delete(tm.Cells, key)
		} else {
			tm.Cells[key] = cell
		}
		a.markDirty()
	}
}

func splitWidths(s string) []string {
	var out []string
	for _, w := range strings.Split(s, ",") {
		if w = strings.TrimSpace(w); w != "" {
			out = append(out, w)
		}
	}
	return out
}
