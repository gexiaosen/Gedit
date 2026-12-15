package main

import (
	"sort"
	"time"

	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/pins"
)

// isDocPinned reports whether the document with this library-relative path
// shows in the pinned group.
func (a *app) isDocPinned(rel string) bool {
	_, ok := a.docPins[rel]
	return ok
}

// toggleDocPin flips the pin of f, persists it atomically, and rebuilds the
// sidebar so the pinned group follows the change immediately.
func (a *app) toggleDocPin(f library.File) {
	st, err := pins.Toggle(a.root, f.Rel, time.Now())
	if err != nil {
		a.opErr = "置顶保存失败：" + err.Error()
		return
	}
	a.docPins = map[string]time.Time{}
	for _, e := range st.Ordered() {
		a.docPins[e.Rel] = time.Unix(0, e.At)
	}
	a.rebuildRows()
	if i := a.rowForPath(f.Path); i >= 0 {
		a.selected = i
	}
}

// pinnedFiles returns the pinned documents that still match the sidebar
// filter, ordered by pin time oldest first, for the top "置顶" group.
func (a *app) pinnedFiles(query string) []library.File {
	type entry struct {
		at time.Time
		f  library.File
	}
	var entries []entry
	for rel, at := range a.docPins {
		f, ok := a.fileByRel(rel)
		if !ok || !library.Match(f, query) {
			continue
		}
		entries = append(entries, entry{at: at, f: f})
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].at.Before(entries[j].at) })
	out := make([]library.File, len(entries))
	for i, e := range entries {
		out[i] = e.f
	}
	return out
}
