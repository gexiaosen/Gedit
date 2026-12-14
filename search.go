package main

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/eason/gedit/internal/library"
	"github.com/eason/gedit/internal/search"
	"github.com/egoist/mygo/ui"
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
		text = xmlPlainText(text)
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

func xmlPlainText(src string) string {
	dec := xml.NewDecoder(strings.NewReader(src))
	var b strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if cd, ok := tok.(xml.CharData); ok {
			b.Write(cd)
			b.WriteByte(' ')
		}
	}
	return collapseSpace(b.String())
}

func collapseSpace(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\r", " ")), " ")
}

// snippet finds the first token in text and returns a short readable
// excerpt around it, cut on rune boundaries.
func snippet(text, token string) string {
	text = collapseSpace(text)
	if text == "" {
		return ""
	}
	runes := []rune(text)
	lower := strings.ToLower(string(runes))
	byteAt := strings.Index(lower, strings.ToLower(token))
	if byteAt < 0 {
		if len(runes) > 96 {
			return string(runes[:96]) + "…"
		}
		return text
	}
	at := utf8.RuneCountInString(lower[:byteAt])
	start := at - 36
	if start < 0 {
		start = 0
	}
	end := at + 64
	if end > len(runes) {
		end = len(runes)
	}
	out := string(runes[start:end])
	if start > 0 {
		out = "…" + out
	}
	if end < len(runes) {
		out += "…"
	}
	return out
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
	for _, f := range a.lib.Files {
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
		hits = append(hits, searchHit{File: f, Snippet: sn, Score: score})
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
			ui.Text(c, "没有找到正文匹配").FontSize(13).TextColor(t.TextMuted)
			ui.Text(c, "搜索文档标题、路径和正文").FontSize(11).TextColor(t.TextMuted)
		})
		return
	}
	hits := a.searchHits
	a.searchList.Selected = &a.searchSelected
	a.searchList.RowHeight = 44
	a.searchList.Key = func(i int) any { return hits[i].File.Path }
	a.searchList.Label = func(i int) string { return hits[i].File.Title }
	list := ui.List(c, &a.searchList, len(hits), func(i int) {
		a.searchRow(c, hits[i], i)
	}).Grow(1)
	if list.Changed() {
		a.openSearchSelected()
	}
}

func (a *app) searchRow(c *ui.Context, h searchHit, i int) {
	t := c.Theme()
	row := ui.Row(c).Height(44).Padding(6, 6).Gap(8).Radius(6).WidthPercent(100)
	if i == a.searchSelected {
		row.Background(ui.Hex("#e9e9e7"))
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
			ui.Text(c, h.Snippet).FontSize(10.5).TextColor(t.TextMuted).MaxLines(1)
		})
	})
}
