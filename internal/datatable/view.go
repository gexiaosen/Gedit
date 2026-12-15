package datatable

import (
	"sort"
	"strings"
)

// View types persisted in the metadata JSON and rendered by the app.
const (
	ViewTable    = "table"
	ViewBoard    = "board"
	ViewCalendar = "calendar"
	ViewForm     = "form"
	ViewGantt    = "gantt"
)

// Column filter operators. "eq" / "gt" / "lt" compare numerically or by
// date when the field type supports it; otherwise they fall back to a
// case-insensitive text compare, matching Compare's own fallback.
const (
	OpEqual    = "eq"
	OpContains = "contains"
	OpEmpty    = "empty"
	OpNotEmpty = "notEmpty"
	OpGreater  = "gt"
	OpLess     = "lt"
)

// SortRule is one level of a multi-column sort. Rules apply left to right:
// the first rule is the primary key, following rules break ties.
type SortRule struct {
	Column string `json:"column"`
	Desc   bool   `json:"desc,omitempty"`
}

// ColumnFilter narrows one column. Empty Value is ignored by gt/lt/eq but
// still meaningful for empty / notEmpty.
type ColumnFilter struct {
	Column string `json:"column"`
	Op     string `json:"op"`
	Value  string `json:"value,omitempty"`
}

// FilterSet groups the per-column filters of a view; filters across columns
// combine with AND.
type FilterSet struct {
	Columns []ColumnFilter `json:"columns,omitempty"`
}

// ViewMeta is one saved view inside the metadata JSON `views` array. The
// CSV stores raw cell values only: grouping, filtering, sorting, board and
// calendar configuration all live here.
type ViewMeta struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Type          string     `json:"type"`
	GroupBy       string     `json:"groupBy,omitempty"`
	Filter        FilterSet  `json:"filter,omitempty"`
	Sort          []SortRule `json:"sort,omitempty"`
	BoardField    string     `json:"boardField,omitempty"`
	CalendarField string     `json:"calendarField,omitempty"`
	GanttStart    string     `json:"ganttStart,omitempty"`
	GanttEnd      string     `json:"ganttEnd,omitempty"`
	VisibleFields []string   `json:"visibleFields,omitempty"`
}

// Group is one bucket of a grouped table view, with its row count.
type Group struct {
	Key   string
	Count int
	Rows  []ViewRow
}

// BoardColumn is one Kanban lane: its key is the stored option value, Title
// the Chinese-friendly label shown above the lane.
type BoardColumn struct {
	Key   string
	Title string
	Rows  []ViewRow
}

// GanttBar is one row laid out as a time bar. Start and End are canonical
// YYYY-MM-DD day keys; a missing end falls back to the start day, so a
// milestone renders as a one-day bar.
type GanttBar struct {
	RowIdx int     `json:"rowIdx"`
	Title  string  `json:"title"`
	Start  string  `json:"start"`
	End    string  `json:"end"`
	Row    ViewRow `json:"-"`
}

// ViewOutput is the rendered result of applying a view definition to a
// loaded table. Only the fields relevant to the view type are populated;
// Flat always holds the filtered, sorted rows in order.
type ViewOutput struct {
	View          ViewMeta
	TitleField    int
	Groups        []Group
	Flat          []ViewRow
	BoardColumns  []BoardColumn
	Calendar      map[string][]ViewRow
	CalendarOrder []string
	Gantt         []GanttBar
	GanttSpan     [2]string
}

const emptyGroupLabel = "（空）"

// ViewByName returns the saved view with the given name, if any.
func (t *Table) ViewByName(name string) (ViewMeta, bool) {
	for _, v := range t.MetaViews() {
		if v.Name == name {
			return v, true
		}
	}
	return ViewMeta{}, false
}

// LegacyView builds the default table view from the v1 sort keys, so a v1
// metadata file without a views array still opens with its saved sort.
func (t *Table) LegacyView() ViewMeta {
	v := ViewMeta{ID: "default", Name: "默认", Type: ViewTable}
	if t.meta != nil && t.meta.SortColumn != "" {
		v.Sort = []SortRule{{Column: t.meta.SortColumn, Desc: t.meta.SortDesc}}
	}
	return v
}

// RenderView applies the view's filters, multi-column sort and grouping,
// computes formula cells, and lays the rows out for board or calendar views.
func (t *Table) RenderView(v ViewMeta) ViewOutput {
	out := ViewOutput{View: v, TitleField: t.titleField(v)}

	rows := make([]ViewRow, 0, len(t.Rows))
	for i, raw := range t.Rows {
		rawCopy := append([]string(nil), raw...)
		rows = append(rows, ViewRow{Idx: i, Cells: t.computedCells(rawCopy), Raw: t.rowFull(rawCopy)})
	}
	rows = t.filterRows(rows, v.Filter.Columns)
	t.sortRows(rows, v.Sort)
	out.Flat = rows

	switch v.Type {
	case ViewBoard:
		out.BoardColumns = t.boardColumns(v, rows)
	case ViewCalendar:
		out.Calendar, out.CalendarOrder = t.calendarBuckets(v, rows)
	case ViewGantt:
		out.Gantt, out.GanttSpan = t.ganttBars(v, rows)
	}

	if v.GroupBy != "" && t.ColumnIndex(v.GroupBy) >= 0 {
		out.Groups = t.groupRows(v, rows)
	} else {
		out.Groups = []Group{{Key: "", Count: len(rows), Rows: rows}}
	}
	return out
}

// ComputedCells returns the display cells for one raw row, evaluating every
// formula column; a broken formula shows FormulaErrorLabel and leaves the
// raw row alone.
func (t *Table) ComputedCells(row []string) []string {
	return t.computedCells(row)
}

func (t *Table) computedCells(row []string) []string {
	cells := make([]string, len(t.Fields))
	for ci, f := range t.Fields {
		if f.Type == TypeFormula {
			val, err := t.EvalFormula(ci, row)
			if err != nil {
				val = FormulaErrorLabel
			}
			cells[ci] = val
			continue
		}
		if p := t.physicalIndex(ci); p < len(row) {
			cells[ci] = row[p]
		}
	}
	return cells
}

func (t *Table) filterRows(rows []ViewRow, filters []ColumnFilter) []ViewRow {
	if len(filters) == 0 {
		return rows
	}
	out := make([]ViewRow, 0, len(rows))
	for _, r := range rows {
		ok := true
		for _, fl := range filters {
			ci := t.ColumnIndex(fl.Column)
			if ci < 0 {
				continue
			}
			cell := ""
			if ci < len(r.Cells) {
				cell = r.Cells[ci]
			}
			if !matchFilter(t.Fields[ci], cell, fl) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, r)
		}
	}
	return out
}

func matchFilter(f Field, cell string, fl ColumnFilter) bool {
	switch fl.Op {
	case OpEmpty:
		return strings.TrimSpace(cell) == ""
	case OpNotEmpty:
		return strings.TrimSpace(cell) != ""
	case OpEqual:
		want := strings.TrimSpace(fl.Value)
		have := strings.TrimSpace(cell)
		if f.Type == TypeNumber || f.Type == TypeDate {
			return Compare(have, want, f.Type) == 0
		}
		return strings.EqualFold(have, want)
	case OpNotEqual:
		want := strings.TrimSpace(fl.Value)
		have := strings.TrimSpace(cell)
		if f.Type == TypeNumber || f.Type == TypeDate {
			return Compare(have, want, f.Type) != 0
		}
		return !strings.EqualFold(have, want)
	case OpContains:
		return strings.Contains(strings.ToLower(strings.TrimSpace(cell)), strings.ToLower(strings.TrimSpace(fl.Value)))
	case OpGreater:
		return Compare(cell, fl.Value, f.Type) > 0
	case OpLess:
		return Compare(cell, fl.Value, f.Type) < 0
	}
	return true
}

func (t *Table) sortRows(rows []ViewRow, rules []SortRule) {
	if len(rows) <= 1 || len(rules) == 0 {
		return
	}
	// Stable sort applied from the last rule to the first, so the primary
	// rule ends up determining the final order and later rules only break
	// ties, mirroring spreadsheet multi-column sorting.
	for k := len(rules) - 1; k >= 0; k-- {
		rule := rules[k]
		ci := t.ColumnIndex(rule.Column)
		if ci < 0 {
			continue
		}
		f := t.Fields[ci]
		sort.SliceStable(rows, func(a, b int) bool {
			ca, cb := rows[a].Cells[ci], rows[b].Cells[ci]
			cmp := Compare(ca, cb, f.Type)
			if rule.Desc {
				return cmp > 0
			}
			return cmp < 0
		})
	}
}

func (t *Table) groupRows(v ViewMeta, rows []ViewRow) []Group {
	ci := t.ColumnIndex(v.GroupBy)
	var order []string
	bucket := map[string][]ViewRow{}
	for _, r := range rows {
		key := emptyGroupLabel
		if ci >= 0 && ci < len(r.Cells) {
			if trimmed := strings.TrimSpace(r.Cells[ci]); trimmed != "" {
				key = trimmed
			}
		}
		if _, ok := bucket[key]; !ok {
			order = append(order, key)
		}
		bucket[key] = append(bucket[key], r)
	}
	groups := make([]Group, 0, len(order))
	for _, key := range order {
		groups = append(groups, Group{Key: key, Count: len(bucket[key]), Rows: bucket[key]})
	}
	return groups
}

// GanttColumns resolves the start and end date field indexes for a view,
// falling back to the first two date columns when the view does not pin
// them. It is shared by the gantt renderer and the app-side reschedule drag.
func (t *Table) GanttColumns(v ViewMeta) (startCI, endCI int) {
	startCI = t.ColumnIndex(v.GanttStart)
	endCI = t.ColumnIndex(v.GanttEnd)
	var dates []int
	for i, f := range t.Fields {
		if f.Type == TypeDate {
			dates = append(dates, i)
		}
	}
	if startCI < 0 && len(dates) > 0 {
		startCI = dates[0]
	}
	if endCI < 0 {
		if len(dates) > 1 {
			endCI = dates[1]
		} else {
			endCI = startCI
		}
	}
	return startCI, endCI
}

func (t *Table) boardColumns(v ViewMeta, rows []ViewRow) []BoardColumn {
	ci := t.ColumnIndex(v.BoardField)
	if ci < 0 {
		for i, f := range t.Fields {
			if f.Type == TypeSelect || f.Type == TypeCheckbox {
				ci = i
				break
			}
		}
	}
	if ci < 0 {
		return nil
	}
	f := t.Fields[ci]
	var order []string
	seen := map[string]bool{}
	add := func(k string) {
		if !seen[k] {
			seen[k] = true
			order = append(order, k)
		}
	}
	if f.Type == TypeSelect || f.Type == TypeMultiSelect {
		for _, o := range f.Options {
			add(o)
		}
	}
	for _, r := range rows {
		cell := strings.TrimSpace(cellAt(r, ci))
		if f.Type == TypeMultiSelect {
			for _, p := range splitMultiSelect(cell) {
				add(p)
			}
		} else {
			add(cell)
		}
	}
	match := func(cell, key string) bool {
		cell = strings.TrimSpace(cell)
		if f.Type == TypeMultiSelect {
			for _, p := range splitMultiSelect(cell) {
				if p == key {
					return true
				}
			}
			return false
		}
		return cell == key
	}
	cols := make([]BoardColumn, 0, len(order))
	for _, key := range order {
		title := key
		switch {
		case key == "":
			title = "未分类"
		case f.Type == TypeCheckbox:
			if datatableBoolTitle(key) {
				title = "是"
			} else {
				title = "否"
			}
		}
		col := BoardColumn{Key: key, Title: title}
		for _, r := range rows {
			if match(cellAt(r, ci), key) {
				col.Rows = append(col.Rows, r)
			}
		}
		cols = append(cols, col)
	}
	return cols
}

func datatableBoolTitle(key string) bool {
	return BoolValue(key)
}

func (t *Table) calendarBuckets(v ViewMeta, rows []ViewRow) (map[string][]ViewRow, []string) {
	ci := t.ColumnIndex(v.CalendarField)
	if ci < 0 {
		for i, f := range t.Fields {
			if f.Type == TypeDate {
				ci = i
				break
			}
		}
	}
	out := map[string][]ViewRow{}
	var order []string
	for _, r := range rows {
		if ci < 0 {
			continue
		}
		parsed, ok := parseDate(strings.TrimSpace(cellAt(r, ci)))
		if !ok {
			continue
		}
		key := parsed.Format("2006-01-02")
		if _, seen := out[key]; !seen {
			order = append(order, key)
		}
		out[key] = append(out[key], r)
	}
	sort.Strings(order)
	return out, order
}

// ganttBars lays the filtered, sorted rows out as time bars. The start field
// falls back to the first date column, the end field to the second date column
// (or the start field for one-day milestones). Rows without a parseable
// start date are dropped; an end earlier than the start is clamped to the
// start day instead of silently swapping the two.
func (t *Table) ganttBars(v ViewMeta, rows []ViewRow) ([]GanttBar, [2]string) {
	startCI, endCI := t.GanttColumns(v)
	if startCI < 0 {
		return nil, [2]string{}
	}
	titleCI := t.titleField(v)
	var bars []GanttBar
	minDay, maxDay := "", ""
	for _, r := range rows {
		start, ok := parseDate(strings.TrimSpace(cellAt(r, startCI)))
		if !ok {
			continue
		}
		startKey := canonicalDate(start)
		endKey := startKey
		if endCI >= 0 && endCI != startCI {
			if endParsed, ok := parseDate(strings.TrimSpace(cellAt(r, endCI))); ok {
				endKey = canonicalDate(endParsed)
			}
		}
		if endKey < startKey {
			endKey = startKey
		}
		bars = append(bars, GanttBar{
			RowIdx: r.Idx,
			Title:  cellAt(r, titleCI),
			Start:  startKey,
			End:    endKey,
			Row:    r,
		})
		if minDay == "" || startKey < minDay {
			minDay = startKey
		}
		if maxDay == "" || endKey > maxDay {
			maxDay = endKey
		}
	}
	sort.SliceStable(bars, func(i, j int) bool { return bars[i].Start < bars[j].Start })
	return bars, [2]string{minDay, maxDay}
}

// VisibleIndexes resolves VisibleFields to column indexes, keeping the view's
// field order; an empty list means every field in CSV order.
func (t *Table) VisibleIndexes(v ViewMeta) []int {
	if len(v.VisibleFields) == 0 {
		out := make([]int, len(t.Fields))
		for i := range t.Fields {
			out[i] = i
		}
		return out
	}
	var out []int
	for _, name := range v.VisibleFields {
		if ci := t.ColumnIndex(name); ci >= 0 {
			out = append(out, ci)
		}
	}
	if len(out) == 0 {
		out = []int{0}
	}
	return out
}

func (t *Table) titleField(v ViewMeta) int {
	vis := t.VisibleIndexes(v)
	for _, ci := range vis {
		name := strings.TrimSpace(t.Fields[ci].Name)
		switch name {
		case "名称", "标题", "Name", "name", "Title", "title":
			return ci
		}
	}
	if len(vis) > 0 {
		return vis[0]
	}
	return 0
}

func cellAt(r ViewRow, ci int) string {
	if ci < 0 || ci >= len(r.Cells) {
		return ""
	}
	return r.Cells[ci]
}
