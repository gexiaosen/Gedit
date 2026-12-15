// Package libraryroots persists the list of recently opened document
// libraries shown in the sidebar library selector. The file lives outside
// any library because it belongs to the editor, not to a note; the package
// is pure Go and must not import MyGo.
package libraryroots

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Root is one entry in the recent-libraries list. Path is the absolute
// library directory; Name is an optional custom label; Pinned marks a
// favorite library that sorts ahead of the rest.
type Root struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	Pinned  bool   `json:"pinned"`
	Mounted bool   `json:"mounted,omitempty"`
}

// State is the whole list as written to disk.
type State struct {
	Roots []Root `json:"roots"`
}

// DefaultPath resolves the editor-wide config file:
// $XDG_CONFIG_HOME/gedit/library-roots.json (or ~/.config/gedit/...), with
// ~/.gedit/library-roots.json as the fallback when the config dir is
// unavailable.
func DefaultPath() string {
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		return filepath.Join(dir, "gedit", "library-roots.json")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".gedit", "library-roots.json")
}

// Load reads the list. A missing file returns an empty State; corrupt JSON,
// an unreadable file, or a malformed entry falls back to a cleaned State
// instead of failing the editor.
func Load(path string) State {
	data, err := os.ReadFile(path)
	if err != nil {
		return State{Roots: []Root{}}
	}
	var raw State
	if err := json.Unmarshal(data, &raw); err != nil {
		return State{Roots: []Root{}}
	}
	return normalize(raw)
}

// Add registers root as the most recently used library. An existing entry
// keeps its pinned flag and custom name; duplicates collapse to one entry.
// The returned State is ready to save.
func Add(s State, root, name string) State {
	root = filepath.Clean(strings.TrimSpace(root))
	name = strings.TrimSpace(name)
	out := State{Roots: []Root{}}
	var kept *Root
	for _, r := range s.Roots {
		if strings.EqualFold(r.Path, root) {
			rr := r
			kept = &rr
			continue
		}
		out.Roots = append(out.Roots, r)
	}
	entry := Root{Path: root, Name: name, Pinned: false}
	if kept != nil {
		entry.Pinned = kept.Pinned
		if entry.Name == "" {
			entry.Name = kept.Name
		}
	}
	out.Roots = append([]Root{entry}, out.Roots...)
	return normalize(out)
}

// TogglePinned flips the favorite marker of the entry matching root and
// returns the cleaned State. An unknown root is added unpinned.
func TogglePinned(s State, root string) State {
	root = filepath.Clean(strings.TrimSpace(root))
	out := State{Roots: []Root{}}
	found := false
	for _, r := range s.Roots {
		if strings.EqualFold(r.Path, root) {
			r.Pinned = !r.Pinned
			found = true
		}
		out.Roots = append(out.Roots, r)
	}
	if !found {
		out.Roots = append(out.Roots, Root{Path: root})
	}
	return normalize(out)
}

// Display returns the label for r: its custom name when set, otherwise the
// base directory name.
func Display(r Root) string {
	if r.Name != "" {
		return r.Name
	}
	return filepath.Base(r.Path)
}

// Save writes the list atomically: a temporary file in the config directory
// is written, synced and renamed over the old file, so a crash mid-write
// cannot leave a truncated list. Entries are cleaned before writing.
func Save(path string, s State) error {
	s = normalize(s)
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "library-roots.json.tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	_ = tmp.Chmod(0o644)
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// normalize drops empty and duplicate entries, cleans paths and names, and
// sorts pinned favorites ahead of the rest while preserving the stored
// most-recently-used order inside each group.
func normalize(s State) State {
	out := State{Roots: []Root{}}
	seen := map[string]bool{}
	for _, r := range s.Roots {
		p := filepath.Clean(strings.TrimSpace(r.Path))
		if p == "." || p == "/" || p == "" {
			continue
		}
		key := strings.ToLower(p)
		if seen[key] {
			continue
		}
		seen[key] = true
		out.Roots = append(out.Roots, Root{
			Path:    p,
			Name:    strings.TrimSpace(r.Name),
			Pinned:  r.Pinned,
			Mounted: r.Mounted,
		})
	}
	sort.SliceStable(out.Roots, func(i, j int) bool {
		return out.Roots[i].Pinned && !out.Roots[j].Pinned
	})
	return out
}
