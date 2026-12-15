package main

import (
	"hash/fnv"
	"regexp"
	"strings"
	"unicode"

	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/outline"
)

// cliBlock is one block the CLI exposes by index. It mirrors the document's
// top-level text units for read-only listing and index-based edits. The CLI
// block model is paragraph/heading/code/list/quote based on the source text;
// it is not the GUI rich-text block model, and edits stay inside the source
// bytes.
type cliBlock struct {
	Index  int    `json:"index"`
	Type   string `json:"type"`
	Title  string `json:"title"`
	Line   int    `json:"line"`
	Offset int    `json:"offset"`
	Text   string `json:"-"`
}

var (
	headingRe = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)
	listRe    = regexp.MustCompile(`^\s*([-*+]|\d+\.)\s+`)
	quoteRe   = regexp.MustCompile(`^\s*>`)
	fenceRe   = regexp.MustCompile("^\\s*(`{3,}|~{3,})")
)

// splitFrontBody separates the Markdown front matter from the body. A missing
// or unterminated front matter leaves the whole source as body.
func splitFrontBody(src string) (front, body string, hasFront bool) {
	s := strings.ReplaceAll(src, "\r\n", "\n")
	if !strings.HasPrefix(s, "---\n") {
		return "", s, false
	}
	rest := s[len("---\n"):]
	if i := strings.Index(rest, "\n---\n"); i >= 0 {
		return rest[:i], rest[i+len("\n---\n"):], true
	}
	return "", s, false
}

// parseBlocks splits a Markdown body into indexed blocks. Line numbers and
// rune offsets are measured against the body (front matter excluded), 1-based
// lines and 0-based offsets.
func parseBlocks(body string) []cliBlock {
	lines := strings.Split(body, "\n")
	var blocks []cliBlock
	offset := 0
	i := 0
	for i < len(lines) {
		line := lines[i]
		trim := strings.TrimSpace(line)
		if trim == "" {
			offset += len([]rune(line)) + 1
			i++
			continue
		}
		startLine := i + 1
		startOff := offset

		if m := fenceRe.FindStringIndex(line); m != nil {
			marker := strings.TrimSpace(line)
			marker = marker[:3]
			lang := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "`"))
			lang = strings.TrimPrefix(lang, "~")
			lang = strings.TrimSpace(lang)
			var code []string
			closed := false
			j := i + 1
			for j < len(lines) {
				if fenceRe.MatchString(lines[j]) {
					closed = true
					break
				}
				code = append(code, lines[j])
				j++
			}
			title := "代码块"
			if lang != "" {
				title = "代码块 " + lang
			}
			for _, c := range code {
				if t := strings.TrimSpace(c); t != "" {
					title = truncateRunesCLI(t, 40)
					break
				}
			}
			text := strings.Join(lines[i:j+1], "\n")
			blocks = append(blocks, cliBlock{Index: len(blocks), Type: "code", Title: title, Line: startLine, Offset: startOff, Text: text})
			offset += len([]rune(text)) + 1
			if !closed {
				return blocks
			}
			i = j + 1
			continue
		}

		if m := headingRe.FindStringSubmatch(line); m != nil {
			level := len(m[1])
			title := outline.HeadingText(m[2])
			blocks = append(blocks, cliBlock{Type: headingType(level), Title: title, Line: startLine, Offset: startOff, Text: line})
			offset += len([]rune(line)) + 1
			i++
			continue
		}

		if listRe.MatchString(line) {
			var items []string
			j := i
			for j < len(lines) && (listRe.MatchString(lines[j]) || (strings.TrimSpace(lines[j]) != "" && j > i && strings.HasPrefix(lines[j], "  ") && !headingRe.MatchString(lines[j]))) {
				items = append(items, lines[j])
				j++
			}
			first := strings.TrimSpace(listRe.ReplaceAllString(items[0], ""))
			blocks = append(blocks, cliBlock{Type: "list", Title: truncateRunesCLI(first, 40), Line: startLine, Offset: startOff, Text: strings.Join(items, "\n")})
			offset += len([]rune(strings.Join(items, "\n"))) + 1
			i = j
			continue
		}

		if quoteRe.MatchString(line) {
			var items []string
			j := i
			for j < len(lines) && quoteRe.MatchString(lines[j]) {
				items = append(items, lines[j])
				j++
			}
			first := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(items[0]), ">"))
			blocks = append(blocks, cliBlock{Type: "quote", Title: truncateRunesCLI(first, 40), Line: startLine, Offset: startOff, Text: strings.Join(items, "\n")})
			offset += len([]rune(strings.Join(items, "\n"))) + 1
			i = j
			continue
		}

		var items []string
		j := i
		for j < len(lines) {
			if strings.TrimSpace(lines[j]) == "" || headingRe.MatchString(lines[j]) || listRe.MatchString(lines[j]) || quoteRe.MatchString(lines[j]) || fenceRe.MatchString(lines[j]) {
				break
			}
			items = append(items, lines[j])
			j++
		}
		first := strings.TrimSpace(items[0])
		blocks = append(blocks, cliBlock{Type: "paragraph", Title: truncateRunesCLI(first, 40), Line: startLine, Offset: startOff, Text: strings.Join(items, "\n")})
		offset += len([]rune(strings.Join(items, "\n"))) + 1
		i = j
	}
	numberBlocks(blocks)
	return blocks
}

func numberBlocks(blocks []cliBlock) {
	for i := range blocks {
		blocks[i].Index = i
	}
}

func headingType(level int) string {
	if level < 1 {
		level = 1
	}
	if level > 6 {
		level = 6
	}
	return "heading" + itoa(level)
}

// reassembleBlocks joins edited blocks back into a body with one blank line
// between blocks and a single trailing newline.
func reassembleBlocks(blocks []cliBlock) string {
	var parts []string
	for _, b := range blocks {
		parts = append(parts, strings.TrimRight(b.Text, "\n"))
	}
	body := strings.Join(parts, "\n\n")
	if body != "" {
		body += "\n"
	}
	return body
}

// docBlocks lists the CLI blocks of a scanned document. Markdown uses the
// paragraph model above; DocxXML falls back to its plain-text lines because
// the CLI has no rich-text block serializer.
func docBlocks(f library.File, src string) []cliBlock {
	if f.Kind == library.DocxXML {
		plain := docxml.PlainText(src)
		var blocks []cliBlock
		offset := 0
		for i, line := range strings.Split(plain, "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			blocks = append(blocks, cliBlock{Type: "paragraph", Title: truncateRunesCLI(strings.TrimSpace(line), 40), Line: i + 1, Offset: offset, Text: line})
			offset += len([]rune(line)) + 1
		}
		numberBlocks(blocks)
		return blocks
	}
	_, body, _ := splitFrontBody(src)
	return parseBlocks(body)
}

// anchorHash returns the short stable anchor hash of a block: FNV-1a 32-bit
// over the lowercased slug, 8 hex chars. It is a CLI-local identifier, not
// the GUI block id or a wiki-link anchor.
func anchorHash(title, typ string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(slugify(title) + "|" + typ))
	return itoaHex(h.Sum32())
}

func slugify(s string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			b.WriteRune(r)
			lastDash = false
		case lastDash:
		default:
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func itoaHex(n uint32) string {
	const hex = "0123456789abcdef"
	var b [8]byte
	for i := 7; i >= 0; i-- {
		b[i] = hex[n&0xf]
		n >>= 4
	}
	return string(b[:])
}

// headingSlugs returns the slug of every heading block, used by `check` to
// flag duplicated heading anchors.
func headingSlugs(blocks []cliBlock) map[string][]int {
	out := map[string][]int{}
	for _, b := range blocks {
		if strings.HasPrefix(b.Type, "heading") {
			slug := slugify(b.Title)
			if slug != "" {
				out[slug] = append(out[slug], b.Index)
			}
		}
	}
	return out
}
