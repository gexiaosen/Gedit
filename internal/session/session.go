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

// State is what Save writes and Load reads: the open tabs and the path of
// the active one.
type State struct {
	Tabs   []Tab  `json:"tabs"`
	Active string `json:"active"`
	// Recent lists the documents opened most recently, newest first, by
	// absolute path. It feeds the palette's first screen; a path that no
	// longer exists is dropped on load rather than blocking the rest.
	Recent []string `json:"recent,omitempty"`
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

// Validate drops tabs whose path no longer exists, and falls back to the
// first remaining tab when the active path is missing or invalid. The
// exists check is supplied by the caller so this package stays independent
// of the library scanner.
func (st State) Validate(exists func(string) bool) State {
	kept := make([]Tab, 0, len(st.Tabs))
	activeKept := false
	for _, t := range st.Tabs {
		if t.Path == "" || !exists(t.Path) {
			continue
		}
		kept = append(kept, t)
		if t.Path == st.Active {
			activeKept = true
		}
	}
	active := st.Active
	if !activeKept {
		active = ""
		if len(kept) > 0 {
			active = kept[0].Path
		}
	}
	recent := make([]string, 0, len(st.Recent))
	seen := map[string]bool{}
	for _, p := range st.Recent {
		if p == "" || seen[p] || !exists(p) {
			continue
		}
		seen[p] = true
		recent = append(recent, p)
	}
	return State{Tabs: kept, Active: active, Recent: recent}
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
