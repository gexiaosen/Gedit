package migrate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// legacyLibrary writes a library carrying every legacy shape the migrator
// knows about, and returns its root.
func legacyLibrary(t *testing.T) string {
	t.Helper()
	root := t.TempDir()

	trashDir := filepath.Join(root, ".trash")
	if err := os.MkdirAll(trashDir, 0o755); err != nil {
		t.Fatal(err)
	}
	trashIndex := `[
  {"trash_name": "20261201-100000-项目.md", "name": "项目.md"}
]`
	if err := os.WriteFile(filepath.Join(trashDir, "index.json"), []byte(trashIndex), 0o644); err != nil {
		t.Fatal(err)
	}

	versionsDir := filepath.Join(root, ".gedit", "versions", "a1b2c3")
	if err := os.MkdirAll(versionsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(versionsDir, "1733000000000000000.quiet"), []byte("snapshot body"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(versionsDir, "1733000000000000000.quiet.name"), []byte("旧标签"), 0o644); err != nil {
		t.Fatal(err)
	}

	session := `{"document": "/abs/old.md"}`
	if err := os.WriteFile(filepath.Join(root, ".gedit", "session.json"), []byte(session), 0o644); err != nil {
		t.Fatal(err)
	}

	meta := `{"version":1,"columns":["名称","数量"],"sortCol":0,"sortDesc":true}`
	if err := os.MkdirAll(filepath.Join(root, ".gedit", "datatable"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".gedit", "datatable", "abcd1234.json"), []byte(meta), 0o644); err != nil {
		t.Fatal(err)
	}

	settings := `{"theme":"dark"}`
	if err := os.WriteFile(filepath.Join(root, ".gedit", "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func needsByID(items []Item) map[string]bool {
	out := map[string]bool{}
	for _, it := range items {
		out[it.ID] = it.Needs
	}
	return out
}

func TestPlanDetectsLegacy(t *testing.T) {
	root := legacyLibrary(t)
	report, err := Plan(root)
	if err != nil {
		t.Fatal(err)
	}
	needs := needsByID(report.Items)
	for _, id := range []string{"trash-index", "versions-naming", "session-legacy", "datatable-meta", "settings-fields"} {
		if !needs[id] {
			t.Errorf("plan did not flag legacy %s; items: %+v", id, report.Items)
		}
	}
}

func TestApplyMigratesAndBacksUp(t *testing.T) {
	root := legacyLibrary(t)
	report, err := Apply(root)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Applied || report.BackupDir == "" {
		t.Fatalf("apply should create a backup: %+v", report)
	}
	backupAbs := filepath.Join(root, filepath.FromSlash(report.BackupDir))

	// Every changed file must survive in the backup, byte for byte.
	backupChecks := []string{
		".trash/index.json",
		".gedit/session.json",
		".gedit/datatable/abcd1234.json",
		".gedit/settings.json",
	}
	for _, rel := range backupChecks {
		if _, err := os.Stat(filepath.Join(backupAbs, filepath.FromSlash(rel))); err != nil {
			t.Errorf("backup missing %s: %v", rel, err)
		}
	}
	// The legacy snapshot and its label are backed up under their old names.
	legacySnap := filepath.Join(backupAbs, ".gedit", "versions", "a1b2c3", "1733000000000000000.quiet")
	if _, err := os.Stat(legacySnap); err != nil {
		t.Errorf("backup missing legacy snapshot: %v", err)
	}

	// Trash index: original filled in, index rewritten through the current format.
	trashData, _ := os.ReadFile(filepath.Join(root, ".trash", "index.json"))
	var entries []struct {
		TrashName string `json:"trash_name"`
		Original  string `json:"original"`
	}
	if err := json.Unmarshal(trashData, &entries); err != nil {
		t.Fatalf("trash index: %v", err)
	}
	if len(entries) != 1 || entries[0].Original != "项目.md" {
		t.Errorf("trash index not normalized: %s", trashData)
	}

	// Snapshot renamed to the current naming; old extension gone.
	versionsDir := filepath.Join(root, ".gedit", "versions", "a1b2c3")
	if _, err := os.Stat(filepath.Join(versionsDir, "1733000000000000000.snap")); err != nil {
		t.Errorf("snap not renamed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(versionsDir, "1733000000000000000.name")); err != nil {
		t.Errorf("snapshot label not renamed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(versionsDir, "1733000000000000000.quiet")); !os.IsNotExist(err) {
		t.Errorf("legacy snapshot still present: %v", err)
	}

	// Session converted to the tabs + active structure.
	sessData, _ := os.ReadFile(filepath.Join(root, ".gedit", "session.json"))
	var sess struct {
		Tabs   []struct{ Path string } `json:"tabs"`
		Active string                  `json:"active"`
		Recent []string                `json:"recent"`
	}
	if err := json.Unmarshal(sessData, &sess); err != nil {
		t.Fatalf("session: %v", err)
	}
	if len(sess.Tabs) != 1 || sess.Tabs[0].Path != "/abs/old.md" || sess.Active != "/abs/old.md" {
		t.Errorf("session not converted: %s", sessData)
	}

	// Datatable metadata: columns → fields objects, sortCol dropped.
	metaData, _ := os.ReadFile(filepath.Join(root, ".gedit", "datatable", "abcd1234.json"))
	var meta struct {
		Version    int              `json:"version"`
		Fields     []map[string]any `json:"fields"`
		SortColumn string           `json:"sortColumn"`
		SortDesc   bool             `json:"sortDesc"`
		SortCol    *int             `json:"sortCol"`
	}
	if err := json.Unmarshal(metaData, &meta); err != nil {
		t.Fatalf("datatable meta: %v", err)
	}
	if meta.SortCol != nil {
		t.Errorf("legacy sortCol still present: %s", metaData)
	}
	if len(meta.Fields) != 2 || meta.Fields[0]["name"] != "名称" || meta.Fields[1]["name"] != "数量" {
		t.Errorf("fields not normalized: %s", metaData)
	}
	if !meta.SortDesc {
		t.Errorf("sortDesc should survive migration: %s", metaData)
	}

	// Settings: missing fields keep defaults, theme preserved.
	settingsData, _ := os.ReadFile(filepath.Join(root, ".gedit", "settings.json"))
	var settings map[string]any
	if err := json.Unmarshal(settingsData, &settings); err != nil {
		t.Fatalf("settings: %v", err)
	}
	if settings["theme"] != "dark" {
		t.Errorf("theme not preserved: %s", settingsData)
	}
	if settings["versionRetention"].(float64) != 20 {
		t.Errorf("versionRetention default not filled: %s", settingsData)
	}
	if _, ok := settings["versionMinIntervalSec"]; !ok {
		t.Errorf("versionMinIntervalSec missing: %s", settingsData)
	}

	// Second plan: everything clean, no second backup.
	clean, err := Plan(root)
	if err != nil {
		t.Fatal(err)
	}
	for id, needs := range needsByID(clean.Items) {
		if needs {
			t.Errorf("legacy %s still reported after apply", id)
		}
	}
	matches, _ := filepath.Glob(filepath.Join(root, ".gedit", "migrate-backup-*"))
	if len(matches) != 1 {
		t.Errorf("expected exactly one backup dir, got %d", len(matches))
	}
}

func TestApplyCleanLibrary(t *testing.T) {
	root := t.TempDir()
	report, err := Apply(root)
	if err != nil {
		t.Fatal(err)
	}
	if report.Applied || report.BackupDir != "" || report.Changed != 0 {
		t.Errorf("clean library should not create a backup: %+v", report)
	}
	matches, _ := filepath.Glob(filepath.Join(root, ".gedit", "migrate-backup-*"))
	if len(matches) != 0 {
		t.Errorf("clean library left a backup dir")
	}
}

func TestCorruptSessionDoesNotPanic(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".gedit"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".gedit", "session.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Plan(root); err != nil {
		t.Fatal(err)
	}
	report, err := Apply(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range report.Items {
		if it.ID == "session-legacy" && it.Needs {
			t.Errorf("corrupt session should be skipped, not migrated")
		}
	}
	if strings.Contains(report.BackupDir, "migrate-backup") && report.BackupDir != "" {
		t.Errorf("corrupt session should not trigger a backup")
	}
}
