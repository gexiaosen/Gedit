package datatable

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

// legacySchemaFields is the physical column layout built by hand to imitate a
// database written by the pre-v2 store: every column TEXT, legacy value
// encodings still on disk.
func legacySchemaFields() []FieldMeta {
	return []FieldMeta{
		{Name: "标题", Type: string(TypeText)},
		{Name: "完成", Type: string(TypeCheckbox)},
		{Name: "到期", Type: string(TypeDate)},
		{Name: "工时", Type: string(TypeNumber)},
		{Name: "标签", Type: string(TypeMultiSelect)},
	}
}

func buildLegacyDB(t *testing.T, root, rel string) (oldIDs []string) {
	t.Helper()
	path := SQLiteDBPath(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	stmts := []string{
		`CREATE TABLE rows (
			__id INTEGER PRIMARY KEY AUTOINCREMENT,
			__created TEXT NOT NULL,
			__updated TEXT NOT NULL,
			c0 TEXT, c1 TEXT, c2 TEXT, c3 TEXT, c4 TEXT
		)`,
		`CREATE TABLE meta (k TEXT PRIMARY KEY, v TEXT)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	legacy := [][]string{
		{"任务A", "yes", "2026/12/1", "12.00", "后端, 前端"},
		{"任务B", "否", "2026.1.2", "N/A", "独立;后端"},
	}
	for _, cells := range legacy {
		res, err := db.Exec(
			"INSERT INTO rows(__created, __updated, c0, c1, c2, c3, c4) VALUES(?, ?, ?, ?, ?, ?, ?)",
			append([]any{now, now}, toAny(cells)...)...)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		oldIDs = append(oldIDs, strconv.FormatInt(id, 10))
	}
	schema := physicalSchema{Fields: legacySchemaFields()}
	data, err := json.Marshal(schema)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO meta(k, v) VALUES('schema', ?)", string(data)); err != nil {
		t.Fatal(err)
	}
	return oldIDs
}

func toAny(s []string) []any {
	out := make([]any, len(s))
	for i := range s {
		out[i] = s[i]
	}
	return out
}

func TestMigrateSchemaLossless(t *testing.T) {
	root := t.TempDir()
	rel := "旧表.csv"
	oldIDs := buildLegacyDB(t, root, rel)

	// Dry-run: plan and counts only, database untouched and no version tag.
	rep, err := MigrateStoreSchema(root, rel, true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Rows != 2 || rep.Columns != 5 || rep.Fallback != 1 {
		t.Fatalf("dry-run report = %+v", rep)
	}
	db, err := sql.Open("sqlite", SQLiteDBPath(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	var version string
	_ = db.QueryRow("SELECT v FROM meta WHERE k = 'schema_version'").Scan(&version)
	db.Close()
	if version != "" {
		t.Fatal("dry-run 不应写入 schema_version")
	}

	// Apply: legacy encodings normalize, unparseable junk survives, ids kept.
	rep, err = MigrateStoreSchema(root, rel, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.BackupDir == "" || rep.Normalized == 0 {
		t.Fatalf("apply report = %+v", rep)
	}
	if _, err := os.Stat(rep.BackupDir); err != nil {
		t.Fatalf("备份目录缺失: %v", err)
	}

	loaded, err := NewStore(root, rel).Load(root, rel)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Rows) != 2 {
		t.Fatalf("rows = %d", len(loaded.Rows))
	}
	want := [][]string{
		{"任务A", "true", "2026-12-01", "12", "后端|前端"},
		{"任务B", "false", "2026-01-02", "N/A", "独立|后端"},
	}
	for i, row := range want {
		got := loaded.Rows[i]
		if len(got) != len(row) {
			t.Fatalf("row %d width = %d", i, len(got))
		}
		for j := range row {
			if got[j] != row[j] {
				t.Errorf("row %d col %d = %q, want %q", i, j, got[j], row[j])
			}
		}
		if loaded.RowID(i) != oldIDs[i] {
			t.Errorf("row %d id = %q, want %q", i, loaded.RowID(i), oldIDs[i])
		}
	}

	// Column affinities follow the type mapping.
	db2, err := sql.Open("sqlite", SQLiteDBPath(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	affinity := map[string]string{}
	rows, err := db2.Query("PRAGMA table_info(rows)")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			t.Fatal(err)
		}
		affinity[name] = typ
	}
	rows.Close()
	wantAff := map[string]string{"c1": "INTEGER", "c3": "REAL", "c0": "TEXT", "c2": "TEXT", "c4": "TEXT"}
	for col, aff := range wantAff {
		if affinity[col] != aff {
			t.Errorf("affinity %s = %q, want %q", col, affinity[col], aff)
		}
	}

	// Re-running the migration is a no-op.
	rep2, err := MigrateStoreSchema(root, rel, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep2.Rows != 0 || len(rep2.Plan) == 0 {
		t.Fatalf("idempotent report = %+v", rep2)
	}
}
