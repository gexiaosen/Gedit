package datatable

import (
	"errors"
	"fmt"
	"strings"
)

// FieldRef describes one place a saved view (or the persisted default sort)
// references a column by name. It backs the delete-field guard: a column a
// view filters, sorts, groups or groups the board/calendar/gantt by cannot be
// dropped unless the caller passes an explicit override.
type FieldRef struct {
	View   string `json:"view"`
	Slot   string `json:"slot"`
	Column string `json:"column"`
}

// fieldRefs collects every saved-view / default-sort reference to column name.
// The returned list is empty when no definition references the column.
func (t *Table) fieldRefs(name string) []FieldRef {
	var out []FieldRef
	slot := func(view, slot, col string) {
		if col == name {
			out = append(out, FieldRef{View: view, Slot: slot, Column: col})
		}
	}
	for _, v := range t.MetaViews() {
		viewName := v.Name
		if viewName == "" {
			viewName = v.ID
		}
		slot(viewName, "groupBy", v.GroupBy)
		slot(viewName, "boardField", v.BoardField)
		slot(viewName, "calendarField", v.CalendarField)
		slot(viewName, "ganttStart", v.GanttStart)
		slot(viewName, "ganttEnd", v.GanttEnd)
		for i, sr := range v.Sort {
			slot(viewName, fmt.Sprintf("sort[%d].column", i), sr.Column)
		}
		for i, fl := range v.Filter.Columns {
			slot(viewName, fmt.Sprintf("filter[%d].column", i), fl.Column)
		}
		for i, vis := range v.VisibleFields {
			slot(viewName, fmt.Sprintf("visibleFields[%d]", i), vis)
		}
	}
	if t.meta != nil && t.meta.SortColumn == name {
		out = append(out, FieldRef{View: "<default>", Slot: "sortColumn", Column: name})
	}
	return out
}

// FieldReferences returns every saved-view and default-sort reference to the
// named column, so the CLI can list what would break before a delete/rename.
func (t *Table) FieldReferences(name string) []FieldRef { return t.fieldRefs(name) }

// RenameReferences rewrites every saved-view and default-sort column reference
// that still points at oldName to newName. It is called together with
// RenameField so a renamed column keeps working in saved views.
func (t *Table) RenameReferences(oldName, newName string) {
	if t.meta == nil || oldName == newName {
		return
	}
	for vi := range t.meta.Views {
		v := &t.meta.Views[vi]
		if v.GroupBy == oldName {
			v.GroupBy = newName
		}
		if v.BoardField == oldName {
			v.BoardField = newName
		}
		if v.CalendarField == oldName {
			v.CalendarField = newName
		}
		if v.GanttStart == oldName {
			v.GanttStart = newName
		}
		if v.GanttEnd == oldName {
			v.GanttEnd = newName
		}
		for si := range v.Sort {
			if v.Sort[si].Column == oldName {
				v.Sort[si].Column = newName
			}
		}
		for fi := range v.Filter.Columns {
			if v.Filter.Columns[fi].Column == oldName {
				v.Filter.Columns[fi].Column = newName
			}
		}
		vis := v.VisibleFields[:0]
		for _, col := range v.VisibleFields {
			if col != oldName {
				vis = append(vis, col)
			}
		}
		v.VisibleFields = vis
	}
	if t.meta.SortColumn == oldName {
		t.meta.SortColumn = newName
	}
}

// DropReferences removes every saved-view and default-sort reference to the
// named column. It runs on a forced delete so stale view definitions never
// point at a column that no longer exists.
func (t *Table) DropReferences(name string) {
	t.RenameReferences(name, "")
	if t.meta != nil && t.meta.SortColumn == "" {
		t.meta.SortDesc = false
	}
}

// ReorderField moves the field at index i to target. Physical CSV columns are
// permuted together with the fields; formula fields stay virtual and carry no
// stored cell.
func (t *Table) ReorderField(i, target int) error {
	if t.readOnly {
		return errors.New("只读数据源，不能调整字段顺序")
	}
	n := len(t.Fields)
	if i < 0 || i >= n || target < 0 || target >= n {
		return fmt.Errorf("字段序号超出范围: %d → %d", i, target)
	}
	if i == target {
		return nil
	}
	// Snapshot each physical cell by field name before touching field order:
	// after the move the old field indexes no longer identify the fields, so
	// indexing by position would pair values with the wrong column.
	oldPhys := t.physicalCols()
	snapshot := make([]map[string]string, len(t.Rows))
	for r, row := range t.Rows {
		cells := map[string]string{}
		for k, fi := range oldPhys {
			val := ""
			if k < len(row) {
				val = row[k]
			}
			cells[t.Fields[fi].Name] = val
		}
		snapshot[r] = cells
	}

	f := t.Fields[i]
	t.Fields = append(t.Fields[:i], t.Fields[i+1:]...)
	t.Fields = append(t.Fields[:target], append([]Field{f}, t.Fields[target:]...)...)

	for r, cells := range snapshot {
		newRow := make([]string, t.physicalWidth())
		for ni, f := range t.Fields {
			if f.Type == TypeFormula {
				continue
			}
			if p := t.physicalIndex(ni); p >= 0 {
				newRow[p] = cells[f.Name]
			}
		}
		t.Rows[r] = newRow
	}
	t.invalidateCache()
	return nil
}

// FieldNames returns the current field names in display order, joined by comma
// for error messages.
func (t *Table) FieldNames() string {
	names := make([]string, 0, len(t.Fields))
	for _, f := range t.Fields {
		names = append(names, f.Name)
	}
	return strings.Join(names, ", ")
}
