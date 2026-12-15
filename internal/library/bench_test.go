package library

// Benchmark for scanning a 10k-document Markdown library: title extraction,
// head detection and file listing over a flat nested folder layout.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// BenchmarkScan10k builds a 10000-page Markdown library once outside the
// timer, then measures a full Scan per iteration.
func BenchmarkScan10k(b *testing.B) {
	const docs = 10_000
	root := b.TempDir()
	for i := 0; i < docs; i++ {
		rel := filepath.Join("笔记", fmt.Sprintf("子目录-%02d", i%50), fmt.Sprintf("%05d.md", i))
		abs := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			b.Fatal(err)
		}
		var sb strings.Builder
		fmt.Fprintf(&sb, "# 文档 %d\n\n正文：项目记录编号 %d，包含摘要段落与 [[链接-%d]]。\n", i, i, i%200)
		if err := os.WriteFile(abs, []byte(sb.String()), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Scan(root); err != nil {
			b.Fatal(err)
		}
	}
}
