package search

import (
	"strings"
	"testing"
)

// BenchmarkGroupByLine50k simulates a 50,000-document library: every
// document carries twelve plain lines plus one matched line, and the query
// matches that one line. The op compiles no regex and keeps pinyin off, so it
// measures the word matcher plus the per-line metadata grouping a large
// library search pays on top of the old hit-only path.
func BenchmarkGroupByLine50k(b *testing.B) {
	const docs = 50000
	var sb strings.Builder
	for i := 0; i < 12; i++ {
		sb.WriteString("普通行内容，不含关键词。\n")
	}
	sb.WriteString("这一行包含关键词需要被命中。\n")
	base := sb.String()
	corpus := make([]string, docs)
	for i := range corpus {
		corpus[i] = base
	}
	matcher, err := Compile("关键词", Options{})
	if err != nil {
		b.Fatal(err)
	}
	// The GUI keeps one Index per document until it changes, matching that
	// cached path: the benchmark measures the matcher plus the new line
	// metadata grouping, not the per-document index rebuild.
	indexes := make([]*Index, len(corpus))
	for i, text := range corpus {
		indexes[i] = NewIndex(text)
	}
	b.ResetTimer()
	b.ReportAllocs()
	for n := 0; n < b.N; n++ {
		for i, text := range corpus {
			hits := matcher.MatchIndex(indexes[i])
			GroupByLine(text, hits)
		}
	}
}
