package search

import (
	"strings"
	"unicode/utf8"
)

// Offset is one matched span inside a LineHit: Start and End are byte
// offsets into the whole document text, Text is the matched substring. The
// UI decides whether to highlight the span itself, wrap it in [[ ]] in the
// copied snippet, or rely on the returned offsets alone.
type Offset struct {
	Start int
	End   int
	Text  string
}

// LineHit is one source line carrying one or more matches. Line is the
// 0-based source line; LineStart and LineEnd are byte offsets of the line's
// first and last byte in the original text; LineText is the trimmed line
// excerpt; Offsets lists every match on the line, in source order.
type LineHit struct {
	Line      int
	LineStart int
	LineEnd   int
	LineText  string
	Offsets   []Offset
}

// lineLimit caps the excerpt kept per matched line, in runes. A very long
// table row or URL must not blow up the result list.
const lineLimit = 160

// GroupByLine orders matches by source line, collapses every match on the
// same line into one LineHit, and trims the line to a short excerpt. Matches
// that fall outside the text are skipped; an empty text or empty match list
// returns nil. The returned slice is sorted by line number ascending.
func GroupByLine(text string, hits []Match) []LineHit {
	if len(text) == 0 || len(hits) == 0 {
		return nil
	}
	lines := lineSpans(text)
	byLine := map[int]*LineHit{}
	var order []int
	for _, h := range hits {
		if h.Start < 0 || h.End > len(text) || h.End <= h.Start {
			continue
		}
		line := lineOf(lines, h.Start)
		if line < 0 {
			continue
		}
		lh, ok := byLine[line]
		if !ok {
			lspan := lines[line]
			raw := strings.TrimSpace(text[lspan.start:lspan.end])
			lh = &LineHit{
				Line:      line,
				LineStart: lspan.start,
				LineEnd:   lspan.end,
				LineText:  trimRunes(raw, lineLimit),
			}
			byLine[line] = lh
			order = append(order, line)
		}
		lh.Offsets = append(lh.Offsets, Offset{Start: h.Start, End: h.End, Text: h.Text})
	}
	if len(order) == 0 {
		return nil
	}
	sortInts(order)
	out := make([]LineHit, 0, len(order))
	for _, ln := range order {
		lh := byLine[ln]
		for i := 1; i < len(lh.Offsets); i++ {
			if lh.Offsets[i].Start < lh.Offsets[i-1].Start {
				lh.Offsets[i-1], lh.Offsets[i] = lh.Offsets[i], lh.Offsets[i-1]
				i = 0
			}
		}
		out = append(out, *lh)
	}
	return out
}

// Marked wraps every matched span in line's excerpt in [[ ]], using the
// offsets returned with the hit. Spans outside the excerpt are ignored, and
// overlapping spans are resolved left to right. The returned text is what a
// plain list row can show without rich-text highlight support.
func Marked(h LineHit, text string) string {
	if len(h.Offsets) == 0 {
		return h.LineText
	}
	start := h.LineStart
	segments := make([]string, 0, 2*len(h.Offsets)+1)
	cursor := start
	for _, o := range h.Offsets {
		if o.Start < cursor || o.End > len(text) {
			continue
		}
		if o.Start > cursor {
			segments = append(segments, text[cursor:o.Start])
		}
		segments = append(segments, "[["+text[o.Start:o.End]+"]]")
		cursor = o.End
	}
	if cursor < len(text) {
		segments = append(segments, text[cursor:h.LineEnd])
	}
	return trimRunes(strings.Join(segments, ""), lineLimit)
}

type lineSpan struct{ start, end int }

// lineSpans splits text into byte spans per source line. The trailing
// newline of a line belongs to the previous line's end boundary.
func lineSpans(text string) []lineSpan {
	var spans []lineSpan
	off := 0
	for {
		nl := strings.IndexByte(text[off:], '\n')
		if nl < 0 {
			spans = append(spans, lineSpan{start: off, end: len(text)})
			break
		}
		end := off + nl
		spans = append(spans, lineSpan{start: off, end: end})
		off = end + 1
		if off >= len(text) {
			spans = append(spans, lineSpan{start: len(text), end: len(text)})
			break
		}
	}
	return spans
}

func lineOf(spans []lineSpan, off int) int {
	lo, hi := 0, len(spans)-1
	for lo <= hi {
		mid := (lo + hi) / 2
		if off < spans[mid].start {
			hi = mid - 1
		} else if off >= spans[mid].end && mid+1 < len(spans) && off >= spans[mid+1].start {
			lo = mid + 1
		} else {
			return mid
		}
	}
	if lo >= len(spans) {
		return len(spans) - 1
	}
	return lo
}

func trimRunes(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	runes := []rune(s)
	return string(runes[:limit]) + "…"
}

func sortInts(v []int) {
	for i := 1; i < len(v); i++ {
		for j := i; j > 0 && v[j] < v[j-1]; j-- {
			v[j], v[j-1] = v[j-1], v[j]
		}
	}
}
