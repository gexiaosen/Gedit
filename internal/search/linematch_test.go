package search

import (
	"strings"
	"testing"
)

func TestGroupByLineCollapsesAndOrders(t *testing.T) {
	text := strings.Join([]string{
		"# 标题一",
		"北京笔记里的关键词出现一次",
		"无关行",
		"关键词在第三处，关键词再来一次",
		"",
	}, "\n")
	hits := []Match{
		{Start: strings.Index(text, "第三处") - 9, End: strings.Index(text, "第三处") - 3, Text: "关键词"},
	}
	// Rebuild deterministic offsets for every "关键词".
	hits = nil
	idx := 0
	for {
		i := strings.Index(text[idx:], "关键词")
		if i < 0 {
			break
		}
		lo := idx + i
		hits = append(hits, Match{Start: lo, End: lo + len("关键词"), Text: "关键词"})
		idx = lo + len("关键词")
	}
	got := GroupByLine(text, hits)
	if len(got) != 2 {
		t.Fatalf("lines = %d, want 2: %+v", len(got), got)
	}
	if got[0].Line != 1 || got[1].Line != 3 {
		t.Fatalf("lines = %d, %d", got[0].Line, got[1].Line)
	}
	if len(got[1].Offsets) != 2 {
		t.Fatalf("line 3 offsets = %d, want 2", len(got[1].Offsets))
	}
	if got[0].LineText == "" || !strings.Contains(got[0].LineText, "关键词") {
		t.Fatalf("line text = %q", got[0].LineText)
	}
}

func TestMarkedWrapsSpans(t *testing.T) {
	text := "第一段 关键词 尾巴"
	hits := []Match{{Start: strings.Index(text, "关键词"), End: strings.Index(text, "关键词") + len("关键词"), Text: "关键词"}}
	got := GroupByLine(text, hits)
	if len(got) != 1 {
		t.Fatalf("lines = %d", len(got))
	}
	marked := Marked(got[0], text)
	if !strings.Contains(marked, "[[关键词]]") {
		t.Fatalf("marked = %q", marked)
	}
}

func TestGroupByLineSkipsBadOffsets(t *testing.T) {
	text := "abc"
	got := GroupByLine(text, []Match{{Start: -1, End: 2}, {Start: 1, End: 1}})
	if got != nil {
		t.Fatalf("expected nil, got %+v", got)
	}
	if GroupByLine("", []Match{{Start: 0, End: 1}}) != nil {
		t.Fatal("empty text should return nil")
	}
}

func TestLineTextTruncatesLongLine(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 300; i++ {
		b.WriteString("词")
	}
	b.WriteString("关键词")
	text := b.String()
	hits := []Match{{Start: len(text) - len("关键词"), End: len(text), Text: "关键词"}}
	got := GroupByLine(text, hits)
	if !strings.HasSuffix(got[0].LineText, "…") {
		t.Fatalf("long line not truncated: %d runes", len([]rune(got[0].LineText)))
	}
}
