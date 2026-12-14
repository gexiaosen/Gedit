package search

import (
	"strings"
	"testing"
)

func TestMatch(t *testing.T) {
	tests := []struct {
		name    string
		query   string
		opt     Options
		text    string
		wantErr bool
		// wantFrag lists substrings that must occur among the matched
		// texts; an empty list with wantErr false means "must match".
		wantFrag []string
		wantNone bool
	}{
		{
			name:     "chinese substring",
			query:    "天气",
			text:     "今天天气真好",
			wantFrag: []string{"天气"},
		},
		{
			name:     "multiple words all required",
			query:    "天气 真好",
			text:     "今天天气真好",
			wantFrag: []string{"天气", "真好"},
		},
		{
			name:     "regex digits",
			opt:      Options{Regex: true},
			query:    `\d{4}`,
			text:     "编号 2026 年记录",
			wantFrag: []string{"2026"},
		},
		{
			name:     "regex case insensitive",
			opt:      Options{Regex: true},
			query:    "quiet",
			text:     "The Quiet App",
			wantFrag: []string{"Quiet"},
		},
		{
			name:    "invalid regex returns error",
			opt:     Options{Regex: true},
			query:   "[",
			text:    "anything",
			wantErr: true,
		},
		{
			name:     "pinyin initials",
			opt:      Options{Pinyin: true},
			query:    "bj",
			text:     "北京欢迎你",
			wantFrag: []string{"北京"},
		},
		{
			name:     "pinyin full",
			opt:      Options{Pinyin: true},
			query:    "beijing",
			text:     "中国北京",
			wantFrag: []string{"北京"},
		},
		{
			name:     "mixed chinese and english",
			opt:      Options{Pinyin: true},
			query:    "go yuyan",
			text:     "Go语言设计",
			wantFrag: []string{"Go", "语言"},
		},
		{
			name:     "english still literal without pinyin",
			text:     "hello world",
			query:    "world",
			wantFrag: []string{"world"},
		},
		{
			name:     "case insensitive word",
			text:     "Quiet Notes",
			query:    "notes",
			wantFrag: []string{"Notes"},
		},
		{
			name:     "missing word matches nothing",
			text:     "天气不错",
			query:    "天气 下雨",
			wantNone: true,
		},
		{
			name:     "empty query matches nothing",
			text:     "abc",
			wantNone: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := Compile(tt.query, tt.opt)
			if tt.wantErr {
				if err == nil {
					t.Fatal("Compile: expected error, got nil")
				}
				if !strings.Contains(err.Error(), "regular expression") {
					t.Errorf("error = %q, want a readable regex message", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Compile: unexpected error: %v", err)
			}
			got := m.Match(tt.text)
			if tt.wantNone {
				if len(got) != 0 {
					t.Errorf("Match = %v, want no matches", got)
				}
				return
			}
			if len(got) == 0 {
				t.Fatal("Match: expected at least one hit")
			}
			var texts []string
			for _, h := range got {
				texts = append(texts, h.Text)
				if h.End <= h.Start {
					t.Errorf("Match %+v: End must be greater than Start", h)
				}
				if h.Text == "" {
					t.Errorf("Match %+v: empty Text", h)
				}
			}
			joined := strings.Join(texts, "|")
			for _, frag := range tt.wantFrag {
				if !strings.Contains(joined, frag) {
					t.Errorf("matches = %q, want fragment %q", joined, frag)
				}
			}
		})
	}
}

func TestSnippet(t *testing.T) {
	text := "alpha beta gamma delta epsilon"
	m := Match{Start: 11, End: 16, Text: "gamma"}
	got := Snippet(text, m, 6)
	for _, frag := range []string{"beta", "gamma", "delta"} {
		if !strings.Contains(got, frag) {
			t.Errorf("Snippet = %q, want fragment %q", got, frag)
		}
	}
	if !strings.HasPrefix(got, "…") || !strings.HasSuffix(got, "…") {
		t.Errorf("Snippet = %q, want ellipsis on both sides", got)
	}
}

func TestSnippetCollapsesWhitespace(t *testing.T) {
	text := "  alpha\t\tbeta\n\n\tgamma  delta  "
	m := Match{Text: "beta"}
	got := Snippet(text, m, 10)
	if strings.Contains(got, "\t") || strings.Contains(got, "\n") {
		t.Errorf("Snippet = %q, whitespace not collapsed", got)
	}
	if !strings.Contains(got, "beta") {
		t.Errorf("Snippet = %q, want match in the middle", got)
	}
}

func TestMatcherIsReusable(t *testing.T) {
	m, err := Compile("bj", Options{Pinyin: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Match("北京")) == 0 {
		t.Error("first reuse: no match")
	}
	if len(m.Match("上海")) != 0 {
		t.Error("second reuse: stale match")
	}
	if len(m.Match("北京")) == 0 {
		t.Error("third reuse: no match")
	}
}
