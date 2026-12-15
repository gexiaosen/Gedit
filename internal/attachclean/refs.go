package attachclean

import (
	"net/url"
	"regexp"
	"strings"
)

var (
	// mdLink matches Markdown images and links: ![alt](target) and [text](target).
	mdLinkRe = regexp.MustCompile(`!?\[[^\]]*\]\(\s*<?([^)\s>"']+)[^)]*\)`)
	// attrRef matches src / href / path attributes in HTML and DocxXML markup.
	attrRefRe     = regexp.MustCompile(`\b(?:src|href|path)\s*=\s*["']([^"']+)["']`)
	htmlCommentRe = regexp.MustCompile(`(?s)<!--.*?-->`)
	fenceRe       = regexp.MustCompile("^\\s*(```|~~~)")
)

// extractRefs pulls candidate attachment targets out of a cleaned document.
// DocxXML documents contribute markup attributes only; Markdown contributes
// both Markdown links/images and inline HTML attributes.
func extractRefs(text string, isXML bool) []string {
	seen := map[string]bool{}
	var out []string
	add := func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" || seen[raw] {
			return
		}
		seen[raw] = true
		out = append(out, raw)
	}
	if !isXML {
		for _, m := range mdLinkRe.FindAllStringSubmatch(text, -1) {
			add(m[1])
		}
	}
	for _, m := range attrRefRe.FindAllStringSubmatch(text, -1) {
		add(m[1])
	}
	return out
}

// stripCodeAndComments removes fenced code blocks and HTML comments before a
// reference match runs: a path mentioned in commented-out code is not treated
// as a real attachment reference. Inline code spans stay, because a reference
// there still names a real file; erring on the side of "used" protects files
// from a wrong cleanup.
func stripCodeAndComments(src string) string {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var kept []string
	inFence := false
	for _, line := range lines {
		if fenceRe.MatchString(line) {
			inFence = !inFence
			continue
		}
		if !inFence {
			kept = append(kept, line)
		}
	}
	out := strings.Join(kept, "\n")
	out = htmlCommentRe.ReplaceAllString(out, "")
	return out
}

// decodeText undoes the encodings a reference may be written with: percent
// encoding and XML/HTML entities, so a name written either way still matches
// the file on disk.
func decodeText(text string) string {
	if u, err := url.PathUnescape(text); err == nil {
		text = u
	}
	r := strings.NewReplacer(
		"&lt;", "<", "&gt;", ">", "&quot;", "\"", "&#39;", "'", "&apos;", "'", "&amp;", "&",
	)
	text = r.Replace(text)
	// Backslash-escaped punctuation, the Markdown way to hide a marker.
	const punct = `!\#$%&()*+,-./:;<=>?@[]^_{|}~"'`
	var b strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] == '\\' && i+1 < len(text) && strings.ContainsAny(punct, string(text[i+1])) {
			b.WriteByte(text[i+1])
			i++
			continue
		}
		b.WriteByte(text[i])
	}
	return b.String()
}

func unescapePath(s string) (string, error) {
	u, err := url.PathUnescape(s)
	if err != nil {
		return s, err
	}
	return u, nil
}
