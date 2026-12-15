package datatable

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigrateDryRunLeavesFiles(t *testing.T) {
	root := t.TempDir()
	rel := writeQueryTable(t, root)

	before, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := MigrateToSQLite(root, rel, true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Rows != 4 || rep.TargetBackend != BackendSQLite || rep.BackupDir == "" {
		t.Fatalf("report = %+v", rep)
	}
	if _, err := os.Stat(SQLiteDBPath(root, rel)); !os.IsNotExist(err) {
		t.Fatal("dry-run 不应创建数据库文件")
	}
	after, _ := os.ReadFile(filepath.Join(root, rel))
	if string(after) != string(before) {
		t.Fatal("dry-run 修改了 CSV")
	}

	if SQLiteCompiled() {
		repApply, err := MigrateToSQLite(root, rel, false)
		if err != nil {
			t.Fatal(err)
		}
		if repApply.BackupDir == "" || repApply.Rows != 4 {
			t.Fatalf("apply report = %+v", repApply)
		}
		if _, err := os.Stat(SQLiteDBPath(root, rel)); err != nil {
			t.Fatalf("数据库文件未创建: %v", err)
		}
		meta, _ := LoadMeta(root, rel)
		if meta.Backend != string(BackendSQLite) {
			t.Fatalf("backend marker = %q", meta.Backend)
		}
		if _, err := RevertToCSV(root, rel); err != nil {
			t.Fatal(err)
		}
		meta, _ = LoadMeta(root, rel)
		if meta.Backend != string(BackendCSV) {
			t.Fatalf("回退后 marker = %q", meta.Backend)
		}
	} else {
		// Applying without the sqlite driver compiled must fail with a clear
		// message instead of silently leaving the table half migrated.
		if _, err := MigrateToSQLite(root, rel, false); err == nil || !strings.Contains(err.Error(), "SQLite") {
			t.Fatalf("apply err = %v", err)
		}
	}
}

func TestRevertFlipsMarker(t *testing.T) {
	root := t.TempDir()
	rel := writeQueryTable(t, root)
	if err := SaveMeta(root, rel, &Meta{Backend: string(BackendSQLite)}); err != nil {
		t.Fatal(err)
	}
	rep, err := RevertToCSV(root, rel)
	if err != nil {
		t.Fatal(err)
	}
	if rep.TargetBackend != BackendCSV || rep.SourceBackend != BackendSQLite {
		t.Fatalf("report = %+v", rep)
	}
	meta, _ := LoadMeta(root, rel)
	if meta.Backend != string(BackendCSV) {
		t.Fatalf("backend marker = %q", meta.Backend)
	}
}

func TestRevertCSVNoop(t *testing.T) {
	root := t.TempDir()
	rel := writeQueryTable(t, root)
	rep, err := RevertToCSV(root, rel)
	if err != nil {
		t.Fatal(err)
	}
	if rep.TargetBackend != BackendCSV {
		t.Fatalf("report = %+v", rep)
	}
}
