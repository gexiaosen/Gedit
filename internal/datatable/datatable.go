// Package datatable is the CSV-backed table document model for Gedit:
// parsing and serialising CSV, inferring column types, comparing and
// sorting values, and persisting per-column metadata next to the library.
//
// The CSV file stays the source of truth: it is human readable, editable
// by other tools and round-trips through encoding/csv. The metadata JSON
// only records type hints, select options, column widths and the default
// sort; missing or corrupt metadata falls back to a plain text table.
package datatable

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/safety"
)

// FieldType is the kind of value one column holds.
type FieldType string

const (
	TypeText        FieldType = "text"
	TypeNumber      FieldType = "number"
	TypeDate        FieldType = "date"
	TypeCheckbox    FieldType = "checkbox"
	TypeSelect      FieldType = "select"
	TypeMultiSelect FieldType = "multiselect"
	TypeURL         FieldType = "url"
	TypeRelation    FieldType = "relation"
	TypeNote        FieldType = "note"
	TypeFormula     FieldType = "formula"
)

// ValidType reports whether t is a recognised field type.
func ValidType(t string) bool {
	switch FieldType(t) {
	case TypeText, TypeNumber, TypeDate, TypeCheckbox, TypeSelect, TypeMultiSelect,
		TypeURL, TypeFormula, TypeRelation, TypeNote:
		return true
	}
	return false
}

// Sortable reports whether a column of this type can be compared for sorting.
func (t FieldType) Sortable() bool {
	switch t {
	case TypeNumber, TypeDate, TypeText, TypeURL, TypeFormula:
		return true
	}
	return false
}

// Field is one resolved column of a loaded table.
type Field struct {
	Name       string
	Type       FieldType
	Options    []string
	Width      float32
	Expression string
}

// FieldMeta is the on-disk description of one column.
type FieldMeta struct {
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	Options    []string `json:"options,omitempty"`
	Width      float32  `json:"width,omitempty"`
	Expression string   `json:"expression,omitempty"`
}

// Meta is the persisted table metadata, stored beside the library under
// .gedit/datatable/<sha256(rel)[:16]>.json.
//
// v2 adds the Views array and LastView field. v1 files that only carry
// fields / sortColumn / sortDesc keep loading unchanged: those legacy keys
// are read as the default table view and are never migrated on disk.
type Meta struct {
	Version    int         `json:"version"`
	Fields     []FieldMeta `json:"fields,omitempty"`
	SortColumn string      `json:"sortColumn,omitempty"`
	SortDesc   bool        `json:"sortDesc,omitempty"`
	Views      []ViewMeta  `json:"views,omitempty"`
	LastView   string      `json:"lastView,omitempty"`
	// Backend records the row persistence backend: "" or "csv" keeps the
	// CSV file as source of truth; "sqlite" stores rows in the per-table
	// SQLite database. It is metadata only and the CSV stays on disk as a
	// retained read-only fallback copy after a SQLite migration.
	Backend string `json:"backend,omitempty"`
}

// Table is one CSV document: its columns, its rows and the metadata the
// columns were resolved from.
type Table struct {
	Rel          string
	Fields       []Field
	Rows         [][]string
	meta         *Meta
	formulaCache map[int]*compiledFormula
	// readOnly marks sources that are virtual or external: folder listings
	// and imported snapshots cannot be edited back through the table model.
	readOnly bool
	// cacheValid / colKeys / rankCache back the prepared-view indexes; the
	// cache is dropped by every mutator (see invalidateCache).
	cacheValid bool
	colKeys    map[int][]colKey
	rankCache  map[string][]int
	// rowIDs aligns one-to-one with Rows and carries the sqlite backend's
	// implicit __id. It is empty for CSV-backed tables; row identity there
	// is the positional index.
	rowIDs []string
}

// ViewRow is one row shown in a filtered, sorted view; Idx is its index
// back into Table.Rows. Cells hold display values (formula columns computed);
// Raw keeps the untouched CSV cells for editing and relation round-trips.
type ViewRow struct {
	Idx   int
	Cells []string
	Raw   []string
}

// ---- CSV parsing and serialisation ----

// BOM is the byte order mark a spreadsheet may prepend to a UTF-8 CSV.
const BOM = "\uFEFF"

// ParseCSV splits src into a header row and data rows. Records shorter
// than the header are padded with empty cells; the header's leading BOM
// is stripped. A completely empty document returns no header and no rows.
func ParseCSV(src string) (header []string, rows [][]string, err error) {
	src = strings.TrimPrefix(src, BOM)
	r := csv.NewReader(strings.NewReader(src))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	records, err := r.ReadAll()
	if err != nil {
		return nil, nil, err
	}
	if len(records) == 0 {
		return nil, nil, nil
	}
	header = records[0]
	for i := range header {
		header[i] = strings.TrimSpace(header[i])
	}
	width := len(header)
	for _, rec := range records[1:] {
		rows = append(rows, pad(rec, width))
	}
	return header, rows, nil
}

// physicalCols returns the field indexes backed by a stored CSV column, in
// field order. Formula fields are excluded: they exist in metadata only.
func (t *Table) physicalCols() []int {
	var out []int
	for i, f := range t.Fields {
		if f.Type != TypeFormula {
			out = append(out, i)
		}
	}
	return out
}

// SerializeCSV writes the table back as UTF-8 comma-separated CSV. Formula
// columns are virtual and are excluded from both header and rows; every other
// field keeps its stored raw value. Cells containing a comma, quote or
// newline are quoted and escaped by the csv writer.
func (t *Table) SerializeCSV() (string, error) {
	phys := t.physicalCols()
	width := len(phys)
	header := make([]string, width)
	for k, fi := range phys {
		header[k] = t.Fields[fi].Name
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.UseCRLF = false
	if err := w.Write(header); err != nil {
		return "", err
	}
	for _, row := range t.Rows {
		cells := make([]string, width)
		for k, fi := range phys {
			if p := t.physicalIndex(fi); p < len(row) {
				cells[k] = row[p]
			}
		}
		if err := w.Write(cells); err != nil {
			return "", err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func pad(rec []string, width int) []string {
	out := make([]string, width)
	copy(out, rec)
	return out
}

// ---- type inference ----

var dateLayouts = []string{
	"2006-01-02", "2006/01/02", "2006/1/2", "2006.01.02", "2006.1.2", "2006年1月2日",
	"2006-01-02 15:04", "2006-01-02 15:04:05", time.RFC3339,
}

// InferType picks a column type from its sample values. Empty values do
// not disqualify a column; an all-empty column stays text.
func InferType(samples []string) FieldType {
	var nonEmpty []string
	for _, v := range samples {
		if strings.TrimSpace(v) != "" {
			nonEmpty = append(nonEmpty, strings.TrimSpace(v))
		}
	}
	if len(nonEmpty) == 0 {
		return TypeText
	}
	if allCheckbox(nonEmpty) {
		return TypeCheckbox
	}
	if allNumber(nonEmpty) {
		return TypeNumber
	}
	if allDate(nonEmpty) {
		return TypeDate
	}
	return TypeText
}

func allNumber(vals []string) bool {
	for _, v := range vals {
		if _, err := strconv.ParseFloat(v, 64); err != nil {
			return false
		}
	}
	return true
}

func allDate(vals []string) bool {
	for _, v := range vals {
		if _, ok := parseDate(v); !ok {
			return false
		}
	}
	return true
}

func allCheckbox(vals []string) bool {
	for _, v := range vals {
		if !isCheckbox(v) {
			return false
		}
	}
	return true
}

func isCheckbox(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "false", "yes", "no", "1", "0", "是", "否":
		return true
	}
	return false
}

// BoolValue normalises a checkbox cell to Go true.
func BoolValue(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "yes", "1", "是":
		return true
	}
	return false
}

func parseDate(v string) (t time.Time, ok bool) {
	for _, layout := range dateLayouts {
		if parsed, err := time.Parse(layout, v); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

// ---- comparison, sorting and filtering ----

// Compare orders two cell values of the given field type. It returns -1,
// 0 or 1. Values that do not parse fall back to a plain string compare so
// a mixed column still sorts deterministically.
func Compare(a, b string, typ FieldType) int {
	switch typ {
	case TypeNumber:
		af, aerr := strconv.ParseFloat(strings.TrimSpace(a), 64)
		bf, berr := strconv.ParseFloat(strings.TrimSpace(b), 64)
		if aerr == nil && berr == nil {
			switch {
			case af < bf:
				return -1
			case af > bf:
				return 1
			}
			return 0
		}
	case TypeDate:
		at, aok := parseDate(strings.TrimSpace(a))
		bt, bok := parseDate(strings.TrimSpace(b))
		if aok && bok {
			return at.Compare(bt)
		}
	case TypeCheckbox:
		ab, bb := BoolValue(a), BoolValue(b)
		switch {
		case ab == bb:
			return 0
		case ab:
			return 1
		}
		return -1
	}
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}

// FilterRows returns the indexes of rows whose any cell contains query,
// case-insensitively. An empty query keeps every row in order.
func FilterRows(rows [][]string, query string) []int {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]int, 0, len(rows))
	for i, row := range rows {
		if q == "" {
			out = append(out, i)
			continue
		}
		hit := false
		for _, cell := range row {
			if strings.Contains(strings.ToLower(cell), q) {
				hit = true
				break
			}
		}
		if hit {
			out = append(out, i)
		}
	}
	return out
}

// View returns the rows matching filter, sorted by sortCol. A negative or
// unsortable sortCol leaves the rows in their stored order.
func (t *Table) View(filter string, sortCol int, desc bool) []ViewRow {
	idx := FilterRows(t.Rows, filter)
	if sortCol >= 0 && sortCol < len(t.Fields) && t.Fields[sortCol].Type.Sortable() {
		sort.SliceStable(idx, func(i, j int) bool {
			c := Compare(t.Rows[idx[i]][sortCol], t.Rows[idx[j]][sortCol], t.Fields[sortCol].Type)
			if desc {
				return c > 0
			}
			return c < 0
		})
	}
	out := make([]ViewRow, 0, len(idx))
	for _, i := range idx {
		out = append(out, ViewRow{Idx: i, Cells: append([]string(nil), t.Rows[i]...)})
	}
	return out
}

// ---- metadata storage ----

// MetaPath returns the metadata JSON file for a library-relative document.
// The file name is the first 16 hex characters of the SHA-256 of the
// slashed relative path, so it never depends on the document name or
// folder layout.
func MetaPath(root, rel string) string {
	clean := filepath.ToSlash(filepath.Clean(rel))
	if clean == "." {
		clean = ""
	}
	sum := sha256.Sum256([]byte(clean))
	name := hex.EncodeToString(sum[:])[:16]
	return filepath.Join(root, ".gedit", "datatable", name+".json")
}

// LoadMeta reads the metadata for rel. A missing file yields an empty
// Meta; a corrupt JSON file falls back to the same empty default instead
// of failing, because the CSV itself remains the source of truth.
func LoadMeta(root, rel string) (*Meta, error) {
	m := &Meta{Version: 1}
	data, err := os.ReadFile(MetaPath(root, rel))
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return m, nil
	}
	var decoded Meta
	if err := json.Unmarshal(data, &decoded); err != nil {
		return m, nil
	}
	decoded.Version = 1
	return &decoded, nil
}

// SaveMeta writes meta atomically beside the library.
func SaveMeta(root, rel string, meta *Meta) error {
	if meta == nil {
		meta = &Meta{}
	}
	meta.Version = 1
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return safety.WriteFileAtomic(MetaPath(root, rel), data)
}

// ---- loading and mutation ----

// Load reads the CSV at rel under root, resolves its columns against the
// stored metadata, and falls back to inferred types for new columns.
func Load(root, rel string) (*Table, error) {
	abs := filepath.Join(root, filepath.FromSlash(rel))
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	header, rows, err := ParseCSV(string(data))
	if err != nil {
		return nil, err
	}
	meta, _ := LoadMeta(root, rel)
	t := &Table{Rel: rel, Rows: rows, meta: meta, cacheValid: true}
	t.Fields = resolveFields(header, rows, meta)
	return t, nil
}

// ReadOnly reports whether the table refuses cell, row and column mutation.
// Virtual sources such as a folder listing are read-only by construction.
func (t *Table) ReadOnly() bool { return t.readOnly }

// newTable assembles a Table from already-resolved parts. It is the shared
// constructor behind Load and the SQLite store, so field resolution and
// formula caching behave identically across backends.
func newTable(rel string, fields []Field, rows [][]string, meta *Meta) *Table {
	if meta == nil {
		meta = &Meta{Version: 1}
	}
	return &Table{Rel: rel, Fields: fields, Rows: rows, meta: meta}
}

// RowID returns the sqlite implicit row id for row i, or "" for CSV-backed
// tables where identity is the positional index.
func (t *Table) RowID(i int) string {
	if i < 0 || i >= len(t.rowIDs) {
		return ""
	}
	return t.rowIDs[i]
}

// setRowID records the sqlite implicit row id for row i.
func (t *Table) setRowID(i int, id string) {
	if i < 0 || i >= len(t.Rows) {
		return
	}
	if len(t.rowIDs) != len(t.Rows) {
		t.rowIDs = make([]string, len(t.Rows))
	}
	t.rowIDs[i] = id
}

// Backend reports the row persistence backend configured for this table.
func (t *Table) Backend() Backend {
	if t.meta != nil && t.meta.Backend == string(BackendSQLite) {
		return BackendSQLite
	}
	return BackendCSV
}

// DefaultSortColumn returns the persisted default sort column index, or -1
// when the stored name does not match a current column.
func (t *Table) DefaultSortColumn() int {
	if t.meta == nil || t.meta.SortColumn == "" {
		return -1
	}
	for i, f := range t.Fields {
		if f.Name == t.meta.SortColumn {
			return i
		}
	}
	return -1
}

// DefaultSortDesc returns the persisted default sort direction.
func (t *Table) DefaultSortDesc() bool {
	if t.meta == nil {
		return false
	}
	return t.meta.SortDesc
}

func resolveFields(header []string, rows [][]string, meta *Meta) []Field {
	byName := map[string]FieldMeta{}
	headerSet := map[string]bool{}
	for _, fm := range meta.Fields {
		byName[fm.Name] = fm
	}
	for _, name := range header {
		headerSet[strings.TrimSpace(name)] = true
	}
	fields := make([]Field, len(header))
	for i, name := range header {
		f := Field{Name: name, Type: TypeText}
		if fm, ok := byName[name]; ok && ValidType(fm.Type) {
			f.Type = FieldType(fm.Type)
			f.Options = append([]string(nil), fm.Options...)
			f.Width = fm.Width
			f.Expression = fm.Expression
		} else {
			var samples []string
			for _, row := range rows {
				if i < len(row) {
					samples = append(samples, row[i])
				}
			}
			f.Type = InferType(samples)
		}
		fields[i] = f
	}
	// Formula columns live in metadata only: they have no CSV header and are
	// appended as virtual fields after every physical column.
	for _, fm := range meta.Fields {
		if fm.Type == string(TypeFormula) && !headerSet[strings.TrimSpace(fm.Name)] && strings.TrimSpace(fm.Name) != "" {
			fields = append(fields, Field{
				Name:       strings.TrimSpace(fm.Name),
				Type:       TypeFormula,
				Expression: fm.Expression,
				Width:      fm.Width,
			})
		}
	}
	return fields
}

// SaveMeta writes the current columns and default sort back to disk. The
// saved view definitions and the active view name survive a metadata rewrite:
// the CSV and the v1/v2 metadata keys are the only things persisted, and view
// state never lands in the CSV itself.
func (t *Table) SaveMeta(root string, sortCol int, desc bool) error {
	meta := &Meta{Version: 1}
	if t.meta != nil {
		meta.Views = append([]ViewMeta(nil), t.meta.Views...)
		meta.LastView = t.meta.LastView
		meta.Backend = t.meta.Backend
	}
	if sortCol >= 0 && sortCol < len(t.Fields) {
		meta.SortColumn = t.Fields[sortCol].Name
		meta.SortDesc = desc
	}
	for _, f := range t.Fields {
		fm := FieldMeta{Name: f.Name, Type: string(f.Type), Width: f.Width, Expression: f.Expression}
		if f.Type == TypeSelect {
			fm.Options = append([]string(nil), f.Options...)
		}
		meta.Fields = append(meta.Fields, fm)
	}
	return SaveMeta(root, t.Rel, meta)
}

// MetaViews returns the persisted view definitions (empty for a v1-only file).
func (t *Table) MetaViews() []ViewMeta {
	if t.meta == nil {
		return nil
	}
	return t.meta.Views
}

// MetaLastView returns the name of the view that was active last session.
func (t *Table) MetaLastView() string {
	if t.meta == nil {
		return ""
	}
	return t.meta.LastView
}

// SaveView upserts a view definition by ID (falling back to name) and writes
// the metadata JSON. It never touches the CSV: view setup is metadata only.
func (t *Table) SaveView(root string, v ViewMeta) error {
	if t.meta == nil {
		t.meta = &Meta{Version: 1}
	}
	views := append([]ViewMeta(nil), t.meta.Views...)
	idx := -1
	for i, existing := range views {
		if (v.ID != "" && existing.ID == v.ID) || existing.Name == v.Name {
			idx = i
			break
		}
	}
	if idx >= 0 {
		views[idx] = v
	} else {
		views = append(views, v)
	}
	t.meta.Views = views
	return t.SaveMeta(root, t.DefaultSortColumn(), t.DefaultSortDesc())
}

// SaveLastView records the active view name without changing any view body.
func (t *Table) SaveLastView(root, name string) error {
	if t.meta == nil {
		t.meta = &Meta{Version: 1}
	}
	t.meta.LastView = name
	return t.SaveMeta(root, t.DefaultSortColumn(), t.DefaultSortDesc())
}

// SetFieldExpression stores the formula expression for a formula column. The
// expression lives in metadata; the CSV cell stays empty and read-only.
func (t *Table) SetFieldExpression(i int, expr string) error {
	if i < 0 || i >= len(t.Fields) {
		return errors.New("字段序号超出范围")
	}
	t.Fields[i].Expression = strings.TrimSpace(expr)
	return nil
}

// ColumnIndex finds a column by name, or -1.
// Cell returns the stored raw value at a full field column index, filling
// missing physical cells with the empty string. It backs board drag-to-lane
// and gantt reschedule reads.
func (t *Table) Cell(row, col int) string {
	if row < 0 || row >= len(t.Rows) || col < 0 || col >= len(t.Fields) {
		return ""
	}
	full := t.rowFull(t.Rows[row])
	if col < len(full) {
		return full[col]
	}
	return ""
}

func (t *Table) ColumnIndex(name string) int {
	for i, f := range t.Fields {
		if f.Name == name {
			return i
		}
	}
	return -1
}

// physicalWidth counts the fields backed by a CSV column. Formula fields are
// virtual: their value is computed on render and never stored in the CSV.
func (t *Table) physicalWidth() int {
	w := 0
	for _, f := range t.Fields {
		if f.Type != TypeFormula {
			w++
		}
	}
	return w
}

// physicalIndex maps a field index to its position inside a stored CSV row.
func (t *Table) physicalIndex(fieldCol int) int {
	p := 0
	for i := 0; i < fieldCol; i++ {
		if t.Fields[i].Type != TypeFormula {
			p++
		}
	}
	return p
}

// rowFull expands a stored physical row to one cell per field; formula
// columns stay empty because their value is computed, not stored.
func (t *Table) rowFull(physical []string) []string {
	out := make([]string, len(t.Fields))
	p := 0
	for i, f := range t.Fields {
		if f.Type == TypeFormula {
			continue
		}
		if p < len(physical) {
			out[i] = physical[p]
		}
		p++
	}
	return out
}

// rowPhysical contracts a full-width row back to the stored CSV layout.
func (t *Table) rowPhysical(full []string) []string {
	out := make([]string, t.physicalWidth())
	p := 0
	for i, f := range t.Fields {
		if f.Type == TypeFormula {
			continue
		}
		if i < len(full) {
			out[p] = full[i]
		}
		p++
	}
	return out
}

// AddRow appends an empty row and returns its index. A read-only table
// refuses and returns -1 without touching the stored rows.
func (t *Table) AddRow() int {
	if t.readOnly {
		return -1
	}
	row := make([]string, t.physicalWidth())
	t.Rows = append(t.Rows, row)
	t.invalidateCache()
	return len(t.Rows) - 1
}

// RemoveRow drops the row at index i.
func (t *Table) RemoveRow(i int) error {
	if t.readOnly {
		return errors.New("只读数据源，不能删除行")
	}
	if i < 0 || i >= len(t.Rows) {
		return fmt.Errorf("行序号超出范围: %d", i)
	}
	t.Rows = append(t.Rows[:i], t.Rows[i+1:]...)
	t.invalidateCache()
	return nil
}

// SetCell writes one cell. Formula columns are read-only; physical columns
// map through to their stored CSV position.
func (t *Table) SetCell(row, col int, value string) error {
	if row < 0 || row >= len(t.Rows) || col < 0 || col >= len(t.Fields) {
		return fmt.Errorf("单元格超出范围: %d,%d", row, col)
	}
	if t.readOnly {
		return errors.New("只读数据源，不能编辑单元格")
	}
	if t.Fields[col].Type == TypeFormula {
		return errors.New("公式列只读")
	}
	full := t.rowFull(t.Rows[row])
	full[col] = value
	t.Rows[row] = t.rowPhysical(full)
	t.invalidateCache()
	return nil
}

// AddField appends a column with the given type and options. A physical
// column pads every existing row; a formula column stays virtual.
func (t *Table) AddField(name, typ string, options []string, width float32) error {
	if t.readOnly {
		return errors.New("只读数据源，不能新增字段")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("字段名不能为空")
	}
	if !ValidType(typ) {
		typ = string(TypeText)
	}
	for _, f := range t.Fields {
		if f.Name == name {
			return fmt.Errorf("字段已存在: %s", name)
		}
	}
	t.Fields = append(t.Fields, Field{
		Name:    name,
		Type:    FieldType(typ),
		Options: append([]string(nil), options...),
		Width:   width,
	})
	if FieldType(typ) != TypeFormula {
		for i := range t.Rows {
			t.Rows[i] = pad(t.Rows[i], t.physicalWidth())
		}
	}
	t.invalidateCache()
	return nil
}

// RenameField changes a column's name.
func (t *Table) RenameField(i int, name string) error {
	if t.readOnly {
		return errors.New("只读数据源，不能重命名字段")
	}
	if i < 0 || i >= len(t.Fields) {
		return errors.New("字段序号超出范围")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("字段名不能为空")
	}
	t.Fields[i].Name = name
	t.invalidateCache()
	return nil
}

// RemoveField drops a column from the fields and, for a physical column,
// from every stored row.
func (t *Table) RemoveField(i int) error {
	if t.readOnly {
		return errors.New("只读数据源，不能删除字段")
	}
	if i < 0 || i >= len(t.Fields) {
		return errors.New("字段序号超出范围")
	}
	physical := t.Fields[i].Type != TypeFormula
	p := t.physicalIndex(i)
	t.Fields = append(t.Fields[:i], t.Fields[i+1:]...)
	if physical {
		for r := range t.Rows {
			row := t.Rows[r]
			if p < len(row) {
				t.Rows[r] = append(row[:p], row[p+1:]...)
			}
		}
	}
	t.invalidateCache()
	return nil
}

// SetFieldType changes a column's type and select options.
func (t *Table) SetFieldType(i int, typ string, options []string) error {
	if t.readOnly {
		return errors.New("只读数据源，不能修改字段类型")
	}
	if i < 0 || i >= len(t.Fields) {
		return errors.New("字段序号超出范围")
	}
	if !ValidType(typ) {
		typ = string(TypeText)
	}
	t.Fields[i].Type = FieldType(typ)
	t.Fields[i].Options = append([]string(nil), options...)
	t.invalidateCache()
	return nil
}
