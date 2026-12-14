package docinfo

import "testing"

func TestComputeMixedChineseEnglish(t *testing.T) {
	src := "---\ntags: [a]\n---\n# 标题\n\n你好，世界。hello world\n\n- 列表项\n"
	got := Compute(src)
	if got.CJK != 7 {
		t.Errorf("CJK = %d, want 7", got.CJK)
	}
	if got.Latin != 2 {
		t.Errorf("Latin = %d, want 2", got.Latin)
	}
	if got.Words != 9 {
		t.Errorf("Words = %d, want 9", got.Words)
	}
	if got.Paragraphs != 2 {
		t.Errorf("Paragraphs = %d, want 2", got.Paragraphs)
	}
	if got.Minutes != 1 {
		t.Errorf("Minutes = %d, want 1", got.Minutes)
	}
}

func TestComputeEmpty(t *testing.T) {
	got := Compute("")
	if got != (Stats{}) {
		t.Errorf("empty = %+v", got)
	}
	got = Compute("# 标题\n")
	if got.Words != 0 || got.Paragraphs != 0 || got.Minutes != 0 {
		t.Errorf("heading-only = %+v", got)
	}
}

func TestComputeCodeFenceExcluded(t *testing.T) {
	src := "正文 hello\n\n```go\nfmt.Println(\"code words inside fence\")\n```\n"
	got := Compute(src)
	if got.Latin != 1 {
		t.Errorf("Latin = %d, want 1 (code excluded)", got.Latin)
	}
	if got.Paragraphs != 2 {
		t.Errorf("Paragraphs = %d, want 2", got.Paragraphs)
	}
}

func TestComputeBadFrontMatter(t *testing.T) {
	// An unclosed front matter block is body; counting must not panic.
	src := "---\ntags: [未闭合\n中文正文 hello\n"
	got := Compute(src)
	if got.CJK != 7 || got.Latin != 2 {
		t.Errorf("bad front matter = %+v", got)
	}
}
