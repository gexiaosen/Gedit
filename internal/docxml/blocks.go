package docxml

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/richmeta"
)

// Extra is a block the structured editor models beside the paragraphs: a
// callout whose body paragraphs live in the rich text. After is the number
// of rich paragraphs that precede the block, Body the number of its own
// paragraphs, so write-back restores the block's place and its children.
type Extra struct {
	Kind  string
	After int
	Body  int
	Attrs map[string]string
	Order []string
}

// SetAttr keeps an Extra attribute in source order: an empty value removes it,
// an unset attribute is never added. It mirrors BlockMeta.SetAttr so the
// structured editor can edit callout properties without touching XML text.
func (e *Extra) SetAttr(key, value string) {
	if e.Attrs == nil {
		e.Attrs = map[string]string{}
	}
	if value == "" {
		delete(e.Attrs, key)
	} else {
		e.Attrs[key] = value
	}
	found := false
	var order []string
	for _, k := range e.Order {
		if k == key {
			found = true
			if value != "" {
				order = append(order, k)
			}
			continue
		}
		order = append(order, k)
	}
	if !found && value != "" {
		order = append(order, key)
	}
	e.Order = order
}

// BlockMeta is the app data attached to the attachment run that stands for
// an img, source or doc-link block, so the writer can rebuild its DocxXML
// element without losing attributes the rich text has no slot for.
type BlockMeta struct {
	Kind   string
	Attrs  map[string]string
	Order  []string
	Figure bool
	// Text keeps an element's inner plain text: a doc-link's title. It is
	// empty for image and source attachments, whose label lives in an attr.
	Text string
}

// AttachmentMeta returns the block meta an attachment carries, if any.
func AttachmentMeta(at *richtext.Attachment) *BlockMeta {
	if at == nil {
		return nil
	}
	meta, _ := at.Data.(*BlockMeta)
	return meta
}

// NewBlockMeta builds the meta a new img or source attachment carries.
func NewBlockMeta(kind string, attrs map[string]string, order []string, figure bool) *BlockMeta {
	return &BlockMeta{Kind: kind, Attrs: attrs, Order: order, Figure: figure}
}

// SetAttr keeps an attribute in source order: an empty value removes it, an
// unset attribute is never added.
func (m *BlockMeta) SetAttr(key, value string) {
	if m.Attrs == nil {
		m.Attrs = map[string]string{}
	}
	if value == "" {
		delete(m.Attrs, key)
	} else {
		m.Attrs[key] = value
	}
	found := false
	var order []string
	for _, k := range m.Order {
		if k == key {
			found = true
			if value != "" {
				order = append(order, k)
			}
			continue
		}
		order = append(order, k)
	}
	if !found && value != "" {
		order = append(order, key)
	}
	m.Order = order
}

// PreMeta is the B03 code-block metadata kept beside the rich paragraphs.
// Wrap and LineNumbers are tri-state: nil means the source did not set the
// attribute, so write-back omits it; an explicit false stays an explicit
// false instead of collapsing into the default.
type PreMeta struct {
	Caption     string
	Label       string
	Wrap        *bool
	LineNumbers *bool
	ShowCode    *bool
	Raw         *bool
}

func preBoolAttr(v string) *bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "1", "yes":
		b := true
		return &b
	case "false", "0", "no":
		b := false
		return &b
	}
	return nil
}

func preMetaOf(n *node) PreMeta {
	return PreMeta{
		Caption:     strings.TrimSpace(n.Attrs["caption"]),
		Label:       strings.TrimSpace(n.Attrs["label"]),
		Wrap:        preBoolAttr(n.Attrs["wrap"]),
		LineNumbers: preBoolAttr(n.Attrs["line-numbers"]),
		ShowCode:    preBoolAttr(n.Attrs["show-code"]),
		Raw:         preBoolAttr(n.Attrs["raw"]),
	}
}

// preMetaAttrs serializes the kept code-block attributes in source order. An
// unset caption/label and a nil tri-state flag never reappear on write-back.
func preMetaAttrs(m PreMeta) (map[string]string, []string) {
	attrs := map[string]string{}
	var order []string
	set := func(k, v string) {
		if v == "" {
			return
		}
		attrs[k] = v
		order = append(order, k)
	}
	set("caption", m.Caption)
	set("label", m.Label)
	if m.Wrap != nil {
		set("wrap", boolWord(*m.Wrap))
	}
	if m.LineNumbers != nil {
		set("line-numbers", boolWord(*m.LineNumbers))
	}
	if m.ShowCode != nil {
		set("show-code", boolWord(*m.ShowCode))
	}
	if m.Raw != nil {
		set("raw", boolWord(*m.Raw))
	}
	return attrs, order
}

func boolWord(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

// ColorTag keeps a span's color names on the run, for the writer to rebuild
// the span. Empty names clear that color.
func ColorTag(text, bg string) string { return encodeColorTag(text, bg) }

// SplitColorTag reads the color names kept on the run's tag.
func SplitColorTag(tag string) (text, bg string) { return decodeColorTag(tag) }

func attrsOf(n *node) (map[string]string, []string) {
	m := make(map[string]string, len(n.AttrOrder))
	for _, k := range n.AttrOrder {
		m[k] = n.Attrs[k]
	}
	order := append([]string(nil), n.AttrOrder...)
	return m, order
}

// attrString serializes the kept attributes in their source order. An empty
// or unset attribute is left out, so an element never gains an attribute the
// source did not set.
func attrString(attrs map[string]string, order []string) string {
	var b strings.Builder
	for _, k := range order {
		v, ok := attrs[k]
		if !ok || v == "" {
			continue
		}
		b.WriteString(" ")
		b.WriteString(k)
		b.WriteString(`="`)
		b.WriteString(attrEscape(v))
		b.WriteString(`"`)
	}
	return b.String()
}

// attachmentOf returns the attachment of a paragraph made of one attachment
// run, or nil when the paragraph holds text as well.
func attachmentOf(p richtext.Paragraph) *richtext.Attachment {
	if len(p.Runs) != 1 {
		return nil
	}
	return p.Runs[0].Attributes.Attachment
}

func writeBlockMeta(b *strings.Builder, meta *BlockMeta) {
	switch meta.Kind {
	case "img":
		fmt.Fprintf(b, "<img%s/>\n", attrString(meta.Attrs, meta.Order))
	case "source":
		inner := fmt.Sprintf("<source%s/>", attrString(meta.Attrs, meta.Order))
		if meta.Figure {
			inner = "<figure>" + inner + "</figure>"
		}
		b.WriteString(inner + "\n")
	case "cite", "doc-link":
		fmt.Fprintf(b, "<%s%s>%s</%s>\n", meta.Kind, attrString(meta.Attrs, meta.Order), xmlEscape(meta.Text), meta.Kind)
	case "countdown":
		fmt.Fprintf(b, "<countdown%s/>\n", attrString(meta.Attrs, meta.Order))
	case "button", "time":
		fmt.Fprintf(b, "<%s%s>%s</%s>\n", meta.Kind, attrString(meta.Attrs, meta.Order), xmlEscape(meta.Text), meta.Kind)
	case "sub-page-list":
		fmt.Fprintf(b, "<sub-page-list%s/>\n", attrString(meta.Attrs, meta.Order))
	case "datatable":
		b.WriteString("<datatable" + attrString(meta.Attrs, meta.Order) + ">")
		for _, line := range strings.Split(meta.Text, "\n") {
			if line != "" {
				b.WriteString("<p>" + xmlEscape(line) + "</p>")
			}
		}
		b.WriteString("</datatable>\n")
	}
}

func sourceURL(n *node) string {
	for _, k := range []string{"src", "path", "href"} {
		if v := strings.TrimSpace(n.Attrs[k]); v != "" {
			return v
		}
	}
	return ""
}

func blockAttachmentParagraph(n *node, kind string, figure bool) richtext.Paragraph {
	attrs, order := attrsOf(n)
	meta := &BlockMeta{Kind: kind, Attrs: attrs, Order: order, Figure: figure}
	name := n.Attrs["caption"]
	if kind == "source" {
		name = n.Attrs["name"]
	}
	at := &richtext.Attachment{URL: sourceURL(n), Name: name, Data: meta}
	return richtext.Paragraph{
		Runs: []richtext.Run{{
			Text:       string(richtext.ObjectReplacement),
			Attributes: richtext.Attributes{Attachment: at},
		}},
	}
}

// --- validation -------------------------------------------------------------

func supportedCallout(n *node) bool {
	if !onlyAttrs(n, "emoji", "background-color", "border-color", "text-color",
		"type", "title", "collapsed", "color") {
		return false
	}
	if t := n.Attrs["type"]; t != "" && richmeta.NormalizeCalloutType(t) == "" {
		return false
	}
	if c := n.Attrs["collapsed"]; c != "" && c != "true" && c != "false" {
		return false
	}
	for _, c := range n.Children {
		if c.Name != "p" || !supportedBlock(c) {
			return false
		}
	}
	return true
}

func supportedImg(n *node) bool {
	if !onlyAttrs(n, "src", "path", "href", "width", "align", "caption", "width-ratio",
		"crop", "remote") {
		return false
	}
	if a := n.Attrs["align"]; a != "" && richmeta.NormalizeAlign(a) == "" {
		return false
	}
	if r := n.Attrs["remote"]; r != "" && r != "true" && r != "false" {
		return false
	}
	if c := n.Attrs["crop"]; c != "" && richmeta.NormalizeCrop(parseFractions(c)) == nil {
		return false
	}
	return len(n.Children) == 0
}

// parseFractions splits a comma crop box [left, top, right, bottom] into
// fractions; a non-numeric or out-of-range entry reports nil so the caller
// keeps the element in its source form.
func parseFractions(s string) []float64 {
	parts := strings.Split(s, ",")
	if len(parts) != 4 {
		return nil
	}
	out := make([]float64, 4)
	for i, p := range parts {
		var v float64
		if _, err := fmt.Sscanf(strings.TrimSpace(p), "%g", &v); err != nil {
			return nil
		}
		if v < 0 || v > 1 {
			return nil
		}
		out[i] = v
	}
	return out
}

func supportedSource(n *node) bool {
	if !onlyAttrs(n, "path", "name") {
		return false
	}
	return len(n.Children) == 0
}

// supportedDocLink reports whether the element is a document link the
// structured editor can model: Quiet's <cite type="doc"> or the <doc-link>
// alias, with only recognized attributes and a plain-text inner title. Any
// other shape stays a raw source block and round trips byte for byte.
func supportedDocLink(n *node) bool {
	switch n.Name {
	case "cite":
		if n.Attrs["type"] != "doc" {
			return false
		}
		if !onlyAttrs(n, "type", "href", "doc-id", "file-type", "title") {
			return false
		}
	case "doc-link":
		if !onlyAttrs(n, "href", "doc-id", "title") {
			return false
		}
	default:
		return false
	}
	for _, c := range n.Children {
		if c.Name != "br" {
			return false
		}
	}
	target := strings.TrimSpace(n.Attrs["href"])
	if target == "" {
		target = strings.TrimSpace(n.Attrs["doc-id"])
	}
	return target != ""
}

func docLinkParagraph(n *node) richtext.Paragraph {
	attrs, order := attrsOf(n)
	target := strings.TrimSpace(n.Attrs["href"])
	byID := false
	if target == "" {
		target = strings.TrimSpace(n.Attrs["doc-id"])
		byID = target != ""
	}
	title := strings.TrimSpace(textOf(n))
	if title == "" {
		title = baseName(target)
	}
	meta := &BlockMeta{Kind: n.Name, Attrs: attrs, Order: order, Text: title}
	dl := DocLink{Target: target, Title: title, ByID: byID}
	at := &richtext.Attachment{URL: target, Name: title, Data: meta}
	return richtext.Paragraph{
		Runs: []richtext.Run{{
			Text: string(richtext.ObjectReplacement),
			Attributes: richtext.Attributes{
				Attachment: at,
				Link:       docLinkDest(dl),
			},
		}},
	}
}

// supportedFigure returns the source child a figure wraps, or nil when the
// figure is not the single-source shape the editor can model.
func supportedFigure(n *node) *node {
	if len(n.Attrs) != 0 {
		return nil
	}
	var src *node
	for _, c := range n.Children {
		if c.Name != "source" {
			return nil
		}
		if src != nil {
			return nil
		}
		src = c
	}
	if src == nil || !supportedSource(src) {
		return nil
	}
	return src
}

// --- color tag -------------------------------------------------------------

// colorTagPrefix marks the run tag the DocxXML bridge uses to keep a span's
// color names. The tag survives in the rich text but never reaches Markdown,
// HTML or RTF.
const colorTagPrefix = "rich-color|"

func encodeColorTag(textColor, bgColor string) string {
	if textColor == "" && bgColor == "" {
		return ""
	}
	return fmt.Sprintf("%stc=%s;bc=%s", colorTagPrefix, textColor, bgColor)
}

func decodeColorTag(tag string) (text, bg string) {
	if !strings.HasPrefix(tag, colorTagPrefix) {
		return "", ""
	}
	for _, kv := range strings.Split(strings.TrimPrefix(tag, colorTagPrefix), ";") {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		switch k {
		case "tc":
			text = v
		case "bc":
			bg = v
		}
	}
	return text, bg
}

// colorTagSet copies the color field held in the run's tag, so nested spans
// accumulate their colors instead of dropping the outer one.
func colorTagSet(tag, field, value string) string {
	tc, bc := decodeColorTag(tag)
	switch field {
	case "tc":
		tc = value
	case "bc":
		bc = value
	}
	return encodeColorTag(tc, bc)
}
