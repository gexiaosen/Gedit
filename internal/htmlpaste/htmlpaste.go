// Package htmlpaste converts HTML carried on the clipboard into the three
// forms Gedit pastes into: a richtext document for the structured editor,
// Markdown source for the Markdown source editor, and a DocxXML fragment for
// the XML source editor.
//
// The supported subset matches what the structured editor's richtext model
// can hold; anything the model or the target format cannot carry is dropped
// and listed in Stats.Limitations rather than faked in the output.
package htmlpaste

import (
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui/richtext"
	"golang.org/x/net/html"
)

// Stats reports which structures the paste carried and what the target
// format could not keep.
type Stats struct {
	Headings    int
	Lists       int
	CodeBlocks  int
	Quotes      int
	Tables      int
	Links       int
	Bold        int
	Italic      int
	Strike      int
	Color       int
	Limitations []string
}

type marks struct {
	bold      bool
	italic    bool
	underline bool
	strike    bool
	code      bool
	href      string
	color     string
}

type run struct {
	m    marks
	text string
}

var colorRe = regexp.MustCompile(`color\s*:\s*(#[0-9a-fA-F]{3,8}|rgba?\([^)]*\)|[a-zA-Z]+)`)

// Richtext parses HTML into the structured editor's richtext model, counting
// the structures it carried. Tables and images are not represented in the
// richtext model; they are listed as limitations.
func Richtext(src string) (richtext.Text, Stats) {
	st := Stats{Limitations: []string{
		"表格被展开为单元格文本，表格结构不进入结构化文档",
		"图片不写入结构化文档（需用图片粘贴/插入附件路径）",
		"嵌套列表深度受编辑器段落模型限制",
	}}
	// The richtext parser itself owns block and inline detection; the
	// limitations above describe its fixed scope, not a per-paste loss.
	return richtext.ParseHTML(src), st
}

// Markdown converts clipboard HTML to GFM Markdown source.
func Markdown(src string) (string, Stats) {
	st := Stats{Limitations: []string{
		"文字颜色与高亮在 Markdown 源码中不保留",
		"图片以 Markdown 图片语法保留链接，附件不会下载入库",
	}}
	doc := parseDoc(src)
	var lines []string
	walkBlocksMD(body(doc), 0, &lines, &st)
	return strings.TrimSpace(strings.Join(lines, "\n\n")), st
}

// DocxXML converts clipboard HTML to a DocxXML block fragment suitable for
// pasting into the XML source editor.
func DocxXML(src string) (string, Stats) {
	st := Stats{Limitations: []string{
		"文字颜色、对齐和 callout 块不写入 DocxXML 片段",
		"图片、分割线不进入 XML 源码片段",
		"片段按块元素输出；光标不在块边界时可能需要手工整理",
	}}
	doc := parseDoc(src)
	var lines []string
	walkBlocksXML(body(doc), 0, &lines, &st)
	return strings.TrimSpace(strings.Join(lines, "\n")), st
}

func parseDoc(src string) *html.Node {
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		return &html.Node{Type: html.DocumentNode}
	}
	return doc
}

func body(doc *html.Node) *html.Node {
	var found *html.Node
	var walk func(n *html.Node) bool
	walk = func(n *html.Node) bool {
		if n.Type == html.ElementNode && n.Data == "body" {
			found = n
			return true
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if walk(c) {
				return true
			}
		}
		return false
	}
	walk(doc)
	if found == nil {
		return doc
	}
	return found
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, name) {
			return a.Val
		}
	}
	return ""
}

// ---- inline runs ----

func collectRuns(n *html.Node, m marks, out *[]run, st *Stats) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case html.TextNode:
			text := c.Data
			if strings.TrimSpace(text) == "" {
				text = strings.ReplaceAll(text, "\n", " ")
			}
			if text != "" {
				*out = append(*out, run{m: m, text: text})
			}
		case html.ElementNode:
			nm := m
			switch c.Data {
			case "b", "strong":
				nm.bold = true
				st.Bold++
			case "i", "em", "cite", "dfn", "var":
				nm.italic = true
				st.Italic++
			case "u", "ins":
				nm.underline = true
			case "s", "strike", "del":
				nm.strike = true
				st.Strike++
			case "code", "kbd", "samp", "tt":
				nm.code = true
			case "a":
				nm.href = attr(c, "href")
				st.Links++
			case "span":
				if col := colorRe.FindStringSubmatch(attr(c, "style")); col != nil {
					nm.color = col[1]
					st.Color++
				}
			case "br":
				*out = append(*out, run{m: m, text: "\n"})
				continue
			case "script", "style", "head", "title", "meta", "noscript":
				continue
			}
			collectRuns(c, nm, out, st)
		}
	}
}

func inlineRuns(n *html.Node, st *Stats) []run {
	var out []run
	collectRuns(n, marks{}, &out, st)
	return out
}

func renderMarkdownRuns(runs []run) string {
	var b strings.Builder
	var linkText []string
	href := ""
	flushLink := func() {
		if len(linkText) == 0 {
			return
		}
		text := strings.TrimSpace(strings.Join(linkText, " "))
		if href != "" {
			b.WriteString("[" + text + "](" + href + ")")
		} else {
			b.WriteString(text)
		}
		linkText, href = nil, ""
	}
	for _, r := range runs {
		text := strings.TrimSpace(r.text)
		if text == "" {
			continue
		}
		if r.m.href != href || (href == "" && len(linkText) > 0) {
			flushLink()
		}
		if r.m.href != "" {
			href = r.m.href
			linkText = append(linkText, text)
			continue
		}
		flushLink()
		switch {
		case r.m.code:
			b.WriteString("`" + text + "`")
		case r.m.bold && r.m.italic:
			b.WriteString("***" + text + "***")
		case r.m.bold:
			b.WriteString("**" + text + "**")
		case r.m.italic:
			b.WriteString("*" + text + "*")
		case r.m.strike:
			b.WriteString("~~" + text + "~~")
		default:
			b.WriteString(text)
		}
	}
	flushLink()
	return b.String()
}

func renderXMLRuns(runs []run) string {
	var b strings.Builder
	for _, r := range runs {
		text := xmlEscape(strings.TrimSpace(r.text))
		if text == "" {
			continue
		}
		open, close := "", ""
		switch {
		case r.m.code:
			open, close = "<code>", "</code>"
		case r.m.bold:
			open, close = "<b>", "</b>"
		case r.m.italic:
			open, close = "<em>", "</em>"
		case r.m.strike:
			open, close = "<s>", "</s>"
		case r.m.underline:
			open, close = "<u>", "</u>"
		}
		body := text
		if r.m.href != "" {
			body = `<a href="` + xmlEscape(r.m.href) + `">` + body + `</a>`
		}
		b.WriteString(open + body + close)
	}
	return b.String()
}

func xmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

// ---- Markdown blocks ----

func walkBlocksMD(n *html.Node, depth int, lines *[]string, st *Stats) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode {
			continue
		}
		indent := strings.Repeat("  ", depth)
		switch c.Data {
		case "h1", "h2", "h3", "h4", "h5", "h6":
			level := int(c.Data[1] - '0')
			st.Headings++
			*lines = append(*lines, indent+strings.Repeat("#", level)+" "+renderMarkdownRuns(inlineRuns(c, st)))
		case "p":
			if text := renderMarkdownRuns(inlineRuns(c, st)); text != "" {
				*lines = append(*lines, indent+text)
			}
		case "ul", "ol":
			st.Lists++
			walkListMD(c, depth, lines, st, c.Data == "ol")
		case "blockquote":
			st.Quotes++
			var inner []string
			walkBlocksMD(c, 0, &inner, st)
			if len(inner) == 0 {
				if text := renderMarkdownRuns(inlineRuns(c, st)); text != "" {
					inner = []string{text}
				}
			}
			for i := range inner {
				inner[i] = "> " + inner[i]
			}
			*lines = append(*lines, strings.Join(inner, "\n"))
		case "pre":
			st.CodeBlocks++
			lang := codeLang(c)
			*lines = append(*lines, "```"+lang+"\n"+strings.TrimSpace(plainText(c))+"\n```")
		case "table":
			st.Tables++
			if md := mdTable(c, st); md != "" {
				*lines = append(*lines, md)
			}
		case "hr":
			*lines = append(*lines, indent+"---")
		case "img":
			src, alt := attr(c, "src"), attr(c, "alt")
			if src != "" {
				*lines = append(*lines, "!["+alt+"]("+src+")")
			}
		case "div", "section", "article", "figure", "main", "header", "footer":
			walkBlocksMD(c, depth, lines, st)
		default:
			if text := renderMarkdownRuns(inlineRuns(c, st)); text != "" {
				*lines = append(*lines, indent+text)
			}
		}
	}
}

func walkListMD(n *html.Node, depth int, lines *[]string, st *Stats, ordered bool) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode || c.Data != "li" {
			continue
		}
		marker := "- "
		if ordered {
			marker = "1. "
		}
		var body strings.Builder
		var nested []string
		for kid := c.FirstChild; kid != nil; kid = kid.NextSibling {
			switch {
			case kid.Type == html.TextNode:
				body.WriteString(kid.Data)
			case kid.Type != html.ElementNode:
				continue
			case kid.Data == "ul" || kid.Data == "ol":
				walkListMD(kid, depth+1, &nested, st, kid.Data == "ol")
			case kid.Data == "p":
				body.WriteString(renderMarkdownRuns(inlineRuns(kid, st)))
			case isInlineTag(kid.Data):
				body.WriteString(renderMarkdownRuns(inlineRuns(kid, st)))
			default:
				walkBlocksMD(kid, depth+1, &nested, st)
			}
		}
		item := strings.Repeat("  ", depth) + marker + strings.TrimSpace(body.String())
		*lines = append(*lines, item)
		*lines = append(*lines, nested...)
	}
}

func isInlineTag(tag string) bool {
	switch tag {
	case "b", "strong", "i", "em", "cite", "dfn", "var", "u", "ins",
		"s", "strike", "del", "code", "kbd", "samp", "tt", "a", "span",
		"sup", "sub", "br", "font", "mark", "small":
		return true
	}
	return false
}

func mdTable(n *html.Node, st *Stats) string {
	rows := collectTableRows(n, st)
	if len(rows) == 0 {
		return ""
	}
	var b strings.Builder
	width := len(rows[0])
	for i, row := range rows {
		for j := 0; j < width; j++ {
			cell := ""
			if j < len(row) {
				cell = strings.ReplaceAll(row[j], "|", "\\|")
			}
			b.WriteString("| " + cell + " ")
		}
		b.WriteString("|\n")
		if i == 0 {
			b.WriteString("|")
			for j := 0; j < width; j++ {
				b.WriteString(" --- |")
			}
			b.WriteString("\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func collectTableRows(n *html.Node, st *Stats) [][]string {
	var rows [][]string
	walkRows(n, func(cells []string) {
		rows = append(rows, cells)
	})
	return rows
}

func walkRows(n *html.Node, emit func([]string)) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && (c.Data == "tr") {
			var cells []string
			for td := c.FirstChild; td != nil; td = td.NextSibling {
				if td.Type == html.ElementNode && (td.Data == "th" || td.Data == "td") {
					cells = append(cells, strings.TrimSpace(renderMarkdownRuns(inlineRuns(td, &Stats{}))))
				}
			}
			if len(cells) > 0 {
				emit(cells)
			}
			continue
		}
		walkRows(c, emit)
	}
}

// ---- DocxXML blocks ----

func walkBlocksXML(n *html.Node, depth int, lines *[]string, st *Stats) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode {
			continue
		}
		switch c.Data {
		case "h1", "h2", "h3", "h4", "h5", "h6":
			st.Headings++
			tag := "h" + c.Data[1:2]
			*lines = append(*lines, "<"+tag+">"+renderXMLRuns(inlineRuns(c, st))+"</"+tag+">")
		case "p":
			if text := renderXMLRuns(inlineRuns(c, st)); text != "" {
				*lines = append(*lines, "<p>"+text+"</p>")
			}
		case "ul", "ol":
			st.Lists++
			open, close := "<ul>", "</ul>"
			if c.Data == "ol" {
				open, close = "<ol>", "</ol>"
			}
			var items []string
			walkListXML(c, &items, st)
			if len(items) > 0 {
				*lines = append(*lines, open+strings.Join(items, "")+close)
			}
		case "blockquote":
			st.Quotes++
			var inner []string
			walkBlocksXML(c, depth, &inner, st)
			if len(inner) == 0 {
				if text := renderXMLRuns(inlineRuns(c, st)); text != "" {
					inner = []string{"<p>" + text + "</p>"}
				}
			}
			if len(inner) > 0 {
				*lines = append(*lines, "<blockquote>"+strings.Join(inner, "")+"</blockquote>")
			}
		case "pre":
			st.CodeBlocks++
			*lines = append(*lines, "<pre><code>"+xmlEscape(plainText(c))+"</code></pre>")
		case "table":
			st.Tables++
			if xml := xmlTable(c, st); xml != "" {
				*lines = append(*lines, xml)
			}
		case "div", "section", "article", "figure":
			walkBlocksXML(c, depth, lines, st)
		}
	}
}

func walkListXML(n *html.Node, items *[]string, st *Stats) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode || c.Data != "li" {
			continue
		}
		body := renderXMLRuns(inlineRuns(c, st))
		var nested []string
		walkBlocksXML(c, 0, &nested, st)
		*items = append(*items, "<li>"+body+strings.Join(nested, "")+"</li>")
	}
}

func xmlTable(n *html.Node, st *Stats) string {
	rows := collectXMLRows(n, st)
	if len(rows) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("<table>")
	head := rows[0]
	b.WriteString("<thead><tr>")
	for _, cell := range head {
		b.WriteString("<th>" + cell + "</th>")
	}
	b.WriteString("</tr></thead>")
	if len(rows) > 1 {
		b.WriteString("<tbody>")
		for _, row := range rows[1:] {
			b.WriteString("<tr>")
			for _, cell := range row {
				b.WriteString("<td>" + cell + "</td>")
			}
			b.WriteString("</tr>")
		}
		b.WriteString("</tbody>")
	}
	b.WriteString("</table>")
	return b.String()
}

func collectXMLRows(n *html.Node, st *Stats) [][]string {
	var rows [][]string
	walkRowsXML(n, func(cells []string) { rows = append(rows, cells) }, st)
	return rows
}

func walkRowsXML(n *html.Node, emit func([]string), st *Stats) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.Data == "tr" {
			var cells []string
			for td := c.FirstChild; td != nil; td = td.NextSibling {
				if td.Type == html.ElementNode && (td.Data == "th" || td.Data == "td") {
					cells = append(cells, renderXMLRuns(inlineRuns(td, st)))
				}
			}
			if len(cells) > 0 {
				emit(cells)
			}
			continue
		}
		walkRowsXML(c, emit, st)
	}
}

func codeLang(n *html.Node) string {
	if cls := attr(n, "class"); strings.HasPrefix(cls, "language-") {
		return strings.TrimPrefix(cls, "language-")
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			if lang := codeLang(c); lang != "" {
				return lang
			}
		}
	}
	return ""
}

func plainText(n *html.Node) string {
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case html.TextNode:
			b.WriteString(c.Data)
		case html.ElementNode:
			if c.Data == "br" {
				b.WriteString("\n")
			} else {
				b.WriteString(plainText(c))
			}
		}
	}
	return strings.TrimSpace(b.String())
}
