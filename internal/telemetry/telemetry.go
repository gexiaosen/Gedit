// Package telemetry implements the opt-in anonymous usage counter for
// Gedit (X10). The switch lives beside the library in
// <library>/.gedit/privacy.json and defaults to off. When off, no event is
// recorded or queued. When on, only a fixed whitelist of function-use
// counters is kept; document content, file paths, titles, author names and
// machine identifiers are never collected.
//
// The endpoint is configured per library. An empty endpoint means "local
// queue only": events are still counted in <library>/.gedit/telemetry/queue.jsonl
// but nothing is sent off the machine. The transport is an injectable Poster
// so tests can use a fake sender or httptest instead of the network.
package telemetry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gexiaosen/gedit/internal/safety"
)

// Settings is the persisted privacy/telemetry switch. JSON keys are fixed
// by the on-disk file and must stay stable across releases.
type Settings struct {
	// Enabled turns anonymous function-use counting on. It defaults to
	// false: Gedit collects nothing until the user opts in.
	Enabled bool `json:"enabled"`
	// Endpoint is the HTTPS endpoint that receives counter batches. An empty
	// endpoint keeps every queued event local; nothing is uploaded.
	Endpoint string `json:"endpoint"`
}

const (
	// SettingsFile is the privacy switch file relative to the library root.
	SettingsFile = ".gedit/privacy.json"
	// QueueFile holds counter events until a flush sends them. It stays on
	// disk when the endpoint is unconfigured, so the count survives restarts.
	QueueFile = ".gedit/telemetry/queue.jsonl"
)

// Whitelist is the only event names Record accepts. The map value is a
// human-readable description kept for status output and audits; the event
// surface is enumerable in code, so an unknown event can never leak.
var Whitelist = map[string]string{
	"app.launch":   "应用启动次数",
	"doc.open":     "打开文档次数",
	"doc.create":   "新建文档次数",
	"command.run":  "命令行命令执行次数",
	"agent.action": "Agent 动作执行次数",
	"backup.run":   "备份（镜像/Git 快照）执行次数",
	"comment.add":  "新增评论次数",
	"guide.import": "开始指南导入次数",
	"update.check": "更新检查次数",
}

// Event is one anonymous counter record. No document-derived field exists
// here on purpose: adding one must go through the whitelist review.
type Event struct {
	At     time.Time `json:"at"`
	Event  string    `json:"event"`
	Count  int       `json:"count"`
	AppVer string    `json:"appVersion"`
}

// Poster sends one JSON batch to an endpoint. The default implementation
// uses an injected *http.Client; tests provide a fake or httptest server.
type Poster interface {
	Post(ctx context.Context, endpoint string, body []byte) error
}

// HTTPPoster is the default Poster backed by an *http.Client.
type HTTPPoster struct {
	Client *http.Client
}

// Post implements Poster.
func (p HTTPPoster) Post(ctx context.Context, endpoint string, body []byte) error {
	client := p.Client
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("telemetry: endpoint returned status %d", resp.StatusCode)
	}
	return nil
}

// DefaultPoster is used by Flush when no explicit Poster is injected.
var DefaultPoster Poster = HTTPPoster{Client: http.DefaultClient}

var (
	// ErrBlockedEvent means the event is not on the whitelist.
	ErrBlockedEvent = errors.New("telemetry: event not allowed by whitelist")
	// ErrNoEndpoint means the switch is on but no endpoint is configured;
	// counters stay in the local queue and nothing is sent.
	ErrNoEndpoint = errors.New("telemetry: endpoint not configured; event kept in local queue")
)

// Path returns the settings file path for a library root.
func Path(root string) string { return filepath.Join(root, SettingsFile) }

// QueuePath returns the local queue file path for a library root.
func QueuePath(root string) string { return filepath.Join(root, QueueFile) }

// Load reads the privacy switch. A missing or corrupt file falls back to
// the factory default: disabled, no endpoint.
func Load(root string) Settings {
	out := Settings{}
	data, err := os.ReadFile(Path(root))
	if err != nil {
		return out
	}
	var raw Settings
	if err := json.Unmarshal(data, &raw); err != nil {
		return out
	}
	out.Enabled = raw.Enabled
	out.Endpoint = strings.TrimSpace(raw.Endpoint)
	return out
}

// Save persists the switch. The .gedit directory is created if needed.
func (s Settings) Save(root string) error {
	s.Endpoint = strings.TrimSpace(s.Endpoint)
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(Path(root)), 0o755); err != nil {
		return err
	}
	return safety.WriteFileAtomic(Path(root), data)
}

// Allowed reports whether an event name is on the whitelist.
func Allowed(event string) bool {
	_, ok := Whitelist[event]
	return ok
}

// Record appends one counter event to the local queue. It is a no-op when
// the switch is off; a blocked event returns ErrBlockedEvent instead of
// being silently dropped. When the endpoint is empty the event still lands
// in the local queue (ErrNoEndpoint is returned as a status hint, the queue
// write itself succeeds).
func Record(root, event, appVersion string) error {
	s := Load(root)
	if !s.Enabled {
		return nil
	}
	if !Allowed(event) {
		return ErrBlockedEvent
	}
	entry := Event{At: time.Now().UTC(), Event: event, Count: 1, AppVer: appVersion}
	if err := appendQueue(root, entry); err != nil {
		return err
	}
	if s.Endpoint == "" {
		return ErrNoEndpoint
	}
	return nil
}

// QueueLen returns how many counter records are waiting in the local queue.
func QueueLen(root string) int {
	entries, _ := readQueue(root)
	return len(entries)
}

// FlushReport describes one flush attempt.
type FlushReport struct {
	Sent          int     `json:"sent"`
	Queued        int     `json:"queued"`
	NotConfigured bool    `json:"notConfigured"`
	Disabled      bool    `json:"disabled"`
	Endpoint      string  `json:"endpoint"`
	Events        []Event `json:"events,omitempty"`
}

// Flush sends the queued counters in one batch when the switch is on and an
// endpoint is configured. A disabled switch or an empty endpoint leaves the
// queue untouched and reports why. poster may be nil to use DefaultPoster.
// On a successful send the queue is cleared; on any failure events stay.
func Flush(ctx context.Context, root string, poster Poster) (FlushReport, error) {
	rep := FlushReport{}
	entries, err := readQueue(root)
	if err != nil {
		return rep, err
	}
	rep.Queued = len(entries)
	rep.Events = entries
	s := Load(root)
	rep.Endpoint = s.Endpoint
	if !s.Enabled {
		rep.Disabled = true
		return rep, nil
	}
	if s.Endpoint == "" {
		rep.NotConfigured = true
		return rep, nil
	}
	if len(entries) == 0 {
		return rep, nil
	}
	if poster == nil {
		poster = DefaultPoster
	}
	payload := map[string]any{
		"kind":   "gedit-telemetry",
		"schema": 1,
		"events": entries,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return rep, err
	}
	if err := poster.Post(ctx, s.Endpoint, body); err != nil {
		return rep, err
	}
	if err := clearQueue(root); err != nil {
		return rep, err
	}
	rep.Sent = len(entries)
	rep.Queued = 0
	rep.Events = nil
	return rep, nil
}

// Summary returns the one-line privacy explanation shown in the UI: what is
// collected, where it goes, and how to turn it off. It takes the resolved
// settings so the wording matches the actual endpoint state.
func Summary(s Settings) string {
	where := "未配置上报端点：计数仅保存在本机库内，不会发送"
	if s.Endpoint != "" {
		where = "上报到 " + s.Endpoint
	}
	return "仅统计功能使用次数（不含文档内容、路径、标题）；" + where + "；可随时在隐私设置关闭。"
}

var queueMu sync.Mutex

func appendQueue(root string, entry Event) error {
	queueMu.Lock()
	defer queueMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(QueuePath(root)), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(QueuePath(root), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(append(data, '\n')); err != nil {
		return err
	}
	return nil
}

func readQueue(root string) ([]Event, error) {
	queueMu.Lock()
	defer queueMu.Unlock()
	data, err := os.ReadFile(QueuePath(root))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Event
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var e Event
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

func clearQueue(root string) error {
	queueMu.Lock()
	defer queueMu.Unlock()
	return os.Remove(QueuePath(root))
}
