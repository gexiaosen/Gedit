package search

// A14 独立验证用一次性基准：测量 10 万字文本上 子串 / 正则 / 拼音 搜索与摘要
// 的单次耗时（ns/op）。本文件只读取 search 包公开 API，不修改业务代码。

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// a14BenchText 重复若干中英混排句子，构造约 runes 个字符的正文。
func a14BenchText(runes int) string {
	pieces := []string{
		"今天北京的天气很好，quiet 笔记文档记录项目进度。",
		"Go 语言设计与实现，编号 2026 年的季度记录。",
		"会议纪要：需求评审通过，下周五提交最终方案。",
	}
	var b strings.Builder
	for utf8.RuneCountInString(b.String()) < runes {
		for _, p := range pieces {
			b.WriteString(p)
		}
	}
	out := b.String()
	rs := []rune(out)
	if len(rs) > runes {
		out = string(rs[:runes])
	}
	return out
}

// a14HanRun 构造一段不被空格/标点打断的连续汉字串，用于暴露拼音匹配在
// 最长连续汉字窗口下的最坏复杂度；长度受控，避免基准运行时间失控。
func a14HanRun(runes int) string {
	word := []rune("北京上海广州深圳杭州成都")
	var b strings.Builder
	for b.Len()/3 < runes {
		for _, r := range word {
			b.WriteRune(r)
		}
	}
	rs := []rune(b.String())
	return string(rs[:runes])
}

func benchA14Match(b *testing.B, query string, opt Options, text string) {
	b.Helper()
	m, err := Compile(query, opt)
	if err != nil {
		b.Fatalf("Compile(%q): %v", query, err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if hits := m.Match(text); len(hits) == 0 {
			b.Fatal("expected at least one hit")
		}
	}
}

// 子串（默认词模式）：10 万字中文混排文本。
func BenchmarkA14Substring100k(b *testing.B) {
	benchA14Match(b, "文档", Options{}, a14BenchText(100_000))
}

// 正则：10 万字中文混排文本。
func BenchmarkA14Regex100k(b *testing.B) {
	benchA14Match(b, `\d{4}`, Options{Regex: true}, a14BenchText(100_000))
}

// 拼音（首字母）：10 万字中文混排文本。
func BenchmarkA14PinyinInitial100k(b *testing.B) {
	benchA14Match(b, "bj", Options{Pinyin: true}, a14BenchText(100_000))
}

// 拼音（全拼）：10 万字中文混排文本。
func BenchmarkA14PinyinFull100k(b *testing.B) {
	benchA14Match(b, "beijing", Options{Pinyin: true}, a14BenchText(100_000))
}

// 最坏情况：连续汉字串上的拼音首字母匹配，观察 ns/op 随串长的增长趋势。
func BenchmarkA14PinyinHanRun(b *testing.B) {
	for _, n := range []int{250, 500, 1000, 2000} {
		text := a14HanRun(n)
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			benchA14Match(b, "bj", Options{Pinyin: true}, text)
		})
	}
}

// 摘要：在 10 万字文本上为一次命中生成摘要（CLI 每个命中都会调用 Snippet）。
func BenchmarkA14Snippet100k(b *testing.B) {
	text := a14BenchText(100_000)
	m := Match{Start: 0, End: 6, Text: "今天北京"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if s := Snippet(text, m, 16); s == "" {
			b.Fatal("empty snippet")
		}
	}
}
