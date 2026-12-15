//go:build sqlite

package datatable

import (
	"os"
	"path/filepath"
	"testing"
)

func formulaMeta() *Meta {
	return &Meta{Version: 1, Fields: []FieldMeta{
		{Name: "合计", Type: string(TypeFormula), Expression: "{工时}*2", Width: 120},
	}}
}

func sampleTable() *Table {
	fields := []Field{
		{Name: "标题", Type: TypeText},
		{Name: "状态", Type: TypeSelect, Options: []string{"open", "closed"}},
		{Name: "到期", Type: TypeDate},
		{Name: "工时", Type: TypeNumber},
		{Name: "合计", Type: TypeFormula, Expression: "{工时}*2"},
	}
	rows := [][]string{
		{"任务A", "open", "2026-03-01", "5"},
		{"任务B", "closed", "2026-01-01", "3"},
		{"任务C", "open", "2026-02-01", "8"},
	}
	return newTable("tasks.csv", fields, rows, formulaMeta())
}

func TestSQLiteStoreRoundtrip(t *testing.T) {
	root := t.TempDir()
	rel := "tasks.csv"
	store := sqliteStoreFactory(root, rel)
	t0 := sampleTable()
	if err := SaveMeta(root, rel, formulaMeta()); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(root, rel, t0); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load(root, rel)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Rows) != 3 {
		t.Fatalf("rows = %d", len(loaded.Rows))
	}
	if len(loaded.Fields) != 5 {
		t.Fatalf("fields = %d", len(loaded.Fields))
	}
	// Formula field is virtual: physical stored row keeps four cells.
	if len(loaded.Rows[0]) != 4 {
		t.Fatalf("physical cells = %d", len(loaded.Rows[0]))
	}
	if loaded.RowID(0) == "" {
		t.Fatal("sqlite row id 未保留")
	}
	// Formula value is computed on load, not read from storage.
	cells := loaded.ComputedCells(loaded.Rows[0])
	if cells[4] == "" || cells[4] == FormulaErrorLabel {
		t.Fatalf("formula cell = %q", cells[4])
	}

	q := store.(SQLQuerier)
	filters := []ColumnFilter{{Column: "状态", Op: OpEqual, Value: "open"}}
	out, err := q.Query(filters, []SortRule{{Column: "到期"}}, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 {
		t.Fatalf("filtered rows = %d", len(out))
	}
	// Sorted by due ascending: 2026-02-01 before 2026-03-01.
	if out[0].Cells[2] != "2026-02-01" || out[1].Cells[2] != "2026-03-01" {
		t.Fatalf("order = %+v", out)
	}
	n, err := q.Count(filters)
	if err != nil || n != 2 {
		t.Fatalf("count = %d, %v", n, err)
	}

	runner := store.(RawSQLRunner)
	cols, sqlRows, err := runner.QuerySQL("SELECT __id, c0 FROM rows ORDER BY __id ASC")
	if err != nil {
		t.Fatal(err)
	}
	if len(cols) != 2 || len(sqlRows) != 3 {
		t.Fatalf("sql = %d cols, %d rows", len(cols), len(sqlRows))
	}

	// Retained CSV fallback copy is refreshed on save.
	csvData, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	if len(csvData) == 0 {
		t.Fatal("CSV 后备副本未刷新")
	}
}

func TestSQLiteTransactionAtomicity(t *testing.T) {
	root := t.TempDir()
	rel := "tasks.csv"
	store := sqliteStoreFactory(root, rel)
	if err := store.Save(root, rel, sampleTable()); err != nil {
		t.Fatal(err)
	}
	db, err := store.(sqliteStore).open()
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("INSERT INTO rows (__created, __updated, c0) VALUES ('x', 'x', 'bogus')"); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	// Rollback aborts the half-finished write; no committed bogus row survives.
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	db.Close()

	rows, err := store.Rows(root, rel)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("rollback 后行数 = %d", len(rows))
	}
}

func TestExportToSQLiteFile(t *testing.T) {
	root := t.TempDir()
	rel := "tasks.csv"
	store := sqliteStoreFactory(root, rel)
	if err := store.Save(root, rel, sampleTable()); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "export", "tasks.db")
	if err := ExportToSQLite(root, rel, out); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(out)
	if err != nil || info.Size() == 0 {
		t.Fatalf("export db = %v, size %v", err, info)
	}
}

// ---- benchmarks: 100k rows, filter + sort ----

func benchBigTable() *Table {
	fields := []Field{
		{Name: "标题", Type: TypeText},
		{Name: "状态", Type: TypeSelect, Options: []string{"open", "closed"}},
		{Name: "到期", Type: TypeDate},
		{Name: "负责人", Type: TypeText},
		{Name: "工时", Type: TypeNumber},
	}
	rows := make([][]string, 0, 100000)
	for i := 0; i < 100000; i++ {
		status := "closed"
		if i%2 == 0 {
			status = "open"
		}
		due := "2026-" + two((i%12)+1) + "-" + two((i%28)+1)
		rows = append(rows, []string{
			"任务-" + itoa(i), status, due, "负责人" + itoa(i%17), itoa(i % 40),
		})
	}
	return newTable("big.csv", fields, rows, &Meta{Version: 1})
}

func two(n int) string {
	if n < 10 {
		return "0" + itoa(n)
	}
	return itoa(n)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// BenchmarkMemoryFilterSort100k scans and sorts every row in memory, matching
// the CSV backend's existing filterRows / sortRows pipeline.
func BenchmarkMemoryFilterSort100k(b *testing.B) {
	t := benchBigTable()
	filters := []ColumnFilter{{Column: "状态", Op: OpEqual, Value: "open"}}
	sorts := []SortRule{{Column: "到期"}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rows := make([]ViewRow, 0, len(t.Rows))
		for idx, raw := range t.Rows {
			rawCopy := append([]string(nil), raw...)
			rows = append(rows, ViewRow{Idx: idx, Cells: t.computedCells(rawCopy), Raw: t.rowFull(rawCopy)})
		}
		rows = t.filterRows(rows, filters)
		t.sortRows(rows, sorts)
		_ = rows
	}
}

// BenchmarkSQLitePushdownFilterSort100k pushes the WHERE filter and ORDER BY
// sort down to SQLite; only the matched, ordered rows leave the database.
func BenchmarkSQLitePushdownFilterSort100k(b *testing.B) {
	root := b.TempDir()
	rel := "big.csv"
	store := sqliteStoreFactory(root, rel)
	if err := store.Save(root, rel, benchBigTable()); err != nil {
		b.Fatal(err)
	}
	q := store.(SQLQuerier)
	filters := []ColumnFilter{{Column: "状态", Op: OpEqual, Value: "open"}}
	sorts := []SortRule{{Column: "到期"}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := q.Query(filters, sorts, "", 0)
		if err != nil {
			b.Fatal(err)
		}
		_ = out
	}
}
