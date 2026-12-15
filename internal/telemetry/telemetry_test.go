package telemetry

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

type fakePoster struct {
	endpoint string
	bodies   [][]byte
	err      error
}

func (f *fakePoster) Post(_ context.Context, endpoint string, body []byte) error {
	f.endpoint = endpoint
	f.bodies = append(f.bodies, body)
	return f.err
}

func enabledLibrary(t *testing.T, endpoint string) string {
	t.Helper()
	root := t.TempDir()
	if err := (Settings{Enabled: true, Endpoint: endpoint}).Save(root); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestDefaultSwitchIsOff(t *testing.T) {
	root := t.TempDir()
	s := Load(root)
	if s.Enabled || s.Endpoint != "" {
		t.Fatalf("default settings = %+v, want disabled", s)
	}
	if err := Record(root, "app.launch", "0.3.0"); err != nil {
		t.Fatal(err)
	}
	if n := QueueLen(root); n != 0 {
		t.Fatalf("queue = %d, want 0 while disabled", n)
	}
	rep, err := Flush(context.Background(), root, &fakePoster{})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Disabled || rep.Sent != 0 {
		t.Fatalf("flush = %+v, want disabled no send", rep)
	}
}

func TestWhitelistRejectsUnknownEvent(t *testing.T) {
	root := enabledLibrary(t, "https://example.invalid/ingest")
	err := Record(root, "doc.content", "0.3.0")
	if !errors.Is(err, ErrBlockedEvent) {
		t.Fatalf("Record = %v, want ErrBlockedEvent", err)
	}
	if n := QueueLen(root); n != 0 {
		t.Fatalf("blocked event landed in queue: %d", n)
	}
	for event := range Whitelist {
		if !Allowed(event) {
			t.Fatalf("whitelist event %s rejected by Allowed", event)
		}
	}
}

func TestEmptyEndpointKeepsQueueLocal(t *testing.T) {
	root := enabledLibrary(t, "")
	if err := Record(root, "doc.open", "0.3.0"); !errors.Is(err, ErrNoEndpoint) {
		t.Fatalf("Record = %v, want ErrNoEndpoint", err)
	}
	if n := QueueLen(root); n != 1 {
		t.Fatalf("queue = %d, want 1 local record", n)
	}
	poster := &fakePoster{}
	rep, err := Flush(context.Background(), root, poster)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.NotConfigured || rep.Sent != 0 || len(poster.bodies) != 0 {
		t.Fatalf("flush = %+v, poster calls %d; want local-only", rep, len(poster.bodies))
	}
	if n := QueueLen(root); n != 1 {
		t.Fatalf("queue = %d after local-only flush, want 1", n)
	}
}

func TestFlushSendsBatchAndClearsQueue(t *testing.T) {
	root := enabledLibrary(t, "https://example.invalid/ingest")
	for _, e := range []string{"app.launch", "doc.open", "agent.action"} {
		if err := Record(root, e, "0.3.0"); err != nil {
			t.Fatal(err)
		}
	}
	poster := &fakePoster{}
	rep, err := Flush(context.Background(), root, poster)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Sent != 3 || rep.Queued != 0 || len(poster.bodies) != 1 {
		t.Fatalf("flush = %+v, poster calls %d", rep, len(poster.bodies))
	}
	if poster.endpoint != "https://example.invalid/ingest" {
		t.Fatalf("endpoint = %q", poster.endpoint)
	}
	var payload struct {
		Events []Event `json:"events"`
	}
	if err := json.Unmarshal(poster.bodies[0], &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Events) != 3 {
		t.Fatalf("batch events = %d", len(payload.Events))
	}
	if n := QueueLen(root); n != 0 {
		t.Fatalf("queue = %d after successful flush, want 0", n)
	}
}

func TestFlushKeepsQueueOnPosterFailure(t *testing.T) {
	root := enabledLibrary(t, "https://example.invalid/ingest")
	_ = Record(root, "doc.create", "0.3.0")
	poster := &fakePoster{err: errors.New("network down")}
	if _, err := Flush(context.Background(), root, poster); err == nil {
		t.Fatal("flush = nil error, want poster failure propagated")
	}
	if n := QueueLen(root); n != 1 {
		t.Fatalf("queue = %d after failed flush, want retained 1", n)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	root := t.TempDir()
	in := Settings{Enabled: true, Endpoint: "  https://example.invalid/ingest  "}
	if err := in.Save(root); err != nil {
		t.Fatal(err)
	}
	out := Load(root)
	if !out.Enabled || out.Endpoint != "https://example.invalid/ingest" {
		t.Fatalf("loaded = %+v", out)
	}
}
