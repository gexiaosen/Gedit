package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gexiaosen/gedit/internal/props"
	"github.com/gexiaosen/gedit/internal/safety"
)

func seedRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeSeed(t, root, "Note.md", "---\ntags: [工作, 工作, 生活]\n---\n# Note\n\nold line\nsecond line\n")
	return root
}

func writeSeed(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readSeed(t *testing.T, root, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestPlanDryRunWritesNothing(t *testing.T) {
	root := seedRoot(t)
	r := New(root)

	plan, err := r.Plan("replace-text", map[string]string{
		"path": "Note.md", "old": "old line", "new": "new line",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Changes) != 1 || plan.Changes[0].OldSize == plan.Changes[0].NewSize && plan.Message == "" {
		t.Fatalf("plan = %+v", plan)
	}

	before := readSeed(t, root, "Note.md")
	if after := readSeed(t, root, "Note.md"); after != before {
		t.Fatal("dry-run changed the document")
	}
	for _, forbidden := range []string{".gedit/agent-log.jsonl", ".gedit/versions"} {
		if _, err := os.Stat(filepath.Join(root, forbidden)); !os.IsNotExist(err) {
			t.Fatalf("dry-run must not create %s", forbidden)
		}
	}
}

func TestApplyReplaceSnapshotsAndLogs(t *testing.T) {
	root := seedRoot(t)
	r := New(root)

	plan, err := r.Plan("replace-text", map[string]string{
		"path": "Note.md", "old": "old line", "new": "new line",
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := r.Apply(plan)
	if err != nil || !res.Applied {
		t.Fatalf("apply = %+v err = %v", res, err)
	}
	after := readSeed(t, root, "Note.md")
	if !strings.Contains(after, "new line") || strings.Contains(after, "old line") {
		t.Fatalf("content = %q", after)
	}

	snaps, err := (safety.Store{Root: root}).Versions("Note.md")
	if err != nil || len(snaps) == 0 {
		t.Fatalf("snapshots = %d err = %v", len(snaps), err)
	}
	oldSnap, _ := (safety.Store{Root: root}).Read(snaps[0])
	if !strings.Contains(string(oldSnap), "old line") {
		t.Fatal("snapshot does not hold the previous bytes")
	}

	logs, err := r.LoadLog()
	if err != nil || len(logs) != 1 {
		t.Fatalf("logs = %d err = %v", len(logs), err)
	}
	if !logs[0].Applied || logs[0].Status != "applied" {
		t.Fatalf("log entry = %+v", logs[0])
	}
}

func TestApplyNewDocDoesNotOverwrite(t *testing.T) {
	root := seedRoot(t)
	r := New(root)

	plan, err := r.Plan("new-doc", map[string]string{
		"path": "docs/Plan", "title": "Plan", "body": "body",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "Plan.md")); !os.IsNotExist(err) {
		t.Fatal("dry-run created the document")
	}
	if _, err := r.Apply(plan); err != nil {
		t.Fatal(err)
	}
	body := readSeed(t, root, "docs/Plan.md")
	if !strings.Contains(body, "# Plan") || !strings.Contains(body, "body") {
		t.Fatalf("new doc = %q", body)
	}

	// A second apply must refuse to overwrite the existing document.
	if _, err := r.Apply(plan); err == nil {
		t.Fatal("overwrote an existing document")
	}
}

func TestApplyOrganizeTags(t *testing.T) {
	root := seedRoot(t)
	r := New(root)

	plan, err := r.Plan("organize-tags", map[string]string{"path": "Note.md"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := r.Apply(plan)
	if err != nil || !res.Applied {
		t.Fatalf("apply = %+v err = %v", res, err)
	}
	tags := props.Parse(readSeed(t, root, "Note.md")).Tags
	if len(tags) != 2 || tags[0] != "工作" || tags[1] != "生活" {
		t.Fatalf("tags = %v", tags)
	}
	snaps, _ := (safety.Store{Root: root}).Versions("Note.md")
	if len(snaps) == 0 {
		t.Fatal("tag organize did not snapshot the previous version")
	}
}

func TestReadOnlyApplyKeepsDocument(t *testing.T) {
	root := seedRoot(t)
	r := New(root)

	plan, err := r.Plan("read-doc", map[string]string{"path": "Note.md"})
	if err != nil {
		t.Fatal(err)
	}
	before := readSeed(t, root, "Note.md")
	res, err := r.Apply(plan)
	if err != nil || res.Applied {
		t.Fatalf("apply = %+v err = %v", res, err)
	}
	if res.Message == "" {
		t.Fatal("read-doc returned no preview")
	}
	if after := readSeed(t, root, "Note.md"); after != before {
		t.Fatal("read-only action mutated the document")
	}
	logs, _ := r.LoadLog()
	if len(logs) != 1 || logs[0].Applied {
		t.Fatalf("read-only log = %+v", logs)
	}
}

func TestInsertBlockApply(t *testing.T) {
	root := seedRoot(t)
	r := New(root)
	plan, err := r.Plan("insert-block", map[string]string{"path": "Note.md", "text": "added paragraph"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Apply(plan); err != nil {
		t.Fatal(err)
	}
	after := readSeed(t, root, "Note.md")
	if !strings.Contains(after, "added paragraph") {
		t.Fatalf("content = %q", after)
	}
}

func TestUnsafePathRejected(t *testing.T) {
	root := seedRoot(t)
	r := New(root)
	if _, err := r.Plan("new-doc", map[string]string{"path": "../escape.md"}); err != ErrUnsafe {
		t.Fatalf("err = %v, want ErrUnsafe", err)
	}
	if _, err := r.Plan("replace-text", map[string]string{"path": ".gedit/mcp.json"}); err != ErrUnsafe {
		t.Fatalf("err = %v, want ErrUnsafe", err)
	}
}

func TestReplaceMissingTextErrors(t *testing.T) {
	root := seedRoot(t)
	r := New(root)
	if _, err := r.Plan("replace-text", map[string]string{"path": "Note.md", "old": "absent", "new": "x"}); err == nil {
		t.Fatal("missing old text did not error")
	}
}

func TestLogRotation(t *testing.T) {
	root := seedRoot(t)
	r := New(root)
	path := LogPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	// Pre-fill the log over the rotation cap with garbage lines.
	pad := strings.Repeat("x", LogMaxSize+1)
	if err := os.WriteFile(path, []byte(pad), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.appendLog(LogEntry{Action: "replace-text", Status: "applied"}); err != nil {
		t.Fatal(err)
	}
	rotated := path + ".1"
	if info, err := os.Stat(rotated); err != nil || info.Size() < LogMaxSize {
		t.Fatalf("rotated log missing or small: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) >= LogMaxSize || !strings.Contains(string(data), "replace-text") {
		t.Fatalf("new log size = %d data = %q", len(data), data)
	}
}
