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
	TypeText     FieldType = "text"
	TypeNumber   FieldType = "number"
	TypeDate     FieldType = "date"
	TypeCheckbox FieldType = "checkbox"
	TypeSelect   FieldType = "select"
)

// ValidType reports whether t is a recognised field type.
func ValidType(t string) bool {
	switch FieldType(t) {
	case TypeText, TypeNumber, TypeDate, TypeCheckbox, TypeSelect:
		return true
	}
	return false
}

// Sortable reports whether a column of this type can be compared for sorting.
func (t FieldType) Sortable() bool {
	switch t {
	case TypeNumber, TypeDate, TypeText:
		return true
	}
	return false
}

// Field is one resolved column of a loaded table.
type Field struct {
	Name    string
	Type    FieldType
	Options []string
	Width   float32
}

// FieldMeta is the on-disk description of one column.
type FieldMeta struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Options []string `json:"options,omitempty"`
	Width   float32  `json:"width,omitempty"`
}

// Meta is the persisted table metadata, stored beside the library under
// .gedit/datatable/<sha256(rel)[:16]>.json.
type Meta struct {
	Version    int         `json:"version"`
	Fields     []FieldMeta `json:"fields,omitempty"`
	SortColumn string      `json:"sortColumn,omitempty"`
	SortDesc   bool        `json:"sortDesc,omitempty"`
}

// Table is one CSV document: its columns, its rows and the metadata the
// columns were resolved from.
type Table struct {
	Rel    string
	Fields []Field
	Rows   [][]string
	meta   *Meta
}

// ViewRow is one row shown in a filtered, sorted view; Idx is its index
// back into Table.Rows.
type ViewRow struct {
	Idx   int
	Cells []string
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

// SerializeCSV writes the table back as UTF-8 comma-separated CSV. Fields
// containing a comma, a quote or a newline are quoted and escaped by the
// csv writer; empty rows keep one empty cell per column.
func (t *Table) SerializeCSV() (string, error) {
	width := len(t.Fields)
	if width == 0 && len(t.Rows) > 0 {
		width = len(t.Rows[0])
	}
	header := make([]string, width)
	for i, f := range t.Fields {
		header[i] = f.Name
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.UseCRLF = false
	if err := w.Write(header); err != nil {
		return "", err
	}
	for _, row := range t.Rows {
		if err := w.Write(pad(row, width)); err != nil {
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
	"2006-01-02", "2006/01/02", "2006.01.02", "2006年1月2日",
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
	t := &Table{Rel: rel, Rows: rows, meta: meta}
	t.Fields = resolveFields(header, rows, meta)
	return t, nil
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
	for _, fm := range meta.Fields {
		byName[fm.Name] = fm
	}
	fields := make([]Field, len(header))
	for i, name := range header {
		f := Field{Name: name, Type: TypeText}
		if fm, ok := byName[name]; ok && ValidType(fm.Type) {
			f.Type = FieldType(fm.Type)
			f.Options = append([]string(nil), fm.Options...)
			f.Width = fm.Width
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
	return fields
}

// SaveMeta writes the current columns and default sort back to disk.
func (t *Table) SaveMeta(root string, sortCol int, desc bool) error {
	meta := &Meta{Version: 1}
	if sortCol >= 0 && sortCol < len(t.Fields) {
		meta.SortColumn = t.Fields[sortCol].Name
		meta.SortDesc = desc
	}
	for _, f := range t.Fields {
		fm := FieldMeta{Name: f.Name, Type: string(f.Type), Width: f.Width}
		if f.Type == TypeSelect {
			fm.Options = append([]string(nil), f.Options...)
		}
		meta.Fields = append(meta.Fields, fm)
	}
	return SaveMeta(root, t.Rel, meta)
}

// ColumnIndex finds a column by name, or -1.
func (t *Table) ColumnIndex(name string) int {
	for i, f := range t.Fields {
		if f.Name == name {
			return i
		}
	}
	return -1
}

// AddRow appends an empty row and returns its index.
func (t *Table) AddRow() int {
	row := make([]string, len(t.Fields))
	t.Rows = append(t.Rows, row)
	return len(t.Rows) - 1
}

// RemoveRow drops the row at index i.
func (t *Table) RemoveRow(i int) error {
	if i < 0 || i >= len(t.Rows) {
		return fmt.Errorf("行序号超出范围: %d", i)
	}
	t.Rows = append(t.Rows[:i], t.Rows[i+1:]...)
	return nil
}

// SetCell writes one cell, padding the row when the table grew a column.
func (t *Table) SetCell(row, col int, value string) error {
	if row < 0 || row >= len(t.Rows) || col < 0 || col >= len(t.Fields) {
		return fmt.Errorf("单元格超出范围: %d,%d", row, col)
	}
	t.Rows[row] = pad(t.Rows[row], len(t.Fields))
	t.Rows[row][col] = value
	return nil
}

// AddField appends a column with the given type and options, padding every
// existing row with an empty cell.
func (t *Table) AddField(name, typ string, options []string, width float32) error {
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
	for i := range t.Rows {
		t.Rows[i] = pad(t.Rows[i], len(t.Fields))
	}
	return nil
}

// RenameField changes a column's name.
func (t *Table) RenameField(i int, name string) error {
	if i < 0 || i >= len(t.Fields) {
		return errors.New("字段序号超出范围")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("字段名不能为空")
	}
	t.Fields[i].Name = name
	return nil
}

// RemoveField drops a column from the fields and every row.
func (t *Table) RemoveField(i int) error {
	if i < 0 || i >= len(t.Fields) {
		return errors.New("字段序号超出范围")
	}
	t.Fields = append(t.Fields[:i], t.Fields[i+1:]...)
	for r := range t.Rows {
		row := t.Rows[r]
		if i < len(row) {
			t.Rows[r] = append(row[:i], row[i+1:]...)
		}
	}
	return nil
}

// SetFieldType changes a column's type and select options.
func (t *Table) SetFieldType(i int, typ string, options []string) error {
	if i < 0 || i >= len(t.Fields) {
		return errors.New("字段序号超出范围")
	}
	if !ValidType(typ) {
		typ = string(TypeText)
	}
	t.Fields[i].Type = FieldType(typ)
	t.Fields[i].Options = append([]string(nil), options...)
	return nil
}
