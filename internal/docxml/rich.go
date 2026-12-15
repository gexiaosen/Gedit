package docxml

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// Rich is a DocxXML page reduced to the blocks the rich editor knows.
// The title and properties are kept as their original XML so their
// attributes and layout survive. Raw keeps the blocks the structured
// editor cannot model, copied back to the page unchanged; a page with
// any such block is edited as source instead.
type Rich struct {
	Text          richtext.Text
	TitleXML      string
	PropertiesXML string
	PreLangs      []string
	PreMetas      []PreMeta
	Raw           []RawBlock
	Extras        []Extra
}

// RawBlock is a top-level block kept as source XML, outside the rich text.
// After is the number of rich paragraphs that precede it, so write-back
// restores its place in the page.
type RawBlock struct {
	Name  string
	XML   string
	After int
}

func richBlocks(root *node) []*node {
	if len(root.Children) == 1 {
		switch root.Children[0].Name {
		case "doc", "document", "fragment":
			return root.Children[0].Children
		}
	}
	return root.Children
}

// passthroughBlocks are top-level blocks the structured editor has no
// paragraph for, but which round trip byte for byte as a retained source
// block. A page made of supported blocks plus only these still opens in the
// structured editor instead of falling back to the source editor.
var passthroughBlocks = map[string]bool{
	"hr": true,
	// Read-only blocks Gedit does not structure yet: their source is kept
	// verbatim and written back unchanged.
	"sub-page-list": true,
	"toc":           true,
	"math":          true,
}

// ToRichText converts a page whose blocks are all supported by the
// structured editor. It returns an error for anything it cannot round
// trip, including tables, images, boards, comments and styled spans.
func ToRichText(src string) (Rich, error) {
	r, err := ToRichPage(src)
	if err != nil {
		return Rich{}, err
	}
	for _, rb := range r.Raw {
		if !passthroughBlocks[rb.Name] {
			return Rich{}, fmt.Errorf("包含暂不支持结构化编辑的块：<%s>", rb.Name)
		}
	}
	return r, nil
}

// ToRichPage partitions a page into the blocks the rich editor models and
// the unsupported blocks kept verbatim as source. The latter are recorded
// with their place in the page and written back unchanged.
func ToRichPage(src string) (Rich, error) {
	root, err := Parse(src)
	if err != nil {
		return Rich{}, err
	}
	blocks := richBlocks(root)
	var paras []richtext.Paragraph
	var preLangs []string
	var preMetas []PreMeta
	var raw []RawBlock
	var extras []Extra
	keepRaw := func(n *node) {
		raw = append(raw, RawBlock{Name: n.Name, XML: src[n.Start:n.End], After: len(paras)})
	}
	for _, n := range blocks {
		switch n.Name {
		case "title", "properties":
			continue
		case "callout":
			if !supportedCallout(n) {
				keepRaw(n)
				continue
			}
			start := len(paras)
			body := 0
			for _, p := range childrenNamed(n, "p") {
				paras = append(paras, richtext.Paragraph{
					Style: richtext.ParagraphStyle{Align: alignOf(p)},
					Runs:  inlineRunsOf(p),
				})
				body++
			}
			attrs, order := attrsOf(n)
			extras = append(extras, Extra{Kind: "callout", After: start, Body: body, Attrs: attrs, Order: order})
			continue
		case "img":
			if !supportedImg(n) {
				keepRaw(n)
				continue
			}
			paras = append(paras, blockAttachmentParagraph(n, "img", false))
			continue
		case "source":
			if !supportedSource(n) {
				keepRaw(n)
				continue
			}
			paras = append(paras, blockAttachmentParagraph(n, "source", false))
			continue
		case "figure":
			if src := supportedFigure(n); src != nil {
				paras = append(paras, blockAttachmentParagraph(src, "source", true))
			} else {
				keepRaw(n)
			}
			continue
		case "cite", "doc-link":
			if !supportedDocLink(n) {
				keepRaw(n)
				continue
			}
			paras = append(paras, docLinkParagraph(n))
			continue
		case "countdown", "button", "time", "sub-page-list", "datatable":
			if !supportedSpecial(n) {
				keepRaw(n)
				continue
			}
			paras = append(paras, specialParagraph(n))
			continue
		}
		if !supportedBlock(n) {
			keepRaw(n)
			continue
		}
		switch n.Name {
		case "p":
			paras = append(paras, richtext.Paragraph{
				Style: richtext.ParagraphStyle{Align: alignOf(n)},
				Runs:  inlineRunsOf(n),
			})
		case "h1", "h2", "h3", "h4", "h5", "h6":
			level := int(n.Name[1] - '0')
			paras = append(paras, richtext.Paragraph{
				Style: richtext.ParagraphStyle{Heading: level, Align: alignOf(n)},
				Runs:  inlineRunsOf(n),
			})
		case "ul", "ol":
			paras = appendList(paras, n, 0)
		case "checkbox":
			paras = appendCheckbox(paras, n, 0)
		case "blockquote":
			for _, p := range childrenNamed(n, "p") {
				paras = append(paras, richtext.Paragraph{
					Style: richtext.ParagraphStyle{Quote: true},
					Runs:  inlineRunsOf(p),
				})
			}
		case "pre":
			lang := n.Attrs["lang"]
			preLangs = append(preLangs, lang)
			preMetas = append(preMetas, preMetaOf(n))
			code := strings.TrimSuffix(textOf(n), "\n")
			lines := strings.Split(code, "\n")
			if code == "" {
				lines = []string{""}
			}
			for _, line := range lines {
				paras = append(paras, richtext.Paragraph{
					Style: richtext.ParagraphStyle{CodeBlock: true},
					Runs:  []richtext.Run{{Text: line}},
				})
			}
		}
	}
	return Rich{
		Text:          richtext.TextOf(paras...),
		TitleXML:      rawElement(src, "title"),
		PropertiesXML: rawElement(src, "properties"),
		PreLangs:      preLangs,
		PreMetas:      preMetas,
		Raw:           raw,
		Extras:        extras,
	}, nil
}

// FromRichText writes the supported blocks back as DocxXML. The output
// is parsed once before it is returned, so a bug in the writer cannot
// quietly replace a page with broken XML.
func FromRichText(text richtext.Text, titleXML, propertiesXML string, preLangs []string) (string, error) {
	return FromRichTextRaw(text, titleXML, propertiesXML, preLangs, nil, nil, nil)
}

// FromRichTextRaw is FromRichText plus the code-block metadata recorded in
// Rich.PreMetas, the unsupported blocks in Rich.Raw and the structured extras
// in Rich.Extras, written back at their original place: raw blocks byte for
// byte, extras and pre metadata from their model.
func FromRichTextRaw(text richtext.Text, titleXML, propertiesXML string, preLangs []string, preMetas []PreMeta, raw []RawBlock, extras []Extra) (string, error) {
	var b strings.Builder
	if titleXML != "" {
		b.WriteString(strings.TrimSpace(titleXML))
		b.WriteString("\n")
	}
	if propertiesXML != "" {
		b.WriteString(strings.TrimSpace(propertiesXML))
		b.WriteString("\n")
	}
	var paras []richtext.Paragraph
	for _, p := range text.Paragraphs() {
		paras = append(paras, p)
	}
	rawAt, extraAt := 0, 0
	flushRaw := func(i int) {
		for rawAt < len(raw) && raw[rawAt].After <= i {
			b.WriteString(strings.TrimSpace(raw[rawAt].XML))
			b.WriteString("\n")
			rawAt++
		}
	}
	for i := 0; i < len(paras); {
		flushRaw(i)
		if extraAt < len(extras) && extras[extraAt].After <= i {
			ex := extras[extraAt]
			extraAt++
			end := min(i+ex.Body, len(paras))
			b.WriteString("<callout" + attrString(ex.Attrs, ex.Order) + ">")
			for j := i; j < end; j++ {
				b.WriteString("<p>")
				b.WriteString(inlineXML(paras[j].Runs))
				b.WriteString("</p>")
			}
			b.WriteString("</callout>\n")
			i = end
			continue
		}
		p := paras[i]
		if at := attachmentOf(p); at != nil {
			if meta, _ := at.Data.(*BlockMeta); meta != nil {
				writeBlockMeta(&b, meta)
				i++
				continue
			}
		}
		switch {
		case p.Style.Heading > 0:
			level := min(p.Style.Heading, 6)
			open := fmt.Sprintf("<h%d%s>", level, alignAttr(p.Style.Align))
			b.WriteString(open)
			b.WriteString(inlineXML(p.Runs))
			fmt.Fprintf(&b, "</h%d>\n", level)
			i++
		case p.Style.List == richtext.Bullets || p.Style.List == richtext.Numbers:
			i = writeList(&b, paras, i)
		case p.Style.List == richtext.Tasks:
			i = writeTasks(&b, paras, i)
		case p.Style.Quote:
			b.WriteString("<blockquote>\n")
			for i < len(paras) && paras[i].Style.Quote {
				b.WriteString("  <p>")
				b.WriteString(inlineXML(paras[i].Runs))
				b.WriteString("</p>\n")
				i++
			}
			b.WriteString("</blockquote>\n")
		case p.Style.CodeBlock:
			lang := ""
			if len(preLangs) > 0 {
				lang = preLangs[0]
				preLangs = preLangs[1:]
			}
			meta := PreMeta{}
			if len(preMetas) > 0 {
				meta = preMetas[0]
				preMetas = preMetas[1:]
			}
			mAttrs, mOrder := preMetaAttrs(meta)
			if lang != "" {
				mAttrs["lang"] = lang
				mOrder = append([]string{"lang"}, mOrder...)
			}
			var code strings.Builder
			for i < len(paras) && paras[i].Style.CodeBlock {
				if code.Len() > 0 {
					code.WriteString("\n")
				}
				code.WriteString(plainRuns(paras[i].Runs))
				i++
			}
			fmt.Fprintf(&b, "<pre%s><code>", attrString(mAttrs, mOrder))
			b.WriteString(xmlEscape(code.String()))
			b.WriteString("</code></pre>\n")
		default:
			b.WriteString("<p")
			b.WriteString(alignAttr(p.Style.Align))
			b.WriteString(">")
			b.WriteString(inlineXML(p.Runs))
			b.WriteString("</p>\n")
			i++
		}
	}
	flushRaw(len(paras))
	for ; extraAt < len(extras); extraAt++ {
		ex := extras[extraAt]
		b.WriteString("<callout" + attrString(ex.Attrs, ex.Order) + "></callout>\n")
	}
	out := strings.TrimRight(b.String(), "\n") + "\n"
	if _, err := Parse(out); err != nil {
		return "", fmt.Errorf("生成的 DocxXML 不合法：%w", err)
	}
	return out, nil
}

func writeList(b *strings.Builder, paras []richtext.Paragraph, i int) int {
	kind := paras[i].Style.List
	indent := paras[i].Style.Indent
	tag := "ul"
	if kind == richtext.Numbers {
		tag = "ol"
	}
	if indent > 0 {
		b.WriteString(strings.Repeat("  ", indent))
	}
	b.WriteString("<")
	b.WriteString(tag)
	b.WriteString(">\n")
	level := strings.Repeat("  ", indent+1)
	for i < len(paras) && paras[i].Style.List == kind && paras[i].Style.Indent == indent {
		b.WriteString(level)
		b.WriteString("<li>")
		b.WriteString(inlineXML(paras[i].Runs))
		i++
		if i < len(paras) && paras[i].Style.List != richtext.NoList && paras[i].Style.Indent > indent {
			// Close the <li> on its own line, with the nested list inside.
			b.WriteString("\n")
			i = writeList(b, paras, i)
			b.WriteString(level)
			b.WriteString("</li>\n")
		} else {
			b.WriteString("</li>\n")
		}
	}
	b.WriteString(strings.Repeat("  ", indent))
	b.WriteString("</")
	b.WriteString(tag)
	b.WriteString(">\n")
	return i
}

func writeTasks(b *strings.Builder, paras []richtext.Paragraph, i int) int {
	indent := paras[i].Style.Indent
	level := strings.Repeat("  ", indent)
	for i < len(paras) && paras[i].Style.List == richtext.Tasks && paras[i].Style.Indent == indent {
		done := "false"
		if paras[i].Style.Checked {
			done = "true"
		}
		b.WriteString(level)
		fmt.Fprintf(b, `<checkbox done="%s">`, done)
		b.WriteString(inlineXML(paras[i].Runs))
		i++
		if i < len(paras) && paras[i].Style.List == richtext.Tasks && paras[i].Style.Indent > indent {
			b.WriteString("\n")
			i = writeTasks(b, paras, i)
			b.WriteString(level)
		}
		b.WriteString("</checkbox>\n")
	}
	return i
}

func alignOf(n *node) ui.Align {
	switch n.Attrs["align"] {
	case "center":
		return ui.Center
	case "right", "end":
		return ui.End
	default:
		return ui.Start
	}
}

func alignAttr(a ui.Align) string {
	switch a {
	case ui.Center:
		return ` align="center"`
	case ui.End:
		return ` align="right"`
	default:
		return ""
	}
}

// isRichBlock names a block the structured editor models when its content
// is supported; blocks outside this set stay in the source untouched.
func isRichBlock(name string) bool {
	switch name {
	case "p", "h1", "h2", "h3", "h4", "h5", "h6", "ul", "ol", "checkbox", "blockquote", "pre":
		return true
	}
	return false
}

func supportedBlock(n *node) bool {
	switch n.Name {
	case "p", "h1", "h2", "h3", "h4", "h5", "h6":
		if !onlyAttrs(n, "align") {
			return false
		}
		return inlineSupported(n)
	case "ul", "ol":
		if len(n.Attrs) > 0 {
			return false
		}
		for _, li := range childrenNamed(n, "li") {
			if len(li.Attrs) > 0 || !inlineSupportedShallow(li) {
				return false
			}
			for _, c := range li.Children {
				if c.Name == "ul" || c.Name == "ol" {
					if !supportedBlock(c) {
						return false
					}
				} else if isBlock(c.Name) {
					return false
				}
			}
		}
		return true
	case "checkbox":
		if !onlyAttrs(n, "done") {
			return false
		}
		if !inlineSupportedShallow(n) {
			return false
		}
		for _, c := range n.Children {
			if c.Name == "checkbox" && !supportedBlock(c) {
				return false
			}
		}
		return true
	case "blockquote":
		if len(n.Attrs) > 0 {
			return false
		}
		for _, c := range n.Children {
			if c.Name != "p" || !supportedBlock(c) {
				return false
			}
		}
		return true
	case "pre":
		if !onlyAttrs(n, "lang", "caption", "label", "wrap", "line-numbers", "show-code", "raw") {
			return false
		}
		for _, c := range n.Children {
			if c.Name != "code" || len(c.Attrs) > 0 {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func inlineSupported(n *node) bool {
	for _, c := range n.Children {
		if isBlock(c.Name) || !inlineNodeSupported(c) {
			return false
		}
	}
	return true
}

func inlineSupportedShallow(n *node) bool {
	for _, c := range n.Children {
		if isBlock(c.Name) {
			continue
		}
		if !inlineNodeSupported(c) {
			return false
		}
	}
	return true
}

func inlineNodeSupported(n *node) bool {
	switch n.Name {
	case "b", "strong", "em", "i", "u", "del", "s", "strike", "code", "br":
		return len(n.Attrs) == 0
	case "a":
		return onlyAttrs(n, "href") && inlineSupported(n)
	case "span":
		if !onlyAttrs(n, "text-color", "background-color") {
			return false
		}
		for _, k := range []string{"text-color", "background-color"} {
			if v := n.Attrs[k]; v != "" && !ColorValid(v) {
				return false
			}
		}
		return inlineSupported(n)
	default:
		return false
	}
}

func onlyAttrs(n *node, allowed ...string) bool {
	for k := range n.Attrs {
		ok := false
		for _, a := range allowed {
			if k == a {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

func inlineRunsOf(n *node) []richtext.Run {
	strip := blockChild(n)
	var runs []richtext.Run
	for _, it := range n.Items {
		if it.child == nil {
			if strip && strings.TrimSpace(it.text) == "" {
				continue
			}
			text := layoutText(it.text, strip)
			if text == "" {
				continue
			}
			runs = append(runs, richtext.Run{Text: text, Attributes: richtext.Attributes{}})
			continue
		}
		if strip && isBlock(it.child.Name) {
			continue
		}
		appendInlineNode(it.child, richtext.Attributes{}, &runs)
	}
	return runs
}

func blockChild(n *node) bool {
	for _, c := range n.Children {
		if isBlock(c.Name) {
			return true
		}
	}
	return false
}

// layoutText keeps line breaks as the editor's line separator in plain text,
// and drops the layout whitespace and newlines around a nested block.
func layoutText(s string, strip bool) string {
	if !strip {
		return strings.ReplaceAll(s, "\n", "\u2028")
	}
	return strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
}

func appendInlineRuns(n *node, a richtext.Attributes, runs *[]richtext.Run) {
	for _, it := range n.Items {
		if it.child == nil {
			*runs = append(*runs, richtext.Run{Text: strings.ReplaceAll(it.text, "\n", "\u2028"), Attributes: a})
			continue
		}
		appendInlineNode(it.child, a, runs)
	}
}

func appendInlineNode(n *node, a richtext.Attributes, runs *[]richtext.Run) {
	switch n.Name {
	case "b", "strong":
		a.Weight = max(a.Weight, 700)
	case "em", "i":
		a.Italic = true
	case "u":
		a.Underline = true
	case "del", "s", "strike":
		a.Strikethrough = true
	case "code":
		a.Code = true
	case "a":
		a.Link = n.Attrs["href"]
	case "br":
		*runs = append(*runs, richtext.Run{Text: "\u2028", Attributes: a})
		return
	case "span":
		if tc := n.Attrs["text-color"]; tc != "" {
			a.Color = ColorOf(tc)
			a.Tag = colorTagSet(a.Tag, "tc", tc)
		}
		if bc := n.Attrs["background-color"]; bc != "" {
			a.Background = ColorOf(bc)
			a.Tag = colorTagSet(a.Tag, "bc", bc)
		}
	default:
		return
	}
	appendInlineRuns(n, a, runs)
}

func appendList(paras []richtext.Paragraph, n *node, depth int) []richtext.Paragraph {
	kind := richtext.Bullets
	if n.Name == "ol" {
		kind = richtext.Numbers
	}
	for _, li := range childrenNamed(n, "li") {
		paras = append(paras, richtext.Paragraph{
			Style: richtext.ParagraphStyle{List: kind, Indent: depth},
			Runs:  inlineRunsOf(li),
		})
		for _, c := range li.Children {
			if c.Name == "ul" || c.Name == "ol" {
				paras = appendList(paras, c, depth+1)
			}
		}
	}
	return paras
}

func appendCheckbox(paras []richtext.Paragraph, n *node, depth int) []richtext.Paragraph {
	paras = append(paras, richtext.Paragraph{
		Style: richtext.ParagraphStyle{List: richtext.Tasks, Indent: depth, Checked: n.Attrs["done"] == "true"},
		Runs:  inlineRunsOf(n),
	})
	for _, c := range n.Children {
		if c.Name == "checkbox" {
			paras = appendCheckbox(paras, c, depth+1)
		}
	}
	return paras
}

func inlineXML(runs []richtext.Run) string {
	var b strings.Builder
	for _, r := range runs {
		parts := strings.Split(r.Text, "\u2028")
		for i, part := range parts {
			if i > 0 {
				b.WriteString("<br/>")
			}
			if part == "" {
				continue
			}
			b.WriteString(wrapRun(part, r.Attributes))
		}
	}
	return b.String()
}

func wrapRun(s string, a richtext.Attributes) string {
	open, close := "", ""
	if tc, bc := decodeColorTag(a.Tag); tc != "" || bc != "" {
		open += `<span`
		if tc != "" {
			open += ` text-color="` + attrEscape(tc) + `"`
		}
		if bc != "" {
			open += ` background-color="` + attrEscape(bc) + `"`
		}
		open += ">"
		close = "</span>" + close
	}
	if a.Link != "" {
		open += `<a href="` + attrEscape(a.Link) + `">`
		close = "</a>" + close
	}
	if a.Bold() {
		open += "<b>"
		close = "</b>" + close
	}
	if a.Italic {
		open += "<em>"
		close = "</em>" + close
	}
	if a.Underline {
		open += "<u>"
		close = "</u>" + close
	}
	if a.Strikethrough {
		open += "<del>"
		close = "</del>" + close
	}
	if a.Code {
		open += "<code>"
		close = "</code>" + close
	}
	return open + xmlEscape(s) + close
}

func plainRuns(runs []richtext.Run) string {
	var b strings.Builder
	for _, r := range runs {
		b.WriteString(strings.ReplaceAll(r.Text, "\u2028", "\n"))
	}
	return b.String()
}

func xmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

func attrEscape(s string) string {
	s = xmlEscape(s)
	s = strings.ReplaceAll(s, `"`, "&quot;")
	return s
}

// rawElement returns the source of an element, including its tags, so
// properties and title attributes keep their original order and escapes.
func rawElement(src, name string) string {
	start := strings.Index(src, "<"+name)
	if start < 0 {
		return ""
	}
	end := strings.Index(src[start:], "</"+name+">")
	if end < 0 {
		return ""
	}
	end += start + len("</"+name+">")
	return src[start:end]
}
