// Package docinfo counts the plain-text statistics a document header shows:
// words (Chinese characters one each, Latin runs one word each), paragraphs
// and an estimated reading time. It reads Markdown source only and keeps no
// third-party dependency.
package docinfo

import (
	"math"
	"strings"
	"unicode"
)

// Stats is the summary shown in the document information popover.
type Stats struct {
	// Words is CJK characters plus Latin words.
	Words int
	// CJK is the number of Chinese (and other CJK) characters counted.
	CJK int
	// Latin is the number of Latin/number words counted.
	Latin int
	// Paragraphs is the number of prose blocks, excluding headings and
	// horizontal rules; code blocks and lists count as one block each.
	Paragraphs int
	// Minutes is the estimated reading time, rounded up to the next whole
	// minute; zero when there is no text.
	Minutes int
}

// Compute reads a Markdown document and returns its statistics. Front matter,
// headings, horizontal rules and fenced code bodies are excluded from the
// prose counts.
func Compute(src string) Stats {
	body := cleanProse(stripFront(src))
	cjk, latin := countWords(body)
	return Stats{
		Words:      cjk + latin,
		CJK:        cjk,
		Latin:      latin,
		Paragraphs: countParagraphs(body),
		Minutes:    readingMinutes(cjk, latin),
	}
}

// cleanProse drops heading and horizontal-rule lines outside code fences,
// keeping fenced code blocks intact so they still count as one block.
func cleanProse(body string) string {
	inFence := false
	var out []string
	for _, line := range strings.Split(body, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			inFence = !inFence
			out = append(out, line)
			continue
		}
		if !inFence && (isHeading(trim) || isHR(trim)) {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func isHeading(s string) bool {
	if len(s) == 0 || s[0] != '#' {
		return false
	}
	n := 0
	for n < len(s) && s[n] == '#' {
		n++
	}
	return n <= 6 && (n == len(s) || s[n] == ' ' || s[n] == '\t')
}

func isHR(s string) bool {
	return s == "---" || s == "***" || s == "___"
}

func stripFront(src string) string {
	s := strings.ReplaceAll(src, "\r\n", "\n")
	if !strings.HasPrefix(s, "---\n") {
		return s
	}
	rest := s[len("---\n"):]
	if i := strings.Index(rest, "\n---"); i >= 0 {
		return rest[i+len("\n---"):]
	}
	return s
}

// countWords walks the body outside fenced code, counting CJK runes
// individually and each contiguous Latin/number run as one word.
func countWords(body string) (cjk, latin int) {
	inFence := false
	latinRun := false
	flushLatin := func() {
		if latinRun {
			latin++
			latinRun = false
		}
	}
	for _, line := range strings.Split(body, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		for _, r := range line {
			switch {
			case isCJK(r):
				flushLatin()
				cjk++
			case isWordRune(r):
				latinRun = true
			default:
				flushLatin()
			}
		}
		flushLatin()
	}
	return cjk, latin
}

func countParagraphs(body string) int {
	blocks := strings.Split(body, "\n\n")
	n := 0
	for _, b := range blocks {
		trim := strings.TrimSpace(b)
		if trim == "" {
			continue
		}
		first := strings.TrimSpace(strings.Split(trim, "\n")[0])
		if strings.HasPrefix(first, "#") || first == "---" || first == "***" || first == "___" {
			continue
		}
		n++
	}
	return n
}

// readingMinutes estimates time at 300 CJK characters and 200 Latin words
// per minute, rounded up; an empty document reads in zero minutes.
func readingMinutes(cjk, latin int) int {
	if cjk == 0 && latin == 0 {
		return 0
	}
	minutes := float64(cjk)/300 + float64(latin)/200
	return int(math.Ceil(minutes))
}

func isCJK(r rune) bool {
	return unicode.Is(unicode.Han, r) ||
		unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) ||
		unicode.Is(unicode.Hangul, r)
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}
