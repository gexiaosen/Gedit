// Package htmltext extracts plain readable text from an HTML document. It
// is a deliberately small, dependency-free reader for Gedit's read-only HTML
// view: it strips scripts, styles and markup, keeps block structure and
// heading levels, and decodes the common entities. It never executes any
// script or renders stylesheet rules.
package htmltext

import (
	"html"
	"regexp"
	"strings"
	"unicode"
)

var (
	commentRe    = regexp.MustCompile(`(?s)<!--.*?-->`)
	scriptRe     = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`)
	styleRe      = regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style>`)
	noscriptRe   = regexp.MustCompile(`(?is)<noscript\b[^>]*>.*?</noscript>`)
	headRe       = regexp.MustCompile(`(?is)<head\b[^>]*>.*?</head>`)
	titleRe      = regexp.MustCompile(`(?is)<title\b[^>]*>(.*?)</title>`)
	headingRe    = regexp.MustCompile(`(?is)<h([1-6])\b[^>]*>(.*?)</h[1-6]>`)
	blockOpenRe  = regexp.MustCompile(`(?is)<(p|div|section|article|header|footer|aside|nav|main|blockquote|pre|table|tr|ul|ol|dl|figure|figcaption|fieldset|details|summary)\b[^>]*>`)
	blockCloseRe = regexp.MustCompile(`(?is)</(p|div|section|article|header|footer|aside|nav|main|blockquote|pre|table|tr|ul|ol|dl|figure|figcaption|fieldset|details|summary)>`)
	listItemRe   = regexp.MustCompile(`(?is)<li\b[^>]*>`)
	brRe         = regexp.MustCompile(`(?is)<br\s*/?>`)
	hrRe         = regexp.MustCompile(`(?is)<hr\b[^>]*>`)
	anyTagRe     = regexp.MustCompile(`(?s)<[^>]+>`)
)

// Extract returns the readable plain text of src: scripts and styles are
// removed first, block-level elements become line breaks, headings keep
// their level as Markdown-style "#" prefixes, and entities are decoded.
// The result is trimmed and never contains more than one blank line in a
// row. An empty input returns an empty string.
func Extract(src string) string {
	if strings.TrimSpace(src) == "" {
		return ""
	}
	s := commentRe.ReplaceAllString(src, "")
	s = scriptRe.ReplaceAllString(s, "")
	s = styleRe.ReplaceAllString(s, "")
	s = noscriptRe.ReplaceAllString(s, "")

	// Headings are lifted out before the generic block rules so their level
	// survives as a visible prefix; the heading text itself keeps inline
	// markup stripping below.
	s = headingRe.ReplaceAllStringFunc(s, func(m string) string {
		parts := headingRe.FindStringSubmatch(m)
		if len(parts) != 3 {
			return m
		}
		level := parts[1]
		text := stripInline(parts[2])
		n := int(level[0] - '0')
		if n < 1 {
			n = 1
		}
		hashes := strings.Repeat("#", n)
		return "\n\n" + hashes + " " + strings.TrimSpace(text) + "\n\n"
	})

	s = blockOpenRe.ReplaceAllString(s, "\n")
	s = blockCloseRe.ReplaceAllString(s, "\n")
	s = listItemRe.ReplaceAllString(s, "\n• ")
	s = brRe.ReplaceAllString(s, "\n")
	s = hrRe.ReplaceAllString(s, "\n\n")
	s = anyTagRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)

	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	var b strings.Builder
	blank := false
	for _, line := range lines {
		line = strings.TrimSpace(stripSpaces(line))
		if line == "" {
			if !blank {
				b.WriteString("\n")
				blank = true
			}
			continue
		}
		b.WriteString(line)
		b.WriteString("\n")
		blank = false
	}
	return strings.TrimSpace(b.String())
}

// Title returns the document <title> text, decoded and trimmed, or an
// empty string when the head carries none.
func Title(src string) string {
	m := titleRe.FindStringSubmatch(src)
	if m == nil {
		return ""
	}
	return strings.TrimSpace(html.UnescapeString(strings.TrimSpace(stripInline(m[1]))))
}

// Count returns the non-whitespace rune count of readable text, the "字数"
// Gedit shows beside a note. Whitespace and Markdown heading hashes do not
// count, so a heading alone does not inflate the figure.
func Count(text string) int {
	n := 0
	for _, r := range text {
		if unicode.IsSpace(r) || r == '#' || r == '•' {
			continue
		}
		n++
	}
	return n
}

func stripInline(s string) string {
	s = anyTagRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	return stripSpaces(s)
}

func stripSpaces(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r)
	}), " ")
}

// WordCount is a small helper kept for callers that already hold raw HTML:
// it extracts the text and counts it in one pass.
func WordCount(src string) int {
	return Count(Extract(src))
}
