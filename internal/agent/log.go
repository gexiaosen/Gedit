package agent

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// LogMaxSize rotates agent-log.jsonl once it reaches 1 MiB: the current file
// moves to agent-log.jsonl.1 and a fresh file starts.
const LogMaxSize = 1 << 20

// LogEntry is one recorded Agent run, persisted as one JSON line in
// <library>/.gedit/agent-log.jsonl.
type LogEntry struct {
	At      string            `json:"at"`
	Action  string            `json:"action"`
	Label   string            `json:"label"`
	Params  map[string]string `json:"params,omitempty"`
	Context map[string]string `json:"context,omitempty"`
	Applied bool              `json:"applied"`
	Status  string            `json:"status"`
	Result  string            `json:"result,omitempty"`
	Files   []string          `json:"files,omitempty"`
}

// LogPath returns the agent log path for a library root.
func LogPath(root string) string {
	return filepath.Join(root, ".gedit", "agent-log.jsonl")
}

// appendLog writes one entry, rotating the log before appending when it has
// reached the size cap. Writes are append-only and one line per entry, so a
// crash leaves either the old or the new line, never a half JSON object.
func (r *Runner) appendLog(e LogEntry) error {
	r.logMu.Lock()
	defer r.logMu.Unlock()

	path := LogPath(r.Root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if info, err := os.Stat(path); err == nil && info.Size() >= LogMaxSize {
		_ = os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := json.NewEncoder(f).Encode(e); err != nil {
		return err
	}
	return f.Sync()
}

// log records one Agent run. Dry-run plans do not reach here; only Apply
// calls log, so the panel history reflects executed actions.
func (r *Runner) log(p Plan, applied bool, status, result string, files []string) error {
	e := LogEntry{
		At:      now().Format(time.RFC3339),
		Action:  p.Action,
		Label:   p.Label,
		Params:  marshalParams(p.Params),
		Context: marshalParams(p.Context),
		Applied: applied,
		Status:  status,
		Result:  truncate(result, 500),
		Files:   files,
	}
	return r.appendLog(e)
}

// LoadLog reads the history newest-first. A missing log returns an empty
// slice; unreadable or corrupt trailing lines are skipped rather than failing
// the panel.
func (r *Runner) LoadLog() ([]LogEntry, error) {
	data, err := os.ReadFile(LogPath(r.Root))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []LogEntry
	dec := json.NewDecoder(bytes.NewReader(data))
	for dec.More() {
		var e LogEntry
		if err := dec.Decode(&e); err != nil {
			break
		}
		entries = append(entries, e)
	}
	for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
		entries[i], entries[j] = entries[j], entries[i]
	}
	return entries, nil
}
