// Package pins persists the document pins of one library: the pinned notes
// show up in a separate group at the top of the sidebar. The data lives in
// <library>/.gedit/pins.json as paths relative to the library root, so a
// moved or deleted document can be dropped cleanly on the next launch.
// The package is pure Go and must not import MyGo.
package pins

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Entry is one pinned document. Rel uses slash separators relative to the
// library root; At is the pin time in nanoseconds since the Unix epoch.
type Entry struct {
	Rel string `json:"rel"`
	At  int64  `json:"at"`
}

// State is the whole pin list as written to disk.
type State struct {
	Pins []Entry `json:"pins"`
}

// Dir returns the per-library metadata directory.
func Dir(root string) string { return filepath.Join(root, ".gedit") }

// Path returns the pins file for a library root.
func Path(root string) string { return filepath.Join(Dir(root), "pins.json") }

// Load reads the pins file. A missing file returns an empty State; corrupt
// JSON or an unreadable file falls back to an empty State instead of failing.
func Load(root string) State {
	data, err := os.ReadFile(Path(root))
	if err != nil {
		return State{Pins: []Entry{}}
	}
	var raw State
	if err := json.Unmarshal(data, &raw); err != nil {
		return State{Pins: []Entry{}}
	}
	return normalize(raw)
}

// Validate drops entries whose document no longer exists. exists reports
// whether a relative path is still inside the library; the check is supplied
// by the caller so this package stays independent of the scanner.
func (s State) Validate(exists func(rel string) bool) State {
	out := State{Pins: []Entry{}}
	for _, e := range s.Pins {
		if exists(e.Rel) {
			out.Pins = append(out.Pins, e)
		}
	}
	return out
}

// Ordered returns the entries oldest pinned first, stable on ties.
func (s State) Ordered() []Entry {
	out := make([]Entry, len(s.Pins))
	copy(out, s.Pins)
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out
}

// Has reports whether rel is pinned.
func (s State) Has(rel string) bool {
	for _, e := range s.Pins {
		if e.Rel == rel {
			return true
		}
	}
	return false
}

// Save writes the pins atomically: a temporary file in the metadata directory
// is written, synced and renamed over the old file. Entries are cleaned first.
func Save(root string, s State) error {
	s = normalize(s)
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := Dir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "pins.json.tmp-*")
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
	return os.Rename(name, Path(root))
}

// Toggle flips rel's pinned state and persists the new state atomically. It
// returns the resulting State. An unreadable or corrupt existing file is
// treated as empty, so toggling never fails just because the old pins were
// damaged.
func Toggle(root, rel string, now time.Time) (State, error) {
	rel = filepath.ToSlash(filepath.Clean(strings.TrimSpace(rel)))
	st := Load(root)
	next := State{Pins: []Entry{}}
	found := false
	for _, e := range st.Pins {
		if e.Rel == rel {
			found = true
			continue
		}
		next.Pins = append(next.Pins, e)
	}
	if !found {
		next.Pins = append(next.Pins, Entry{Rel: rel, At: now.UnixNano()})
	}
	if err := Save(root, next); err != nil {
		return State{}, err
	}
	return next, nil
}

// RenameRel rewrites an entry's relative path after a move or rename. The
// pin time and order are preserved; a document that was not pinned is left
// alone. The cleaned State is returned, with the save error reported
// separately.
func RenameRel(root, oldRel, newRel string) (State, error) {
	oldRel = filepath.ToSlash(filepath.Clean(oldRel))
	newRel = filepath.ToSlash(filepath.Clean(newRel))
	st := Load(root)
	next := State{Pins: []Entry{}}
	for _, e := range st.Pins {
		if e.Rel == oldRel {
			e.Rel = newRel
		}
		next.Pins = append(next.Pins, e)
	}
	if err := Save(root, next); err != nil {
		return State{}, err
	}
	return next, nil
}

// MoveRel relocates a pinned entry between two libraries: the source root
// drops oldRel and the destination root gains newRel with the original pin
// time and order. A document that was not pinned leaves both records alone;
// the returned bool reports whether a pin actually moved. When both roots
// are the same library this is a plain rel rewrite.
func MoveRel(srcRoot, oldRel, dstRoot, newRel string) (bool, error) {
	oldRel = filepath.ToSlash(filepath.Clean(strings.TrimSpace(oldRel)))
	newRel = filepath.ToSlash(filepath.Clean(strings.TrimSpace(newRel)))
	if oldRel == "" || newRel == "" {
		return false, nil
	}
	srcSt := Load(srcRoot)
	var at int64
	found := false
	nextSrc := State{Pins: []Entry{}}
	for _, e := range srcSt.Pins {
		if e.Rel == oldRel {
			found = true
			at = e.At
			continue
		}
		nextSrc.Pins = append(nextSrc.Pins, e)
	}
	if !found {
		return false, nil
	}
	if err := Save(srcRoot, nextSrc); err != nil {
		return false, err
	}
	dstSt := Load(dstRoot)
	nextDst := State{Pins: []Entry{}}
	for _, e := range dstSt.Pins {
		if e.Rel != newRel {
			nextDst.Pins = append(nextDst.Pins, e)
		}
	}
	nextDst.Pins = append(nextDst.Pins, Entry{Rel: newRel, At: at})
	if err := Save(dstRoot, nextDst); err != nil {
		return false, err
	}
	return true, nil
}

// normalize cleans paths, drops empty or parent-escaping entries, and removes
// duplicates, keeping the first occurrence.
func normalize(s State) State {
	out := State{Pins: []Entry{}}
	seen := map[string]bool{}
	for _, e := range s.Pins {
		rel := filepath.ToSlash(filepath.Clean(strings.TrimSpace(e.Rel)))
		if rel == "." || rel == ".." || rel == "" || strings.HasPrefix(rel, "../") {
			continue
		}
		if seen[rel] {
			continue
		}
		seen[rel] = true
		at := e.At
		if at <= 0 {
			at = 1
		}
		out.Pins = append(out.Pins, Entry{Rel: rel, At: at})
	}
	return out
}
