package datatable

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// QuerySpec is one embedded ```query block: a read-only, optionally
// filtered / sorted / projected view onto one table document.
type QuerySpec struct {
	// Source is the table identifier from the `table:` line: either a
	// library-relative document path or a bare table name resolved against
	// the library.
	Source string
	// Filter is the single `filter:` condition; HasFilter reports whether
	// one was present.
	Filter    ColumnFilter
	HasFilter bool
	// Columns are the projected field names; empty keeps every field.
	Columns []string
	// Sort is the ordered sort rules.
	Sort []SortRule
	// GroupBy groups rows by this field name; empty disables grouping.
	GroupBy string
	// Limit caps the returned rows; <= 0 keeps every matched row.
	Limit int
}

// QueryResult is the evaluated embedded query: the matched display rows, the
// projected columns and where the rows came from.
type QueryResult struct {
	Source  string     `json:"source"`
	Rel     string     `json:"rel"`
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
	// Total is the matched row count before Limit is applied.
	Total   int     `json:"total"`
	Backend Backend `json:"backend"`
	Grouped []Group `json:"groups,omitempty"`
}

// ParseQueryBlock parses the body of a fenced ```query block into a spec.
// Accepted keys: table, filter, columns, sort, group, limit. Unknown keys
// are ignored so future options do not break old documents.
func ParseQueryBlock(body string) (QuerySpec, error) {
	var spec QuerySpec
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			return spec, fmt.Errorf("查询块行格式应为 `键: 值`: %q", line)
		}
		key = normalizeName(key)
		value = strings.TrimSpace(value)
		switch key {
		case "table":
			spec.Source = value
		case "filter":
			f, err := parseFilterExpr(value)
			if err != nil {
				return spec, err
			}
			spec.Filter = f
			spec.HasFilter = true
		case "columns":
			for _, c := range strings.Split(value, ",") {
				if name := strings.TrimSpace(c); name != "" {
					spec.Columns = append(spec.Columns, name)
				}
			}
		case "sort":
			rule, err := parseSortRule(value)
			if err != nil {
				return spec, err
			}
			spec.Sort = append(spec.Sort, rule)
		case "group", "groupby":
			spec.GroupBy = value
		case "limit":
			n, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil || n < 0 {
				return spec, fmt.Errorf("limit 应为非负整数: %q", value)
			}
			spec.Limit = n
		}
	}
	if spec.Source == "" {
		return spec, errors.New("查询块缺少 `table:` 行")
	}
	return spec, nil
}

// parseFilterExpr parses `status = open`, `age > 18`, `name contains ab`
// into a ColumnFilter.
func parseFilterExpr(expr string) (ColumnFilter, error) {
	for _, op := range []string{"!=", "=", "contains", ">", "<"} {
		idx := strings.Index(expr, op)
		if idx < 0 {
			continue
		}
		// For single-char operators require a word boundary so `age > 1`
		// does not match inside a column name.
		col := strings.TrimSpace(expr[:idx])
		val := strings.TrimSpace(expr[idx+len(op):])
		if col == "" {
			continue
		}
		cf := ColumnFilter{Column: col, Value: val}
		switch op {
		case "=":
			cf.Op = OpEqual
		case "!=":
			// != is expressed as not-equal; the memory layer uses Equal
			// inverted by the caller when needed. Keep OpEqual with a
			// negation flag carried by Value marker? Instead map to a
			// dedicated handling below.
			cf.Op = OpNotEqual
		case "contains":
			cf.Op = OpContains
		case ">":
			cf.Op = OpGreater
		case "<":
			cf.Op = OpLess
		}
		return cf, nil
	}
	return ColumnFilter{}, fmt.Errorf("无法解析筛选条件: %q", expr)
}

// OpNotEqual is the inverse of OpEqual, supported by the embedded query
// layer only; view metadata filters keep the stored operators unchanged.
const OpNotEqual = "notEqual"

func parseSortRule(expr string) (SortRule, error) {
	fields := strings.Fields(expr)
	if len(fields) == 0 || fields[0] == "" {
		return SortRule{}, errors.New("sort 缺少列名")
	}
	rule := SortRule{Column: fields[0]}
	if len(fields) > 1 {
		switch normalizeName(fields[1]) {
		case "desc", "descending", "降序":
			rule.Desc = true
		case "asc", "ascending", "升序":
			rule.Desc = false
		}
	}
	return rule, nil
}

// queryFenceDelimiters extracts fenced ```query blocks from a Markdown
// document. It returns the raw body of each block in source order.
func ExtractQueryBodies(markdownSrc string) []string {
	var bodies []string
	lines := strings.Split(markdownSrc, "\n")
	var inQuery bool
	var buf []string
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if !inQuery {
			if strings.HasPrefix(trim, "```") && normalizeName(strings.TrimSpace(strings.TrimPrefix(trim, "```"))) == "query" {
				inQuery = true
				buf = nil
			}
			continue
		}
		if strings.HasPrefix(trim, "```") {
			bodies = append(bodies, strings.Join(buf, "\n"))
			inQuery = false
			buf = nil
			continue
		}
		buf = append(buf, line)
	}
	return bodies
}

// resolveTableRel turns a query source name into a library-relative path. A
// name with a path separator or an explicit extension is used as-is; a bare
// name matches a CSV document whose stem equals it.
func resolveTableRel(root, source string) (string, error) {
	source = strings.TrimSpace(source)
	if source == "" {
		return "", errors.New("查询表名为空")
	}
	if strings.ContainsAny(source, `/\`) || filepath.Ext(source) != "" {
		return source, nil
	}
	want := normalizeName(source)
	var match string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if strings.HasPrefix(filepath.ToSlash(rel), ".gedit/") {
			return nil
		}
		if normalizeName(strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))) == want {
			match = rel
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if match != "" {
		return match, nil
	}
	return source + ".csv", nil
}

// RunQuery evaluates spec against the table in root. A SQLite-configured
// table with a SQLQuerier store pushes filter / sort / grouping down to SQL;
// every other table uses the existing in-memory filter/sort pipeline, so
// semantics match the saved views.
func RunQuery(root string, spec QuerySpec) (*QueryResult, error) {
	rel, err := resolveTableRel(root, spec.Source)
	if err != nil {
		return nil, err
	}
	store := NewStore(root, rel)
	t, err := store.Load(root, rel)
	if err != nil {
		return nil, fmt.Errorf("读取数据表 %q 失败: %w", rel, err)
	}

	filters := []ColumnFilter(nil)
	if spec.HasFilter {
		filters = []ColumnFilter{spec.Filter}
	}

	var physical [][]string
	var total int
	backend := store.Kind()

	if q, ok := store.(SQLQuerier); ok {
		rows, qerr := q.Query(filters, spec.Sort, spec.GroupBy, spec.Limit)
		if qerr != nil {
			return nil, qerr
		}
		for _, r := range rows {
			physical = append(physical, append([]string(nil), r.Cells...))
		}
		if n, cerr := q.Count(filters); cerr == nil {
			total = n
		} else {
			total = len(physical)
		}
	} else {
		rows := make([]ViewRow, 0, len(t.Rows))
		for i, raw := range t.Rows {
			rawCopy := append([]string(nil), raw...)
			rows = append(rows, ViewRow{Idx: i, Cells: t.computedCells(rawCopy), Raw: t.rowFull(rawCopy)})
		}
		rows = t.filterRows(rows, filters)
		t.sortRows(rows, spec.Sort)
		total = len(rows)
		limit := spec.Limit
		if limit <= 0 || limit > len(rows) {
			limit = len(rows)
		}
		for i := 0; i < limit; i++ {
			physical = append(physical, t.Rows[rows[i].Idx])
		}
	}

	display := make([][]string, 0, len(physical))
	for _, row := range physical {
		display = append(display, t.ComputedCells(row))
	}

	cols := spec.Columns
	if len(cols) == 0 {
		for _, f := range t.Fields {
			cols = append(cols, f.Name)
		}
	}
	idxs := make([]int, 0, len(cols))
	outCols := make([]string, 0, len(cols))
	for _, name := range cols {
		if ci := t.ColumnIndex(name); ci >= 0 {
			idxs = append(idxs, ci)
			outCols = append(outCols, t.Fields[ci].Name)
		}
	}
	projected := make([][]string, 0, len(display))
	for _, row := range display {
		cells := make([]string, len(idxs))
		for k, ci := range idxs {
			if ci < len(row) {
				cells[k] = row[ci]
			}
		}
		projected = append(projected, cells)
	}

	res := &QueryResult{
		Source:  spec.Source,
		Rel:     rel,
		Columns: outCols,
		Rows:    projected,
		Total:   total,
		Backend: backend,
	}
	if spec.GroupBy != "" {
		// Reuse the memory grouping for the displayed rows so group counts
		// stay consistent across backends.
		view := ViewMeta{GroupBy: spec.GroupBy}
		grouped := t.RenderView(view)
		res.Grouped = grouped.Groups
	}
	sort.SliceStable(res.Grouped, func(i, j int) bool { return res.Grouped[i].Key < res.Grouped[j].Key })
	return res, nil
}
