// Package fontprefs persists the per-library font favorites and recently used
// families beside the preferences: <library>/.gedit/fonts.json. The store is
// pure Go; a corrupt or missing file falls back to empty lists.
package fontprefs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// RecentCap bounds the recently used font list, matching the emoji recent
// list.
const RecentCap = 8

// Store keeps the curated-independent font memory: families the user starred,
// and the most recently chosen families, newest first.
type Store struct {
	Favorites []string `json:"favorites"`
	Recent    []string `json:"recent"`
	path      string
}

// Path returns the persisted font preferences file for a library root.
func Path(root string) string { return filepath.Join(root, ".gedit", "fonts.json") }

// New loads the store, falling back to empty lists when the file is missing
// or corrupt.
func New(root string) *Store {
	s := &Store{path: Path(root)}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return s
	}
	var raw Store
	if err := json.Unmarshal(data, &raw); err != nil {
		return s
	}
	for _, f := range raw.Favorites {
		if n, ok := normalize(f); ok {
			s.Favorites = append(s.Favorites, n)
		}
	}
	for _, f := range raw.Recent {
		if n, ok := normalize(f); ok {
			s.Recent = append(s.Recent, n)
		}
	}
	s.trim()
	return s
}

// AddFavorite stars a family; RemoveFavorite unstars it. Unknown or unsafe
// names are rejected by normalize.
func (s *Store) AddFavorite(family string) bool {
	n, ok := normalize(family)
	if !ok {
		return false
	}
	for _, f := range s.Favorites {
		if f == n {
			return false
		}
	}
	s.Favorites = append(s.Favorites, n)
	return true
}

// RemoveFavorite unstars a family; reports whether it was starred.
func (s *Store) RemoveFavorite(family string) bool {
	n, ok := normalize(family)
	if !ok {
		return false
	}
	out := s.Favorites[:0]
	removed := false
	for _, f := range s.Favorites {
		if f == n {
			removed = true
			continue
		}
		out = append(out, f)
	}
	s.Favorites = out
	return removed
}

// IsFavorite reports whether the family is starred.
func (s *Store) IsFavorite(family string) bool {
	n, ok := normalize(family)
	if !ok {
		return false
	}
	for _, f := range s.Favorites {
		if f == n {
			return true
		}
	}
	return false
}

// NoteRecent moves family to the front of the recent list and caps it.
func (s *Store) NoteRecent(family string) {
	n, ok := normalize(family)
	if !ok {
		return
	}
	out := make([]string, 0, RecentCap)
	out = append(out, n)
	for _, r := range s.Recent {
		if r != n && len(out) < RecentCap {
			out = append(out, r)
		}
	}
	s.Recent = out
}

// Save writes the store atomically.
func (s *Store) Save() error {
	s.trim()
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".fonts.json.tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	_ = tmp.Chmod(0o644)
	_ = tmp.Sync()
	tmp.Close()
	return os.Rename(name, s.path)
}

func (s *Store) trim() {
	if len(s.Recent) > RecentCap {
		s.Recent = s.Recent[:RecentCap]
	}
	seen := map[string]bool{}
	out := s.Favorites[:0]
	for _, f := range s.Favorites {
		if !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	s.Favorites = out
}

// normalize keeps a family only when it is short, printable and cannot name a
// path or escape the preferences directory.
func normalize(family string) (string, bool) {
	family = strings.TrimSpace(family)
	if family == "" || len([]rune(family)) > 80 || strings.ContainsAny(family, `/\{};`) {
		return "", false
	}
	return family, true
}
