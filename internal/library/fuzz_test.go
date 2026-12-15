package library

// Fuzz target for library path and title parsing: arbitrary document
// contents must reach the scanner and title extractors without panicking.
// Seed corpus: testdata/fuzz/FuzzLibraryScanNoPanic/.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// FuzzLibraryScanNoPanic writes fuzz-derived Markdown and DocxXML pages
// into a fresh temporary library, scans it, and runs title/path matching
// over the result. The property is "no panic, no scan error"; bad title
// extraction degrades to an empty title.
func FuzzLibraryScanNoPanic(f *testing.F) {
	f.Add([]byte("# 标题\n\n正文第一段，包含链接 [[另一页]] 与表格。\n"))
	f.Fuzz(func(t *testing.T, seed []byte) {
		root := t.TempDir()
		content := string(seed)
		if len(content) > 8<<10 {
			content = content[:8<<10]
		}

		md := filepath.Join(root, "fuzz-note.md")
		if err := os.WriteFile(md, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		xml := filepath.Join(root, "fuzz-page.xml")
		page := "<document><title>fuzz</title><p>" + strings.ReplaceAll(content, "<", "&lt;") + "</p></document>"
		if err := os.WriteFile(xml, []byte(page), 0o644); err != nil {
			t.Fatal(err)
		}
		sub := filepath.Join(root, "子目录")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sub, "deep.md"), []byte("# 深层\n"+content), 0o644); err != nil {
			t.Fatal(err)
		}

		res, err := Scan(root)
		if err != nil {
			t.Fatalf("scan: %v", err)
		}
		for _, file := range res.Files {
			Match(file, "")
			Match(file, "fuzz")
		}
		Filter(res.Files, "fuzz")
		Filter(res.Files, "")
	})
}
