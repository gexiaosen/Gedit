// Package docxml reads DocxXML into a small generic tree and renders the
// parts Gedit can show as Markdown. The original XML is never changed.
package docxml

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/gexiaosen/gedit/internal/richmeta"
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
	return renderMarkdown(src, false)
}

// ToMarkdownExport renders the page as Markdown for export instead of the
// reading pane. Blocks the structured editor has no form for degrade to plain
// Markdown without losing content: a document link becomes a [[wiki link]],
// a footnote keeps its reference, and math keeps its source in a code span.
func ToMarkdownExport(src string) (View, error) {
	return renderMarkdown(src, true)
}

func renderMarkdown(src string, export bool) (View, error) {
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
	renderBlocks(root.Children, &out, export)
	return View{Title: title, Markdown: strings.TrimSpace(out.String())}, nil
}

// DocLink is a reference from one document to another: a Quiet
// `<cite type="doc" href="relative/page.xml">` (or the legacy `<doc-link>`
// alias). Target is the href when present, otherwise the doc-id. Rel is the
// href resolved against the source document's directory as a clean
// library-relative path; it is empty when the link targets a doc-id, an
// external URL, or escapes the library root.
type DocLink struct {
	Target string
	Title  string
	Rel    string
	ByID   bool
}

// DocLinks lists every document link in src, in source order, walking nested
// blocks as well as top-level elements. sourceRel is the library-relative
// path of the document src lives in; it lets each href be resolved to a
// library-relative path for backlink matching. It is shared by the backlink
// pane, the outgoing-link list and the app's in-app open handler.
func DocLinks(src, sourceRel string) []DocLink {
	root, err := Parse(src)
	if err != nil {
		return nil
	}
	var out []DocLink
	var walk func(n *node)
	walk = func(n *node) {
		if dl, ok := docLinkOf(n); ok {
			if !dl.ByID {
				dl.Rel = ResolveLinkRel(sourceRel, dl.Target)
			}
			out = append(out, dl)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	for _, c := range root.Children {
		walk(c)
	}
	return out
}

// ResolveLinkRel turns an href relative to the source document into a clean
// library-relative path using slash separators. It returns an empty string
// when the href is empty, an external URL, absolute, carries no path, or
// resolves above the library root.
func ResolveLinkRel(sourceRel, href string) string {
	href = strings.TrimSpace(href)
	if href == "" {
		return ""
	}
	if strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") ||
		strings.HasPrefix(href, "mailto:") || strings.HasPrefix(href, "gedit-doc-id://") {
		return ""
	}
	if i := strings.IndexByte(href, '#'); i >= 0 {
		href = href[:i]
	}
	if i := strings.IndexByte(href, '?'); i >= 0 {
		href = href[:i]
	}
	href = strings.TrimSpace(href)
	if href == "" || strings.HasPrefix(href, "/") {
		return ""
	}
	dir := filepath.Dir(filepath.FromSlash(sourceRel))
	joined := filepath.Clean(filepath.Join(dir, filepath.FromSlash(href)))
	joined = filepath.ToSlash(joined)
	if joined == "." || joined == ".." || strings.HasPrefix(joined, "../") {
		return ""
	}
	return joined
}

// docLinkOf recognizes a document-link element: Quiet's `<cite type="doc">`
// or the `<doc-link>` alias. A missing target leaves it a plain cite.
func docLinkOf(n *node) (DocLink, bool) {
	isDoc := n.Name == "doc-link" || (n.Name == "cite" && n.Attrs["type"] == "doc")
	if !isDoc {
		return DocLink{}, false
	}
	target := strings.TrimSpace(n.Attrs["href"])
	byID := false
	if target == "" {
		target = strings.TrimSpace(n.Attrs["doc-id"])
		byID = target != ""
	}
	if target == "" {
		return DocLink{}, false
	}
	title := strings.TrimSpace(textOf(n))
	if title == "" {
		title = baseName(target)
	}
	return DocLink{Target: target, Title: title, ByID: byID}, true
}

func baseName(target string) string {
	if i := strings.LastIndexAny(target, "/\\"); i >= 0 {
		target = target[i+1:]
	}
	return strings.TrimSuffix(target, filepathExt(target))
}

func filepathExt(p string) string {
	i := strings.LastIndexByte(p, '.')
	if i < 0 {
		return ""
	}
	return p[i:]
}

func renderBlocks(nodes []*node, out *strings.Builder, export bool) {
	var listLast int
	listPending := false
	for _, n := range nodes {
		if n.Name != "ol" {
			listPending = false
		}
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
			out.WriteString(inline(n, export))
			out.WriteString("\n\n")
		case "p":
			s := strings.TrimSpace(inline(n, export))
			if s != "" {
				out.WriteString(s)
				out.WriteString("\n\n")
			}
		case "ul", "ol":
			numbers := []int(nil)
			var num ListNumbering
			if n.Name == "ol" {
				num = ParseListNumbering(n.Attrs)
				numbers = num.Numbers(len(childrenNamed(n, "li")), listLast, listPending)
				if len(numbers) > 0 {
					listLast = numbers[len(numbers)-1]
					listPending = true
				}
			}
			renderList(n, 0, out, export, numbers)
			if num.Mode != "" {
				fmt.Fprintf(out, "<!-- gedit:ol numbering=%q start=%d -->\n", num.Mode, num.Start)
			}
			out.WriteString("\n")
		case "checkbox":
			renderCheckbox(n, 0, out, export)
			out.WriteString("\n")
		case "blockquote":
			body := renderChildren(n, export)
			for _, line := range strings.Split(strings.TrimRight(body, "\n"), "\n") {
				out.WriteString("> ")
				out.WriteString(line)
				out.WriteString("\n")
			}
			out.WriteString("\n")
		case "pre":
			if cm := preComment(n); cm != "" {
				out.WriteString(cm)
			}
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
			if cm := calloutComment(n); cm != "" {
				out.WriteString(cm)
			}
			if heading := calloutHeading(n); heading != "" {
				out.WriteString("> " + heading + "\n")
			}
			body := renderChildren(n, export)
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
			renderBlocks(n.Children, out, export)
		case "table":
			renderTable(n, out, export)
		case "grid", "column", "document", "doc", "fragment":
			renderBlocks(n.Children, out, export)
		case "cite", "doc-link":
			if dl, ok := docLinkOf(n); ok {
				writeDocLinkBlock(n, dl, out, export)
			} else {
				renderUnknownBlock(n, out, export)
			}
		case "sub-page-list":
			writeSubPageList(n, out, export)
		case "toc":
			writeTOC(n, out, export)
		case "math":
			writeMathBlock(n, out, export)
		case "whiteboard":
			out.WriteString("> 画板未实现（已在本次重写中排除）\n\n")
		case "datatable":
			writeDataTable(n, out, export)
		case "sheet":
			out.WriteString("> 表格将在后续迭代实现\n\n")
		case "bookmark":
			title := n.Attrs["title"]
			href := n.Attrs["href"]
			if href != "" {
				fmt.Fprintf(out, "[%s](%s)\n\n", escape(title), href)
			}
		case "countdown":
			writeCountdown(n, out, export)
		case "button":
			writeButton(n, out, export, false)
		case "time":
			writeTime(n, out, export, false)
		default:
			renderUnknownBlock(n, out, export)
		}
	}
}

// renderUnknownBlock keeps a block the structured editor cannot model: the
// source stays verbatim in a fenced block in both the reader and the Markdown
// export, so nothing drops on the way out.
func renderUnknownBlock(n *node, out *strings.Builder, export bool) {
	if n.Raw != "" {
		fmt.Fprintf(out, "<!-- gedit:unsupported: <%s> preserved verbatim -->\n", n.Name)
		writeRawFence(out, n.Raw)
		out.WriteString("\n")
	} else if body := strings.TrimSpace(inline(n, export)); body != "" {
		out.WriteString(body)
		out.WriteString("\n\n")
	}
}

// writeDocLinkBlock renders a document link standing on its own as a card: the
// title links into the app, the relative path stays visible beside it. In the
// Markdown export the card degrades to a [[wiki link]] so the reference
// survives outside Gedit.
func writeDocLinkBlock(n *node, dl DocLink, out *strings.Builder, export bool) {
	if export {
		fmt.Fprintf(out, "[[%s]]\n\n", escape(dl.Title))
		return
	}
	dest := docLinkDest(dl)
	out.WriteString("> 📄 ")
	fmt.Fprintf(out, "[%s](%s)\n", escape(dl.Title), dest)
	fmt.Fprintf(out, "> `%s`\n\n", escape(dl.Target))
}

// docLinkDest encodes a document link as an internal destination the app's
// OnLink handler recognizes; doc-id links use a separate scheme because an id
// never resolves as a library-relative path.
func docLinkDest(dl DocLink) string {
	scheme := "gedit-doc://"
	if dl.ByID {
		scheme = "gedit-doc-id://"
	}
	return scheme + url.QueryEscape(dl.Target)
}

func writeSubPageList(n *node, out *strings.Builder, export bool) {
	if export {
		out.WriteString("<!-- gedit:sub-page-list 子页面列表 -->\n\n")
		return
	}
	// The reader renders the block through the ```sub-page-list fence hook,
	// which lists the library's child pages; the fence itself carries no data.
	out.WriteString("```sub-page-list\n```\n\n")
}

// writeDataTable serializes an embedded data-table block as a ```datatable
// fence: an optional `src: <path>` first line, then the inline CSV rows kept
// verbatim from the block's `<p>` children.
func writeDataTable(n *node, out *strings.Builder, export bool) {
	block := ParseDataBlockNode(n)
	out.WriteString("```datatable\n")
	if block.Src != "" {
		fmt.Fprintf(out, "src: %s\n", escape(block.Src))
	}
	for _, p := range n.Children {
		if p.Name != "p" {
			continue
		}
		out.WriteString(strings.TrimSuffix(textOf(p), "\n"))
		out.WriteString("\n")
	}
	out.WriteString("```\n\n")
}

func writeTOC(n *node, out *strings.Builder, export bool) {
	if export {
		out.WriteString("<!-- gedit:toc 目录块 -->\n\n")
		return
	}
	out.WriteString("> 📑 目录块（Gedit 暂不自动生成目录，源码已原样保留）\n\n")
}

// writeMathBlock keeps a math block's source verbatim: Gedit draws no LaTeX and
// adds no math dependency, the source stays readable in a code block.
func writeMathBlock(n *node, out *strings.Builder, export bool) {
	code := strings.TrimRight(textOf(n), "\n")
	if export {
		out.WriteString("```math\n")
		out.WriteString(code)
		out.WriteString("\n```\n\n")
		return
	}
	out.WriteString("> 公式（源码保留，不渲染 LaTeX）：`")
	out.WriteString(strings.ReplaceAll(strings.TrimSpace(code), "`", "\\`"))
	out.WriteString("`\n\n")
}

func renderList(n *node, depth int, out *strings.Builder, export bool, numbers []int) {
	items := childrenNamed(n, "li")
	num := ParseListNumbering(n.Attrs)
	if n.Name == "ol" && numbers == nil {
		numbers = num.Numbers(len(items), 0, false)
	}
	for i, li := range items {
		indent := strings.Repeat("  ", depth)
		marker := "- "
		if n.Name == "ol" {
			if num.Mode == "" {
				marker = "1. "
			} else {
				marker = fmt.Sprintf("%d. ", numbers[i])
			}
		}
		text := strings.TrimSpace(inlineShallow(li, export))
		out.WriteString(indent)
		out.WriteString(marker)
		out.WriteString(text)
		out.WriteString("\n")
		for _, child := range li.Children {
			if child.Name == "ul" || child.Name == "ol" {
				renderList(child, depth+1, out, export, nil)
			} else if child.Name == "p" {
				s := strings.TrimSpace(inline(child, export))
				if s != "" {
					out.WriteString(indent)
					out.WriteString("  ")
					out.WriteString(s)
					out.WriteString("\n")
				}
			} else if child.Name == "checkbox" {
				renderCheckbox(child, depth+1, out, export)
			}
		}
	}
}

func renderCheckbox(n *node, depth int, out *strings.Builder, export bool) {
	box := "[ ]"
	if n.Attrs["done"] == "true" {
		box = "[x]"
	}
	indent := strings.Repeat("  ", depth)
	fmt.Fprintf(out, "%s- %s %s\n", indent, box, strings.TrimSpace(inlineShallow(n, export)))
	for _, c := range n.Children {
		if c.Name == "checkbox" {
			renderCheckbox(c, depth+1, out, export)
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
	caption := strings.TrimSpace(n.Attrs["caption"])
	meta := richmeta.Image{
		Width:  strings.TrimSpace(n.Attrs["width"]),
		Align:  richmeta.NormalizeAlign(n.Attrs["align"]),
		Crop:   richmeta.NormalizeCrop(parseFractions(n.Attrs["crop"])),
		Remote: preBoolAttr(n.Attrs["remote"]),
	}
	if meta.Width != "" || meta.Align != "" || len(meta.Crop) > 0 || meta.Remote != nil {
		if line, err := richmeta.Encode(richmeta.KindImage, meta); err == nil {
			out.WriteString(line + "\n")
		}
	}
	alt := caption
	if alt == "" {
		alt = "图片"
	}
	if caption != "" {
		fmt.Fprintf(out, "![%s](%s %q)\n\n", escape(alt), src, escape(caption))
	} else {
		fmt.Fprintf(out, "![%s](%s)\n\n", escape(alt), src)
	}
}

func renderTable(n *node, out *strings.Builder, export bool) {
	if cm := tableComment(n); cm != "" {
		out.WriteString(cm)
	}
	type placement struct {
		row, col, colSpan, rowSpan int
		text                       string
	}
	var placements []placement
	grid := map[string]bool{}
	rowIdx := -1
	headRow := -1
	for _, sec := range n.Children {
		if sec.Name != "thead" && sec.Name != "tbody" && sec.Name != "tfoot" {
			continue
		}
		head := sec.Name == "thead"
		for _, tr := range childrenNamed(sec, "tr") {
			rowIdx++
			if head && headRow < 0 {
				headRow = rowIdx
			}
			c := 0
			for _, td := range tr.Children {
				if td.Name != "td" && td.Name != "th" {
					continue
				}
				for grid[slotKey(rowIdx, c)] {
					c++
				}
				cs := spanAttr(td, "colspan")
				rs := spanAttr(td, "rowspan")
				cell := strings.TrimSpace(cellMarkdown(td, export))
				cell = strings.ReplaceAll(cell, "\n", "<br>")
				cell = strings.ReplaceAll(cell, "|", "\\|")
				for rr := rowIdx; rr < rowIdx+rs; rr++ {
					for cc := c; cc < c+cs; cc++ {
						grid[slotKey(rr, cc)] = true
					}
				}
				placements = append(placements, placement{rowIdx, c, cs, rs, cell})
				c += cs
			}
		}
	}
	if len(placements) == 0 {
		return
	}
	width := 0
	for _, p := range placements {
		if p.col+p.colSpan > width {
			width = p.col + p.colSpan
		}
	}
	rows := make([][]string, rowIdx+1)
	for i := range rows {
		rows[i] = make([]string, width)
	}
	for _, p := range placements {
		rows[p.row][p.col] = p.text
	}
	if headRow < 0 {
		headRow = 0
	}
	header := rows[headRow]
	var body [][]string
	for i, r := range rows {
		if i != headRow {
			body = append(body, r)
		}
	}
	if caption := n.Attrs["caption"]; caption != "" {
		fmt.Fprintf(out, "*%s*\n\n", escape(caption))
	}
	writeMdRow(out, header)
	out.WriteString("|")
	for i := 0; i < width; i++ {
		out.WriteString(" --- |")
	}
	out.WriteString("\n")
	for _, r := range body {
		writeMdRow(out, r)
	}
	out.WriteString("\n")
}

// preComment keeps the B03 code-block metadata (caption, label, wrap, line
// numbers) in a comment before the fence; an unset block keeps plain GFM.
func preComment(n *node) string {
	m := richmeta.Code{
		Caption: strings.TrimSpace(n.Attrs["caption"]),
		Label:   strings.TrimSpace(n.Attrs["label"]),
	}
	if p := preBoolAttr(n.Attrs["wrap"]); p != nil {
		m.Wrap = *p
	}
	if p := preBoolAttr(n.Attrs["line-numbers"]); p != nil {
		m.LineNumbers = *p
	}
	if p := preBoolAttr(n.Attrs["show-code"]); p != nil {
		m.ShowCode = p
	}
	if p := preBoolAttr(n.Attrs["raw"]); p != nil && *p {
		m.Raw = true
	}
	if richmeta.CodeEmpty(m) {
		return ""
	}
	line, err := richmeta.Encode(richmeta.KindCode, m)
	if err != nil {
		return ""
	}
	return line + "\n"
}

// calloutComment keeps the B02 callout type/title/collapsed/color in a
// comment beside the GitBook-style heading line.
func calloutComment(n *node) string {
	m := richmeta.Callout{
		Type:      richmeta.NormalizeCalloutType(n.Attrs["type"]),
		Title:     strings.TrimSpace(n.Attrs["title"]),
		Collapsed: n.Attrs["collapsed"] == "true",
		Color:     strings.TrimSpace(n.Attrs["color"]),
	}
	if m.Type == "" && m.Title == "" && !m.Collapsed && m.Color == "" {
		return ""
	}
	line, err := richmeta.Encode(richmeta.KindCallout, m)
	if err != nil {
		return ""
	}
	return line + "\n"
}

// calloutHeading renders the GitBook-style `> [!TYPE] Title` line a Markdown
// reader understands; the folding `-` marks a collapsed callout.
func calloutHeading(n *node) string {
	t := richmeta.NormalizeCalloutType(n.Attrs["type"])
	if t == "" {
		t = "note"
	}
	title := strings.TrimSpace(n.Attrs["title"])
	fold := ""
	if n.Attrs["collapsed"] == "true" {
		fold = "-"
	}
	if title == "" {
		return fmt.Sprintf("[!%s]%s", strings.ToUpper(t), fold)
	}
	return fmt.Sprintf("[!%s]%s %s", strings.ToUpper(t), fold, escape(title))
}

// tableComment keeps the B04 table metadata GFM has no syntax for: caption,
// header-row switch, column widths and per-cell background/vertical
// alignment, in a comment immediately before the table.
func tableComment(n *node) string {
	m := richmeta.Table{Caption: strings.TrimSpace(n.Attrs["caption"])}
	for _, ch := range n.Children {
		if ch.Name != "colgroup" {
			continue
		}
		for _, col := range ch.Children {
			if col.Name == "col" {
				m.Cols = append(m.Cols, strings.TrimSpace(col.Attrs["width"]))
			}
		}
	}
	hasHead := false
	rowIdx := -1
	for _, sec := range n.Children {
		if sec.Name == "thead" {
			hasHead = true
		}
		for _, tr := range childrenNamed(sec, "tr") {
			rowIdx++
			colIdx := -1
			for _, el := range tr.Children {
				if el.Name != "td" && el.Name != "th" {
					continue
				}
				colIdx++
				if el.Name == "th" {
					hasHead = true
				}
				bg := strings.TrimSpace(el.Attrs["background-color"])
				va := richmeta.NormalizeVAlign(el.Attrs["valign"])
				if bg == "" && va == "" {
					continue
				}
				if m.Cells == nil {
					m.Cells = map[string]richmeta.TableCellMeta{}
				}
				m.Cells[richmeta.CellKey(rowIdx, colIdx)] = richmeta.TableCellMeta{
					Bg: bg, VAlign: va,
					ColSpan: spanAttr(el, "colspan"), RowSpan: spanAttr(el, "rowspan"),
				}
			}
		}
	}
	// A DocxXML table without any th/thead is a headerless table; the explicit
	// false is what a GFM reader would otherwise lose.
	header := hasHead
	m.Header = &header
	if m.Caption == "" && len(m.Cols) == 0 && len(m.Cells) == 0 && hasHead {
		return ""
	}
	line, err := richmeta.Encode(richmeta.KindTable, m)
	if err != nil {
		return ""
	}
	return line + "\n"
}

func slotKey(r, c int) string {
	return fmt.Sprintf("%d,%d", r, c)
}

func writeMdRow(out *strings.Builder, cells []string) {
	out.WriteString("|")
	for _, cell := range cells {
		out.WriteString(" ")
		out.WriteString(cell)
		out.WriteString(" |")
	}
	out.WriteString("\n")
}

func cellMarkdown(n *node, export bool) string {
	for _, c := range n.Children {
		if isBlock(c.Name) {
			return renderChildren(n, export)
		}
	}
	return inline(n, export)
}

func renderChildren(n *node, export bool) string {
	var b strings.Builder
	renderBlocks(n.Children, &b, export)
	return strings.TrimSpace(b.String())
}

func inline(n *node, export bool) string {
	var b strings.Builder
	inlineInto(n, &b, export)
	return strings.TrimSpace(b.String())
}

// inlineShallow renders a node's own text and inline children, but not
// nested block children such as lists or paragraphs.
func inlineShallow(n *node, export bool) string {
	var b strings.Builder
	inlineParts(n, &b, true, export)
	return strings.TrimSpace(b.String())
}

func inlineInto(n *node, b *strings.Builder, export bool) {
	inlineParts(n, b, false, export)
}

func inlineParts(n *node, b *strings.Builder, shallow bool, export bool) {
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
		inlineNode(it.child, b, export)
	}
}

func inlineNode(n *node, b *strings.Builder, export bool) {
	switch n.Name {
	case "b", "strong":
		b.WriteString("**")
		inlineInto(n, b, export)
		b.WriteString("**")
	case "i", "em":
		b.WriteString("*")
		inlineInto(n, b, export)
		b.WriteString("*")
	case "u":
		b.WriteString("<u>")
		inlineInto(n, b, export)
		b.WriteString("</u>")
	case "del", "s", "strike":
		b.WriteString("~~")
		inlineInto(n, b, export)
		b.WriteString("~~")
	case "code":
		b.WriteString("`")
		b.WriteString(strings.ReplaceAll(textOf(n), "`", "\\`"))
		b.WriteString("`")
	case "a":
		href := n.Attrs["href"]
		label := strings.TrimSpace(inline(n, export))
		if href == "" {
			b.WriteString(label)
		} else {
			fmt.Fprintf(b, "[%s](%s)", label, href)
		}
	case "cite", "doc-link":
		if dl, ok := docLinkOf(n); ok {
			if export {
				fmt.Fprintf(b, "[[%s]]", escape(dl.Title))
			} else {
				fmt.Fprintf(b, "[%s](%s) `%s`", escape(dl.Title), docLinkDest(dl), escape(dl.Target))
			}
			return
		}
		href := n.Attrs["href"]
		label := strings.TrimSpace(inline(n, export))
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
		// The equation source is kept verbatim; Gedit renders no LaTeX and
		// adds no math dependency.
		b.WriteString("`")
		b.WriteString(strings.ReplaceAll(textOf(n), "`", "\\`"))
		b.WriteString("`")
	case "br":
		b.WriteString("<br>")
	case "footnote-ref":
		fmt.Fprintf(b, "[^%s]", n.Attrs["id"])
	case "button":
		writeButton(n, b, export, true)
	case "time":
		writeTime(n, b, export, true)
	case "countdown":
		if rem, ok := countdownRemaining(n, docNow()); ok {
			b.WriteString("⏳ " + rem)
		}
	case "span":
		renderMarkdownSpan(n, b, export)
	case "p", "checkbox", "li", "title":
		inlineInto(n, b, export)
	case "img":
		writeImage(n, b)
	default:
		if !isBlock(n.Name) {
			inlineInto(n, b, export)
		}
	}
}

// renderMarkdownSpan writes a colored / highlighted span as inline HTML: a
// text color rides on `<span style="color:#rrggbb">`, a background on `<mark>`.
// GFM passes inline HTML through, and the structured editor rebuilds the span
// from its text-color / background-color attributes on read-back.
func renderMarkdownSpan(n *node, b *strings.Builder, export bool) {
	tc := strings.TrimSpace(n.Attrs["text-color"])
	bc := strings.TrimSpace(n.Attrs["background-color"])
	if tc == "" && bc == "" {
		inlineInto(n, b, export)
		return
	}
	var inner strings.Builder
	inlineInto(n, &inner, export)
	open, close := "", ""
	if tc != "" {
		hex, _ := ColorHexValue(tc)
		if hex == "" {
			hex = tc
		}
		open = `<span style="color:` + hex + `">`
		close = "</span>"
	}
	if bc != "" {
		open = "<mark>" + open
		close = close + "</mark>"
	}
	b.WriteString(open + inner.String() + close)
}

func isBlock(name string) bool {
	switch name {
	case "p", "ul", "ol", "li", "checkbox", "blockquote", "pre", "hr", "callout",
		"img", "source", "figure", "table", "grid", "column", "whiteboard", "datatable", "sheet", "bookmark",
		"sub-page-list", "toc", "math", "countdown",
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

// ReferencedText returns the plain text plus synthetic [[target]] references
// for every document link, so wiki-link based backlink and outgoing matching
// recognizes DocxXML document links the same way it recognizes [[wiki links]].
// sourceRel is the library-relative path of the source document; a resolved
// library-relative reference is emitted alongside the raw target and title.
func ReferencedText(src, sourceRel string) string {
	var b strings.Builder
	b.WriteString(PlainText(src))
	for _, dl := range DocLinks(src, sourceRel) {
		if rel := strings.TrimSpace(dl.Rel); rel != "" {
			b.WriteString(" [[" + rel + "]]")
		} else if t := strings.TrimSpace(dl.Target); t != "" {
			b.WriteString(" [[" + t + "]]")
		}
		if t := strings.TrimSpace(dl.Title); t != "" {
			b.WriteString(" [[" + t + "]]")
		}
	}
	return b.String()
}
