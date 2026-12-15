package export

import (
	"encoding/json"
	"html"
	"strings"

	"github.com/gexiaosen/gedit/internal/richmeta"
)

// writeBlocks renders the block-level Markdown in lines into b. Gedit's own
// block-metadata comments are consumed here instead of leaking into a
// paragraph; an unrecognized HTML comment is skipped as well.
func writeBlocks(b *strings.Builder, lines []string) {
	i := 0
	var pendingTable *richmeta.Table
	for i < len(lines) {
		trim := strings.TrimSpace(lines[i])
		if trim == "" {
			i++
			continue
		}
		if strings.HasPrefix(trim, "<!--") {
			if k, p, ok := richmeta.Parse(trim); ok && k == richmeta.KindTable {
				var tm richmeta.Table
				if json.Unmarshal([]byte(p), &tm) == nil {
					pendingTable = &tm
				}
			}
			i++
			continue
		}
		switch {
		case strings.HasPrefix(trim, "```"):
			i = writeFence(b, lines, i)
		case isTable(lines, i):
			i = writeTable(b, lines, i, pendingTable)
			pendingTable = nil
		case strings.HasPrefix(trim, "#"):
			i = writeHeading(b, lines, i)
		case strings.HasPrefix(trim, ">"):
			i = writeQuote(b, lines, i)
		case isListItem(trim):
			writeListBlock(b, lines, &i)
		default:
			i = writeParagraph(b, lines, i)
		}
	}
}

// writeFence consumes a ``` ... ``` code block, marking the language if any.
func writeFence(b *strings.Builder, lines []string, i int) int {
	open := strings.TrimSpace(lines[i])
	lang := strings.TrimSpace(strings.TrimPrefix(open, "```"))
	lang = strings.SplitN(lang, " ", 2)[0]
	var body []string
	end := len(lines)
	for j := i + 1; j < len(lines); j++ {
		if strings.TrimSpace(lines[j]) == "```" {
			end = j
			break
		}
		body = append(body, lines[j])
	}
	if lang != "" {
		b.WriteString(`<div class="code-lang">` + html.EscapeString(lang) + "</div>")
	}
	b.WriteString("<pre><code")
	if lang != "" {
		b.WriteString(` class="language-` + html.EscapeString(lang) + `"`)
	}
	b.WriteString(">")
	b.WriteString(html.EscapeString(strings.Join(body, "\n")))
	b.WriteString("</code></pre>")
	return end + 1
}

// writeHeading renders an ATX heading, level 1 through 6.
func writeHeading(b *strings.Builder, lines []string, i int) int {
	trim := strings.TrimSpace(lines[i])
	level := 0
	for level < len(trim) && trim[level] == '#' {
		level++
	}
	if level > 6 {
		level = 6
	}
	text := strings.TrimSpace(trim[level+1:])
	tag := "h" + itoa(level)
	b.WriteString("<" + tag + ">")
	writeInline(b, text)
	b.WriteString("</" + tag + ">")
	return i + 1
}

// writeQuote consumes consecutive >-prefixed lines as one blockquote.
func writeQuote(b *strings.Builder, lines []string, i int) int {
	var inner []string
	for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
		t := strings.TrimSpace(lines[i])
		t = strings.TrimPrefix(t, ">")
		t = strings.TrimPrefix(t, " ")
		inner = append(inner, t)
		i++
	}
	b.WriteString("<blockquote><p>")
	for k, t := range inner {
		if k > 0 {
			b.WriteString("<br>")
		}
		writeInline(b, t)
	}
	b.WriteString("</p></blockquote>")
	return i
}

// writeParagraph collects consecutive plain lines into one paragraph.
func writeParagraph(b *strings.Builder, lines []string, i int) int {
	var plain []string
	for i < len(lines) {
		trim := strings.TrimSpace(lines[i])
		if trim == "" || strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, ">") ||
			strings.HasPrefix(trim, "#") || isListItem(trim) || isTable(lines, i) {
			break
		}
		plain = append(plain, strings.TrimSpace(lines[i]))
		i++
	}
	b.WriteString("<p>")
	for k, t := range plain {
		if k > 0 {
			b.WriteString(" ")
		}
		writeInline(b, t)
	}
	b.WriteString("</p>")
	return i
}

// --- Lists ---------------------------------------------------------------

type listNode struct {
	indent  int
	ordered bool
	checked *bool
	body    string
	kids    []*listNode
}

func isListItem(s string) bool {
	_, _, _, ok := matchItem(s)
	return ok
}

// matchItem parses "- ", "* ", "+ ", "1. " and the optional "- [ ]" /
// "- [x]" task marker at the start of s (already trimmed).
func matchItem(s string) (ordered bool, checked *bool, body string, ok bool) {
	switch {
	case strings.HasPrefix(s, "- "), strings.HasPrefix(s, "* "), strings.HasPrefix(s, "+ "):
		body = s[2:]
	default:
		dot := strings.IndexByte(s, '.')
		if dot <= 0 || dot+2 >= len(s) || s[dot+1] != ' ' || !allDigits(s[:dot]) {
			return false, nil, "", false
		}
		ordered = true
		body = s[dot+2:]
	}
	if len(body) >= 4 && body[0] == '[' && body[2] == ']' && body[3] == ' ' &&
		(body[1] == ' ' || body[1] == 'x' || body[1] == 'X') {
		c := body[1] != ' '
		checked = &c
		body = body[4:]
	}
	return ordered, checked, body, true
}

// writeListBlock parses the list region starting at *i and renders it,
// respecting indentation for nested lists.
func writeListBlock(b *strings.Builder, lines []string, i *int) {
	var roots []*listNode
	var stack []*listNode
	for *i < len(lines) {
		line := strings.ReplaceAll(lines[*i], "\t", "  ")
		indent := leadingSpaces(line)
		trim := strings.TrimSpace(line)
		if trim == "" {
			break
		}
		ordered, checked, body, ok := matchItem(trim)
		if !ok {
			break
		}
		node := &listNode{indent: indent, ordered: ordered, checked: checked, body: body}
		for len(stack) > 0 && stack[len(stack)-1].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			roots = append(roots, node)
		} else {
			stack[len(stack)-1].kids = append(stack[len(stack)-1].kids, node)
		}
		stack = append(stack, node)
		*i++
	}
	writeListNodes(b, roots)
}

// writeListNodes groups consecutive children of the same kind into one list.
func writeListNodes(b *strings.Builder, nodes []*listNode) {
	for k := 0; k < len(nodes); {
		ordered := nodes[k].ordered
		tag := "ul"
		if ordered {
			tag = "ol"
		}
		b.WriteString("<" + tag + ">")
		for k < len(nodes) && nodes[k].ordered == ordered {
			n := nodes[k]
			b.WriteString("<li")
			if n.checked != nil {
				b.WriteString(` class="task"`)
			}
			b.WriteString(">")
			if n.checked != nil {
				b.WriteString(`<input type="checkbox" disabled`)
				if *n.checked {
					b.WriteString(" checked")
				}
				b.WriteString("> ")
			}
			writeInline(b, n.body)
			if len(n.kids) > 0 {
				writeListNodes(b, n.kids)
			}
			b.WriteString("</li>")
			k++
		}
		b.WriteString("</" + tag + ">")
	}
}

// --- Tables --------------------------------------------------------------

// isTable reports whether lines[i] and lines[i+1] look like a GFM table: a
// header row followed by a dash/colon separator row.
func isTable(lines []string, i int) bool {
	if i+1 >= len(lines) {
		return false
	}
	header := strings.TrimSpace(lines[i])
	sep := strings.TrimSpace(lines[i+1])
	if !strings.Contains(header, "|") || !strings.Contains(sep, "|") {
		return false
	}
	cells := splitRow(sep)
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		t := strings.TrimSpace(c)
		if t == "" {
			return false
		}
		for _, ch := range t {
			if ch != '-' && ch != ':' {
				return false
			}
		}
	}
	return true
}

func writeTable(b *strings.Builder, lines []string, i int, meta *richmeta.Table) int {
	header := splitRow(lines[i])
	i += 2
	var rows [][]string
	for i < len(lines) && strings.Contains(strings.TrimSpace(lines[i]), "|") {
		rows = append(rows, splitRow(lines[i]))
		i++
	}
	headerRow := true
	if meta != nil && meta.Header != nil && !*meta.Header {
		headerRow = false
	}
	b.WriteString("<table>")
	if meta != nil && meta.Caption != "" {
		b.WriteString("<caption>" + html.EscapeString(meta.Caption) + "</caption>")
	}
	if meta != nil {
		for _, w := range meta.Cols {
			if w = strings.TrimSpace(w); w != "" {
				b.WriteString(`<col style="width:` + html.EscapeString(w) + `">`)
			}
		}
	}
	body := rows
	if !headerRow {
		body = append([][]string{header}, rows...)
	}
	if headerRow {
		b.WriteString("<thead><tr>")
		for _, c := range header {
			b.WriteString("<th>")
			writeInline(b, strings.TrimSpace(c))
			b.WriteString("</th>")
		}
		b.WriteString("</tr></thead>")
	}
	b.WriteString("<tbody>")
	for ri, row := range body {
		b.WriteString("<tr>")
		for ci, c := range row {
			b.WriteString("<td" + cellMetaAttrs(meta, ri, ci) + ">")
			writeInline(b, strings.TrimSpace(c))
			b.WriteString("</td>")
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</tbody></table>")
	return i
}

// cellMetaAttrs keeps a cell's background name and vertical alignment in
// data attributes: the palette names are Gedit theme tokens, not CSS
// colors, so the standalone HTML renderer must not fake a background style.
func cellMetaAttrs(meta *richmeta.Table, row, col int) string {
	if meta == nil {
		return ""
	}
	cell, ok := meta.Cells[richmeta.CellKey(row, col)]
	if !ok {
		return ""
	}
	var attrs []string
	if cell.Bg != "" {
		attrs = append(attrs, `data-cell-bg="`+html.EscapeString(cell.Bg)+`"`)
	}
	if cell.VAlign != "" {
		attrs = append(attrs, `data-valign="`+html.EscapeString(cell.VAlign)+`"`)
	}
	if len(attrs) == 0 {
		return ""
	}
	return " " + strings.Join(attrs, " ")
}

func splitRow(s string) []string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "|")
	s = strings.TrimSuffix(s, "|")
	return strings.Split(s, "|")
}

// --- Inline --------------------------------------------------------------

// writeInline renders inline Markdown: code, images, links, bold, italic,
// strikethrough, escaping every piece of text and attribute.
func writeInline(b *strings.Builder, s string) {
	var plain strings.Builder
	flush := func() {
		if plain.Len() > 0 {
			b.WriteString(html.EscapeString(plain.String()))
			plain.Reset()
		}
	}
	for i := 0; i < len(s); {
		rest := s[i:]
		switch {
		case rest[0] == '`':
			flush()
			back := 0
			for back < len(rest) && rest[back] == '`' {
				back++
			}
			run := rest[:back]
			end := strings.Index(rest[back:], run)
			if end < 0 {
				b.WriteString(html.EscapeString(run))
				i += back
				continue
			}
			b.WriteString("<code>")
			b.WriteString(html.EscapeString(rest[back : back+end]))
			b.WriteString("</code>")
			i += back + end + back
		case strings.HasPrefix(rest, "!["):
			flush()
			text, url, next, ok := parseLink(rest[2:])
			if !ok {
				plain.WriteString("![")
				i += 2
				continue
			}
			b.WriteString(`<img src="` + html.EscapeString(url) + `" alt="` + html.EscapeString(text) + `">`)
			i += 2 + next
		case rest[0] == '[':
			flush()
			text, url, next, ok := parseLink(rest[1:])
			if !ok {
				plain.WriteByte('[')
				i++
				continue
			}
			b.WriteString(`<a href="` + html.EscapeString(url) + `">`)
			writeInline(b, text)
			b.WriteString("</a>")
			i += 1 + next
		case strings.HasPrefix(rest, "~~"):
			flush()
			end := strings.Index(rest[2:], "~~")
			if end < 0 {
				plain.WriteString("~~")
				i += 2
				continue
			}
			b.WriteString("<del>")
			writeInline(b, rest[2:2+end])
			b.WriteString("</del>")
			i += 2 + end + 2
		case strings.HasPrefix(rest, "**"):
			flush()
			end := strings.Index(rest[2:], "**")
			if end < 0 {
				plain.WriteString("**")
				i += 2
				continue
			}
			b.WriteString("<strong>")
			writeInline(b, rest[2:2+end])
			b.WriteString("</strong>")
			i += 2 + end + 2
		case rest[0] == '*' || rest[0] == '_':
			mark := rest[0]
			end := strings.IndexByte(rest[1:], mark)
			if end <= 0 {
				plain.WriteByte(mark)
				i++
				continue
			}
			flush()
			b.WriteString("<em>")
			writeInline(b, rest[1:1+end])
			b.WriteString("</em>")
			i += 1 + end + 1
		default:
			plain.WriteByte(rest[0])
			i++
		}
	}
	flush()
}

// parseLink parses text](url) (an optional "title" is ignored) from s,
// returning the text, url, bytes consumed after the opening bracket was
// stripped, and whether the link was well formed.
func parseLink(s string) (text, url string, consumed int, ok bool) {
	close := strings.IndexByte(s, ']')
	if close < 0 || close+1 >= len(s) || s[close+1] != '(' {
		return "", "", 0, false
	}
	open := close + 2
	depth := 1
	j := open
	for j < len(s) && depth > 0 {
		switch s[j] {
		case '(':
			depth++
		case ')':
			depth--
		}
		j++
	}
	if depth != 0 {
		return "", "", 0, false
	}
	url = strings.TrimSpace(s[open : j-1])
	if space := strings.IndexByte(url, ' '); space >= 0 {
		url = strings.TrimSpace(url[:space])
	}
	return s[:close], url, j, true
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

func leadingSpaces(s string) int {
	n := 0
	for n < len(s) && s[n] == ' ' {
		n++
	}
	return n
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [4]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
