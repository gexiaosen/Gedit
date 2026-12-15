// Package keymap is the shared command registry and persisted shortcut map
// for Gedit. The command palette and the shortcut sheet read the same
// registry, so every listed command has one canonical ID, one default
// binding and one current binding. The package is pure Go: it must not
// import MyGo, and a corrupt or missing keymap file falls back to defaults.
package keymap

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Binding is one shortcut: the modifier tokens in Mods ("Cmd", "Shift",
// "Ctrl", "Alt") and the main Key ("P", "Slash", "Backslash", ...). An empty
// Key means the command is intentionally cleared.
type Binding struct {
	Mods []string `json:"mods"`
	Key  string   `json:"key"`
}

// Empty reports whether the binding binds no key at all (default-cleared).
func (b Binding) Empty() bool { return strings.TrimSpace(b.Key) == "" }

// Canonical returns the binding with modifier order and key casing
// normalized, so two representations of the same shortcut compare equal.
func (b Binding) Canonical() Binding {
	modSet := map[string]bool{}
	order := []string{}
	for _, m := range b.Mods {
		m = strings.Title(strings.ToLower(strings.TrimSpace(m)))
		switch m {
		case "Cmd", "Shift", "Ctrl", "Alt":
			if !modSet[m] {
				modSet[m] = true
				order = append(order, m)
			}
		}
	}
	sort.Strings(order)
	key := strings.TrimSpace(b.Key)
	if len(key) == 1 {
		key = strings.ToUpper(key)
	}
	return Binding{Mods: order, Key: key}
}

// Equal reports whether two bindings are the same shortcut after
// normalization; two empty bindings are equal.
func (b Binding) Equal(other Binding) bool {
	x, y := b.Canonical(), other.Canonical()
	if x.Empty() && y.Empty() {
		return true
	}
	if x.Empty() || y.Empty() {
		return false
	}
	if x.Key != y.Key || len(x.Mods) != len(y.Mods) {
		return false
	}
	for i, m := range x.Mods {
		if m != y.Mods[i] {
			return false
		}
	}
	return true
}

// Command is one registry entry. Title is resolved through i18n by the UI; the
// registry keeps the stable ID and category only.
type Command struct {
	ID       string
	Category string
	Default  Binding
}

// DefaultCommands returns the built-in registry. IDs match the command
// palette's "cmd:" prefix without the prefix, so the two share one source.
func DefaultCommands() []Command {
	return []Command{
		{ID: "quick", Category: "general", Default: Binding{Mods: []string{"Cmd"}, Key: "P"}},
		{ID: "commands", Category: "general", Default: Binding{Mods: []string{"Cmd"}, Key: "K"}},
		{ID: "shortcuts", Category: "general", Default: Binding{Mods: []string{"Cmd"}, Key: "Slash"}},
		{ID: "find", Category: "editing", Default: Binding{Mods: []string{"Cmd"}, Key: "F"}},
		{ID: "save", Category: "editing", Default: Binding{Mods: []string{"Cmd"}, Key: "S"}},
		{ID: "newwindow", Category: "window", Default: Binding{Mods: []string{"Cmd"}, Key: "N"}},
		{ID: "quicknote", Category: "window", Default: Binding{Mods: []string{"Cmd", "Shift"}, Key: "N"}},
		{ID: "split", Category: "view", Default: Binding{Mods: []string{"Cmd"}, Key: "Backslash"}},
		{ID: "gallery", Category: "view", Default: Binding{Mods: []string{"Cmd", "Shift"}, Key: "G"}},
	}
}

// Store keeps the registry and the per-command overrides. A nil *Binding means
// the command was explicitly cleared; a missing entry follows Default.
type Store struct {
	commands  []Command
	byID      map[string]Command
	overrides map[string]*Binding
	path      string
}

// Path returns the persisted keymap beside the preferences:
// <library>/.gedit/keymap.json.
func Path(root string) string { return filepath.Join(root, ".gedit", "keymap.json") }

// New loads the persisted overrides for root and falls back to the defaults
// when the file is missing or corrupt.
func New(root string) *Store {
	s := &Store{
		commands:  DefaultCommands(),
		byID:      map[string]Command{},
		overrides: map[string]*Binding{},
		path:      Path(root),
	}
	for _, c := range s.commands {
		s.byID[c.ID] = c
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return s
	}
	var raw struct {
		Bindings map[string]*Binding `json:"bindings"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return s
	}
	for id, b := range raw.Bindings {
		if _, ok := s.byID[id]; !ok {
			continue
		}
		if b == nil {
			s.overrides[id] = nil
			continue
		}
		canon := b.Canonical()
		if !canon.Empty() {
			s.overrides[id] = &canon
		}
	}
	return s
}

// Commands returns the registry entries in default order.
func (s *Store) Commands() []Command { return s.commands }

// Known reports whether id is a registry command.
func (s *Store) Known(id string) bool { _, ok := s.byID[id]; return ok }

// Binding returns the current effective binding for id: the override, the
// cleared marker, or the default.
func (s *Store) Binding(id string) Binding {
	if ov, ok := s.overrides[id]; ok {
		if ov == nil {
			return Binding{}
		}
		return *ov
	}
	if c, ok := s.byID[id]; ok {
		return c.Default
	}
	return Binding{}
}

// IsDefault reports whether id still follows its factory binding.
func (s *Store) IsDefault(id string) bool {
	_, ok := s.overrides[id]
	return !ok
}

// SetBinding assigns id a new shortcut. An unknown command, or an empty key,
// is rejected; the conflict check is the caller's job (Conflict) so the UI
// can warn before saving.
func (s *Store) SetBinding(id string, b Binding) error {
	if _, ok := s.byID[id]; !ok {
		return fmt.Errorf("unknown command: %q", id)
	}
	canon := b.Canonical()
	if canon.Empty() {
		return fmt.Errorf("empty shortcut")
	}
	s.overrides[id] = &canon
	return nil
}

// Clear removes id's binding, persisting the cleared state separately from
// the default.
func (s *Store) Clear(id string) error {
	if _, ok := s.byID[id]; !ok {
		return fmt.Errorf("unknown command: %q", id)
	}
	s.overrides[id] = nil
	return nil
}

// Reset restores one command to its default; ResetAll clears every override.
func (s *Store) Reset(id string) error {
	if _, ok := s.byID[id]; !ok {
		return fmt.Errorf("unknown command: %q", id)
	}
	delete(s.overrides, id)
	return nil
}

// ResetAll drops every override and cleared binding.
func (s *Store) ResetAll() { s.overrides = map[string]*Binding{} }

// Conflict returns another command already bound to b, excluding excludeID
// (the command being edited). The second result is false when b is free.
func (s *Store) Conflict(excludeID string, b Binding) (string, bool) {
	canon := b.Canonical()
	if canon.Empty() {
		return "", false
	}
	for _, c := range s.commands {
		if c.ID == excludeID {
			continue
		}
		if s.Binding(c.ID).Equal(canon) {
			return c.ID, true
		}
	}
	return "", false
}

// Match returns the command ID whose effective binding equals b, if any.
func (s *Store) Match(b Binding) string {
	canon := b.Canonical()
	if canon.Empty() {
		return ""
	}
	for _, c := range s.commands {
		if s.Binding(c.ID).Equal(canon) {
			return c.ID
		}
	}
	return ""
}

// Save writes the overrides atomically: a temporary file in the preferences
// directory is synced and renamed over the old keymap, so a crash mid-write
// cannot leave a truncated file.
func (s *Store) Save() error {
	raw := struct {
		Bindings map[string]*Binding `json:"bindings"`
	}{Bindings: s.overrides}
	data, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".keymap.json.tmp-*")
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
