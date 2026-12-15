// Package recent persists the documents opened most recently, across every
// library. Unlike the per-library session file, this list belongs to the
// editor: it records the library root and the library-relative path side by
// side, so an entry still resolves after the user switches between libraries.
// The package is pure Go and must not import MyGo.
package recent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/safety"
)

// Cap is the maximum number of entries kept. Quiet keeps 20; the same
// window keeps the palette's first screen useful without scrolling.
const Cap = 20

// Entry is one recently opened document. Library is the absolute library
// root; Path is the path relative to that root; OpenedAt is when the
// document was last opened, newest first in the list.
type Entry struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Library  string    `json:"library"`
	Path     string    `json:"path"`
	OpenedAt time.Time `json:"openedAt"`
}

// AbsPath resolves the entry's document path against its library root.
func (e Entry) AbsPath() string {
	return filepath.Join(e.Library, filepath.FromSlash(e.Path))
}

// Store is the persisted recent list, newest first.
type Store struct {
	Entries []Entry `json:"entries"`
}

// Key returns the stable identity of a document inside a library: the
// cleaned root plus the slash-relative path.
func Key(library, rel string) string {
	return filepath.Clean(library) + "|" + filepath.ToSlash(strings.TrimSpace(rel))
}

// DefaultPath resolves the editor-wide recent file:
// $XDG_CONFIG_HOME/gedit/recent.json (or ~/.config/gedit/...), with
// ~/.gedit/recent.json as the fallback when the config dir is unavailable.
// GEDIT_RECENT_FILE overrides the path for tests and scripting.
func DefaultPath() string {
	if env := strings.TrimSpace(os.Getenv("GEDIT_RECENT_FILE")); env != "" {
		return env
	}
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		return filepath.Join(dir, "gedit", "recent.json")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".gedit", "recent.json")
}

// Load reads the recent list. A missing file returns an empty Store; a
// corrupt file or an entry missing both library and path falls back to an
// empty cleaned list instead of failing the editor.
func Load(path string) Store {
	data, err := os.ReadFile(path)
	if err != nil {
		return Store{Entries: []Entry{}}
	}
	var raw Store
	if err := json.Unmarshal(data, &raw); err != nil {
		return Store{Entries: []Entry{}}
	}
	out := Store{Entries: make([]Entry, 0, Cap)}
	seen := map[string]bool{}
	for _, e := range raw.Entries {
		e.Library = filepath.Clean(e.Library)
		e.Path = filepath.ToSlash(strings.TrimSpace(e.Path))
		e.ID = Key(e.Library, e.Path)
		if e.Library == "" || e.Path == "" || seen[e.ID] {
			continue
		}
		if e.OpenedAt.IsZero() {
			e.OpenedAt = time.Now()
		}
		seen[e.ID] = true
		out.Entries = append(out.Entries, e)
	}
	sortNewestFirst(out.Entries)
	if len(out.Entries) > Cap {
		out.Entries = out.Entries[:Cap]
	}
	return out
}

// Add records title/library/rel as the most recently opened document. An
// existing entry moves to the front and keeps its newer title; duplicates
// collapse to one entry. The list never exceeds Cap.
func (s *Store) Add(title, library, rel string, now time.Time) {
	library = filepath.Clean(strings.TrimSpace(library))
	rel = filepath.ToSlash(strings.TrimSpace(rel))
	if library == "" || rel == "" {
		return
	}
	key := Key(library, rel)
	if title = strings.TrimSpace(title); title == "" {
		title = filepath.Base(rel)
	}
	if now.IsZero() {
		now = time.Now()
	}
	out := make([]Entry, 0, Cap+1)
	out = append(out, Entry{ID: key, Title: title, Library: library, Path: rel, OpenedAt: now})
	for _, e := range s.Entries {
		if e.ID != key && len(out) < Cap {
			out = append(out, e)
		}
	}
	s.Entries = out
}

// Save writes the store through a temporary file followed by an atomic
// rename, so a crash never leaves a half-written recent list.
func Save(path string, s Store) error {
	if s.Entries == nil {
		s.Entries = []Entry{}
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return safety.WriteFileAtomic(path, data)
}

// RelativeTime renders t relative to now as a short Chinese label:
// 刚刚, N 分钟前, N 小时前, N 天前, or the local date when older than a week.
func RelativeTime(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmtInt(d.Minutes()) + " 分钟前"
	case d < 24*time.Hour:
		return fmtInt(d.Hours()) + " 小时前"
	case d < 7*24*time.Hour:
		return fmtInt(d.Hours()/24) + " 天前"
	default:
		return t.Local().Format("2006-01-02")
	}
}

func fmtInt(v float64) string {
	n := int64(v + 0.5)
	if n < 1 {
		n = 1
	}
	return itoa(n)
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func sortNewestFirst(es []Entry) {
	for i := 1; i < len(es); i++ {
		for j := i; j > 0 && es[j].OpenedAt.After(es[j-1].OpenedAt); j-- {
			es[j], es[j-1] = es[j-1], es[j]
		}
	}
}
