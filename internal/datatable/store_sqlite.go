// SQLite row backend for datatable. Always compiled: the driver is pure Go,
// so the default build links it and every packaged app can migrate tables.
//
// Storage layout under the library root:
//
//	.gedit/tables/<sha256(rel)[:16]>.db
//
// One physical SQLite table `rows` holds every non-formula column plus the
// implicit bookkeeping columns __id, __created and __updated. Formula
// columns are never stored: their value is recomputed on load, matching the
// CSV backend. Views, select options and formula expressions stay in the
// existing metadata JSON.
package datatable

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pure-Go SQLite, CGO_ENABLED=0 cross-compile friendly

	"github.com/gexiaosen/gedit/internal/safety"
)

func init() {
	RegisterSQLiteStore(func(root, rel string) Store {
		return sqliteStore{root: root, rel: rel, id: TableID(rel)}
	})
	RegisterSQLiteExport(exportSQLiteFile)
}

// QuerySQL runs one validated read-only SELECT against the database and
// returns column names plus every row as string cells.
func (s sqliteStore) QuerySQL(query string) ([]string, [][]string, error) {
	if err := ValidateReadOnlySQL(query); err != nil {
		return nil, nil, err
	}
	db, err := s.open()
	if err != nil {
		return nil, nil, err
	}
	defer db.Close()
	rows, err := db.Query(query)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, nil, err
	}
	var out [][]string
	for rows.Next() {
		cells := make([]sql.NullString, len(cols))
		dest := make([]any, len(cols))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, nil, err
		}
		line := make([]string, len(cols))
		for i, c := range cells {
			line[i] = c.String
		}
		out = append(out, line)
	}
	return cols, out, rows.Err()
}

// exportSQLiteFile copies any table (CSV or SQLite backed) into a standalone
// SQLite database at out. The destination is created fresh; no existing
// database file is deleted or overwritten in place beyond the atomic rename
// safety convention of the surrounding call.
func exportSQLiteFile(root, rel, out string) error {
	src := NewStore(root, rel)
	t, err := src.Load(root, rel)
	if err != nil {
		return err
	}
	physical := physicalFields(t)
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", out)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, p := range []string{"PRAGMA busy_timeout = 5000", "PRAGMA journal_mode = WAL", "PRAGMA synchronous = NORMAL"} {
		if _, err := db.Exec(p); err != nil {
			return err
		}
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`CREATE TABLE rows (
		__id INTEGER PRIMARY KEY AUTOINCREMENT,
		__created TEXT NOT NULL,
		__updated TEXT NOT NULL
	)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE TABLE meta (k TEXT PRIMARY KEY, v TEXT)`); err != nil {
		return err
	}
	for i := range physical {
		if _, err := tx.Exec(fmt.Sprintf("ALTER TABLE rows ADD COLUMN %s %s", colName(i), SQLiteAffinity(physical[i].Type))); err != nil {
			return err
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for i, row := range t.Rows {
		cells := make([]string, len(physical))
		for p := range physical {
			if p < len(row) {
				cells[p] = row[p]
			}
		}
		cols := []string{"__created", "__updated"}
		marks := []string{"?", "?"}
		args := []any{now, now}
		for p := range physical {
			cols = append(cols, colName(p))
			marks = append(marks, "?")
			args = append(args, cells[p])
		}
		if _, err := tx.Exec("INSERT INTO rows ("+strings.Join(cols, ", ")+") VALUES ("+strings.Join(marks, ", ")+")", args...); err != nil {
			return err
		}
		_ = i
	}
	meta := physicalSchema{Fields: make([]FieldMeta, 0, len(physical))}
	for _, f := range physical {
		meta.Fields = append(meta.Fields, FieldMeta{Name: f.Name, Type: string(f.Type), Width: f.Width, Expression: f.Expression, Options: append([]string(nil), f.Options...)})
	}
	data, _ := json.Marshal(meta)
	if _, err := tx.Exec("INSERT INTO meta(k, v) VALUES('schema', ?)", string(data)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	_, _ = db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	return nil
}

type sqliteStore struct {
	root string
	rel  string
	id   string
}

func (s sqliteStore) Kind() Backend { return BackendSQLite }

func (s sqliteStore) Exists(root, rel string) bool {
	_, err := os.Stat(SQLiteDBPath(root, rel))
	return err == nil
}

func (s sqliteStore) dbPath() string { return SQLiteDBPath(s.root, s.rel) }

func (s sqliteStore) open() (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(s.dbPath()), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", s.dbPath())
	if err != nil {
		return nil, err
	}
	// One connection keeps WAL writers serialised; busy_timeout covers
	// the remaining cross-process contention.
	db.SetMaxOpenConns(1)
	pragmas := []string{
		"PRAGMA busy_timeout = 5000",
		"PRAGMA journal_mode = WAL",
		"PRAGMA foreign_keys = ON",
		"PRAGMA synchronous = NORMAL",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			db.Close()
			return nil, err
		}
	}
	return db, nil
}

// physicalSchema is the persisted description of stored columns. Formula
// fields are intentionally absent.
type physicalSchema struct {
	Fields []FieldMeta `json:"fields"`
}

func (s sqliteStore) loadSchema(db *sql.DB) ([]Field, error) {
	var raw string
	row := db.QueryRow("SELECT v FROM meta WHERE k = 'schema'")
	if err := row.Scan(&raw); errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var sch physicalSchema
	if err := json.Unmarshal([]byte(raw), &sch); err != nil {
		return nil, err
	}
	fields := make([]Field, 0, len(sch.Fields))
	for _, fm := range sch.Fields {
		fields = append(fields, Field{
			Name:       fm.Name,
			Type:       FieldType(fm.Type),
			Options:    append([]string(nil), fm.Options...),
			Width:      fm.Width,
			Expression: fm.Expression,
		})
	}
	return fields, nil
}

func (s sqliteStore) persistSchema(db *sql.DB, physical []Field) error {
	meta := physicalSchema{Fields: make([]FieldMeta, 0, len(physical))}
	for _, f := range physical {
		meta.Fields = append(meta.Fields, FieldMeta{
			Name: f.Name, Type: string(f.Type), Width: f.Width, Expression: f.Expression,
			Options: append([]string(nil), f.Options...),
		})
	}
	data, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	_, err = db.Exec("INSERT INTO meta(k, v) VALUES('schema', ?) ON CONFLICT(k) DO UPDATE SET v = excluded.v", string(data))
	return err
}

func (s sqliteStore) ensureTable(db *sql.DB, physical []Field) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS rows (
			__id INTEGER PRIMARY KEY AUTOINCREMENT,
			__created TEXT NOT NULL,
			__updated TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS meta (k TEXT PRIMARY KEY, v TEXT)`,
	}
	for _, st := range stmts {
		if _, err := db.Exec(st); err != nil {
			return err
		}
	}
	existing, err := s.columnNames(db)
	if err != nil {
		return err
	}
	for i := range physical {
		col := colName(i)
		if _, ok := existing[col]; !ok {
			if _, err := db.Exec(fmt.Sprintf("ALTER TABLE rows ADD COLUMN %s TEXT", col)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s sqliteStore) columnNames(db *sql.DB) (map[string]bool, error) {
	rows, err := db.Query("PRAGMA table_info(rows)")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		out[name] = true
	}
	return out, rows.Err()
}

func colName(i int) string { return "c" + strconv.Itoa(i) }

func physicalFields(t *Table) []Field {
	var out []Field
	for _, f := range t.Fields {
		if f.Type != TypeFormula {
			out = append(out, f)
		}
	}
	return out
}

func (s sqliteStore) Load(root, rel string) (*Table, error) {
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	defer db.Close()

	if err := s.ensureTable(db, nil); err != nil {
		return nil, err
	}
	physical, err := s.loadSchema(db)
	if err != nil {
		return nil, err
	}
	meta, _ := LoadMeta(root, rel)
	if physical == nil {
		// Database created before schema was written: fall back to the
		// retained CSV copy so the table still opens.
		return Load(root, rel)
	}

	rows, err := s.Rows(root, rel)
	if err != nil {
		return nil, err
	}
	tableRows := make([][]string, len(rows))
	fields := make([]Field, 0, len(physical)+len(meta.Fields))
	fields = append(fields, physical...)

	// Re-append formula fields from metadata, matching resolveFields.
	headerSet := map[string]bool{}
	for _, f := range physical {
		headerSet[f.Name] = true
	}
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

	for i, r := range rows {
		tableRows[i] = append([]string(nil), r.Cells...)
	}
	t := newTable(rel, fields, tableRows, meta)
	for i, r := range rows {
		t.setRowID(i, r.ID)
	}
	return t, nil
}

func (s sqliteStore) Rows(root, rel string) ([]StoredRow, error) {
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	defer db.Close()

	physical, err := s.loadSchema(db)
	if err != nil {
		return nil, err
	}
	if physical == nil {
		return nil, nil
	}
	cols := []string{"__id", "__created", "__updated"}
	for i := range physical {
		cols = append(cols, colName(i))
	}
	query := "SELECT " + strings.Join(cols, ", ") + " FROM rows ORDER BY __id ASC"
	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StoredRow
	for rows.Next() {
		var id, created, updated string
		cells := make([]string, len(physical))
		dest := []any{&id, &created, &updated}
		for i := range cells {
			dest = append(dest, &cells[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		out = append(out, StoredRow{ID: id, Created: created, Updated: updated, Cells: cells})
	}
	return out, rows.Err()
}

func (s sqliteStore) Schema(root, rel string) (*Meta, error) { return LoadMeta(root, rel) }

// Save persists rows in a single write transaction: either every row and
// the schema land, or none do. The retained CSV fallback copy is refreshed
// after the commit through an atomic rename.
func (s sqliteStore) Save(root, rel string, t *Table) error {
	physical := physicalFields(t)
	db, err := s.open()
	if err != nil {
		return err
	}
	defer db.Close()

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS rows (
		__id INTEGER PRIMARY KEY AUTOINCREMENT,
		__created TEXT NOT NULL,
		__updated TEXT NOT NULL
	)`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS meta (k TEXT PRIMARY KEY, v TEXT)`); err != nil {
		return err
	}
	existingCols, err := s.columnNamesTx(tx)
	if err != nil {
		return err
	}
	for i := range physical {
		col := colName(i)
		if !existingCols[col] {
			if _, err := tx.Exec(fmt.Sprintf("ALTER TABLE rows ADD COLUMN %s %s", col, SQLiteAffinity(physical[i].Type))); err != nil {
				return err
			}
		}
	}

	existingIDs := map[string]bool{}
	idRows, err := tx.Query("SELECT __id FROM rows")
	if err != nil {
		return err
	}
	for idRows.Next() {
		var id string
		if err := idRows.Scan(&id); err != nil {
			idRows.Close()
			return err
		}
		existingIDs[id] = true
	}
	idRows.Close()

	now := time.Now().UTC().Format(time.RFC3339)
	incoming := map[string]bool{}
	for i, row := range t.Rows {
		id := t.RowID(i)
		cells := make([]string, len(physical))
		for p := range physical {
			if p < len(row) {
				cells[p] = row[p]
			}
		}
		if id == "" || !existingIDs[id] {
			cols := []string{"__created", "__updated"}
			marks := []string{"?", "?"}
			args := []any{now, now}
			for p := range physical {
				cols = append(cols, colName(p))
				marks = append(marks, "?")
				args = append(args, cells[p])
			}
			q := "INSERT INTO rows (" + strings.Join(cols, ", ") + ") VALUES (" + strings.Join(marks, ", ") + ")"
			res, err := tx.Exec(q, args...)
			if err != nil {
				return err
			}
			newID, _ := res.LastInsertId()
			id = strconv.FormatInt(newID, 10)
			t.setRowID(i, id)
		} else {
			incoming[id] = true
			sets := []string{"__updated = ?"}
			args := []any{now}
			for p := range physical {
				sets = append(sets, colName(p)+" = ?")
				args = append(args, cells[p])
			}
			args = append(args, id)
			q := "UPDATE rows SET " + strings.Join(sets, ", ") + " WHERE __id = ?"
			if _, err := tx.Exec(q, args...); err != nil {
				return err
			}
		}
	}
	for id := range existingIDs {
		if !incoming[id] {
			if _, err := tx.Exec("DELETE FROM rows WHERE __id = ?", id); err != nil {
				return err
			}
		}
	}

	if err := s.persistSchemaTx(tx, physical); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	committed = true

	// Refresh the retained CSV fallback copy atomically. The CSV stays a
	// read-only snapshot of the latest committed state; SQLite remains the
	// source of truth until a revert flips the metadata marker.
	if text, err := t.SerializeCSV(); err == nil {
		_ = safety.WriteFileAtomic(filepath.Join(root, filepath.FromSlash(rel)), []byte(text))
	}
	// Checkpoint so a file-level backup or snapshot copies a complete DB.
	_, _ = db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	return nil
}

func (s sqliteStore) columnNamesTx(tx *sql.Tx) (map[string]bool, error) {
	rows, err := tx.Query("PRAGMA table_info(rows)")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		out[name] = true
	}
	return out, rows.Err()
}

func (s sqliteStore) persistSchemaTx(tx *sql.Tx, physical []Field) error {
	meta := physicalSchema{Fields: make([]FieldMeta, 0, len(physical))}
	for _, f := range physical {
		meta.Fields = append(meta.Fields, FieldMeta{
			Name: f.Name, Type: string(f.Type), Width: f.Width, Expression: f.Expression,
			Options: append([]string(nil), f.Options...),
		})
	}
	data, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO meta(k, v) VALUES('schema', ?) ON CONFLICT(k) DO UPDATE SET v = excluded.v", string(data))
	return err
}

// ---- SQL pushdown ----

// whereClause translates filters into a SQL WHERE expression plus bound
// parameters. Column names are resolved to physical indexes; unknown or
// formula-only conditions are dropped from the SQL (and stay to the caller's
// memory fallback if needed).
func (s sqliteStore) whereClause(db *sql.DB, filters []ColumnFilter) (string, []any, error) {
	physical, err := s.loadSchema(db)
	if err != nil {
		return "", nil, err
	}
	fieldByCol := map[string]int{}
	for i, f := range physical {
		fieldByCol[f.Name] = i
	}
	var conds []string
	var args []any
	for _, fl := range filters {
		fi, ok := fieldByCol[fl.Column]
		if !ok {
			continue
		}
		col := colName(fi)
		typ := physical[fi].Type
		switch fl.Op {
		case OpEmpty:
			conds = append(conds, "TRIM(COALESCE("+col+", '')) = ''")
		case OpNotEmpty:
			conds = append(conds, "TRIM(COALESCE("+col+", '')) <> ''")
		case OpEqual, OpNotEqual:
			expr := s.compareExpr(col, typ, "=", fl.Value)
			if fl.Op == OpNotEqual {
				expr = "NOT (" + expr + ")"
			}
			conds = append(conds, expr)
			args = append(args, sqlValue(typ, fl.Value))
		case OpContains:
			conds = append(conds, "LOWER("+col+") LIKE '%' || LOWER(?) || '%'")
			args = append(args, fl.Value)
		case OpGreater, OpLess:
			op := ">"
			if fl.Op == OpLess {
				op = "<"
			}
			conds = append(conds, s.compareExpr(col, typ, op, fl.Value))
			args = append(args, sqlValue(typ, fl.Value))
		}
	}
	if len(conds) == 0 {
		return "", args, nil
	}
	return "WHERE " + strings.Join(conds, " AND "), args, nil
}

func (s sqliteStore) compareExpr(col string, typ FieldType, op, value string) string {
	switch typ {
	case TypeNumber:
		return "CAST(" + col + " AS REAL) " + op + " CAST(? AS REAL)"
	case TypeDate:
		return "date(" + col + ") " + op + " date(?)"
	case TypeCheckbox:
		return "(" + col + " = 'true' OR " + col + " = 'yes' OR " + col + " = '1' OR " + col + " = '是') " + op + " ('1' = '1')"
	}
	return "LOWER(" + col + ") " + op + " LOWER(?)"
}

func sqlValue(typ FieldType, raw string) any {
	if typ == TypeNumber {
		if v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64); err == nil {
			return v
		}
	}
	return raw
}

func (s sqliteStore) orderBy(db *sql.DB, sorts []SortRule) (string, []any, error) {
	physical, err := s.loadSchema(db)
	if err != nil {
		return "", nil, err
	}
	fieldByCol := map[string]int{}
	for i, f := range physical {
		fieldByCol[f.Name] = i
	}
	var rules []string
	for _, rule := range sorts {
		fi, ok := fieldByCol[rule.Column]
		if !ok {
			continue
		}
		col := colName(fi)
		expr := col
		if physical[fi].Type == TypeNumber {
			expr = "CAST(" + col + " AS REAL)"
		} else if physical[fi].Type == TypeDate {
			expr = "date(" + col + ")"
		}
		dir := "ASC"
		if rule.Desc {
			dir = "DESC"
		}
		rules = append(rules, expr+" "+dir)
	}
	if len(rules) == 0 {
		return "", nil, nil
	}
	return "ORDER BY " + strings.Join(rules, ", "), nil, nil
}

func (s sqliteStore) Query(filters []ColumnFilter, sorts []SortRule, groupBy string, limit int) ([]StoredRow, error) {
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	defer db.Close()

	physical, err := s.loadSchema(db)
	if err != nil {
		return nil, err
	}
	where, whereArgs, err := s.whereClause(db, filters)
	if err != nil {
		return nil, err
	}
	order, _, err := s.orderBy(db, sorts)
	if err != nil {
		return nil, err
	}

	cols := []string{"__id", "__created", "__updated"}
	for i := range physical {
		cols = append(cols, colName(i))
	}
	q := "SELECT " + strings.Join(cols, ", ") + " FROM rows " + where + " " + order
	if limit > 0 {
		q += " LIMIT ?"
		whereArgs = append(whereArgs, limit)
	}
	rows, err := db.Query(q, whereArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StoredRow
	for rows.Next() {
		var id, created, updated string
		cells := make([]string, len(physical))
		dest := []any{&id, &created, &updated}
		for i := range cells {
			dest = append(dest, &cells[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		out = append(out, StoredRow{ID: id, Created: created, Updated: updated, Cells: cells})
	}
	return out, rows.Err()
}

func (s sqliteStore) Count(filters []ColumnFilter) (int, error) {
	db, err := s.open()
	if err != nil {
		return 0, err
	}
	defer db.Close()
	where, args, err := s.whereClause(db, filters)
	if err != nil {
		return 0, err
	}
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM rows "+where, args...).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// ---- schema v2: type-aligned columns and canonical encoding -------------

const (
	schemaVersionKey     = "schema_version"
	schemaVersionCurrent = "2"
)

// SchemaReport describes one legacy SQLite schema migration plan or result.
// Normalized counts cells rewritten to the canonical encoding; Fallback
// counts legacy values that could not parse and were preserved verbatim so
// the migration stays lossless.
type SchemaReport struct {
	Rel        string   `json:"rel"`
	DryRun     bool     `json:"dryRun"`
	Rows       int      `json:"rows"`
	Columns    int      `json:"columns"`
	Normalized int      `json:"normalized"`
	Fallback   int      `json:"fallback"`
	BackupDir  string   `json:"backupDir,omitempty"`
	Plan       []string `json:"plan,omitempty"`
}

type schemaMigrator interface {
	MigrateSchema(dryRun bool) (*SchemaReport, error)
}

// MigrateStoreSchema aligns an existing per-table SQLite database with the
// current field-type storage mapping: it rebuilds the physical rows table
// with the declared column affinities and rewrites legacy cell values to
// their canonical encoding. Unparseable legacy values are kept verbatim.
// The CSV backend has no database layer and reports a no-op plan.
func MigrateStoreSchema(root, rel string, dryRun bool) (*SchemaReport, error) {
	rel = filepath.ToSlash(filepath.Clean(rel))
	store := NewStore(root, rel)
	if m, ok := store.(schemaMigrator); ok {
		return m.MigrateSchema(dryRun)
	}
	return &SchemaReport{Rel: rel, Plan: []string{"当前后端不支持 schema 迁移"}}, nil
}

func (s sqliteStore) MigrateSchema(dryRun bool) (*SchemaReport, error) {
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if err := s.ensureTable(db, nil); err != nil {
		return nil, err
	}
	physical, err := s.loadSchema(db)
	if err != nil {
		return nil, err
	}
	report := &SchemaReport{Rel: s.rel, DryRun: dryRun}
	if len(physical) == 0 {
		report.Plan = []string{"未找到物理列 schema，保留旧库不动（数据不受影响）"}
		return report, nil
	}
	report.Columns = len(physical)

	var version string
	_ = db.QueryRow("SELECT v FROM meta WHERE k = ?", schemaVersionKey).Scan(&version)
	if version == schemaVersionCurrent {
		report.Plan = []string{"schema 已是 v2，列亲和与编码对齐，无需迁移"}
		return report, nil
	}

	colNames := []string{"__id", "__created", "__updated"}
	for i := range physical {
		colNames = append(colNames, colName(i))
	}
	rows, err := db.Query("SELECT " + strings.Join(colNames, ", ") + " FROM rows ORDER BY __id ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type oldRow struct {
		id, created, updated string
		cells                []string
	}
	var olds []oldRow
	normalized, fallback := 0, 0
	for rows.Next() {
		var id, created, updated string
		cells := make([]string, len(physical))
		dest := []any{&id, &created, &updated}
		for i := range cells {
			dest = append(dest, &cells[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		for i, f := range physical {
			canon, _ := NormalizeCell(f.Type, f.Options, cells[i])
			if canon != cells[i] {
				normalized++
			}
			if legacyFallback(f.Type, cells[i]) {
				fallback++
			}
			cells[i] = canon
		}
		olds = append(olds, oldRow{id: id, created: created, updated: updated, cells: cells})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	report.Rows = len(olds)
	report.Normalized = normalized
	report.Fallback = fallback
	report.Plan = []string{
		"备份旧数据库到 " + backupRoot(s.root, time.Now()),
		"重建 rows 表：按字段类型声明列亲和（REAL / INTEGER / TEXT）",
		fmt.Sprintf("规范化 %d 个单元格编码；%d 个无法解析的旧值原样保留", normalized, fallback),
		"保留 __id、__created、__updated 与每一行数据，不删除任何记录",
	}
	if dryRun {
		return report, nil
	}

	backup := backupRoot(s.root, time.Now())
	if data, err := os.ReadFile(s.dbPath()); err == nil {
		if err := os.MkdirAll(backup, 0o755); err != nil {
			return nil, err
		}
		if err := writeBackupFile(filepath.Join(backup, TableID(s.rel)+".db"), data); err != nil {
			return nil, err
		}
	}
	report.BackupDir = backup

	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	newCols := []string{
		"__id INTEGER PRIMARY KEY AUTOINCREMENT",
		"__created TEXT NOT NULL",
		"__updated TEXT NOT NULL",
	}
	for i, f := range physical {
		newCols = append(newCols, colName(i)+" "+SQLiteAffinity(f.Type))
	}
	if _, err := tx.Exec("CREATE TABLE rows_new (" + strings.Join(newCols, ", ") + ")"); err != nil {
		return nil, err
	}
	for _, o := range olds {
		cols := []string{"__id", "__created", "__updated"}
		marks := []string{"?", "?", "?"}
		args := []any{o.id, o.created, o.updated}
		for i := range physical {
			cols = append(cols, colName(i))
			marks = append(marks, "?")
			args = append(args, o.cells[i])
		}
		if _, err := tx.Exec("INSERT INTO rows_new ("+strings.Join(cols, ", ")+") VALUES ("+strings.Join(marks, ", ")+")", args...); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec("DROP TABLE rows"); err != nil {
		return nil, err
	}
	if _, err := tx.Exec("ALTER TABLE rows_new RENAME TO rows"); err != nil {
		return nil, err
	}
	if err := s.persistSchemaTx(tx, physical); err != nil {
		return nil, err
	}
	if _, err := tx.Exec("INSERT INTO meta(k, v) VALUES(?, ?) ON CONFLICT(k) DO UPDATE SET v = excluded.v", schemaVersionKey, schemaVersionCurrent); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	committed = true
	_, _ = db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	return report, nil
}

// legacyFallback reports whether a non-empty cell could not parse as its
// declared type and was therefore preserved verbatim by the migration.
func legacyFallback(typ FieldType, raw string) bool {
	if IsEmptyValue(raw) {
		return false
	}
	trimmed := strings.TrimSpace(raw)
	switch typ {
	case TypeNumber:
		_, err := strconv.ParseFloat(trimmed, 64)
		return err != nil
	case TypeDate:
		_, ok := parseDate(trimmed)
		return !ok
	case TypeURL:
		return !validURLish(trimmed)
	}
	return false
}
