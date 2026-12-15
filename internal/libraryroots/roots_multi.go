package libraryroots

import (
	"path/filepath"
	"strings"
)

// Mount registers an external folder as a top-level sidebar root. An existing
// entry keeps its pinned flag, custom name and position; a new entry is
// appended at the end so the user's mounted order survives a restart. The
// legacy recent-libraries list reads into the same State, so an old single
// library configuration shows up as exactly one mounted root.
func Mount(s State, root, name string) State {
	root = filepath.Clean(strings.TrimSpace(root))
	name = strings.TrimSpace(name)
	if root == "" || root == "." || root == "/" {
		return s
	}
	out := State{Roots: []Root{}}
	found := false
	for _, r := range s.Roots {
		if strings.EqualFold(r.Path, root) {
			r.Name = firstNonEmpty(name, r.Name)
			r.Mounted = true
			out.Roots = append(out.Roots, r)
			found = true
			continue
		}
		out.Roots = append(out.Roots, r)
	}
	if !found {
		out.Roots = append(out.Roots, Root{Path: root, Name: name, Mounted: true})
	}
	return normalize(out)
}

// Unmount removes one mounted root. Unmounting the only entry leaves an
// empty State; the editor itself keeps working on the directory it was
// started from.
func Unmount(s State, root string) State {
	root = filepath.Clean(strings.TrimSpace(root))
	out := State{Roots: []Root{}}
	for _, r := range s.Roots {
		if strings.EqualFold(r.Path, root) {
			continue
		}
		out.Roots = append(out.Roots, r)
	}
	return normalize(out)
}

// Rename sets the display name of a mounted root. An empty name clears the
// custom label and falls back to the base directory name on display.
func Rename(s State, root, name string) State {
	root = filepath.Clean(strings.TrimSpace(root))
	name = strings.TrimSpace(name)
	out := State{Roots: []Root{}}
	for _, r := range s.Roots {
		if strings.EqualFold(r.Path, root) {
			r.Name = name
		}
		out.Roots = append(out.Roots, r)
	}
	return normalize(out)
}

// Move moves the entry at from to the slot to, preserving the order of every
// other entry. Out-of-range indices are ignored and the State is returned
// unchanged. Pinned favorites still sort ahead on reload; within that group
// the dragged order is kept stable.
func Move(s State, from, to int) State {
	n := len(s.Roots)
	if from < 0 || from >= n || to < 0 || to >= n || from == to {
		return s
	}
	roots := append([]Root(nil), s.Roots...)
	entry := roots[from]
	roots = append(roots[:from], roots[from+1:]...)
	roots = append(roots[:to], append([]Root{entry}, roots[to:]...)...)
	return State{Roots: roots}
}

// Index returns the position of the root in the stored order, or -1 when the
// root is not mounted.
func Index(s State, root string) int {
	root = filepath.Clean(strings.TrimSpace(root))
	for i, r := range s.Roots {
		if strings.EqualFold(r.Path, root) {
			return i
		}
	}
	return -1
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
