// Package docxml reads DocxXML into a small generic tree and renders the
// parts Gedit can show as Markdown. The original XML is never changed.
package docxml

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"
)

// View is what a DocxXML page shows in the reading pane.
type View struct {
	Title    string
	Markdown string
}

type node struct {
	Name      string
	Attrs     map[string]string
	AttrOrder []string
	Text      string
	Items     []item
	Children  []*node
	// Start and End are the byte span of the element in the source, so a
	// block the structured editor keeps as source can be copied back verbatim.
	// Raw is that source slice, preserved when the block has no Markdown form.
	Start int64
	End   int64
	Raw   string
}

// item keeps text and child elements in the order they were in the
// source, so spaces between inline elements survive the tree.
type item struct {
	text  string
	child *node
}

// Parse reads an XML document into a tree. It accepts a single root block,
// a list of top-level blocks, or a wrapper such as <document>.
func Parse(src string) (*node, error) {
	dec := xml.NewDecoder(strings.NewReader(src))
	root := &node{Name: "#document"}
	stack := []*node{root}
	for {
		off := dec.InputOffset()
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &node{Name: t.Name.Local, Attrs: map[string]string{}, Start: off}
			for _, a := range t.Attr {
				n.Attrs[a.Name.Local] = a.Value
				n.AttrOrder = append(n.AttrOrder, a.Name.Local)
			}
			parent := stack[len(stack)-1]
			parent.Children = append(parent.Children, n)
			parent.Items = append(parent.Items, item{child: n})
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 1 {
				n := stack[len(stack)-1]
				n.End = dec.InputOffset()
				if e, s := n.End, n.Start; e > s && e <= int64(len(src)) {
					n.Raw = src[s:e]
				}
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			n := stack[len(stack)-1]
			n.Text += string(t)
			n.Items = append(n.Items, item{text: string(t)})
		}
	}
	if len(root.Children) == 0 {
		return nil, errors.New("empty DocxXML")
	}
	return root, nil
}

// ToMarkdown renders the page's title, headings, paragraphs, lists, code,
// quotes, callouts, tables, images and links as Markdown for the viewer.
// Blocks Gedit does not implement yet are named instead of drawn.
func ToMarkdown(src string) (View, error) {
	root, err := Parse(src)
	if err != nil {
		return View{}, err
	}
	var title string
	for _, c := range root.Children {
		if c.Name == "title" {
			title = strings.TrimSpace(textOf(c))
			break
		}
	}
	var out strings.Builder
	renderBlocks(root.Children, &out)
	return View{Title: title, Markdown: strings.TrimSpace(out.String())}, nil
}

func renderBlocks(nodes []*node, out *strings.Builder) {
	for _, n := range nodes {
		switch n.Name {
		case "title", "properties", "comments":
			// The title is the document header; the other two are metadata.
		case "h1", "h2", "h3", "h4", "h5", "h6", "h7", "h8", "h9":
			level := int(n.Name[1] - '0')
			if level > 6 {
				level = 6
			}
			out.WriteString(strings.Repeat("#", level))
			out.WriteString(" ")
			out.WriteString(inline(n))
			out.WriteString("\n\n")
		case "p":
			s := strings.TrimSpace(inline(n))
			if s != "" {
				out.WriteString(s)
				out.WriteString("\n\n")
			}
		case "ul", "ol":
			renderList(n, 0, out)
			out.WriteString("\n")
		case "checkbox":
			renderCheckbox(n, 0, out)
			out.WriteString("\n")
		case "blockquote":
			body := renderChildren(n)
			for _, line := range strings.Split(strings.TrimRight(body, "\n"), "\n") {
				out.WriteString("> ")
				out.WriteString(line)
				out.WriteString("\n")
			}
			out.WriteString("\n")
		case "pre":
			lang := n.Attrs["lang"]
			code := textOf(n)
			out.WriteString("```")
			out.WriteString(lang)
			out.WriteString("\n")
			out.WriteString(strings.TrimRight(code, "\n"))
			out.WriteString("\n```\n\n")
		case "hr":
			out.WriteString("---\n\n")
		case "callout":
			body := renderChildren(n)
			if body != "" {
				for _, line := range strings.Split(strings.TrimRight(body, "\n"), "\n") {
					out.WriteString("> ")
					out.WriteString(line)
					out.WriteString("\n")
				}
				out.WriteString("\n")
			}
		case "img":
			writeImage(n, out)
		case "source":
			name := n.Attrs["name"]
			if name == "" {
				name = n.Attrs["path"]
			}
			if name != "" {
				fmt.Fprintf(out, "📎 %s\n\n", escape(name))
			}
		case "figure":
			renderBlocks(n.Children, out)
		case "table":
			renderTable(n, out)
		case "grid", "column", "document", "doc", "fragment":
			renderBlocks(n.Children, out)
		case "whiteboard":
			out.WriteString("> 画板未实现（已在本次重写中排除）\n\n")
		case "datatable":
			out.WriteString("> 数据表将在 I5 实现\n\n")
		case "sheet":
			out.WriteString("> 表格将在后续迭代实现\n\n")
		case "bookmark":
			title := n.Attrs["title"]
			href := n.Attrs["href"]
			if href != "" {
				fmt.Fprintf(out, "[%s](%s)\n\n", escape(title), href)
			}
		default:
			// Unknown blocks get a placeholder comment and keep their source
			// verbatim, so Markdown export never silently drops a block the
			// structured editor has no form for.
			if n.Raw != "" {
				fmt.Fprintf(out, "<!-- gedit:unsupported: <%s> preserved verbatim -->\n", n.Name)
				writeRawFence(out, n.Raw)
				out.WriteString("\n")
			} else if body := strings.TrimSpace(inline(n)); body != "" {
				out.WriteString(body)
				out.WriteString("\n\n")
			}
		}
	}
}

func renderList(n *node, depth int, out *strings.Builder) {
	for _, li := range childrenNamed(n, "li") {
		indent := strings.Repeat("  ", depth)
		marker := "- "
		if n.Name == "ol" {
			marker = "1. "
		}
		text := strings.TrimSpace(inlineShallow(li))
		out.WriteString(indent)
		out.WriteString(marker)
		out.WriteString(text)
		out.WriteString("\n")
		for _, child := range li.Children {
			if child.Name == "ul" || child.Name == "ol" {
				renderList(child, depth+1, out)
			} else if child.Name == "p" {
				s := strings.TrimSpace(inline(child))
				if s != "" {
					out.WriteString(indent)
					out.WriteString("  ")
					out.WriteString(s)
					out.WriteString("\n")
				}
			} else if child.Name == "checkbox" {
				renderCheckbox(child, depth+1, out)
			}
		}
	}
}

func renderCheckbox(n *node, depth int, out *strings.Builder) {
	box := "[ ]"
	if n.Attrs["done"] == "true" {
		box = "[x]"
	}
	indent := strings.Repeat("  ", depth)
	fmt.Fprintf(out, "%s- %s %s\n", indent, box, strings.TrimSpace(inlineShallow(n)))
	for _, c := range n.Children {
		if c.Name == "checkbox" {
			renderCheckbox(c, depth+1, out)
		}
	}
}

// writeRawFence preserves an unsupported block's source in a fenced block,
// choosing a four-backtick fence when the source itself contains triples.
func writeRawFence(out *strings.Builder, raw string) {
	fence := "```"
	if strings.Contains(raw, "```") {
		fence = "````"
	}
	out.WriteString(fence + "xml\n")
	out.WriteString(strings.TrimRight(raw, "\n"))
	out.WriteString("\n" + fence + "\n")
}

func writeImage(n *node, out *strings.Builder) {
	src := n.Attrs["path"]
	if src == "" {
		src = n.Attrs["href"]
	}
	if src == "" {
		return
	}
	caption := n.Attrs["caption"]
	if caption == "" {
		caption = "图片"
	}
	fmt.Fprintf(out, "![%s](%s)\n\n", escape(caption), src)
}

func renderTable(n *node, out *strings.Builder) {
	var rows [][]string
	var header []string
	for _, sec := range n.Children {
		if sec.Name != "thead" && sec.Name != "tbody" {
			continue
		}
		for _, tr := range childrenNamed(sec, "tr") {
			var cells []string
			for _, td := range tr.Children {
				if td.Name != "td" && td.Name != "th" {
					continue
				}
				cell := strings.TrimSpace(cellMarkdown(td))
				cell = strings.ReplaceAll(cell, "\n", "<br>")
				cell = strings.ReplaceAll(cell, "|", "\\|")
				cells = append(cells, cell)
			}
			if sec.Name == "thead" && header == nil {
				header = cells
			} else {
				rows = append(rows, cells)
			}
		}
	}
	if header == nil && len(rows) > 0 {
		header, rows = rows[0], rows[1:]
	}
	if len(header) == 0 {
		return
	}
	width := len(header)
	for _, r := range rows {
		if len(r) > width {
			width = len(r)
		}
	}
	if caption := n.Attrs["caption"]; caption != "" {
		fmt.Fprintf(out, "*%s*\n\n", escape(caption))
	}
	out.WriteString("|")
	for i := 0; i < width; i++ {
		cell := ""
		if i < len(header) {
			cell = header[i]
		}
		out.WriteString(" ")
		out.WriteString(cell)
		out.WriteString(" |")
	}
	out.WriteString("\n|")
	for i := 0; i < width; i++ {
		out.WriteString(" --- |")
	}
	out.WriteString("\n")
	for _, r := range rows {
		out.WriteString("|")
		for i := 0; i < width; i++ {
			cell := ""
			if i < len(r) {
				cell = r[i]
			}
			out.WriteString(" ")
			out.WriteString(cell)
			out.WriteString(" |")
		}
		out.WriteString("\n")
	}
	out.WriteString("\n")
}

func cellMarkdown(n *node) string {
	for _, c := range n.Children {
		if isBlock(c.Name) {
			return renderChildren(n)
		}
	}
	return inline(n)
}

func renderChildren(n *node) string {
	var b strings.Builder
	renderBlocks(n.Children, &b)
	return strings.TrimSpace(b.String())
}

func inline(n *node) string {
	var b strings.Builder
	inlineInto(n, &b)
	return strings.TrimSpace(b.String())
}

// inlineShallow renders a node's own text and inline children, but not
// nested block children such as lists or paragraphs.
func inlineShallow(n *node) string {
	var b strings.Builder
	inlineParts(n, &b, true)
	return strings.TrimSpace(b.String())
}

func inlineInto(n *node, b *strings.Builder) {
	inlineParts(n, b, false)
}

func inlineParts(n *node, b *strings.Builder, shallow bool) {
	if len(n.Items) == 0 {
		b.WriteString(escape(n.Text))
		return
	}
	for _, it := range n.Items {
		if it.child == nil {
			b.WriteString(escape(it.text))
			continue
		}
		if shallow && isBlock(it.child.Name) {
			continue
		}
		inlineNode(it.child, b)
	}
}

func inlineNode(n *node, b *strings.Builder) {
	switch n.Name {
	case "b", "strong":
		b.WriteString("**")
		inlineInto(n, b)
		b.WriteString("**")
	case "i", "em":
		b.WriteString("*")
		inlineInto(n, b)
		b.WriteString("*")
	case "u":
		b.WriteString("<u>")
		inlineInto(n, b)
		b.WriteString("</u>")
	case "del", "s", "strike":
		b.WriteString("~~")
		inlineInto(n, b)
		b.WriteString("~~")
	case "code":
		b.WriteString("`")
		b.WriteString(strings.ReplaceAll(textOf(n), "`", "\\`"))
		b.WriteString("`")
	case "a":
		href := n.Attrs["href"]
		label := strings.TrimSpace(inline(n))
		if href == "" {
			b.WriteString(label)
		} else {
			fmt.Fprintf(b, "[%s](%s)", label, href)
		}
	case "cite":
		href := n.Attrs["href"]
		label := strings.TrimSpace(inline(n))
		if label == "" {
			if n.Attrs["type"] == "user" {
				label = "@用户"
			} else {
				label = "引用"
			}
		}
		if href == "" {
			b.WriteString(escape(label))
		} else {
			fmt.Fprintf(b, "[%s](%s)", label, href)
		}
	case "latex":
		b.WriteString("`")
		b.WriteString(strings.ReplaceAll(textOf(n), "`", "\\`"))
		b.WriteString("`")
	case "br":
		b.WriteString("<br>")
	case "footnote-ref":
		fmt.Fprintf(b, "[^%s]", n.Attrs["id"])
	case "span", "p", "checkbox", "li", "title":
		inlineInto(n, b)
	case "img":
		writeImage(n, b)
	default:
		if !isBlock(n.Name) {
			inlineInto(n, b)
		}
	}
}

func isBlock(name string) bool {
	switch name {
	case "p", "ul", "ol", "li", "checkbox", "blockquote", "pre", "hr", "callout",
		"img", "source", "figure", "table", "grid", "column", "whiteboard", "datatable", "sheet", "bookmark",
		"h1", "h2", "h3", "h4", "h5", "h6", "h7", "h8", "h9", "comments", "properties", "title":
		return true
	default:
		return false
	}
}

func childrenNamed(n *node, name string) []*node {
	var out []*node
	for _, c := range n.Children {
		if c.Name == name {
			out = append(out, c)
		}
	}
	return out
}

func textOf(n *node) string {
	var b strings.Builder
	textInto(n, &b)
	return b.String()
}

func textInto(n *node, b *strings.Builder) {
	if len(n.Items) == 0 {
		b.WriteString(n.Text)
		return
	}
	for _, it := range n.Items {
		if it.child == nil {
			b.WriteString(it.text)
			continue
		}
		if it.child.Name == "br" {
			b.WriteString("\n")
			continue
		}
		textInto(it.child, b)
	}
}

func escape(s string) string {
	r := strings.NewReplacer(
		"\\", "\\\\",
		"*", "\\*",
		"_", "\\_",
		"[", "\\[",
		"]", "\\]",
		"`", "\\`",
	)
	return r.Replace(s)
}

// PlainTitle is the title with inline markup removed.
func PlainTitle(n *node) string {
	s := strings.TrimSpace(textOf(n))
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
}

// PlainText returns the concatenated character data of src with whitespace
// collapsed, dropping element tags and attributes. It is the readable text
// used for matching and backlink context, not a block-level rendering.
func PlainText(src string) string {
	dec := xml.NewDecoder(strings.NewReader(src))
	var b strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if cd, ok := tok.(xml.CharData); ok {
			b.Write(cd)
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(strings.ReplaceAll(b.String(), "\r", " ")), " ")
}
