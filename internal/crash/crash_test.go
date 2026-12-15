package crash

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/gexiaosen/gedit/internal/appver"
)

type poster struct {
	endpoint string
	bodies   [][]byte
	err      error
}

func (p *poster) Post(_ context.Context, endpoint string, body []byte) error {
	p.endpoint = endpoint
	p.bodies = append(p.bodies, body)
	return p.err
}

func TestCaptureWritesLocalReportByDefault(t *testing.T) {
	root := t.TempDir()
	p := &poster{}
	rep, err := Handle(root, "cli", "boom: nil pointer", "stack-trace-text", p)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Version != appver.Version || rep.OS == "" || rep.Arch == "" || rep.Source != "cli" {
		t.Fatalf("report = %+v", rep)
	}
	data, err := os.ReadFile(filepath.Join(ReportDir(root), rep.ID))
	if err != nil {
		t.Fatal(err)
	}
	var onDisk Report
	if err := json.Unmarshal(data, &onDisk); err != nil {
		t.Fatal(err)
	}
	if onDisk.Panic != "boom: nil pointer" || onDisk.Stack != "stack-trace-text" {
		t.Fatalf("on-disk report = %+v", onDisk)
	}
	if len(p.bodies) != 0 {
		t.Fatalf("default switch must not upload, poster calls = %d", len(p.bodies))
	}
}

func TestUploadOnlyWhenEnabledAndEndpointSet(t *testing.T) {
	root := t.TempDir()
	p := &poster{}
	if _, err := Handle(root, "gui", "first", "stack", p); err != nil {
		t.Fatal(err)
	}
	if len(p.bodies) != 0 {
		t.Fatal("disabled: unexpected upload")
	}
	// Enabled but no endpoint: still local-only.
	if err := (Settings{Enabled: true, Endpoint: "  "}).Save(root); err != nil {
		t.Fatal(err)
	}
	if _, err := Handle(root, "gui", "second", "stack", p); err != nil {
		t.Fatal(err)
	}
	if len(p.bodies) != 0 {
		t.Fatal("empty endpoint: unexpected upload")
	}
	// Enabled with endpoint: upload once, local report retained.
	if err := (Settings{Enabled: true, Endpoint: "https://example.invalid/crash"}).Save(root); err != nil {
		t.Fatal(err)
	}
	rep, err := Handle(root, "gui", "third", "stack", p)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.bodies) != 1 || p.endpoint != "https://example.invalid/crash" {
		t.Fatalf("poster calls = %d endpoint = %q", len(p.bodies), p.endpoint)
	}
	var sent Report
	if err := json.Unmarshal(p.bodies[0], &sent); err != nil {
		t.Fatal(err)
	}
	if sent.ID != rep.ID || sent.Panic != "third" {
		t.Fatalf("sent report = %+v", sent)
	}
	if _, err := os.Stat(filepath.Join(ReportDir(root), rep.ID)); err != nil {
		t.Fatalf("local report must survive upload: %v", err)
	}
}

func TestListShowClearRoundTrip(t *testing.T) {
	root := t.TempDir()
	first, _ := Capture(root, "cli", "one", "stack-one")
	second, _ := Capture(root, "cli", "two", "stack-two")
	list, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("list = %d reports", len(list))
	}
	if list[0].ID != second.ID {
		t.Fatalf("list order = %s, want newest %s first", list[0].ID, second.ID)
	}
	got, err := Show(root, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Panic != "two" {
		t.Fatalf("show = %+v", got)
	}
	if _, err := Show(root, "../"+first.ID); err == nil {
		t.Fatal("path-escape id must be rejected")
	}
	if err := Clear(root); err != nil {
		t.Fatal(err)
	}
	list, _ = List(root)
	if len(list) != 0 {
		t.Fatalf("after clear = %d reports", len(list))
	}
}

func TestUploadFailureKeepsLocalReport(t *testing.T) {
	root := t.TempDir()
	_ = (Settings{Enabled: true, Endpoint: "https://example.invalid/crash"}).Save(root)
	p := &poster{err: errors.New("offline")}
	rep, err := Handle(root, "cli", "oops", "stack", p)
	if err == nil {
		t.Fatal("upload error should propagate")
	}
	if _, err := os.Stat(filepath.Join(ReportDir(root), rep.ID)); err != nil {
		t.Fatalf("local report retained after upload failure: %v", err)
	}
}
