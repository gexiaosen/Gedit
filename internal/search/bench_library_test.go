package search

// Benchmark for a whole-library search pass: matching a query against a
// 10k-document index and generating one snippet per hit. Reads only the
// public search API; no business code changes.

import (
	"fmt"
	"strings"
	"testing"
)

// BenchmarkLibrary10kSummaries emulates the CLI's "search over the whole
// library" path: one compiled matcher, 10k prebuilt document indexes, and a
// Snippet call for every hit.
func BenchmarkLibrary10kSummaries(b *testing.B) {
	const docs = 10_000
	indexes := make([]*Index, docs)
	for i := 0; i < docs; i++ {
		var sb strings.Builder
		for j := 0; j < 5; j++ {
			sb.WriteString(fmt.Sprintf("第 %d 段：项目文档记录编号 %d，包含关键词 文档 进度 会议纪要。\n", j, i*5+j))
		}
		indexes[i] = NewIndex(sb.String())
	}
	m, err := Compile("文档", Options{})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, x := range indexes {
			for _, hit := range m.MatchIndex(x) {
				Snippet(x.Text, hit, 16)
			}
		}
	}
}
