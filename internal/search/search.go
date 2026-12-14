// Package search compiles a library-wide query and reports where it
// matches a document's text.
//
// The default matcher keeps the app's original semantics: the query is
// split on whitespace, every word must occur (case-insensitively), and
// matches are returned as byte ranges into the original text. With
// Options.Regex the whole query is one case-insensitive Go regular
// expression; with Options.Pinyin a Chinese character sequence also
// matches its full pinyin or its pinyin initials (for example "bj" and
// "beijing" both match 北京).
package search

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/mozillazg/go-pinyin"
)

// Options controls how a query is interpreted.
type Options struct {
	// Regex treats the whole query as a single case-insensitive Go
	// regular expression instead of space-separated words.
	Regex bool
	// Pinyin lets Chinese text match its pinyin initials and full
	// pinyin, in addition to the literal match.
	Pinyin bool
}

// Match is one occurrence of the query in a piece of text. Start and End
// are byte offsets into the original (un-normalized) text; Text is the
// matched substring.
type Match struct {
	Start, End int
	Text       string
}

// Matcher is a compiled query safe for concurrent use by the methods of
// its own value.
type Matcher struct {
	regex  *regexp.Regexp
	words  []string
	pinyin bool
}

var pinyinArgs = pinyin.NewArgs()

// Index is the searchable form of one document's text: its runes with
// their offsets and, once a pinyin query asks for it, their pinyin. An
// app builds one per document and keeps it until the text changes, so a
// pinyin search does not recompute the whole article on every keystroke.
type Index struct {
	Text string

	mu   sync.Mutex
	segs []seg
	py   []seg
}

// NewIndex returns an index of text. Pinyin is worked out on first use.
func NewIndex(text string) *Index { return &Index{Text: text} }

// segsFor returns the runes, with pinyin when it is asked for.
func (x *Index) segsFor(withPinyin bool) []seg {
	x.mu.Lock()
	defer x.mu.Unlock()
	if withPinyin {
		if x.py == nil {
			x.py = buildSegs(x.Text, true)
		}
		return x.py
	}
	if x.segs == nil {
		x.segs = buildSegs(x.Text, false)
	}
	return x.segs
}

// Compile parses query according to opt. A malformed regular expression
// returns a readable error instead of panicking.
func Compile(query string, opt Options) (*Matcher, error) {
	m := &Matcher{pinyin: opt.Pinyin}
	q := strings.TrimSpace(query)
	if q == "" {
		return m, nil
	}
	if opt.Regex {
		re, err := regexp.Compile("(?i)" + q)
		if err != nil {
			return nil, fmt.Errorf("invalid regular expression %q: %w", q, err)
		}
		m.regex = re
		return m, nil
	}
	m.words = strings.Fields(strings.ToLower(q))
	return m, nil
}

// Match returns every occurrence of the query in text. In word mode an
// empty slice means one or more words did not occur; in regex mode empty
// string matches are skipped.
func (m *Matcher) Match(text string) []Match {
	return m.MatchIndex(NewIndex(text))
}

// MatchIndex matches the query against an index built once for a
// document's text.
func (m *Matcher) MatchIndex(x *Index) []Match {
	text := x.Text
	if m.regex != nil {
		idx := m.regex.FindAllStringIndex(text, -1)
		out := make([]Match, 0, len(idx))
		for _, i := range idx {
			if i[1] == i[0] {
				continue
			}
			out = append(out, Match{Start: i[0], End: i[1], Text: text[i[0]:i[1]]})
		}
		return out
	}
	if len(m.words) == 0 {
		return nil
	}
	segs := x.segsFor(m.pinyin)
	seen := map[[2]int]bool{}
	var all []Match
	for _, w := range m.words {
		hits := directHits(segs, text, w)
		if m.pinyin {
			hits = append(hits, pinyinHits(segs, text, w)...)
		}
		if len(hits) == 0 {
			return nil
		}
		for _, h := range hits {
			k := [2]int{h.Start, h.End}
			if !seen[k] {
				seen[k] = true
				all = append(all, h)
			}
		}
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].Start != all[j].Start {
			return all[i].Start < all[j].Start
		}
		return all[i].End < all[j].End
	})
	return all
}

// seg is one rune of the source text with the offsets and optional
// pinyin used to test a query word against it. lower is the rune itself,
// lowercased, so matching never allocates a per-rune string.
type seg struct {
	lo, hi  int
	lower   rune
	han     bool
	full    string
	initial string
}

// pinyinCache keeps the pinyin of a rune across documents: libraries
// repeat the same characters far more than they use new ones.
var pinyinCache sync.Map // rune -> [2]string{full, initial}

func pinyinOf(r rune) (full, initial string) {
	if v, ok := pinyinCache.Load(r); ok {
		p := v.([2]string)
		return p[0], p[1]
	}
	py := pinyin.Pinyin(string(r), pinyinArgs)
	if len(py) > 0 && len(py[0]) > 0 && py[0][0] != "" {
		full = py[0][0]
		initial = full[:1]
	}
	pinyinCache.Store(r, [2]string{full, initial})
	return full, initial
}

func buildSegs(text string, usePinyin bool) []seg {
	segs := make([]seg, 0, utf8.RuneCountInString(text))
	i := 0
	for _, r := range text {
		hi := i + utf8.RuneLen(r)
		s := seg{lo: i, hi: hi, lower: unicode.ToLower(r)}
		if unicode.Is(unicode.Han, r) {
			s.han = true
			if usePinyin {
				s.full, s.initial = pinyinOf(r)
			}
		}
		segs = append(segs, s)
		i = hi
	}
	return segs
}

// directHits finds w as a case-insensitive literal substring.
func directHits(segs []seg, text, w string) []Match {
	wr := []rune(w)
	if len(wr) == 0 {
		return nil
	}
	var out []Match
	n := len(segs)
	for i := 0; i+len(wr) <= n; i++ {
		ok := true
		for j, r := range wr {
			if segs[i+j].lower != r {
				ok = false
				break
			}
		}
		if ok {
			lo, hi := segs[i].lo, segs[i+len(wr)-1].hi
			out = append(out, Match{Start: lo, End: hi, Text: text[lo:hi]})
			i += len(wr) - 1
		}
	}
	return out
}

// pinyinHits finds w as the full pinyin or initials of a consecutive
// Chinese character window. A run's pinyin is laid out once and a window
// is read as its slice of that string, so a query scans each run in
// O(runes*len(w)) rather than rebuilding every window.
func pinyinHits(segs []seg, text, w string) []Match {
	if !isASCIILetters(w) {
		return nil
	}
	var out []Match
	n := len(segs)
	lw := len(w)
	for a := 0; a < n; {
		if !segs[a].han {
			a++
			continue
		}
		b := a
		for b < n && segs[b].han {
			b++
		}
		run := b - a
		full := make([]byte, 0, run*6)
		ini := make([]byte, 0, run)
		prefFull := make([]int, run+1)
		prefIni := make([]int, run+1)
		for k := a; k < b; k++ {
			prefFull[k-a] = len(full)
			prefIni[k-a] = len(ini)
			full = append(full, segs[k].full...)
			if segs[k].initial != "" {
				ini = append(ini, segs[k].initial[0])
			}
		}
		prefFull[run], prefIni[run] = len(full), len(ini)
		for i := a; i < b; i++ {
			for j := i; j < b; j++ {
				fl := prefFull[j+1-a] - prefFull[i-a]
				il := prefIni[j+1-a] - prefIni[i-a]
				if fl > lw && il > lw {
					break
				}
				if fl == lw && string(full[prefFull[i-a]:prefFull[j+1-a]]) == w {
					lo, hi := segs[i].lo, segs[j].hi
					out = append(out, Match{Start: lo, End: hi, Text: text[lo:hi]})
					continue
				}
				if il == lw && string(ini[prefIni[i-a]:prefIni[j+1-a]]) == w {
					lo, hi := segs[i].lo, segs[j].hi
					out = append(out, Match{Start: lo, End: hi, Text: text[lo:hi]})
				}
			}
		}
		a = b
	}
	return out
}

func isASCIILetters(w string) bool {
	for _, r := range w {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return w != ""
}

// Snippet returns a short excerpt of text around match, with up to width
// runes on each side, whitespace collapsed, and the matched word kept in
// the middle. Ellipsis marks show when the excerpt does not reach either
// end of the text.
func Snippet(text string, m Match, width int) string {
	clean := strings.Join(strings.Fields(strings.NewReplacer(
		"\r", " ",
		"\n", " ",
		"\t", " ",
	).Replace(text)), " ")
	if clean == "" {
		return ""
	}
	if width < 0 {
		width = 0
	}
	idx := -1
	if m.Text != "" {
		idx = strings.Index(strings.ToLower(clean), strings.ToLower(m.Text))
	}
	if idx < 0 {
		idx = m.Start
		if idx > len(clean) {
			idx = len(clean)
		}
		if idx < 0 {
			idx = 0
		}
		for idx > 0 && !utf8.RuneStart(clean[idx]) {
			idx--
		}
	}
	at := utf8.RuneCountInString(clean[:idx])
	atEnd := at + utf8.RuneCountInString(m.Text)
	runes := []rune(clean)
	start := at - width
	if start < 0 {
		start = 0
	}
	end := atEnd + width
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
