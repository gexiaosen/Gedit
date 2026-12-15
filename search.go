package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/htmltext"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/search"
)

// searchDoc caches the searchable text of a file until its size or
// modification time changes. Typing in the search field must not read the
// whole library from disk on every keystroke.
type searchDoc struct {
	Size     int64
	ModNanos int64
	Text     string
	Index    *search.Index
}

type searchHit struct {
	File    library.File
	Snippet string
	Score   int
	// Lines holds up to the first three matched source lines with their
	// offsets; Total is the whole-document hit count and More the number of
	// matched lines folded away past the visible three.
	Lines []search.LineHit
	Total int
	More  int
}

const (
	searchBodyLimit = 8 << 20
	searchResultCap = 200
)

func (a *app) searchText(f library.File) string {
	info, err := os.Stat(f.Path)
	var size, modNanos int64
	if err == nil {
		size, modNanos = info.Size(), info.ModTime().UnixNano()
		if cached, ok := a.searchDocs[f.Path]; ok && cached.Size == size && cached.ModNanos == modNanos {
			return cached.Text
		}
	}
	if info != nil && size > searchBodyLimit {
		return ""
	}
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return ""
	}
	text := string(data)
	if f.Kind == library.Markdown {
		body, _ := splitFrontmatter(text)
		text = body
	} else if f.Kind == library.DocxXML {
		// Backlinks match [[wiki links]]: a document link contributes its
		// target and title as synthetic references so the pane recognizes it.
		text = docxml.ReferencedText(text, f.Rel)
	} else if f.Kind == library.HTML {
		// Body search matches the de-tagged readable text, not the markup.
		text = htmltext.Extract(text)
	}
	if a.searchDocs == nil {
		a.searchDocs = map[string]searchDoc{}
	}
	a.searchDocs[f.Path] = searchDoc{Size: size, ModNanos: modNanos, Text: text, Index: search.NewIndex(text)}
	return text
}

// searchIndex returns the cached index of a document's text, building it
// with searchText when the cache is cold, so pinyin is worked out once
// rather than on every keystroke.
func (a *app) searchIndex(f library.File) *search.Index {
	text := a.searchText(f)
	if d, ok := a.searchDocs[f.Path]; ok && d.Index != nil && d.Text == text {
		return d.Index
	}
	return search.NewIndex(text)
}

func (a *app) searchLibrary(query string) []searchHit {
	if strings.TrimSpace(query) == "" {
		a.searchErr = ""
		return nil
	}
	matcher, err := search.Compile(query, search.Options{Regex: a.searchRegex, Pinyin: a.searchPinyin})
	if err != nil {
		a.searchErr = err.Error()
		return nil
	}
	a.searchErr = ""
	hits := make([]searchHit, 0, 16)
	for _, f := range a.filteredSearchFiles() {
		if f.Kind == library.Unsupported {
			continue
		}
		title := f.Title + " " + f.Rel
		titleHits := matcher.Match(title)
		text := a.searchText(f)
		bodyHits := matcher.MatchIndex(a.searchIndex(f))
		if len(titleHits) == 0 && len(bodyHits) == 0 {
			continue
		}
		score := 0
		if len(titleHits) > 0 {
			score = 300
		}
		if n := len(bodyHits); n > 0 {
			body := 20 + n
			if n > 10 {
				body += 10
			}
			score += body
		}
		sn := ""
		if len(bodyHits) > 0 {
			sn = search.Snippet(text, bodyHits[0], 36)
		} else if len(titleHits) > 0 {
			sn = search.Snippet(title, titleHits[0], 36)
		}
		if sn == "" {
			sn = filepath.ToSlash(f.Rel)
		}
		lineHits := search.GroupByLine(text, bodyHits)
		more := 0
		if len(lineHits) > 3 {
			more = len(lineHits) - 3
			lineHits = lineHits[:3]
		}
		hits = append(hits, searchHit{
			File:    f,
			Snippet: sn,
			Score:   score,
			Lines:   lineHits,
			Total:   len(titleHits) + len(bodyHits),
			More:    more,
		})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return strings.ToLower(hits[i].File.Rel) < strings.ToLower(hits[j].File.Rel)
	})
	if len(hits) > searchResultCap {
		hits = hits[:searchResultCap]
	}
	return hits
}

func (a *app) searching() bool {
	return strings.TrimSpace(a.query) != ""
}

func (a *app) search() {
	a.searchHits = a.searchLibrary(a.query)
	a.searchSelected = -1
}

func (a *app) toggleSearchRegex() {
	a.searchRegex = !a.searchRegex
	a.queryChanged()
}

func (a *app) toggleSearchPinyin() {
	a.searchPinyin = !a.searchPinyin
	a.queryChanged()
}

func (a *app) queryChanged() {
	a.filter()
}

func (a *app) openFirstSearchHit() {
	if len(a.searchHits) == 0 {
		return
	}
	a.searchSelected = 0
	a.openSearchSelected()
}

func (a *app) openSearchSelected() {
	if a.searchSelected < 0 || a.searchSelected >= len(a.searchHits) {
		return
	}
	a.open(a.searchHits[a.searchSelected].File)
}

func (a *app) searchSidebar(c *ui.Context) {
	t := c.Theme()
	if len(a.searchHits) == 0 {
		ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, i18n.T("sr.noMatch")).FontSize(13).TextColor(t.TextMuted)
			ui.Text(c, i18n.T("sr.placeholderHint")).FontSize(11).TextColor(t.TextMuted)
		})
		return
	}
	a.searchFilterBar(c)
	hits := a.searchHits
	a.searchList.Selected = &a.searchSelected
	a.searchList.RowHeight = 58
	a.searchList.Key = func(i int) any { return hits[i].File.Path }
	a.searchList.Label = func(i int) string { return hits[i].File.Title }
	a.searchList.DragRows = func(rows []int) any {
		if len(rows) != 1 {
			return nil
		}
		h := hits[rows[0]]
		return dragDoc{path: h.File.Path, rel: h.File.Rel, root: a.root}
	}
	a.searchList.DragLabel = func(rows []int) string {
		if len(rows) != 1 {
			return ""
		}
		return hits[rows[0]].File.Title
	}
	list := ui.List(c, &a.searchList, len(hits), func(i int) {
		a.searchRow(c, hits[i], i)
	}).Grow(1)
	if list.Changed() {
		a.openSearchSelected()
	}
}

func (a *app) searchRow(c *ui.Context, h searchHit, i int) {
	t := c.Theme()
	row := ui.Row(c).Height(58).Padding(6, 6).Gap(8).Radius(6).WidthPercent(100)
	if i == a.searchSelected {
		row.Background(rowSelected(t))
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	if row.RowClicked() {
		a.searchSelected = i
		a.openSearchSelected()
	}
	row.Children(func() {
		ui.Row(c).Width(20).Height(20).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconDoc).FontSize(14.5).TextColor(t.TextMuted)
		})
		ui.Column(c).Grow(1).Gap(1).Children(func() {
			ui.Text(c, h.File.Title).FontSize(12.5).MaxLines(1)
			ui.Row(c).WidthPercent(100).Gap(6).Children(func() {
				detail := h.Snippet
				if len(h.Lines) > 0 {
					detail = h.Lines[0].LineText
				}
				ui.Text(c, detail).FontSize(10.5).TextColor(t.TextMuted).MaxLines(1).Grow(1)
				if h.Total > 0 {
					ui.Text(c, i18n.T("sr.hits", map[string]any{"Count": h.Total})).FontSize(10).TextColor(t.TextMuted)
				}
				if h.More > 0 {
					ui.Text(c, i18n.T("sr.more", map[string]any{"Count": h.More})).FontSize(10).TextColor(t.TextMuted)
				}
			})
			ui.Text(c, a.searchMetaLine(h.File)).FontSize(10).TextColor(t.TextMuted).MaxLines(1)
		})
	})
}
