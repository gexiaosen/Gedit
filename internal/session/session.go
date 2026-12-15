// Package session persists the open tabs and active document of one Quiet
// library, and keeps the forward/back navigation history for the editor.
package session

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// historyCap is the maximum number of entries kept in the navigation
// history. Older entries are dropped when a Visit pushes past it.
const historyCap = 50

// Tab is one open document in the session. Path is the document's absolute
// path as the library scanner reports it.
type Tab struct {
	Path   string `json:"path"`
	Pinned bool   `json:"pinned"`
}

// PaneRecord is the persisted open state of one pane: its tabs, the active
// document and the recent list. The split pane and every secondary window
// keep their own record, so closing and reopening a window restores where
// each pane was.
type PaneRecord struct {
	Tabs   []Tab    `json:"tabs"`
	Active string   `json:"active"`
	Recent []string `json:"recent,omitempty"`
}

// WindowRecord persists one top-level window: its main pane, and when the
// window shows a split, the second pane plus the split layout (direction
// and the first pane's share, 1..99 percent).
type WindowRecord struct {
	Main          PaneRecord `json:"main"`
	Split         PaneRecord `json:"split,omitempty"`
	SplitOn       bool       `json:"splitOn,omitempty"`
	SplitVertical bool       `json:"splitVertical,omitempty"`
	SplitRatio    float32    `json:"splitRatio,omitempty"`

	// ID keeps the secondary window's StateKey stable across restarts, and
	// X/Y/Width/Height restore its position and size when the session reloads.
	ID     int `json:"id,omitempty"`
	X      int `json:"x,omitempty"`
	Y      int `json:"y,omitempty"`
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
}

// State is what Save writes and Load reads: the open tabs and the path of
// the active one.
//
// Windows is the per-window record list. Older builds persisted only the
// legacy Tabs, Active and Recent fields; Normalize maps that single-window
// format onto Windows[0] so a new build opens an old session and vice
// versa.
type State struct {
	Tabs    []Tab          `json:"tabs"`
	Active  string         `json:"active"`
	Recent  []string       `json:"recent,omitempty"`
	Windows []WindowRecord `json:"windows,omitempty"`
}

// Normalize returns the window records the session holds, mapping the legacy
// single-window fields onto the first record when Windows is empty. An empty
// session normalizes to one empty record.
func (st State) Normalize() []WindowRecord {
	if len(st.Windows) > 0 {
		return st.Windows
	}
	return []WindowRecord{{Main: PaneRecord{
		Tabs:   st.Tabs,
		Active: st.Active,
		Recent: st.Recent,
	}}}
}

// validatePane drops tabs whose path no longer exists, falls back to the
// first remaining tab when the active path is missing, and cleans the recent
// list. The exists check is supplied by the caller so this package stays
// independent of the library scanner.
func validatePane(p PaneRecord, exists func(string) bool) PaneRecord {
	kept := make([]Tab, 0, len(p.Tabs))
	activeKept := false
	for _, t := range p.Tabs {
		if t.Path == "" || !exists(t.Path) {
			continue
		}
		kept = append(kept, t)
		if t.Path == p.Active {
			activeKept = true
		}
	}
	active := p.Active
	if !activeKept {
		active = ""
		if len(kept) > 0 {
			active = kept[0].Path
		}
	}
	recent := make([]string, 0, len(p.Recent))
	seen := map[string]bool{}
	for _, r := range p.Recent {
		if r == "" || seen[r] || !exists(r) {
			continue
		}
		seen[r] = true
		recent = append(recent, r)
	}
	return PaneRecord{Tabs: kept, Active: active, Recent: recent}
}

// Ordered returns the tabs for display: pinned tabs first, then unpinned
// tabs, with the insertion order preserved inside each group.
func (st State) Ordered() []Tab {
	out := make([]Tab, 0, len(st.Tabs))
	for _, t := range st.Tabs {
		if t.Pinned {
			out = append(out, t)
		}
	}
	for _, t := range st.Tabs {
		if !t.Pinned {
			out = append(out, t)
		}
	}
	return out
}

// Validate drops tabs whose path no longer exists in every persisted pane,
// falls back to the first remaining tab when an active path is missing, and
// drops a split whose second pane lost all of its tabs. The exists check is
// supplied by the caller so this package stays independent of the library
// scanner. The returned State also mirrors record 0 back onto the legacy
// fields for older readers.
func (st State) Validate(exists func(string) bool) State {
	recs := st.Normalize()
	out := make([]WindowRecord, 0, len(recs))
	for _, r := range recs {
		r.Main = validatePane(r.Main, exists)
		r.Split = validatePane(r.Split, exists)
		if r.SplitOn && len(r.Split.Tabs) == 0 {
			r.SplitOn = false
		}
		if r.SplitRatio <= 0 || r.SplitRatio > 100 {
			r.SplitRatio = 50
		}
		out = append(out, r)
	}
	if len(out) == 0 {
		out = []WindowRecord{{}}
	}
	first := out[0].Main
	return State{
		Tabs:    first.Tabs,
		Active:  first.Active,
		Recent:  first.Recent,
		Windows: out,
	}
}

// sessionPath resolves the session file under the library root, creating
// the hidden directory on the way.
func sessionDir(root string) string {
	return filepath.Join(root, ".gedit")
}

// Save writes st to <root>/.gedit/session.json. The directory is created
// when missing, and the file is written through a temporary file followed
// by an atomic rename so a crash never leaves a half-written session.
func Save(root string, st State) error {
	dir := sessionDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if st.Tabs == nil {
		st.Tabs = []Tab{}
	}
	for i := range st.Windows {
		if st.Windows[i].Main.Tabs == nil {
			st.Windows[i].Main.Tabs = []Tab{}
		}
		if st.Windows[i].Split.Tabs == nil {
			st.Windows[i].Split.Tabs = []Tab{}
		}
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	f, err := os.CreateTemp(dir, "session.json.*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)

	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "session.json"))
}

// Load reads the session file under root. A missing file returns the zero
// State and a nil error; a corrupt file returns the zero State and an error
// without panicking.
func Load(root string) (State, error) {
	data, err := os.ReadFile(filepath.Join(sessionDir(root), "session.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return State{}, nil
		}
		return State{}, err
	}
	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return State{}, err
	}
	return st, nil
}

// History keeps the forward/back stack of visited document paths.
type History struct {
	entries []string
	index   int
}

// NewHistory returns an empty navigation history.
func NewHistory() *History {
	return &History{}
}

// Visit records path as the current location. Visiting the path already
// shown does not push another entry. Visiting after a Back drops the
// forward entries; the history never exceeds historyCap entries.
func (h *History) Visit(path string) {
	if path == "" || path == h.Current() {
		return
	}
	keep := h.index + 1
	if keep > len(h.entries) {
		keep = len(h.entries)
	}
	h.entries = append(h.entries[:keep], path)
	if extra := len(h.entries) - historyCap; extra > 0 {
		h.entries = h.entries[extra:]
		h.index -= extra
	}
	h.index = len(h.entries) - 1
}

// Back moves to the previous entry and returns it. It reports false when
// there is nothing to go back to.
func (h *History) Back() (string, bool) {
	if h.index <= 0 {
		return "", false
	}
	h.index--
	return h.entries[h.index], true
}

// Forward moves to the next entry and returns it. It reports false when
// there is nothing to go forward to.
func (h *History) Forward() (string, bool) {
	if h.index >= len(h.entries)-1 {
		return "", false
	}
	h.index++
	return h.entries[h.index], true
}

// Current returns the path of the entry the viewer is showing, or ""
// when the history is empty.
func (h *History) Current() string {
	if h.index < 0 || h.index >= len(h.entries) {
		return ""
	}
	return h.entries[h.index]
}

// CanBack reports whether Back would move to an entry.
func (h *History) CanBack() bool { return h.index > 0 }

// CanForward reports whether Forward would move to an entry.
func (h *History) CanForward() bool { return h.index < len(h.entries)-1 }
