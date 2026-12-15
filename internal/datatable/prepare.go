package datatable

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

// PreparedView is a lazily materialised view of a table: it keeps the
// filtered and sorted row order as indexes into Table.Rows, and display
// cells (including formula columns) are computed only for the rows a caller
// asks for. RenderView copies and computes every row up front, which is
// fine for board / calendar / form layouts but wastes memory and time on a
// flat table with tens of thousands of rows; PreparedView powers the
// windowed table grid and the paginated CLI.
type PreparedView struct {
	t     *Table
	view  ViewMeta
	order []int
}

// colKey is the parsed, comparison-ready value of one cell in a cached
// column. The raw lower-cased text stays as the fallback comparison when a
// cell does not parse as the column's declared type. Parsed values are kept
// by value with presence flags so a cached column does not pin a small heap
// allocation per row.
type colKey struct {
	text   string
	num    float64
	when   *time.Time
	flag   *bool
	hasNum bool
}

// PreparedView applies the view definition to the table without copying
// rows or evaluating formulas: filtering narrows the stored row indexes,
// sorting reuses the per-column parsed-value cache and the cached rank
// order for repeated sorts of the same rules.
func (t *Table) PrepareView(v ViewMeta) *PreparedView {
	p := &PreparedView{t: t, view: v}
	order := make([]int, len(t.Rows))
	for i := range order {
		order[i] = i
	}
	order = p.filterOrder(order, v.Filter.Columns)
	order = p.sortOrder(order, v.Sort)
	p.order = order
	return p
}

// View returns the persisted definition the prepared view was built from.
func (p *PreparedView) View() ViewMeta { return p.view }

// Len is the number of rows left after filtering and sorting.
func (p *PreparedView) Len() int { return len(p.order) }

// RowIndex returns the index back into Table.Rows for prepared position i,
// or -1 when i is outside the prepared window.
func (p *PreparedView) RowIndex(i int) int {
	if i < 0 || i >= len(p.order) {
		return -1
	}
	return p.order[i]
}

// RowAt materialises one prepared row: display cells hold computed formula
// values, Raw keeps the untouched full-width CSV row. False is returned for
// an out-of-range position, matching the window boundary contract.
func (p *PreparedView) RowAt(i int) (ViewRow, bool) {
	if i < 0 || i >= len(p.order) {
		return ViewRow{}, false
	}
	idx := p.order[i]
	rawCopy := append([]string(nil), p.t.Rows[idx]...)
	return ViewRow{Idx: idx, Cells: p.t.computedCells(rawCopy), Raw: p.t.rowFull(rawCopy)}, true
}

// Window returns the prepared rows for [offset, offset+limit). Negative
// offsets clamp to the start; an offset past the end yields an empty slice;
// a limit below zero yields no rows; the upper end clamps to the total.
func (p *PreparedView) Window(offset, limit int) []ViewRow {
	n := len(p.order)
	if offset < 0 {
		offset = 0
	}
	if offset > n {
		offset = n
	}
	if limit < 0 {
		limit = 0
	}
	end := offset + limit
	if end > n {
		end = n
	}
	out := make([]ViewRow, 0, end-offset)
	for i := offset; i < end; i++ {
		if row, ok := p.RowAt(i); ok {
			out = append(out, row)
		}
	}
	return out
}

// filterOrder keeps the row indexes whose cells match every column filter.
// Formula columns are evaluated lazily per row; physical columns match
// against the stored raw value without copying a full display row.
func (p *PreparedView) filterOrder(order []int, filters []ColumnFilter) []int {
	if len(filters) == 0 {
		return order
	}
	hasFormula := false
	for _, fl := range filters {
		if ci := p.t.ColumnIndex(fl.Column); ci >= 0 && p.t.Fields[ci].Type == TypeFormula {
			hasFormula = true
			break
		}
	}
	out := make([]int, 0, len(order))
	for _, idx := range order {
		var cells []string
		match := true
		for _, fl := range filters {
			ci := p.t.ColumnIndex(fl.Column)
			if ci < 0 {
				continue
			}
			cell := ""
			if p.t.Fields[ci].Type == TypeFormula || hasFormula {
				if cells == nil {
					raw := append([]string(nil), p.t.Rows[idx]...)
					cells = p.t.computedCells(raw)
				}
				if ci < len(cells) {
					cell = cells[ci]
				}
			} else if phys := p.t.physicalIndex(ci); phys < len(p.t.Rows[idx]) {
				cell = p.t.Rows[idx][phys]
			}
			if !matchFilter(p.t.Fields[ci], cell, fl) {
				match = false
				break
			}
		}
		if match {
			out = append(out, idx)
		}
	}
	return out
}

// sortOrder applies the sort rules, reusing the cached rank order when the
// rules and the cached columns line up; otherwise it sorts on the cached
// per-column parsed keys. Formula rules fall back to a display-value
// compare, evaluated per row only during the sort.
func (p *PreparedView) sortOrder(order []int, rules []SortRule) []int {
	if len(order) <= 1 || len(rules) == 0 {
		return order
	}
	if rank, ok := p.t.cachedRank(rules); ok {
		sort.SliceStable(order, func(a, b int) bool { return rank[order[a]] < rank[order[b]] })
		return order
	}
	for k := len(rules) - 1; k >= 0; k-- {
		rule := rules[k]
		ci := p.t.ColumnIndex(rule.Column)
		if ci < 0 {
			continue
		}
		f := p.t.Fields[ci]
		keys := p.t.columnKeys(ci)
		var formulaCells map[int][]string
		sort.SliceStable(order, func(a, b int) bool {
			var ca, cb string
			if f.Type == TypeFormula {
				if formulaCells == nil {
					formulaCells = map[int][]string{}
				}
				ra, okA := formulaCells[order[a]]
				rb, okB := formulaCells[order[b]]
				if !okA {
					rawA := append([]string(nil), p.t.Rows[order[a]]...)
					ra = p.t.computedCells(rawA)
					formulaCells[order[a]] = ra
				}
				if !okB {
					rawB := append([]string(nil), p.t.Rows[order[b]]...)
					rb = p.t.computedCells(rawB)
					formulaCells[order[b]] = rb
				}
				ca, cb = ra[ci], rb[ci]
			} else {
				ka, kb := keys[order[a]], keys[order[b]]
				if c := ka.cmp(kb, f.Type); c != 0 {
					if rule.Desc {
						return c > 0
					}
					return c < 0
				}
				return false
			}
			cmp := Compare(ca, cb, f.Type)
			if rule.Desc {
				return cmp > 0
			}
			return cmp < 0
		})
	}
	return order
}

// ---- column value and rank caches ----

// invalidateCache drops every parsed-value and sorted-order cache. It runs
// from every mutator, so an external CSV reload (a fresh Table) and an
// in-memory edit both start from a consistent empty cache.
func (t *Table) invalidateCache() {
	t.cacheValid = false
	t.colKeys = nil
	t.rankCache = nil
}

// columnKeys lazily fills the parsed comparison keys for one field column.
// The cache is per Table and is discarded on the next mutation.
func (t *Table) columnKeys(ci int) []colKey {
	if keys, ok := t.colKeys[ci]; ok {
		return keys
	}
	keys := make([]colKey, len(t.Rows))
	typ := t.Fields[ci].Type
	for i, raw := range t.Rows {
		var cell string
		if phys := t.physicalIndex(ci); phys < len(raw) {
			cell = raw[phys]
		}
		keys[i] = makeColKey(cell, typ)
	}
	if t.colKeys == nil {
		t.colKeys = map[int][]colKey{}
	}
	t.colKeys[ci] = keys
	return keys
}

func makeColKey(cell string, typ FieldType) colKey {
	trimmed := strings.TrimSpace(cell)
	k := colKey{text: strings.ToLower(trimmed)}
	switch typ {
	case TypeNumber:
		if f, err := strconv.ParseFloat(trimmed, 64); err == nil {
			k.num, k.hasNum = f, true
		}
	case TypeDate:
		if when, ok := parseDate(trimmed); ok {
			k.when = &when
		}
	case TypeCheckbox:
		b := BoolValue(cell)
		k.flag = &b
	}
	return k
}

func (k colKey) cmp(b colKey, typ FieldType) int {
	switch typ {
	case TypeNumber:
		if k.hasNum && b.hasNum {
			switch {
			case k.num < b.num:
				return -1
			case k.num > b.num:
				return 1
			}
			return 0
		}
	case TypeDate:
		if k.when != nil && b.when != nil {
			return k.when.Compare(*b.when)
		}
	case TypeCheckbox:
		if k.flag != nil && b.flag != nil {
			switch {
			case *k.flag == *b.flag:
				return 0
			case *k.flag:
				return 1
			}
			return -1
		}
	}
	return strings.Compare(k.text, b.text)
}

// cachedRank returns the cached rank array for the rules, when every rule
// sorts a physical cacheable column and no mutation has invalidated the
// cache. rank[row] is the row's position in the fully sorted order.
func (t *Table) cachedRank(rules []SortRule) ([]int, bool) {
	if !t.cacheValid {
		return nil, false
	}
	key := rankCacheKey(rules)
	if rank, ok := t.rankCache[key]; ok {
		return rank, true
	}
	for _, rule := range rules {
		ci := t.ColumnIndex(rule.Column)
		if ci < 0 || !t.Fields[ci].Type.Sortable() || t.Fields[ci].Type == TypeFormula {
			return nil, false
		}
	}
	order := make([]int, len(t.Rows))
	for i := range order {
		order[i] = i
	}
	for k := len(rules) - 1; k >= 0; k-- {
		rule := rules[k]
		ci := t.ColumnIndex(rule.Column)
		f := t.Fields[ci]
		keys := t.columnKeys(ci)
		sort.SliceStable(order, func(a, b int) bool {
			c := keys[order[a]].cmp(keys[order[b]], f.Type)
			if rule.Desc {
				return c > 0
			}
			return c < 0
		})
	}
	rank := make([]int, len(order))
	for pos, row := range order {
		rank[row] = pos
	}
	if t.rankCache == nil {
		t.rankCache = map[string][]int{}
	}
	t.rankCache[key] = rank
	return rank, true
}

func rankCacheKey(rules []SortRule) string {
	var b strings.Builder
	for i, rule := range rules {
		if i > 0 {
			b.WriteByte(';')
		}
		b.WriteString(rule.Column)
		if rule.Desc {
			b.WriteString("|desc")
		}
	}
	return b.String()
}
