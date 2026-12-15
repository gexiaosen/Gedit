// Package crash records panic reports for Gedit (Z02). A report always lands
// on disk under <library>/.gedit/crash/ so a crash leaves a local forensic
// trail. Uploading is opt-in: it happens only when the switch is on and an
// endpoint is configured; the default is local-only, and no network call is
// made without both.
//
// The package also provides the global recover hooks for the GUI main loop
// and the CLI entry point. After writing (and optionally uploading) a report
// the process exits with status 1, preserving the pre-existing failure
// semantics instead of swallowing the panic.
package crash

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gexiaosen/gedit/internal/appver"
	"github.com/gexiaosen/gedit/internal/safety"
)

var reportSeq uint64

// Settings is the persisted crash-report switch. It defaults to disabled:
// even when on, an empty Endpoint keeps reports local.
type Settings struct {
	Enabled  bool   `json:"enabled"`
	Endpoint string `json:"endpoint"`
}

const (
	// SettingsFile holds the crash switch beside the library.
	SettingsFile = ".gedit/crash.json"
	// Dir holds captured report files.
	Dir = ".gedit/crash"
)

// Report is one captured panic. It deliberately records the environment and
// stack only; no document content, path or title is attached.
type Report struct {
	ID      string `json:"id"`
	At      string `json:"at"`
	Version string `json:"version"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
	Source  string `json:"source"`
	Panic   string `json:"panic"`
	Stack   string `json:"stack"`
}

// Poster uploads one report. Tests inject a fake; production uses HTTPPoster.
type Poster interface {
	Post(ctx context.Context, endpoint string, body []byte) error
}

// HTTPPoster posts JSON to an endpoint.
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
		return fmt.Errorf("crash: endpoint returned status %d", resp.StatusCode)
	}
	return nil
}

// DefaultPoster is used when no poster is injected.
var DefaultPoster Poster = HTTPPoster{Client: http.DefaultClient}

// Path returns the settings file path for a library root.
func Path(root string) string { return filepath.Join(root, SettingsFile) }

// ReportDir returns the report directory for a library root.
func ReportDir(root string) string { return filepath.Join(root, Dir) }

// Load reads the crash switch; a missing or corrupt file defaults to off.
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

// Save persists the crash switch.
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

// Capture writes one panic report to the local report directory. It works
// regardless of the switch: the on-disk trail is the safety net; the switch
// only gates upload. source is "cli" or "gui".
func Capture(root, source, panicValue, stack string) (Report, error) {
	now := time.Now().UTC()
	seq := atomic.AddUint64(&reportSeq, 1)
	rep := Report{
		ID:      fmt.Sprintf("crash-%s-%d-%d.log", now.Format("20060102T150405.000000000"), os.Getpid(), seq),
		At:      now.Format(time.RFC3339),
		Version: appver.Version,
		OS:      runtime.GOOS,
		Arch:    runtime.GOARCH,
		Source:  source,
		Panic:   panicValue,
		Stack:   stack,
	}
	if err := os.MkdirAll(ReportDir(root), 0o755); err != nil {
		return rep, err
	}
	data, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return rep, err
	}
	data = append(data, '\n')
	path := filepath.Join(ReportDir(root), rep.ID)
	if err := safety.WriteFileAtomic(path, data); err != nil {
		return rep, err
	}
	return rep, nil
}

// Handle captures a panic and uploads it when the switch and endpoint allow.
// Upload failures are returned but do not erase the local report.
func Handle(root, source string, panicValue, stack string, poster Poster) (Report, error) {
	rep, err := Capture(root, source, panicValue, stack)
	if err != nil {
		return rep, err
	}
	s := Load(root)
	if !s.Enabled || s.Endpoint == "" {
		return rep, nil
	}
	if poster == nil {
		poster = DefaultPoster
	}
	body, err := json.Marshal(rep)
	if err != nil {
		return rep, err
	}
	if err := poster.Post(context.Background(), s.Endpoint, body); err != nil {
		return rep, fmt.Errorf("crash: 上传失败（本地报告保留）: %w", err)
	}
	return rep, nil
}

// RecoverCLI is the CLI defer hook: recover the panic, record and report it,
// then exit with status 1 like the pre-recover failure semantics.
func RecoverCLI(root string, poster Poster) {
	recovered(root, "cli", poster)
}

// RecoverGUI is the GUI defer hook: record the report, print a one-shot
// notice, then exit with status 1 instead of leaving a half-drawn window.
func RecoverGUI(root string, poster Poster) {
	recovered(root, "gui", poster)
}

func recovered(root, source string, poster Poster) {
	r := recover()
	if r == nil {
		return
	}
	stack := string(stackTrace())
	rep, err := Handle(root, source, fmt.Sprint(r), stack, poster)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gedit: 崩溃报告写入/上传: %v\n", err)
	}
	fmt.Fprintf(os.Stderr, "gedit: 已记录崩溃报告 %s（%s），即将退出\n", rep.ID, rep.At)
	os.Exit(1)
}

// List returns reports newest-first. Missing directory means an empty list.
func List(root string) ([]Report, error) {
	entries, err := os.ReadDir(ReportDir(root))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Report
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".log") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(ReportDir(root), e.Name()))
		if err != nil {
			continue
		}
		var rep Report
		if err := json.Unmarshal(data, &rep); err != nil {
			continue
		}
		out = append(out, rep)
	}
	// Newest first: IDs carry a sortable UTC timestamp prefix.
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].ID > out[i].ID {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out, nil
}

// Show reads one report by ID. The ID is constrained to a plain filename so
// it cannot escape the report directory.
func Show(root, id string) (Report, error) {
	id = strings.TrimSpace(id)
	if id == "" || strings.ContainsAny(id, `/\`) || strings.Contains(id, "..") {
		return Report{}, errors.New("crash: 非法报告 id")
	}
	data, err := os.ReadFile(filepath.Join(ReportDir(root), id))
	if err != nil {
		return Report{}, err
	}
	var rep Report
	if err := json.Unmarshal(data, &rep); err != nil {
		return Report{}, err
	}
	return rep, nil
}

// Clear deletes every captured report, leaving the switch untouched.
func Clear(root string) error {
	entries, err := os.ReadDir(ReportDir(root))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if err := os.Remove(filepath.Join(ReportDir(root), e.Name())); err != nil {
			return err
		}
	}
	return nil
}

func stackTrace() []byte {
	// Use a small buffer: panic stacks are short relative to an allocation.
	buf := make([]byte, 1<<16)
	n := runtime.Stack(buf, false)
	return buf[:n]
}
