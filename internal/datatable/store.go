package datatable

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/gexiaosen/gedit/internal/safety"
)

// Backend identifies where the rows of one table document are persisted.
//
// csv keeps the CSV file as the source of truth, matching the behaviour
// before the SQLite backend existed. sqlite stores rows in a per-table
// SQLite database under .gedit/tables; the CSV file is retained as a
// read-only fallback copy.
type Backend string

const (
	BackendCSV     Backend = "csv"
	BackendSQLite  Backend = "sqlite"
	sqliteTagBuild         = true // kept so docs and errors share the constant
)

// TablesDir is the directory, under the library root, that holds the
// per-table SQLite databases and their migration backups.
const TablesDir = ".gedit/tables"

// StoredRow is one persisted physical row: formula columns are never stored,
// so Cells follows the physical (non-formula) field order. ID, Created and
// Updated are sqlite bookkeeping columns and stay empty for the CSV backend.
type StoredRow struct {
	ID      string
	Created string
	Updated string
	Cells   []string
}

// Store abstracts row persistence for one table document. Implementations
// must keep the metadata (fields, views, formula expressions) in the existing
// metadata JSON; Store owns rows and row identity only.
type Store interface {
	// Kind reports the backend this store implements.
	Kind() Backend
	// Exists reports whether the backend already has data on disk.
	Exists(root, rel string) bool
	// Load reads the table (fields, rows and metadata) from the backend.
	Load(root, rel string) (*Table, error)
	// Save persists the physical rows of t in one atomic write.
	Save(root, rel string, t *Table) error
	// Rows returns every physical row in stored order.
	Rows(root, rel string) ([]StoredRow, error)
	// Schema returns the persisted metadata for the table.
	Schema(root, rel string) (*Meta, error)
}

// SQLQuerier is the optional pushdown interface a Store can implement to
// evaluate filters, sorts and grouping inside its own query engine instead
// of scanning every row in memory.
type SQLQuerier interface {
	// Query evaluates the filters, sorts and grouping and returns the
	// matching physical rows in display order, already limited to limit
	// rows (limit <= 0 means no limit). Column names are validated against
	// the table's fields; unknown or formula-only conditions are ignored by
	// the SQL layer and may be re-applied by the caller.
	Query(filters []ColumnFilter, sorts []SortRule, groupBy string, limit int) ([]StoredRow, error)
	// Count returns the number of rows matching the filters, ignoring sort,
	// grouping and limit.
	Count(filters []ColumnFilter) (int, error)
}

// sqliteStoreFactory is set by the sqlite-backed implementation's init.
// NewStore only uses it for tables whose metadata asks for SQLite; every
// other table stays on the CSV backend.
var sqliteStoreFactory func(root, rel string) Store

// sqliteExportHook exports any table to a standalone SQLite database file.
var sqliteExportHook func(root, rel, out string) error

// RegisterSQLiteStore registers the SQLite store constructor. It is called
// from the sqlite-tagged implementation's init function.
func RegisterSQLiteStore(f func(root, rel string) Store) {
	sqliteStoreFactory = f
}

// RegisterSQLiteExport registers the standalone-database exporter.
func RegisterSQLiteExport(f func(root, rel, out string) error) {
	sqliteExportHook = f
}

// RawSQLRunner is the optional store capability behind `gedit table sql`:
// running one validated read-only SELECT against the backend's own database.
type RawSQLRunner interface {
	QuerySQL(query string) (columns []string, rows [][]string, err error)
}

// Open loads the table through its configured backend store. It is the
// backend-aware replacement for the package-level Load; CSV-backed tables
// behave exactly as before.
func Open(root, rel string) (*Table, error) { return NewStore(root, rel).Load(root, rel) }

// ExportToSQLite writes the table at rel to a standalone SQLite database
// file at out. It is only available in sqlite-tagged builds.
func ExportToSQLite(root, rel, out string) error {
	if sqliteExportHook == nil {
		return errors.New("SQLite 后端未注册")
	}
	return sqliteExportHook(root, rel, out)
}

// SQLiteCompiled reports whether the SQLite backend is registered.
func SQLiteCompiled() bool { return sqliteStoreFactory != nil }

// TableID returns the stable, layout-independent identifier for a
// library-relative document path: the first 16 hex characters of its
// SHA-256, matching the metadata JSON naming scheme.
func TableID(rel string) string {
	clean := filepath.ToSlash(filepath.Clean(rel))
	if clean == "." {
		clean = ""
	}
	sum := sha256.Sum256([]byte(clean))
	return hex.EncodeToString(sum[:])[:16]
}

// SQLiteDBPath returns the database file for rel under root.
func SQLiteDBPath(root, rel string) string {
	return filepath.Join(root, TablesDir, TableID(rel)+".db")
}

// backendOf resolves the configured backend for rel. The metadata marker
// wins; a database file left behind by an earlier SQLite build is treated as
// sqlite as well, so a CSV-only build still reports the real location.
func backendOf(root, rel string) Backend {
	if m, err := LoadMeta(root, rel); err == nil && m.Backend == string(BackendSQLite) {
		return BackendSQLite
	}
	if _, err := os.Stat(SQLiteDBPath(root, rel)); err == nil {
		return BackendSQLite
	}
	return BackendCSV
}

// BackendOf resolves the configured row backend for rel, exporting the
// internal marker/file check for the CLI and diagnostics.
func BackendOf(root, rel string) Backend { return backendOf(root, rel) }

// NewStore returns the store configured for rel. When the marker asks for
// SQLite but this build was compiled without the sqlite tag, the CSV
// read-only copy is used instead, so legacy libraries still open.
func NewStore(root, rel string) Store {
	if backendOf(root, rel) == BackendSQLite && sqliteStoreFactory != nil {
		return sqliteStoreFactory(root, rel)
	}
	return csvStore{root: root, rel: rel}
}

// csvStore is the Store implementation over the existing CSV file. It
// wraps the unchanged Load / SerializeCSV behaviour; existing CSV semantics
// and tests are preserved exactly.
type csvStore struct {
	root string
	rel  string
}

func (s csvStore) Kind() Backend { return BackendCSV }

func (s csvStore) Exists(root, rel string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

func (s csvStore) Load(root, rel string) (*Table, error) { return Load(root, rel) }

func (s csvStore) Schema(root, rel string) (*Meta, error) { return LoadMeta(root, rel) }

func (s csvStore) Rows(root, rel string) ([]StoredRow, error) {
	t, err := Load(root, rel)
	if err != nil {
		return nil, err
	}
	out := make([]StoredRow, len(t.Rows))
	for i, row := range t.Rows {
		out[i] = StoredRow{ID: "", Cells: append([]string(nil), row...)}
	}
	return out, nil
}

// Save writes the physical rows back to the CSV through an atomic sibling
// temp file rename, mirroring the existing CLI add-row write. The metadata
// JSON (views, formula expressions) is left to the existing SaveMeta callers.
func (s csvStore) Save(root, rel string, t *Table) error {
	text, err := t.SerializeCSV()
	if err != nil {
		return err
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	return safety.WriteFileAtomic(abs, []byte(text))
}

// PersistBackend hands the just-edited table to the non-CSV backend, when one
// is configured. The CSV backend needs no extra step: the generic document
// saver already wrote the CSV, and the metadata is saved through SaveMeta.
// It is a no-op for CSV-backed tables and for sqlite-tag-less builds.
func PersistBackend(root, rel string, t *Table) error {
	if backendOf(root, rel) != BackendSQLite || sqliteStoreFactory == nil {
		return nil
	}
	return sqliteStoreFactory(root, rel).Save(root, rel, t)
}

// normalizeRel trims and cleans a user-supplied table source name for
// comparison inside the library.
func normalizeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}
