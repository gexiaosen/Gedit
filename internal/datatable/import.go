package datatable

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// Create writes a new table document into root at rel, as the import
// pipelines do for an external database or sheet. The field definitions
// (name, resolved type, select options) and every row go through the same
// Store path the table editor uses, so the result opens in the GUI table
// view and lists in the CLI like a hand-made table.
//
// backend selects the row persistence: BackendSQLite keeps rows in the
// per-table SQLite database and refreshes the retained CSV fallback copy;
// BackendCSV keeps the CSV file as the source of truth. An unknown backend
// degrades to BackendCSV.
func Create(root, rel string, fields []Field, rows [][]string, backend Backend) (*Table, error) {
	rel = strings.TrimSpace(rel)
	if rel == "" {
		return nil, errors.New("datatable: 数据表路径为空")
	}
	rel = filepath.ToSlash(rel)
	if !strings.HasSuffix(strings.ToLower(rel), ".csv") {
		rel += ".csv"
	}

	resolved := make([]Field, 0, len(fields))
	used := map[string]int{}
	for i, f := range fields {
		name := strings.TrimSpace(f.Name)
		if name == "" {
			name = fmt.Sprintf("列 %d", i+1)
		}
		name = uniqueImportFieldName(name, used)
		typ := f.Type
		if !ValidType(string(typ)) {
			typ = TypeText
		}
		var opts []string
		if typ == TypeSelect {
			opts = dedupeOptions(f.Options)
		}
		resolved = append(resolved, Field{
			Name:    name,
			Type:    typ,
			Options: opts,
			Width:   f.Width,
		})
	}
	if len(resolved) == 0 {
		return nil, errors.New("datatable: 数据表没有列")
	}

	width := len(resolved)
	padded := make([][]string, len(rows))
	for i, r := range rows {
		p := make([]string, width)
		for j := 0; j < width && j < len(r); j++ {
			p[j] = r[j]
		}
		padded[i] = p
	}

	if backend != BackendSQLite {
		backend = BackendCSV
	}
	meta := &Meta{Version: 1, Backend: string(backend)}
	for _, f := range resolved {
		fm := FieldMeta{Name: f.Name, Type: string(f.Type), Width: f.Width}
		if f.Type == TypeSelect {
			fm.Options = append([]string(nil), f.Options...)
		}
		meta.Fields = append(meta.Fields, fm)
	}

	t := newTable(rel, resolved, padded, meta)
	if err := SaveMeta(root, rel, meta); err != nil {
		return nil, err
	}
	if err := NewStore(root, rel).Save(root, rel, t); err != nil {
		return nil, err
	}
	return t, nil
}

// uniqueImportFieldName appends a disambiguating suffix when a column name
// repeats, mirroring the editor's free-name behaviour.
func uniqueImportFieldName(name string, used map[string]int) string {
	base := name
	for n := 2; ; n++ {
		key := strings.ToLower(strings.TrimSpace(name))
		if _, ok := used[key]; !ok {
			used[key] = 1
			return name
		}
		name = fmt.Sprintf("%s %d", base, n)
	}
}

func dedupeOptions(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, o := range in {
		o = strings.TrimSpace(o)
		if o == "" || seen[o] {
			continue
		}
		seen[o] = true
		out = append(out, o)
	}
	return out
}
