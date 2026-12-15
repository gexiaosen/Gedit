package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/datatable"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
)

// Type labels shown in the grid and the field-management dialog. The stored
// metadata keeps the stable datatable.FieldType identifiers; these Chinese
// labels are only the UI side of that mapping.
var tableTypeLabels = map[datatable.FieldType]string{
	datatable.TypeText:        i18n.T("dt.typeText"),
	datatable.TypeNumber:      i18n.T("dt.typeNumber"),
	datatable.TypeDate:        i18n.T("dt.typeDate"),
	datatable.TypeCheckbox:    i18n.T("dt.typeCheckbox"),
	datatable.TypeSelect:      i18n.T("ap.choose"),
	datatable.TypeMultiSelect: i18n.T("dt.typeMultiSelect"),
	datatable.TypeURL:         i18n.T("dt.typeURL"),
	datatable.TypeFormula:     i18n.T("dt.typeFormula"),
	datatable.TypeRelation:    i18n.T("dt.typeRelation"),
	datatable.TypeNote:        i18n.T("dt.typeNote"),
}

var tableTypeLabelOrder = []string{
	i18n.T("dt.typeText"), i18n.T("dt.typeNumber"), i18n.T("dt.typeDate"), i18n.T("dt.typeCheckbox"),
	i18n.T("ap.choose"), i18n.T("dt.typeMultiSelect"), i18n.T("dt.typeURL"),
	i18n.T("dt.typeFormula"), i18n.T("dt.typeRelation"),
}

// viewTypeLabels maps the saved view kind to its toolbar label.
var viewTypeLabels = map[string]string{
	datatable.ViewTable:    i18n.T("dt.viewTable"),
	datatable.ViewBoard:    i18n.T("dt.viewBoard"),
	datatable.ViewCalendar: i18n.T("dt.viewCalendar"),
	datatable.ViewGantt:    i18n.T("dt.viewGantt"),
	datatable.ViewForm:     i18n.T("dt.viewForm"),
}

func dtViewTypeLabel(vt string) string {
	if label, ok := viewTypeLabels[vt]; ok {
		return label
	}
	return viewTypeLabels[datatable.ViewTable]
}

func dtViewTypeFromLabel(label string) string {
	for vt, l := range viewTypeLabels {
		if l == label {
			return vt
		}
	}
	return datatable.ViewTable
}

func tableTypeLabel(t datatable.FieldType) string {
	if label, ok := tableTypeLabels[t]; ok {
		return label
	}
	return tableTypeLabels[datatable.TypeText]
}

func tableTypeFromLabel(label string) datatable.FieldType {
	for typ, l := range tableTypeLabels {
		if l == label {
			return typ
		}
	}
	return datatable.TypeText
}

// ---- dirty and metadata ----

func (a *app) tableDirty() {
	a.markDirty()
	a.invalidatePrepared()
}

// dtBaseBadge marks the active external `.base` view as read-only and shows
// how many non-fatal parse warnings its definition carried.
func (a *app) dtBaseBadge(c *ui.Context) {
	t := c.Theme()
	problems := 0
	for _, b := range a.dtBases {
		if b.Name == a.dtBasePick {
			problems = len(b.Problems)
		}
	}
	ui.Row(c).Padding(6, 14).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, i18n.T("dt.externalView", map[string]any{"Name": a.dtBasePick})).FontSize(11).TextColor(t.TextMuted)
		if problems > 0 {
			ui.Text(c, i18n.T("dt.problemCount", map[string]any{"Count": problems})).FontSize(11).TextColor(t.Danger)
		}
	})
}

// persistTableMeta writes the current columns and default sort to the
// metadata JSON. A metadata failure never blocks the CSV save: the CSV is
// the source of truth, and missing metadata falls back to inferred types.
func (a *app) persistTableMeta() {
	if a.dt == nil || a.root == "" {
		return
	}
	if err := a.dt.SaveMeta(a.root, a.dtSortCol, a.dtSortDesc); err != nil {
		log.Printf("datatable metadata: %v", err)
	}
}

// initDtViewState restores the active view after a table loads. The v1 sort
// keys become the default legacy view; a saved last view wins when present.
func (a *app) initDtViewState(t *datatable.Table) {
	a.dtCollapsed = map[string]bool{}
	a.dtCalMonth = time.Time{}
	a.dtCalSel = ""
	a.dtFormIdx = 0
	a.dtRelCache = map[string]*datatable.Table{}
	a.dtFilterDraft = map[string]string{}
	a.dtSelCol = -1
	a.dtEditDraft, a.dtEditErr = "", ""
	a.dtWorking = t.LegacyView()
	if last := t.MetaLastView(); last != "" {
		if v, ok := t.ViewByName(last); ok {
			a.dtWorking = v
		}
	}
	a.dtViewPick = a.dtWorking.Name
	if a.dtLocateKey != "" {
		if i := t.FindRowByKey(a.dtLocateKey); i >= 0 {
			a.dtSelRow = i
		}
		a.dtLocateKey = ""
	}
}

// commitWorking persists the active view definition and active-view name to
// the metadata JSON. It never writes the CSV: view setup is metadata only.
// fenceTableEntry caches one embedded ```datatable fence's source table
// together with the newest source mtime captured at load.
type fenceTableEntry struct {
	mod   time.Time
	table *datatable.Table
}

// fenceTable opens the table referenced by an embedded datatable fence,
// reusing the cached Table only when neither the CSV fallback nor the SQLite
// database changed since the last load. The fence therefore re-reads its
// source on the next render after an in-app edit, a CLI write or switching
// back from the full table view: rows stay fresh without an event bus.
func (a *app) fenceTable(rel string) (*datatable.Table, error) {
	if a.fenceCache == nil {
		a.fenceCache = map[string]fenceTableEntry{}
	}
	newest := time.Time{}
	if fi, err := os.Stat(filepath.Join(a.root, filepath.FromSlash(rel))); err == nil {
		newest = fi.ModTime()
	}
	if fi, err := os.Stat(datatable.SQLiteDBPath(a.root, rel)); err == nil && fi.ModTime().After(newest) {
		newest = fi.ModTime()
	}
	if e, ok := a.fenceCache[rel]; ok && !newest.After(e.mod) {
		return e.table, nil
	}
	t, err := datatable.Open(a.root, rel)
	if err != nil {
		return nil, err
	}
	a.fenceCache[rel] = fenceTableEntry{mod: newest, table: t}
	return t, nil
}

func (a *app) commitWorking() {
	if a.dt == nil || a.root == "" {
		return
	}
	v := a.dtWorking
	if v.Name == "" {
		v.Name = i18n.T("dt.defaultView")
	}
	if err := a.dt.SaveView(a.root, v); err != nil {
		log.Printf("datatable view metadata: %v", err)
	}
	_ = a.dt.SaveLastView(a.root, v.Name)
}

// ---- layout ----

func (a *app) datatableView(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Surface).Children(func() {
		if a.dtSource {
			a.datatableSource(c)
			return
		}
		a.dtToolbar(c)
		if a.dtBasePick != "" {
			a.dtBaseBadge(c)
		}
		if a.dtReloadNote != "" {
			ui.Row(c).Padding(8, 14).Children(func() {
				ui.Text(c, a.dtReloadNote).FontSize(11).TextColor(t.TextMuted)
			})
		}
		switch a.dtWorking.Type {
		case datatable.ViewBoard:
			a.dtBoard(c)
		case datatable.ViewCalendar:
			a.dtCalendar(c)
		case datatable.ViewGantt:
			a.dtGantt(c)
		case datatable.ViewForm:
			a.dtForm(c)
		default:
			a.dtTable(c)
		}
	})
}

func (a *app) dtToolbar(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Padding(10, 14).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c, &a.dtFilter).Placeholder(i18n.T("dt.filterPlaceholder")).Width(160)

		viewOpts := []string{i18n.T("dt.defaultView")}
		for _, v := range a.dt.MetaViews() {
			viewOpts = append(viewOpts, v.Name)
		}
		extPrefix := i18n.T("dt.externalPrefix", map[string]any{"Name": ""})
		for _, b := range a.dtBases {
			viewOpts = append(viewOpts, i18n.T("dt.externalPrefix", map[string]any{"Name": b.Name}))
		}
		pick := a.dtViewPick
		if pick == "" {
			pick = a.dtWorking.Name
		}
		ui.Select(c, &pick, viewOpts)
		if pick != a.dtViewPick {
			a.dtViewPick = pick
			a.dtFormIdx = 0
			switch {
			case pick == i18n.T("dt.defaultView"):
				a.dtWorking = a.dt.LegacyView()
				a.dtBasePick = ""
				a.commitWorking()
			case strings.HasPrefix(pick, extPrefix):
				// External `.base` views are read-only: apply their filters
				// and columns, but never persist them back to metadata.
				name := strings.TrimPrefix(pick, extPrefix)
				for _, b := range a.dtBases {
					if b.Name == name {
						a.dtWorking = b.ExternalView()
						a.dtBasePick = name
						break
					}
				}
			default:
				if v, ok := a.dt.ViewByName(pick); ok {
					a.dtWorking = v
					a.dtBasePick = ""
					a.commitWorking()
				}
			}
			a.invalidatePrepared()
		}

		if a.dtBasePick == "" {
			typeLabel := dtViewTypeLabel(a.dtWorking.Type)
			typeOpts := []string{
				viewTypeLabels[datatable.ViewTable], viewTypeLabels[datatable.ViewBoard],
				viewTypeLabels[datatable.ViewCalendar], viewTypeLabels[datatable.ViewGantt],
				viewTypeLabels[datatable.ViewForm],
			}
			ui.Select(c, &typeLabel, typeOpts)
			if next := dtViewTypeFromLabel(typeLabel); next != a.dtWorking.Type {
				a.dtWorking.Type = next
				a.dtFormIdx = 0
				a.commitWorking()
				a.invalidatePrepared()
			}
		}

		if a.dtWorking.Type == "" || a.dtWorking.Type == datatable.ViewTable {
			groupOpts := []string{i18n.T("dt.noGroup")}
			for _, f := range a.dt.Fields {
				groupOpts = append(groupOpts, f.Name)
			}
			groupLabel := a.dtWorking.GroupBy
			if groupLabel == "" {
				groupLabel = i18n.T("dt.noGroup")
			}
			ui.Select(c, &groupLabel, groupOpts)
			next := ""
			if groupLabel != i18n.T("dt.noGroup") {
				next = groupLabel
			}
			if next != a.dtWorking.GroupBy {
				a.dtWorking.GroupBy = next
				a.commitWorking()
			}
		}

		if ui.Button(c, i18n.T("dt.addRow")).Clicked() {
			a.dtAddRow()
		}
		del := ui.Button(c, i18n.T("dt.delRow")).Disabled(a.dtSelRow < 0)
		if del.Clicked() {
			a.dtRemoveRow()
		}
		if ui.Button(c, i18n.T("dt.fields")).Clicked() {
			a.dtFieldsOpen = true
		}
		if ui.Button(c, i18n.T("dt.autoWidth")).Clicked() {
			a.dtAutoFitWidths()
		}
		if ui.Button(c, i18n.T("dt.source")).Clicked() {
			a.dtSource = true
		}
		storage := ui.Button(c, i18n.T("dt.storage")).Label(i18n.T("dt.storage")).Tooltip(i18n.T("dt.storageTooltip"))
		storage.PopoverMenuButton(func(m *ui.Menu) {
			if a.dt != nil && a.dt.Backend() == datatable.BackendSQLite {
				if m.Item(i18n.T("dt.backCSV")).Chosen() {
					a.dtMigrateBackend()
				}
			} else {
				if m.Item(i18n.T("dt.migrateSQLite")).Chosen() {
					a.dtMigrateBackend()
				}
			}
		})
		ui.Column(c).Grow(1)
		if a.saveErr != "" {
			ui.Text(c, a.saveErr).FontSize(11).TextColor(t.Danger).MaxLines(2)
		}
		if a.dtEditErr != "" {
			ui.Text(c, a.dtEditErr).FontSize(11).TextColor(t.Danger).MaxLines(2)
		}
	})
}

// ---- table view ----

func (a *app) dtTable(c *ui.Context) {
	t := c.Theme()
	vis := a.dt.VisibleIndexes(a.dtWorking)
	query := strings.ToLower(strings.TrimSpace(a.dtFilter))

	ui.Column(c).WidthPercent(100).Children(func() {
		a.dtTableHeader(c, vis)
		a.dtFilterBar(c)

		// Grouped tables and the ad-hoc quick search still materialise the
		// full rendered view; the flat, unfiltered path uses the prepared
		// view with an on-demand row window (virtualised by the List).
		if a.dtWorking.GroupBy != "" || query != "" {
			a.dtTableLegacy(c, vis, query)
			return
		}
		pv := a.preparedView()
		if pv.Len() == 0 {
			empty := i18n.T("dt.emptyTable")
			if len(a.dtWorking.Filter.Columns) > 0 {
				empty = i18n.T("dt.emptyFilter")
			}
			ui.Row(c).Padding(24).Justify(ui.Center).Children(func() {
				ui.Text(c, empty).FontSize(12).TextColor(t.TextMuted)
			})
			return
		}
		ui.List(c, &a.dtList, pv.Len(), func(i int) {
			row, ok := pv.RowAt(i)
			if !ok {
				return
			}
			a.dtViewRow(c, row, vis, !a.dt.ReadOnly())
		}).Grow(1)
	})
}

// preparedView returns the cached prepared view, rebuilding it after a sort,
// filter or row mutation invalidates the previous one.
func (a *app) preparedView() *datatable.PreparedView {
	if a.dtPrepared == nil {
		a.dtPrepared = a.dt.PrepareView(a.dtWorking)
	}
	return a.dtPrepared
}

func (a *app) invalidatePrepared() { a.dtPrepared = nil }

// dtTableLegacy is the pre-v3 full-materialisation table layout, kept for
// grouped views and quick search where every row has to be visible anyway.
func (a *app) dtTableLegacy(c *ui.Context, vis []int, query string) {
	t := c.Theme()
	out := a.dt.RenderView(a.dtWorking)

	if len(out.Flat) == 0 {
		empty := i18n.T("dt.emptyTable")
		if query != "" || len(a.dtWorking.Filter.Columns) > 0 {
			empty = i18n.T("dt.emptyFilter")
		}
		ui.Row(c).Padding(24).Justify(ui.Center).Children(func() {
			ui.Text(c, empty).FontSize(12).TextColor(t.TextMuted)
		})
		return
	}

	for _, g := range out.Groups {
		rows := g.Rows
		if query != "" {
			var kept []datatable.ViewRow
			for _, r := range rows {
				if quickMatch(r, query) {
					kept = append(kept, r)
				}
			}
			rows = kept
		}
		if len(rows) == 0 {
			continue
		}
		a.dtGroup(c, g.Key, rows, vis)
	}
}

func (a *app) dtTableHeader(c *ui.Context, vis []int) {
	t := c.Theme()
	ui.Row(c).Height(32).Background(t.SurfaceHover).
		BorderWidth(0, 0, 1, 0).BorderColor(semBorder(t)).Children(func() {
		for _, ci := range vis {
			f := a.dt.Fields[ci]
			a.dtCellBox(c, f.Width, func() {
				head := ui.Row(c).Gap(4).WidthPercent(100).AlignItems(ui.Center)
				if f.Type == datatable.TypeNumber {
					head.Justify(ui.End)
				}
				if f.Type.Sortable() {
					shift := head.ClickModifiers()&ui.Shift != 0
					if head.Clicked() {
						a.tableSortBy(ci, shift)
					}
				}
				head.Children(func() {
					name := f.Name
					if name == "" {
						name = i18n.T("dt.colName", map[string]any{"Index": ci + 1})
					}
					suffix := sortSuffix(a.dtWorking.Sort, f.Name)
					label := ui.Text(c, name+suffix).FontSize(12).Bold().MaxLines(1)
					if f.Type != datatable.TypeNumber {
						label.Grow(1)
					}
					ui.Text(c, tableTypeLabel(f.Type)).FontSize(9.5).TextColor(t.TextMuted)
					filterBtn := ui.Button(c, "⚑").Label(i18n.T("dt.colFilter")).Tooltip(i18n.T("dt.colFilter")).
						FontSize(11).Width(22).Height(22).Padding(0, 0)
					filterBtn.PopoverMenuButton(func(m *ui.Menu) {
						ops := []struct{ label, op string }{
							{i18n.T("dt.opEqual"), datatable.OpEqual},
							{i18n.T("dt.opContains"), datatable.OpContains},
							{i18n.T("dt.opEmpty"), datatable.OpEmpty},
							{i18n.T("dt.opNotEmpty"), datatable.OpNotEmpty},
							{i18n.T("dt.opGreater"), datatable.OpGreater},
							{i18n.T("dt.opLess"), datatable.OpLess},
						}
						for _, op := range ops {
							if m.Item(op.label).Chosen() {
								a.setColumnFilter(ci, op.op)
							}
						}
						if a.hasColumnFilter(ci) {
							if m.Item(i18n.T("dt.clearFilter")).Chosen() {
								a.clearColumnFilter(ci)
							}
						}
					})
				})
			})
		}
	})
}

func sortSuffix(rules []datatable.SortRule, column string) string {
	for i, rule := range rules {
		if rule.Column == column {
			if rule.Desc {
				return " ↓"
			}
			if i == 0 {
				return " ↑"
			}
			return " ·"
		}
	}
	return ""
}

func (a *app) dtFilterBar(c *ui.Context) {
	if len(a.dtWorking.Filter.Columns) == 0 {
		return
	}
	t := c.Theme()
	ui.Row(c).Padding(6, 14).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, i18n.T("dt.filterLabel")).FontSize(11).TextColor(t.TextMuted)
		for i, fl := range a.dtWorking.Filter.Columns {
			ci := a.dt.ColumnIndex(fl.Column)
			field := fl.Column
			if ci >= 0 {
				field = a.dt.Fields[ci].Name
			}
			opLabel := filterOpLabel(fl.Op)
			draft := a.dtFilterDraft[fl.Column]
			if draft == "" {
				draft = fl.Value
			}
			ui.Text(c, field+" "+opLabel).FontSize(11.5)
			if fl.Op != datatable.OpEmpty && fl.Op != datatable.OpNotEmpty {
				if input := ui.TextInput(c, &draft).Width(110); input.Submitted() || draft != fl.Value {
					a.dtFilterDraft[fl.Column] = draft
					a.dtWorking.Filter.Columns[i].Value = draft
					if input.Submitted() {
						a.commitWorking()
					}
				}
			}
			clear := ui.Button(c, "✕").Label(i18n.T("dt.clearOne")).FontSize(11).Width(22).Height(22).Padding(0, 0)
			if clear.Clicked() {
				a.clearColumnFilter(ci)
			}
		}
	})
}

func filterOpLabel(op string) string {
	switch op {
	case datatable.OpEqual:
		return i18n.T("dt.opEqual")
	case datatable.OpContains:
		return i18n.T("dt.opContains")
	case datatable.OpEmpty:
		return i18n.T("dt.opEmpty")
	case datatable.OpNotEmpty:
		return i18n.T("dt.opNotEmpty")
	case datatable.OpGreater:
		return i18n.T("dt.opGreater")
	case datatable.OpLess:
		return i18n.T("dt.opLess")
	}
	return op
}

func (a *app) dtGroup(c *ui.Context, key string, rows []datatable.ViewRow, vis []int) {
	t := c.Theme()
	title := key
	if title == "" {
		title = i18n.T("cm.filterAll")
	}
	open := !a.dtCollapsed[key]
	head := ui.Row(c).Height(32).Background(t.SurfaceHover).
		BorderWidth(0, 0, 1, 0).BorderColor(semBorder(t))
	if head.Clicked() {
		if open {
			a.dtCollapsed[key] = true
		} else {
			delete(a.dtCollapsed, key)
		}
	}
	head.Children(func() {
		ui.Text(c, title).FontSize(12.5).Bold().Grow(1)
		ui.Text(c, i18n.T("dt.rowCount", map[string]any{"Count": len(rows)})).FontSize(11).TextColor(t.TextMuted)
	})
	if !open {
		return
	}
	for _, r := range rows {
		a.dtViewRow(c, r, vis, true)
	}
}

func quickMatch(r datatable.ViewRow, query string) bool {
	for _, cell := range r.Cells {
		if strings.Contains(strings.ToLower(cell), query) {
			return true
		}
	}
	return false
}

// ---- sort and filter state ----

func (a *app) tableSortBy(ci int, shift bool) {
	if a.dt == nil || ci < 0 {
		return
	}
	col := a.dt.Fields[ci].Name
	rules := a.dtWorking.Sort
	if shift {
		found := false
		for i := range rules {
			if rules[i].Column == col {
				rules[i].Desc = !rules[i].Desc
				found = true
				break
			}
		}
		if !found {
			rules = append(rules, datatable.SortRule{Column: col})
		}
	} else {
		desc := false
		if len(rules) == 1 && rules[0].Column == col {
			desc = !rules[0].Desc
		}
		rules = []datatable.SortRule{{Column: col, Desc: desc}}
	}
	a.dtWorking.Sort = rules
	a.commitWorking()
	a.invalidatePrepared()
}

func (a *app) hasColumnFilter(ci int) bool {
	if ci < 0 {
		return false
	}
	name := a.dt.Fields[ci].Name
	for _, fl := range a.dtWorking.Filter.Columns {
		if fl.Column == name {
			return true
		}
	}
	return false
}

func (a *app) setColumnFilter(ci int, op string) {
	if a.dt == nil || ci < 0 {
		return
	}
	name := a.dt.Fields[ci].Name
	for i, fl := range a.dtWorking.Filter.Columns {
		if fl.Column == name {
			a.dtWorking.Filter.Columns[i].Op = op
			a.dtWorking.Filter.Columns[i].Value = a.dtFilterDraft[name]
			a.commitWorking()
			return
		}
	}
	a.dtWorking.Filter.Columns = append(a.dtWorking.Filter.Columns, datatable.ColumnFilter{
		Column: name,
		Op:     op,
		Value:  a.dtFilterDraft[name],
	})
	a.commitWorking()
	a.invalidatePrepared()
}

func (a *app) clearColumnFilter(ci int) {
	if a.dt == nil || ci < 0 {
		return
	}
	name := a.dt.Fields[ci].Name
	kept := a.dtWorking.Filter.Columns[:0]
	for _, fl := range a.dtWorking.Filter.Columns {
		if fl.Column != name {
			kept = append(kept, fl)
		}
	}
	a.dtWorking.Filter.Columns = kept
	delete(a.dtFilterDraft, name)
	a.commitWorking()
	a.invalidatePrepared()
}

// ---- row rendering ----

func (a *app) dtCellBox(c *ui.Context, width float32, fn func()) {
	box := ui.Row(c).PaddingLeft(8).PaddingRight(8)
	if width > 0 {
		box.Width(width)
	} else {
		box.Grow(1)
	}
	box.Children(fn)
}

func (a *app) dtViewRow(c *ui.Context, r datatable.ViewRow, vis []int, editable bool) {
	t := c.Theme()
	rowIdx := r.Idx
	if rowIdx < 0 || rowIdx >= len(a.dt.Rows) {
		return
	}
	rowBox := ui.Row(c).Height(34).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(semBorder(t))
	if rowIdx == a.dtSelRow {
		rowBox.Background(rowSelected(t))
	} else if rowBox.Hovered() {
		rowBox.Background(t.SurfaceHover)
	}
	if rowBox.Clicked() {
		a.dtSelRow = rowIdx
	}
	rowBox.Children(func() {
		for _, ci := range vis {
			f := a.dt.Fields[ci]
			raw := ""
			if ci < len(r.Raw) {
				raw = r.Raw[ci]
			}
			a.dtCellBox(c, f.Width, func() {
				if editable {
					a.dtDisplayCell(c, r, ci, raw, f)
					return
				}
				a.dtReadonlyCell(c, ci, r.Cells[ci], f)
			})
		}
	})
}

func (a *app) dtReadonlyCell(c *ui.Context, ci int, display string, f datatable.Field) {
	switch f.Type {
	case datatable.TypeRelation:
		a.relationChip(c, display)
	default:
		box := ui.Row(c).WidthPercent(100)
		box.Children(func() {
			ui.Text(c, display).FontSize(12).MaxLines(1)
		})
	}
}

func (a *app) dtDisplayCell(c *ui.Context, r datatable.ViewRow, ci int, raw string, f datatable.Field) {
	rowIdx := r.Idx
	switch f.Type {
	case datatable.TypeFormula:
		a.dtReadonlyCell(c, ci, r.Cells[ci], f)
	case datatable.TypeRelation:
		a.relationChip(c, raw)
	case datatable.TypeCheckbox:
		checked := datatable.BoolValue(raw)
		ui.Checkbox(c, &checked, "")
		canon := "false"
		if checked {
			canon = "true"
		}
		if canon != raw {
			_ = a.dt.SetCell(rowIdx, ci, canon)
			a.tableDirty()
		}
	case datatable.TypeSelect:
		if len(f.Options) > 0 {
			sel := raw
			ui.Select(c, &sel, f.Options)
			if sel != raw {
				_ = a.dt.SetCell(rowIdx, ci, sel)
				a.tableDirty()
			}
			return
		}
		a.dtTextCell(c, rowIdx, ci, &raw, f, r)
	case datatable.TypeNumber:
		box := ui.Row(c).WidthPercent(100).Justify(ui.End)
		box.Children(func() {
			ui.Text(c, raw).FontSize(12).MaxLines(1)
		})
		if box.Clicked() {
			a.dtSelRow = rowIdx
			a.dtEditRow, a.dtEditCol = rowIdx, ci
		}
		a.dtMaybeEdit(c, r, ci, &raw, f)
	default:
		a.dtTextCell(c, rowIdx, ci, &raw, f, r)
	}
}

func (a *app) dtTextCell(c *ui.Context, rowIdx, col int, cell *string, f datatable.Field, r datatable.ViewRow) {
	box := ui.Row(c).WidthPercent(100)
	box.Children(func() {
		ui.Text(c, *cell).FontSize(12).MaxLines(1)
	})
	if box.Clicked() {
		a.dtSelRow = rowIdx
		a.dtSelCol = visiblePosition(a.dtVisibleColIndexes(), col)
		a.dtEditRow, a.dtEditCol = rowIdx, col
		a.dtEditDraft = *cell
		a.dtEditErr = ""
	}
	a.dtMaybeEdit(c, r, col, cell, f)
}

func (a *app) dtMaybeEdit(c *ui.Context, r datatable.ViewRow, ci int, cell *string, f datatable.Field) {
	if a.dtEditRow != r.Idx || a.dtEditCol != ci {
		return
	}
	if a.dtEditDraft == "" && *cell != "" {
		a.dtEditDraft = *cell
	}
	value := a.dtEditDraft
	input := ui.TextInput(c, &value).AutoFocus()
	a.dtEditDraft = value
	if input.Submitted() {
		a.dtCommitCell(r.Idx, ci, value)
		return
	}
	if a.dtEditErr != "" {
		ui.Text(c, a.dtEditErr).FontSize(10).TextColor(c.Theme().Danger).MaxLines(2)
	}
}

// dtCommitCell validates and writes one committed cell. Invalid input keeps
// the pending editor open and surfaces the type-specific reason; the original
// stored value is untouched until a commit succeeds.
func (a *app) dtCommitCell(rowIdx, ci int, value string) bool {
	if a.dt == nil || rowIdx < 0 || ci < 0 || ci >= len(a.dt.Fields) {
		return false
	}
	f := a.dt.Fields[ci]
	if f.Type == datatable.TypeFormula {
		return false
	}
	if err := datatable.ValidateCell(f, value); err != nil {
		a.dtEditErr = i18n.T("dt.cellRejected", map[string]any{"Err": err.Error()})
		return false
	}
	canon, _ := datatable.NormalizeCell(f.Type, f.Options, value)
	if err := a.dt.SetCell(rowIdx, ci, canon); err != nil {
		return false
	}
	a.dtEditErr, a.dtEditDraft = "", ""
	a.dtEditRow, a.dtEditCol = -1, -1
	a.tableDirty()
	return true
}

func (a *app) dtCancelEdit() {
	a.dtEditRow, a.dtEditCol = -1, -1
	a.dtEditDraft, a.dtEditErr = "", ""
}

// dtCommitPending commits the in-place editor, matching Enter semantics.
func (a *app) dtCommitPending() {
	if a.dtEditRow >= 0 {
		a.dtCommitCell(a.dtEditRow, a.dtEditCol, a.dtEditDraft)
	}
}

func (a *app) dtVisibleColIndexes() []int {
	if a.dt == nil {
		return nil
	}
	return a.dt.VisibleIndexes(a.dtWorking)
}

// dtNav moves the active selection by a row/column delta. The pending editor
// is cancelled on move, matching spreadsheet navigation; the selection wraps
// at the visible row and column bounds.
func (a *app) dtNav(dRow, dCol int) {
	if a.dt == nil || a.dtWorking.Type != datatable.ViewTable {
		return
	}
	pv := a.preparedView()
	rows := pv.Len()
	cols := len(a.dtVisibleColIndexes())
	if rows == 0 || cols == 0 {
		return
	}
	if a.dtEditRow >= 0 {
		a.dtCancelEdit()
	}
	row, col := a.dtSelRow, a.dtSelCol
	if row < 0 {
		row = 0
	}
	if col < 0 {
		col = 0
	}
	row = clampDt(row+dRow, 0, rows-1)
	col = clampDt(col+dCol, 0, cols-1)
	a.dtSelRow, a.dtSelCol = row, col
}

// dtBeginEditSelected opens the text editor on the selected cell. Formula and
// relation cells are read-only and skipped.
func (a *app) dtBeginEditSelected() {
	if a.dt == nil || a.dtSelRow < 0 || a.dtSelCol < 0 {
		return
	}
	vis := a.dtVisibleColIndexes()
	if a.dtSelCol >= len(vis) {
		return
	}
	ci := vis[a.dtSelCol]
	out := a.dt.RenderView(a.dtWorking)
	if a.dtSelRow >= len(out.Flat) {
		return
	}
	r := out.Flat[a.dtSelRow]
	f := a.dt.Fields[ci]
	if f.Type == datatable.TypeFormula || f.Type == datatable.TypeRelation {
		return
	}
	a.dtEditRow, a.dtEditCol = r.Idx, ci
	a.dtEditDraft = ""
	if ci < len(r.Raw) {
		a.dtEditDraft = r.Raw[ci]
	}
	a.dtEditErr = ""
}

// dtHandleKeys wires spreadsheet-style navigation in the table view: arrows
// and Tab move the selection, Enter opens or commits the editor, Esc cancels
// the pending edit. It ignores everything while a modal or source view is up.
func (a *app) dtHandleKeys(c *ui.Context) {
	if a.dt == nil || a.dtFieldsOpen || a.dtSource || a.dtBasePick != "" {
		return
	}
	if a.dtWorking.Type != datatable.ViewTable {
		return
	}
	switch {
	case c.Shortcut(0, ui.KeyLeft):
		a.dtNav(0, -1)
	case c.Shortcut(0, ui.KeyRight):
		a.dtNav(0, 1)
	case c.Shortcut(0, ui.KeyUp):
		a.dtNav(-1, 0)
	case c.Shortcut(0, ui.KeyDown):
		a.dtNav(1, 0)
	case c.Shortcut(0, ui.KeyTab):
		a.dtNav(0, 1)
	case c.Shortcut(ui.Shift, ui.KeyTab):
		a.dtNav(0, -1)
	case c.Shortcut(0, ui.KeyEnter):
		if a.dtEditRow >= 0 {
			a.dtCommitPending()
		} else {
			a.dtBeginEditSelected()
		}
	case c.Shortcut(0, ui.KeyEscape):
		a.dtCancelEdit()
	}
}

func clampDt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func visiblePosition(vis []int, physical int) int {
	for i, v := range vis {
		if v == physical {
			return i
		}
	}
	return 0
}

// ---- board view ----

func (a *app) boardFieldIndex() int {
	ci := a.dt.ColumnIndex(a.dtWorking.BoardField)
	if ci < 0 {
		for i, f := range a.dt.Fields {
			if f.Type == datatable.TypeSelect || f.Type == datatable.TypeCheckbox {
				return i
			}
		}
	}
	return ci
}

func (a *app) dtBoard(c *ui.Context) {
	t := c.Theme()
	out := a.dt.RenderView(a.dtWorking)
	vis := a.dt.VisibleIndexes(a.dtWorking)
	boardCI := a.boardFieldIndex()

	var laneTitles, laneKeys []string
	for _, bc := range out.BoardColumns {
		laneTitles = append(laneTitles, bc.Title)
		laneKeys = append(laneKeys, bc.Key)
	}
	ui.Row(c).Grow(1).Children(func() {
		if len(out.BoardColumns) == 0 {
			ui.Row(c).Padding(24).Justify(ui.Center).Children(func() {
				ui.Text(c, i18n.T("dt.kanbanNoField")).FontSize(12).TextColor(t.TextMuted)
			})
			return
		}
		for _, col := range out.BoardColumns {
			lane := ui.Column(c).Width(230).Gap(8).Padding(8).Background(t.Surface).
				BorderWidth(1, 0, 0, 0).BorderColor(semBorder(t))
			if v, ok := ui.Drop[dtCardDrag](lane); ok {
				a.dtMoveCardToLane(v.rowIdx, col.Key)
			}
			lane.Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, col.Title).FontSize(12.5).Bold().Grow(1)
					ui.Text(c, strconv.Itoa(len(col.Rows))).FontSize(11).TextColor(t.TextMuted)
				})
				ui.Scroll(c).Grow(1).Children(func() {
					ui.Column(c).Gap(8).Children(func() {
						for _, r := range col.Rows {
							a.boardCard(c, r, out.TitleField, vis, col, boardCI, laneTitles, laneKeys)
						}
					})
				})
			})
		}
	})
}

func (a *app) boardCard(c *ui.Context, r datatable.ViewRow, titleField int, vis []int, col datatable.BoardColumn, boardCI int, laneTitles, laneKeys []string) {
	t := c.Theme()
	card := ui.Column(c).Gap(4).Padding(10).Background(t.SurfaceHover).
		BorderWidth(1, 1, 1, 1).BorderColor(semBorder(t))
	card.Drag(dtCardDrag{rowIdx: r.Idx})
	card.Children(func() {
		title := ""
		if titleField >= 0 && titleField < len(r.Cells) {
			title = r.Cells[titleField]
		}
		if title == "" {
			title = i18n.T("dt.unnamed")
		}
		ui.Text(c, title).FontSize(12.5).Bold().MaxLines(2)
		for _, ci := range vis {
			if ci == titleField || ci == boardCI {
				continue
			}
			if a.dt.Fields[ci].Type == datatable.TypeRelation {
				continue
			}
			if ci >= len(r.Cells) {
				continue
			}
			ui.Text(c, a.dt.Fields[ci].Name+": "+r.Cells[ci]).FontSize(11).TextColor(t.TextMuted).MaxLines(1)
		}

		// Card relocation: each card carries a "移动到…" dropdown. The
		// native ui drag source plumbing only supports List rows today, so
		// the dropdown reuses the tested Select control, works deterministically
		// under the headless tester and keeps the board metadata-only.
		pick := col.Title
		ui.Select(c, &pick, laneTitles)
		for i, laneTitle := range laneTitles {
			if laneTitle == pick && laneKeys[i] != col.Key && boardCI >= 0 {
				val := laneKeys[i]
				if a.dt.Fields[boardCI].Type == datatable.TypeCheckbox {
					val = canonicalBool(datatable.BoolValue(val))
				}
				_ = a.dt.SetCell(r.Idx, boardCI, val)
				a.tableDirty()
				break
			}
		}
	})
}

func canonicalBool(checked bool) string {
	if checked {
		return "true"
	}
	return "false"
}

// ---- calendar view ----

func (a *app) dtCalendar(c *ui.Context) {
	t := c.Theme()
	out := a.dt.RenderView(a.dtWorking)
	if a.dtCalMonth.IsZero() {
		a.dtCalMonth = a.defaultCalMonth(out)
	}
	month := a.dtCalMonth
	y, m := month.Year(), int(month.Month())
	monthPrefix := fmt.Sprintf("%04d-%02d", y, m)
	monthRows := 0
	for key, rows := range out.Calendar {
		if strings.HasPrefix(key, monthPrefix) {
			monthRows += len(rows)
		}
	}
	today := time.Now().Format("2006-01-02")

	ui.Column(c).Fill().Padding(10, 14).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if ui.Button(c, "‹").Label(i18n.T("dt.prevMonth")).Width(26).Height(24).Padding(0, 0).Clicked() {
				a.dtCalMonth = time.Date(y, time.Month(m-1), 1, 0, 0, 0, 0, time.Local)
			}
			ui.Text(c, i18n.T("dt.yearMonth", map[string]any{"Year": y, "Month": m})).FontSize(14).Bold().Grow(1)
			if ui.Button(c, i18n.T("dt.today")).Height(24).Padding(0, 8).Clicked() {
				now := time.Now()
				a.dtCalMonth = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
			}
			if ui.Button(c, "›").Label(i18n.T("dt.nextMonth")).Width(26).Height(24).Padding(0, 0).Clicked() {
				a.dtCalMonth = time.Date(y, time.Month(m+1), 1, 0, 0, 0, 0, time.Local)
			}
		})

		weekdays := []string{i18n.T("dt.wdSun"), i18n.T("dt.wdMon"), i18n.T("dt.wdTue"), i18n.T("dt.wdWed"), i18n.T("dt.wdThu"), i18n.T("dt.wdFri"), i18n.T("dt.wdSat")}
		ui.Row(c).Height(28).Children(func() {
			for _, w := range weekdays {
				ui.Column(c).Grow(1).Children(func() {
					ui.Text(c, w).FontSize(11).TextColor(t.TextMuted)
				})
			}
		})

		if monthRows == 0 {
			ui.Row(c).Padding(12).Justify(ui.Center).Children(func() {
				ui.Text(c, i18n.T("dt.emptyMonth")).FontSize(12).TextColor(t.TextMuted)
			})
		}

		first := time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.Local)
		daysIn := time.Date(y, time.Month(m+1), 0, 0, 0, 0, 0, time.Local).Day()
		leading := int(first.Weekday())

		ui.Column(c).Gap(4).Children(func() {
			for row := 0; row < 6; row++ {
				ui.Row(c).Grow(1).Gap(4).Children(func() {
					for col := 0; col < 7; col++ {
						day := row*7 + col - leading + 1
						cell := ui.Column(c).Grow(1).Padding(6).Background(t.Surface)
						if day < 1 || day > daysIn {
							cell.Children(func() {})
							continue
						}
						key := time.Date(y, time.Month(m), day, 0, 0, 0, 0, time.Local).Format("2006-01-02")
						rows := out.Calendar[key]
						cell.BorderWidth(1, 1, 1, 1).BorderColor(semBorder(t))
						isToday := key == today
						if key == a.dtCalSel || isToday {
							cell.Background(t.SurfaceHover)
						}
						if cell.Clicked() {
							a.dtCalSel = key
						}
						cell.Children(func() {
							dayText := strconv.Itoa(day)
							if isToday || key == a.dtCalSel {
								ui.Text(c, dayText).FontSize(11.5).Bold()
							} else {
								ui.Text(c, dayText).FontSize(11.5)
							}
							if len(rows) > 0 {
								ui.Text(c, i18n.T("dt.rowCount", map[string]any{"Count": len(rows)})).FontSize(10.5).TextColor(t.TextMuted)
								preview := rows[0].Cells[out.TitleField]
								if preview != "" {
									ui.Text(c, preview).FontSize(10.5).TextColor(t.TextMuted).MaxLines(1)
								}
							}
						})
					}
				})
			}
		})

		if a.dtCalSel != "" {
			rows := out.Calendar[a.dtCalSel]
			ui.Row(c).Padding(8, 0).Children(func() {
				ui.Text(c, a.dtCalSel+" · "+i18n.T("dt.rowCount", map[string]any{"Count": len(rows)})).FontSize(12).Bold().Grow(1)
			})
			for _, r := range rows {
				ui.Row(c).Padding(4, 0).Children(func() {
					ui.Text(c, r.Cells[out.TitleField]).FontSize(12)
				})
			}
		}
	})
}

// defaultCalMonth picks the month the calendar opens on: the current month
// when it holds records, otherwise the most recent month that does; an empty
// table falls back to the current month.
func (a *app) defaultCalMonth(out datatable.ViewOutput) time.Time {
	now := time.Now()
	nowPrefix := now.Format("2006-01")
	for key := range out.Calendar {
		if strings.HasPrefix(key, nowPrefix) {
			return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
		}
	}
	if n := len(out.CalendarOrder); n > 0 {
		last := out.CalendarOrder[n-1]
		if parsed, err := time.ParseInLocation("2006-01-02", last, time.Local); err == nil {
			return time.Date(parsed.Year(), parsed.Month(), 1, 0, 0, 0, 0, time.Local)
		}
	}
	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
}

// ---- form view ----

// dtGantt lays the prepared rows out as time bars on a shared day axis. The
// axis follows the earliest start and latest end in the view; rows without a
// parseable start date were already dropped by the backend renderer.
func (a *app) dtGantt(c *ui.Context) {
	t := c.Theme()
	out := a.dt.RenderView(a.dtWorking)
	if len(out.Gantt) == 0 {
		ui.Row(c).Padding(24).Justify(ui.Center).Children(func() {
			ui.Text(c, i18n.T("dt.ganttEmpty")).FontSize(12).TextColor(t.TextMuted)
		})
		return
	}
	minDay, maxDay := out.GanttSpan[0], out.GanttSpan[1]
	minT, errMin := time.Parse("2006-01-02", minDay)
	maxT, errMax := time.Parse("2006-01-02", maxDay)
	if errMin != nil || errMax != nil {
		ui.Row(c).Padding(24).Justify(ui.Center).Children(func() {
			ui.Text(c, i18n.T("dt.ganttEmpty")).FontSize(12).TextColor(t.TextMuted)
		})
		return
	}
	day := 24 * time.Hour
	total := maxT.Sub(minT) + day
	if total <= 0 {
		total = day
	}

	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Gap(10).Padding(12).WidthPercent(100).Children(func() {
			ui.Text(c, minDay+" → "+maxDay).FontSize(11).TextColor(t.TextMuted)
			for _, bar := range out.Gantt {
				startT, errS := time.Parse("2006-01-02", bar.Start)
				endT, errE := time.Parse("2006-01-02", bar.End)
				if errS != nil || errE != nil {
					continue
				}
				left := clampPct(float32(startT.Sub(minT)) / float32(total))
				width := clampPct(float32(endT.Sub(startT)+day) / float32(total))
				const trackW = 760
				spacerW := left * trackW
				barW := width * trackW
				if barW < 16 {
					barW = 16
				}
				rowWrap := ui.Row(c).Height(30).AlignItems(ui.Center)
				if v, ok := ui.Drop[dtBarDrag](rowWrap); ok {
					anchor := bar.Start
					if v.edge == dtEdgeRight {
						anchor = bar.End
					}
					a.dtRescheduleBar(v.rowIdx, v.edge, anchor)
				}
				rowWrap.Children(func() {
					ui.Text(c, bar.Title).Width(180).MaxLines(1)
					ui.Row(c).Width(trackW).Height(18).Children(func() {
						ui.Row(c).Width(spacerW)
						barRow := ui.Row(c).Width(barW).Background(t.Accent).Radius(6).Padding(2, 8)
						barRow.Children(func() {
							ui.Row(c).Width(8).Height(18).Drag(dtBarDrag{rowIdx: bar.RowIdx, edge: dtEdgeLeft})
							center := ui.Row(c).Grow(1).Height(18).Padding(2, 8).
								Drag(dtBarDrag{rowIdx: bar.RowIdx, edge: dtEdgeMove})
							center.Children(func() {
								ui.Text(c, bar.Start+" – "+bar.End).FontSize(10).TextColor(t.AccentText).MaxLines(1)
							})
							ui.Row(c).Width(8).Height(18).Drag(dtBarDrag{rowIdx: bar.RowIdx, edge: dtEdgeRight})
						})
					})
				})
			}
		})
	})
}

func clampPct(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func (a *app) dtForm(c *ui.Context) {
	t := c.Theme()
	out := a.dt.RenderView(a.dtWorking)
	n := len(out.Flat)

	ui.Column(c).Fill().Padding(16, 28).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			prev := ui.Button(c, i18n.T("dt.formPrev")).Disabled(n == 0 || a.dtFormIdx == 0)
			if prev.Clicked() {
				a.dtFormIdx--
			}
			ui.Text(c, i18n.T("dt.formIndex", map[string]any{"Index": a.dtFormIdx + 1, "Total": n})).FontSize(12).TextColor(t.TextMuted).Grow(1)
			next := ui.Button(c, i18n.T("dt.formNext")).Disabled(n == 0 || a.dtFormIdx == n-1)
			if next.Clicked() {
				a.dtFormIdx++
			}
			add := ui.Button(c, i18n.T("dt.formNew"))
			if add.Clicked() {
				if i := a.dt.AddRow(); i >= 0 {
					a.dtFormIdx = n
					a.tableDirty()
				}
			}
		})

		if n == 0 {
			ui.Row(c).Padding(24).Justify(ui.Center).Children(func() {
				ui.Text(c, i18n.T("dt.emptyTable")).FontSize(12).TextColor(t.TextMuted)
			})
			return
		}
		if a.dtFormIdx < 0 || a.dtFormIdx >= n {
			a.dtFormIdx = 0
		}
		r := out.Flat[a.dtFormIdx]
		vis := a.dt.VisibleIndexes(a.dtWorking)

		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Gap(14).WidthPercent(100).Children(func() {
				for _, ci := range vis {
					f := a.dt.Fields[ci]
					raw := ""
					if ci < len(r.Raw) {
						raw = r.Raw[ci]
					}
					ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
						ui.Column(c).Width(120).Children(func() {
							ui.Text(c, f.Name).FontSize(12.5).Bold()
							ui.Text(c, tableTypeLabel(f.Type)).FontSize(10).TextColor(t.TextMuted)
						})
						ui.Column(c).Grow(1).Children(func() {
							a.formFieldControl(c, r, ci, raw, f)
						})
					})
				}
			})
		})
	})
}

func (a *app) formFieldControl(c *ui.Context, r datatable.ViewRow, ci int, raw string, f datatable.Field) {
	switch f.Type {
	case datatable.TypeFormula:
		ui.Text(c, r.Cells[ci]).FontSize(13).MaxLines(1)
	case datatable.TypeRelation:
		a.relationChip(c, raw)
	case datatable.TypeCheckbox:
		checked := datatable.BoolValue(raw)
		ui.Checkbox(c, &checked, "")
		if canonicalBool(checked) != raw {
			_ = a.dt.SetCell(r.Idx, ci, canonicalBool(checked))
			a.tableDirty()
		}
	case datatable.TypeSelect:
		if len(f.Options) > 0 {
			sel := raw
			ui.Select(c, &sel, f.Options)
			if sel != raw {
				_ = a.dt.SetCell(r.Idx, ci, sel)
				a.tableDirty()
			}
			return
		}
		a.formTextInput(c, r, ci, &raw, f)
	default:
		a.formTextInput(c, r, ci, &raw, f)
	}
}

// formTextInput commits on Enter only: a half-typed number or date must not
// reach the row until the field validates. Invalid input keeps the previous
// cell value and surfaces the reason through the toolbar error line.
func (a *app) formTextInput(c *ui.Context, r datatable.ViewRow, ci int, raw *string, f datatable.Field) {
	value := *raw
	input := ui.TextInput(c, &value).Grow(1)
	if input.Submitted() {
		if err := datatable.ValidateCell(f, value); err != nil {
			a.dtEditErr = i18n.T("dt.cellRejected", map[string]any{"Err": err.Error()})
			return
		}
		canon, _ := datatable.NormalizeCell(f.Type, f.Options, value)
		if canon != *raw {
			_ = a.dt.SetCell(r.Idx, ci, canon)
			a.tableDirty()
		}
		a.dtEditErr = ""
	}
}

// ---- relation chips ----

func (a *app) relationStatus(ref datatable.RelationRef) datatable.RelationStatus {
	if a.dtRelCache == nil {
		a.dtRelCache = map[string]*datatable.Table{}
	}
	target, cached := a.dtRelCache[ref.Rel]
	if !cached {
		t, err := datatable.Load(a.root, ref.Rel)
		if err != nil {
			return datatable.RelMissingTarget
		}
		target = t
		a.dtRelCache[ref.Rel] = t
	}
	if target.FindRowByKey(ref.Key) < 0 {
		return datatable.RelMissingRow
	}
	return datatable.RelOK
}

func (a *app) relationChip(c *ui.Context, cell string) {
	t := c.Theme()
	ref := datatable.ParseRelation(cell)
	switch {
	case ref.Empty:
		ui.Text(c, "").MaxLines(1)
	case ref.Malformed:
		ui.Text(c, cell).FontSize(12).TextColor(t.Danger).MaxLines(1)
	default:
		status := a.relationStatus(ref)
		bad := status == datatable.RelMissingTarget || status == datatable.RelMissingRow
		label := ref.Key
		if bad {
			label = ref.Key + i18n.T("dt.orphanRecord")
		}
		btn := ui.Button(c, label).Label(i18n.T("dt.openRelation")).Disabled(bad)
		if status == datatable.RelOK && btn.Clicked() {
			a.openRelation(ref)
		}
	}
}

func (a *app) openRelation(ref datatable.RelationRef) {
	for i := range a.lib.Files {
		f := &a.lib.Files[i]
		if f.Kind == library.Unsupported {
			continue
		}
		if strings.TrimSpace(f.Rel) == strings.TrimSpace(ref.Rel) {
			a.dtLocateKey = ref.Key
			a.open(*f)
			return
		}
	}
	a.status = i18n.T("dt.relationMissing", map[string]any{"Rel": ref.Rel})
}

// ---- row and field operations ----

func (a *app) dtAddRow() {
	if a.dt == nil || a.dt.ReadOnly() {
		return
	}
	i := a.dt.AddRow()
	if i < 0 {
		return
	}
	a.dtSelRow = i
	a.dtEditRow, a.dtEditCol = -1, -1
	a.tableDirty()
}

func (a *app) dtRemoveRow() {
	if a.dt == nil || a.dtSelRow < 0 || a.dt.ReadOnly() {
		return
	}
	if err := a.dt.RemoveRow(a.dtSelRow); err != nil {
		return
	}
	a.dtSelRow = -1
	a.tableDirty()
}

// dtMigrateBackend moves the current table between the CSV and SQLite row
// backends. Migration snapshots the CSV and backs it up under
// .gedit/migrate-backup-<ts>/; revert keeps the database file and restores
// the CSV marker. Failures are reported in the status bar, nothing is
// deleted.
func (a *app) dtMigrateBackend() {
	if a.dt == nil || a.rel == "" {
		return
	}
	var rep *datatable.MigrationReport
	var err error
	if a.dt.Backend() == datatable.BackendSQLite {
		rep, err = datatable.RevertToCSV(a.root, a.rel)
	} else {
		rep, err = datatable.MigrateToSQLite(a.root, a.rel, false)
	}
	if err != nil {
		a.status = "后端迁移失败：" + err.Error()
		return
	}
	a.status = fmt.Sprintf("已切换到 %s：%d 行，备份 %s", rep.TargetBackend, rep.Rows, rep.BackupDir)
	if t, reloadErr := datatable.Open(a.root, a.rel); reloadErr == nil {
		a.dt = t
		a.dtSortCol = t.DefaultSortColumn()
		a.dtSortDesc = t.DefaultSortDesc()
		a.initDtViewState(t)
	}
}

func (a *app) dtRenameField(i int, name string) {
	if err := a.dt.RenameField(i, name); err == nil {
		a.persistTableMeta()
		a.tableDirty()
	}
}

func (a *app) dtFieldType(i int, label string) {
	typ := tableTypeFromLabel(label)
	opts := append([]string(nil), a.dt.Fields[i].Options...)
	if typ == datatable.TypeSelect && len(opts) == 0 {
		opts = []string{"选项 1", "选项 2"}
	}
	_ = a.dt.SetFieldType(i, string(typ), opts)
	a.persistTableMeta()
	a.tableDirty()
}

func (a *app) dtFieldOptions(i int, draft string) {
	var opts []string
	for _, p := range strings.Split(draft, ",") {
		if s := strings.TrimSpace(p); s != "" {
			opts = append(opts, s)
		}
	}
	_ = a.dt.SetFieldType(i, string(datatable.TypeSelect), opts)
	a.persistTableMeta()
	a.tableDirty()
}

func (a *app) dtAddField() {
	if a.dt == nil {
		return
	}
	typ := tableTypeFromLabel(a.dtNewType)
	if err := a.dt.AddField(a.dtNewName, string(typ), nil, 0); err == nil {
		a.persistTableMeta()
		a.tableDirty()
		a.dtNewName = ""
	}
}

func (a *app) dtRemoveField(i int) {
	if a.dt == nil {
		return
	}
	_ = a.dt.RemoveField(i)
	a.persistTableMeta()
	a.tableDirty()
}

// ---- source view ----

// openFolderTable treats a library directory as a read-only virtual table:
// one row per file with its name, modification time, size and first line.
// It is reached from the GEDIT_OPEN_DIR test hook and the folder data source.
func (a *app) openFolderTable(rel string) {
	t, err := datatable.LoadFolder(a.root, rel)
	if err != nil {
		a.err = "文件夹读取失败：" + err.Error()
		return
	}
	a.dt = t
	a.rel = rel
	a.title = rel
	a.kind = library.DataTable
	a.dtSortCol, a.dtSortDesc = -1, false
	a.dtFilter = ""
	a.dtEditRow, a.dtEditCol = -1, -1
	a.dtSelRow = -1
	a.dtSource = false
	a.dtFieldsOpen = false
	a.dtReloadNote = ""
	a.dtWorking = datatable.ViewMeta{}
	a.dtViewPick = ""
	a.dtBasePick = ""
	a.initDtViewState(t)
	a.dtPrepared = nil
	a.dtBases = datatable.DiscoverBases(a.root)
	a.openPath = filepath.Join(a.root, filepath.FromSlash(rel))
	a.addTab(a.openPath)
}

func (a *app) datatableSource(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).Padding(10, 14).Gap(8).AlignItems(ui.Center).Children(func() {
			if ui.Button(c, i18n.T("dt.backGrid")).Clicked() {
				a.dtSource = false
			}
			ui.Column(c).Grow(1)
			ui.Text(c, i18n.T("dt.csvSource")).FontSize(11.5).TextColor(t.TextMuted)
		})
		ui.Scroll(c).Grow(1).Padding(20, 28).Children(func() {
			ui.Text(c, a.content).Font("monospace").FontSize(12).LineHeight(1.5).Selectable()
		})
	})
}

// ---- field management dialog ----

func (a *app) datatableFieldsModal(c *ui.Context) {
	if a.dt == nil || a.kind != library.DataTable {
		return
	}
	ui.Modal(c, &a.dtFieldsOpen, func() {
		ui.Column(c).Width(460).Gap(10).Padding(18).Children(func() {
			ui.Text(c, i18n.T("dt.fieldsTitle")).FontSize(15).Bold()
			for i := range a.dt.Fields {
				f := a.dt.Fields[i]
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					name := f.Name
					if input := ui.TextInput(c, &name).Width(118); input.Submitted() || name != f.Name {
						a.dtRenameField(i, name)
					}
					typeDraft := tableTypeLabel(f.Type)
					ui.Select(c, &typeDraft, tableTypeLabelOrder)
					if typeDraft != tableTypeLabel(f.Type) {
						a.dtFieldType(i, typeDraft)
					}
					if f.Type == datatable.TypeSelect {
						optDraft := strings.Join(f.Options, ", ")
						if input := ui.TextInput(c, &optDraft).Width(96); input.Submitted() ||
							optDraft != strings.Join(f.Options, ", ") {
							a.dtFieldOptions(i, optDraft)
						}
					}
					if f.Type == datatable.TypeFormula {
						expr := f.Expression
						if input := ui.TextInput(c, &expr).Placeholder("{数量}*0.9").Width(150); input.Submitted() ||
							expr != f.Expression {
							_ = a.dt.SetFieldExpression(i, expr)
							a.persistTableMeta()
						}
					}
					del := ui.Button(c, i18n.T("cm.delete"))
					if del.Clicked() {
						a.dtRemoveField(i)
					}
				})
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				name := a.dtNewName
				typ := a.dtNewType
				ui.TextInput(c, &name).Placeholder(i18n.T("dt.fieldNamePlaceholder")).Width(140)
				ui.Select(c, &typ, tableTypeLabelOrder)
				if ui.PrimaryButton(c, i18n.T("dt.addField")).Clicked() {
					a.dtNewType = typ
					a.dtNewName = name
					a.dtAddField()
				}
			})
			ui.Row(c).Justify(ui.End).Children(func() {
				if ui.Button(c, i18n.T("ac.close")).Clicked() {
					a.dtFieldsOpen = false
				}
			})
		})
	})
}
