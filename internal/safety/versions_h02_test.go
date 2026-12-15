package safety

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestH02BackgroundSourcesEvictedFirst: when the budget is tight, a background
// maintenance snapshot is evicted before regular document history, and the
// eviction record carries the source label.
func TestH02BackgroundSourcesEvictedFirst(t *testing.T) {
	root := t.TempDir()
	s := Store{Root: root}
	docBytes := []byte(strings.Repeat("d", 128))
	agentBytes := []byte(strings.Repeat("a", 128))

	docRes, err := s.SnapshotPolicy("doc.md", docBytes, Policy{Retain: 5, Source: SourceDoc})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SnapshotPolicy("agent/rel", agentBytes, Policy{Retain: 5, Source: SourceAgent}); err != nil {
		t.Fatal(err)
	}

	// Keep exactly the document snapshot's bytes: the agent backup must be
	// the first victim, not the older document history.
	ev, err := s.EnforceBudget(int64(len(docBytes)), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(ev) != 1 {
		t.Fatalf("evicted %d items, want 1: %+v", len(ev), ev)
	}
	if ev[0].Source != SourceAgent {
		t.Errorf("evicted source = %q, want %q", ev[0].Source, SourceAgent)
	}
	if _, err := os.Lstat(docRes.Path); err != nil {
		t.Errorf("document history should survive the budget: %v", err)
	}
}

// TestH02AllBackgroundClassesJoinBudget: agent backup, attachment cleanup and
// datatable migration snapshots, plus a legacy migration backup directory, all
// participate in the same budget executor, and the eviction log records each
// source explicitly.
func TestH02AllBackgroundClassesJoinBudget(t *testing.T) {
	root := t.TempDir()
	s := Store{Root: root}

	policy := func(source string) Policy { return Policy{Retain: 5, Source: source} }
	if _, err := s.SnapshotPolicy("agent/rel", []byte("old agent"), policy(SourceAgent)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SnapshotPolicy("attachments-cleanup/x", []byte("old cleanup"), policy(SourceAttachClean)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SnapshotPolicy("table.csv", []byte("old table"), policy(SourceTableMigrate)); err != nil {
		t.Fatal(err)
	}

	backupDir := filepath.Join(root, ".gedit", "migrate-backup-20260101-000000.000000")
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backupDir, "old-index.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	total, err := s.BudgetTotal()
	if err != nil {
		t.Fatal(err)
	}
	if total <= 0 {
		t.Error("budget total should count snapshots and migration backup")
	}

	ev, err := s.EnforceBudget(1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	bySource := map[string]bool{}
	for _, e := range ev {
		bySource[e.Source] = true
	}
	for _, want := range []string{SourceAgent, SourceAttachClean, SourceTableMigrate, SourceLegacyMigrate} {
		if !bySource[want] {
			t.Errorf("eviction missing source %q: %+v", want, ev)
		}
	}

	logData, err := os.ReadFile(filepath.Join(root, ".gedit", "versions", ".evictions.log"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"source=" + SourceAgent, "source=" + SourceAttachClean,
		"source=" + SourceTableMigrate, "source=" + SourceLegacyMigrate} {
		if !strings.Contains(string(logData), want) {
			t.Errorf("eviction log missing %s\n%s", want, logData)
		}
	}
	if _, err := os.Lstat(backupDir); !os.IsNotExist(err) {
		t.Error("migration backup directory should be evicted with the rest")
	}
}
