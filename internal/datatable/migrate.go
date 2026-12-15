package datatable

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/gexiaosen/gedit/internal/safety"
)

// MigrationReport describes one CSV ↔ SQLite migration plan or result.
type MigrationReport struct {
	Rel           string   `json:"rel"`
	Action        string   `json:"action"`
	DryRun        bool     `json:"dryRun"`
	Rows          int      `json:"rows"`
	SourceBackend Backend  `json:"sourceBackend"`
	TargetBackend Backend  `json:"targetBackend"`
	BackupDir     string   `json:"backupDir,omitempty"`
	Plan          []string `json:"plan,omitempty"`
}

// backupRoot returns the migration backup directory for one run.
func backupRoot(root string, ts time.Time) string {
	return filepath.Join(root, ".gedit", fmt.Sprintf("migrate-backup-%d", ts.UnixNano()))
}

// backupTable copies the CSV and its metadata JSON into dir, leaving the
// originals untouched. A missing metadata file is not an error.
func backupTable(dir, root, rel string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	csvAbs := filepath.Join(root, filepath.FromSlash(rel))
	if data, err := os.ReadFile(csvAbs); err == nil {
		dst := filepath.Join(dir, filepath.Base(rel))
		if err := writeBackupFile(dst, data); err != nil {
			return err
		}
	}
	metaAbs := MetaPath(root, rel)
	if data, err := os.ReadFile(metaAbs); err == nil {
		dst := filepath.Join(dir, TableID(rel)+".json")
		if err := writeBackupFile(dst, data); err != nil {
			return err
		}
	}
	return nil
}

func writeBackupFile(dst string, data []byte) error {
	return safety.WriteFileAtomic(dst, data)
}

// MigrateToSQLite moves one CSV-backed table to the SQLite row backend.
//
// Before anything is written it takes a safety snapshot and copies the
// original CSV plus metadata into .gedit/migrate-backup-<ts>/. With
// dryRun the plan and row count are returned without touching disk. The
// CSV file is retained on disk as a read-only fallback copy; no row data is
// deleted. RevertToCSV rolls back to it.
func MigrateToSQLite(root, rel string, dryRun bool) (*MigrationReport, error) {
	rel = filepath.ToSlash(filepath.Clean(rel))
	csv := csvStore{root: root, rel: rel}
	if !csv.Exists(root, rel) {
		return nil, fmt.Errorf("数据表不存在: %s", rel)
	}
	current := backendOf(root, rel)
	if current == BackendSQLite {
		return &MigrationReport{Rel: rel, Action: "migrate-sqlite", Rows: 0,
			SourceBackend: BackendSQLite, TargetBackend: BackendSQLite,
			Plan: []string{"该数据表已经是 SQLite 后端，无需迁移"}}, nil
	}
	t, err := csv.Load(root, rel)
	if err != nil {
		return nil, err
	}
	csvText, err := t.SerializeCSV()
	if err != nil {
		return nil, err
	}
	meta, _ := csv.Schema(root, rel)

	ts := time.Now()
	backup := backupRoot(root, ts)
	plan := []string{
		"快照当前 CSV 到版本历史",
		"备份 CSV 与元数据到 " + backup,
		"在 " + SQLiteDBPath(root, rel) + " 创建 SQLite 数据库并写入 " + fmt.Sprintf("%d", len(t.Rows)) + " 行",
		"元数据标记 backend=sqlite；CSV 保留为只读副本",
	}
	report := &MigrationReport{
		Rel: rel, Action: "migrate-sqlite", DryRun: dryRun, Rows: len(t.Rows),
		SourceBackend: BackendCSV, TargetBackend: BackendSQLite, BackupDir: backup, Plan: plan,
	}
	if dryRun {
		return report, nil
	}
	if !SQLiteCompiled() {
		return nil, errors.New("SQLite 后端未注册，无法迁移")
	}

	if _, err := (safety.Store{Root: root}).SnapshotPolicy(rel, []byte(csvText), safety.Policy{
		Retain: 20, Source: safety.SourceTableMigrate,
	}); err != nil {
		return nil, err
	}
	if err := backupTable(backup, root, rel); err != nil {
		return nil, err
	}
	store := sqliteStoreFactory(root, rel)
	if err := store.Save(root, rel, t); err != nil {
		return nil, fmt.Errorf("写入 SQLite 失败: %w", err)
	}
	if meta == nil {
		meta = &Meta{Version: 1}
	}
	meta.Backend = string(BackendSQLite)
	if err := SaveMeta(root, rel, meta); err != nil {
		return nil, err
	}
	return report, nil
}

// RevertToCSV rolls a SQLite-backed table back to the CSV backend. The
// database file is left in place (no DROP TABLE, no irreversible delete):
// the CSV fallback copy is refreshed from the database when the SQLite
// driver is compiled, otherwise the retained copy is reused, and the
// metadata marker is flipped back to csv.
func RevertToCSV(root, rel string) (*MigrationReport, error) {
	rel = filepath.ToSlash(filepath.Clean(rel))
	current := backendOf(root, rel)
	if current != BackendSQLite {
		return &MigrationReport{Rel: rel, Action: "revert-sqlite",
			SourceBackend: BackendCSV, TargetBackend: BackendCSV,
			Plan: []string{"该数据表已经是 CSV 后端，无需回退"}}, nil
	}

	ts := time.Now()
	backup := backupRoot(root, ts)
	report := &MigrationReport{
		Rel: rel, Action: "revert-sqlite",
		SourceBackend: BackendSQLite, TargetBackend: BackendCSV, BackupDir: backup,
	}

	if SQLiteCompiled() {
		if _, statErr := os.Stat(SQLiteDBPath(root, rel)); statErr == nil {
			store := sqliteStoreFactory(root, rel)
			t, err := store.Load(root, rel)
			if err != nil {
				return nil, fmt.Errorf("从 SQLite 读取失败: %w", err)
			}
			report.Rows = len(t.Rows)
			// Snapshot the database file itself before the marker flips.
			if data, err := os.ReadFile(SQLiteDBPath(root, rel)); err == nil {
				if err := os.MkdirAll(backup, 0o755); err != nil {
					return nil, err
				}
				if err := writeBackupFile(filepath.Join(backup, TableID(rel)+".db"), data); err != nil {
					return nil, err
				}
			}
			if _, err := (safety.Store{Root: root}).SnapshotPolicy(rel, []byte(csvTextOf(t)), safety.Policy{
				Retain: 20, Source: safety.SourceTableMigrate,
			}); err != nil {
				return nil, err
			}
			if err := (csvStore{root: root, rel: rel}).Save(root, rel, t); err != nil {
				return nil, fmt.Errorf("回写 CSV 失败: %w", err)
			}
		}
	}

	meta, _ := LoadMeta(root, rel)
	if meta == nil {
		meta = &Meta{Version: 1}
	}
	meta.Backend = string(BackendCSV)
	if err := SaveMeta(root, rel, meta); err != nil {
		return nil, err
	}
	return report, nil
}

func csvTextOf(t *Table) string {
	text, _ := t.SerializeCSV()
	return text
}

// LatestMigrationBackup returns the most recent migration backup directory
// under root, oldest first; empty when none exists.
func MigrationBackups(root string) []string {
	entries, err := os.ReadDir(filepath.Join(root, ".gedit"))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && hasPrefix(e.Name(), "migrate-backup-") {
			out = append(out, filepath.Join(root, ".gedit", e.Name()))
		}
	}
	sort.Strings(out)
	return out
}

func hasPrefix(s, p string) bool { return len(s) >= len(p) && s[:len(p)] == p }
