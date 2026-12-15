package main

import (
	"path"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/recent"
)

// E05: tag / folder / time-window filters shared by the GUI filter bar and
// the CLI `gedit search`. The query text matching itself stays in the search
// package; here we only select which documents the query runs against.

func (a *app) searchDocFilter() library.DocFilter {
	return library.NewDocFilter(strings.Split(a.searchTagText, ","), a.searchFolder, a.searchSince, time.Now())
}

// filteredSearchFiles returns the library files that pass the tag, folder and
// time-window filters, preserving scanner order.
func (a *app) filteredSearchFiles() []library.File {
	return library.ApplyDocFilter(a.lib.Files, a.searchDocFilter())
}

// sinceChoices is the filter-bar cycle order for the modification-time window.
var sinceChoices = []string{"", "today", "7", "30"}

func (a *app) cycleSince() {
	for i, v := range sinceChoices {
		if v == a.searchSince {
			a.searchSince = sinceChoices[(i+1)%len(sinceChoices)]
			return
		}
	}
	a.searchSince = ""
}

func sinceLabel(choice string) string {
	switch choice {
	case "today":
		return i18n.T("sr.sinceToday")
	case "7":
		return i18n.T("sr.since7")
	case "30":
		return i18n.T("sr.since30")
	default:
		return i18n.T("sr.sinceAny")
	}
}

// searchFilterBar draws the tag, folder and time-window controls above the
// result list. Changing a control refilters the current results without
// touching the query text.
func (a *app) searchFilterBar(c *ui.Context) {
	ui.Row(c).Gap(6).Padding(2, 0).Children(func() {
		tag := ui.TextInput(c, &a.searchTagText).Label(i18n.T("sr.filterTag")).WidthPercent(38)
		if tag.Changed() {
			a.queryChanged()
		}
		folder := ui.TextInput(c, &a.searchFolder).Label(i18n.T("sr.filterFolder")).WidthPercent(34)
		if folder.Changed() {
			a.queryChanged()
		}
		since := ui.Button(c, sinceLabel(a.searchSince)).Label(i18n.T("sr.filterSince")).Tooltip(i18n.T("sr.filterSince")).FontSize(11).Height(22).Padding(6, 0)
		if since.Clicked() {
			a.cycleSince()
			a.queryChanged()
		}
	})
}

// searchFolderRel returns the parent folder of rel, or an empty string for a
// top-level document.
func searchFolderRel(rel string) string {
	dir := path.Dir(rel)
	if dir == "." {
		return ""
	}
	return dir
}

// searchMetaLine renders the tags, folder and relative modification time shown
// under each result row.
func (a *app) searchMetaLine(f library.File) string {
	now := time.Now()
	parts := make([]string, 0, 3)
	if len(f.Tags) > 0 {
		parts = append(parts, strings.Join(f.Tags, "·"))
	}
	if folder := searchFolderRel(f.Rel); folder != "" {
		parts = append(parts, folder)
	}
	parts = append(parts, recent.RelativeTime(f.ModTime, now))
	return strings.Join(parts, "  ·  ")
}
