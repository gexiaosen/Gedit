// Package typo holds the editor-behavior rules behind the Z09 switches:
// bracket/quote pairing, CJK-to-Latin spacing and the small arithmetic
// "calculation" command. The rules are pure Go and deterministic, so the
// editor can apply them on either surface and the same logic stays unit
// tested without MyGo.
package typo

import (
	"strconv"
	"strings"
	"unicode"
)

// SwitchRange reports where an editor-behavior switch applies:
//
//	"source" — Markdown / DocxXML source editor only
//	"rich"   — rich text editor only
//	"both"   — both surfaces
//
// The map is the single source the settings panel and docs/SETTINGS-APPEARANCE
// read the range label from; a switch without an entry defaults to "source".
var SwitchRange = map[string]string{
	"autoSaveMs":       "source",
	"smartPunctuation": "source",
	"tabWidth":         "source",
	"softWrap":         "source",
	"pastePlainText":   "rich",
	"autoPair":         "both",
	"codeWrapIndent":   "source",
	"cjkSpacing":       "source",
	"autoCalculate":    "source",
}

// RangeOf returns the documented scope of a switch key, defaulting to
// "source" when the switch is unknown.
func RangeOf(key string) string {
	if r, ok := SwitchRange[key]; ok {
		return r
	}
	return "source"
}

// PairClose returns the closing character for an opener bracket or quote.
// Quotes close with themselves; an unknown opener reports ok=false.
func PairClose(open rune) (rune, bool) {
	switch open {
	case '(', '[', '{':
		return map[rune]rune{'(': ')', '[': ']', '{': '}'}[open], true
	case '"', '\'':
		return open, true
	}
	return 0, false
}

// IsPairOpener reports whether r is a bracket or quote the auto-pair switch
// closes.
func IsPairOpener(r rune) bool {
	_, ok := PairClose(r)
	return ok
}

// IsCJK reports whether r belongs to the CJK scripts the spacing rule treats
// as a full-width character: CJK unified ideographs, kana, hangul, CJK
// punctuation and full-width forms.
func IsCJK(r rune) bool {
	switch {
	case unicode.Is(unicode.Han, r):
		return true
	case r >= 0x3000 && r <= 0x303F: // CJK symbols and punctuation
		return true
	case r >= 0x3040 && r <= 0x30FF: // Hiragana and Katakana
		return true
	case r >= 0xAC00 && r <= 0xD7AF: // Hangul syllables
		return true
	case r >= 0xFF00 && r <= 0xFFEF: // Halfwidth and fullwidth forms
		return true
	}
	return false
}

func isLatinAlnum(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

// Spacing inserts a single space between a CJK rune and an adjacent Latin
// letter or digit, and vice versa. Existing spaces are preserved, so the
// rule never doubles a gap; it leaves punctuation and line breaks alone.
// The normalizer works on plain text; as-you-type insertion in the rich text
// editor is limited by that editor's key hooks (see docs/SETTINGS-APPEARANCE.md).
func Spacing(text string) string {
	runes := []rune(text)
	var out []rune
	needSpace := func(a, b rune) bool {
		return (IsCJK(a) && isLatinAlnum(b)) || (isLatinAlnum(a) && IsCJK(b))
	}
	for i, r := range runes {
		if i > 0 {
			prev := out[len(out)-1]
			if needSpace(prev, r) && prev != ' ' && r != ' ' && prev != '\n' && r != '\n' {
				out = append(out, ' ')
			}
		}
		out = append(out, r)
	}
	return string(out)
}

// SpaceBefore returns the spacing the source editor inserts before a newly
// typed rune when prev and r straddle the CJK / Latin boundary. It returns
// "" when no gap is needed, so the hook can prefix the typed text directly.
func SpaceBefore(prev, r rune) string {
	if prev == 0 || prev == ' ' || prev == '\n' || prev == '\t' {
		return ""
	}
	if (IsCJK(prev) && isLatinAlnum(r)) || (isLatinAlnum(prev) && IsCJK(r)) {
		return " "
	}
	return ""
}

// Calculate evaluates an arithmetic expression a user typed before a trailing
// "=" on its own line, such as "1+2=" or "(3+4)*2=". The second result is
// false when the line is not a calculation, uses an unsupported token, or
// divides by zero. On success the returned line is the original expression,
// " = " and the formatted result, e.g. "1+2 = 3".
func Calculate(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasSuffix(trimmed, "=") {
		return "", false
	}
	expr := strings.TrimSpace(strings.TrimSuffix(trimmed, "="))
	if expr == "" {
		return "", false
	}
	v, ok := eval(expr)
	if !ok {
		return "", false
	}
	return expr + " = " + formatNumber(v), true
}

// formatNumber keeps an integral value as an integer and trims a fraction to
// at most three decimal places, so "2/4" shows "0.5" rather than "0.500".
func formatNumber(v float64) string {
	if v == float64(int64(v)) {
		return strconv.FormatInt(int64(v), 10)
	}
	s := strconv.FormatFloat(v, 'f', 3, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimSuffix(s, ".")
	return s
}

// --- tiny arithmetic evaluator ---------------------------------------------
//
// grammar:
//
//	expr   = term { ("+" | "-") term }
//	term   = factor { ("*" | "/") factor }
//	factor = number | "(" expr ")" | "-" factor

func eval(expr string) (float64, bool) {
	p := &parser{src: expr}
	p.skipSpaces()
	v, ok := p.expr()
	if !ok {
		return 0, false
	}
	p.skipSpaces()
	if p.i != len(p.src) {
		return 0, false
	}
	return v, true
}

type parser struct {
	src string
	i   int
}

func (p *parser) skipSpaces() {
	for p.i < len(p.src) && (p.src[p.i] == ' ' || p.src[p.i] == '\t') {
		p.i++
	}
}

func (p *parser) expr() (float64, bool) {
	v, ok := p.term()
	if !ok {
		return 0, false
	}
	for {
		p.skipSpaces()
		if p.i >= len(p.src) || (p.src[p.i] != '+' && p.src[p.i] != '-') {
			return v, true
		}
		op := p.src[p.i]
		p.i++
		r, ok := p.term()
		if !ok {
			return 0, false
		}
		if op == '+' {
			v += r
		} else {
			v -= r
		}
	}
}

func (p *parser) term() (float64, bool) {
	v, ok := p.factor()
	if !ok {
		return 0, false
	}
	for {
		p.skipSpaces()
		if p.i >= len(p.src) || (p.src[p.i] != '*' && p.src[p.i] != '/') {
			return v, true
		}
		op := p.src[p.i]
		p.i++
		r, ok := p.factor()
		if !ok {
			return 0, false
		}
		if op == '*' {
			v *= r
		} else {
			if r == 0 {
				return 0, false
			}
			v /= r
		}
	}
}

func (p *parser) factor() (float64, bool) {
	p.skipSpaces()
	if p.i >= len(p.src) {
		return 0, false
	}
	switch p.src[p.i] {
	case '(':
		p.i++
		v, ok := p.expr()
		if !ok {
			return 0, false
		}
		p.skipSpaces()
		if p.i >= len(p.src) || p.src[p.i] != ')' {
			return 0, false
		}
		p.i++
		return v, true
	case '-':
		p.i++
		v, ok := p.factor()
		if !ok {
			return 0, false
		}
		return -v, true
	case '+':
		p.i++
		return p.factor()
	}
	start := p.i
	for p.i < len(p.src) && (p.src[p.i] == '.' || (p.src[p.i] >= '0' && p.src[p.i] <= '9')) {
		p.i++
	}
	if p.i == start {
		return 0, false
	}
	v, err := strconv.ParseFloat(p.src[start:p.i], 64)
	if err != nil {
		return 0, false
	}
	return v, true
}
