package library

import (
	"path"
	"strings"
	"time"
)

// Filter selects documents by tag, folder and modification time. It is pure
// Go so the GUI sidebar and the CLI `gedit search` share one rule set; the
// query text matching itself stays in the search package.
type DocFilter struct {
	// Tags is the required tag set: a document matches when it carries every
	// listed tag. An empty list imposes no tag constraint.
	Tags []string
	// Folder matches the document's parent folder relative to its root.
	// The root folder ("" / ".") matches top-level documents only. An empty
	// string imposes no folder constraint.
	Folder string
	// Since, when HasSince is true, keeps documents modified at or after
	// this instant.
	Since    time.Time
	HasSince bool
}

// Time windows accepted by the CLI and the filter bar: "", "today", "7",
// "30" and "any". ResolveWindow maps a stored choice to a cutoff instant.
func ResolveWindow(choice string, now time.Time) (time.Time, bool) {
	switch strings.ToLower(strings.TrimSpace(choice)) {
	case "", "any":
		return time.Time{}, false
	case "today":
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()), true
	case "7", "7d", "week":
		return now.AddDate(0, 0, -7), true
	case "30", "30d", "month":
		return now.AddDate(0, 0, -30), true
	default:
		return time.Time{}, false
	}
}

// NewFilter parses the tag list, folder and time-window choice. Empty
// arguments leave the corresponding constraint off.
func NewDocFilter(tags []string, folder, window string, now time.Time) DocFilter {
	f := DocFilter{Folder: strings.TrimSpace(filepathSlash(folder))}
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t != "" {
			f.Tags = append(f.Tags, strings.ToLower(t))
		}
	}
	f.Since, f.HasSince = ResolveWindow(window, now)
	return f
}

// Match reports whether f satisfies the filter.
func (fl DocFilter) Match(f File) bool {
	if len(fl.Tags) > 0 {
		have := make(map[string]bool, len(f.Tags))
		for _, t := range f.Tags {
			have[strings.ToLower(strings.TrimSpace(t))] = true
		}
		for _, want := range fl.Tags {
			if !have[want] {
				return false
			}
		}
	}
	if fl.Folder != "" {
		dir := path.Dir(f.Rel)
		if dir == "." {
			dir = ""
		}
		if !strings.EqualFold(dir, fl.Folder) {
			return false
		}
	}
	if fl.HasSince && f.ModTime.Before(fl.Since) {
		return false
	}
	return true
}

// Apply returns the files matching the filter, preserving scan order.
func ApplyDocFilter(files []File, fl DocFilter) []File {
	if len(fl.Tags) == 0 && fl.Folder == "" && !fl.HasSince {
		return files
	}
	out := make([]File, 0, len(files))
	for _, f := range files {
		if fl.Match(f) {
			out = append(out, f)
		}
	}
	return out
}

func filepathSlash(p string) string {
	return strings.TrimSuffix(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"), "/")
}
