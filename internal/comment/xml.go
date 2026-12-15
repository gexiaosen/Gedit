package comment

import (
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// ParseThreads reads the <comments> block of a DocxXML page. A page without
// comments returns an empty slice and no error; invalid XML is reported so
// the caller can refuse to write it back.
func ParseThreads(src string) ([]*Thread, error) {
	return parseComments(src)
}

func parseComments(src string) ([]*Thread, error) {
	dec := xml.NewDecoder(strings.NewReader(src))
	var threads []*Thread
	inComments := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "comments":
				if !inComments {
					inComments = true
				}
			case "comment":
				if inComments {
					th, err := parseComment(dec, t)
					if err != nil {
						return nil, err
					}
					threads = append(threads, th)
				}
			}
		case xml.EndElement:
			if t.Name.Local == "comments" {
				inComments = false
			}
		}
	}
	return threads, nil
}

func parseComment(dec *xml.Decoder, start xml.StartElement) (*Thread, error) {
	raw := attrsOf(start.Attr)
	known, extra := splitAttrs(raw, knownThreadAttrs)
	t := &Thread{Attrs: map[string]string{}}
	t.ID = known["id"]
	t.Quote = known["quote"]
	t.Whole = known["whole"] == "true"
	t.Solved = known["solved"] == "true" || known["solved-by"] != ""
	t.SolvedBy = known["solved-by"]
	t.SolvedAt = parseInt(known["solved-at"])
	t.Orphaned = known["orphaned"] == "true"
	if bi := known["block-index"]; bi != "" || known["quote-hash"] != "" {
		t.Anchor = &Anchor{
			BlockIndex:  int(parseInt(bi)),
			BlockTag:    known["block-tag"],
			RangeStart:  int(parseInt(known["range-start"])),
			RangeEnd:    int(parseInt(known["range-end"])),
			QuoteHash:   known["quote-hash"],
			StartBlock:  int(parseInt(known["start-block"])),
			EndBlock:    int(parseInt(known["end-block"])),
			StartOffset: int(parseInt(known["start-offset"])),
			EndOffset:   int(parseInt(known["end-offset"])),
		}
	}
	for _, a := range extra {
		t.SetAttr(a.Name, a.Value)
	}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return t, io.ErrUnexpectedEOF
		}
		if err != nil {
			return nil, err
		}
		switch v := tok.(type) {
		case xml.StartElement:
			switch v.Name.Local {
			case "reply":
				r, err := parseReply(dec, v)
				if err != nil {
					return nil, err
				}
				t.Replies = append(t.Replies, r)
			case "reaction":
				t.Reactions = append(t.Reactions, Reaction{Emoji: attrOf(v, "emoji"), Who: attrOf(v, "who")})
				if err := skipElement(dec, v.Name.Local); err != nil {
					return nil, err
				}
			default:
				if err := skipElement(dec, v.Name.Local); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			if v.Name.Local == "comment" {
				return t, nil
			}
		}
	}
}

func parseReply(dec *xml.Decoder, start xml.StartElement) (Reply, error) {
	raw := attrsOf(start.Attr)
	known, extra := splitAttrs(raw, knownReplyAttrs)
	r := Reply{
		ID:        known["id"],
		Author:    known["by"],
		At:        parseInt(known["at"]),
		Edited:    parseInt(known["edited"]),
		Extra:     extra,
		Reactions: []Reaction{},
	}
	var text strings.Builder
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return r, io.ErrUnexpectedEOF
		}
		if err != nil {
			return r, err
		}
		switch v := tok.(type) {
		case xml.StartElement:
			if v.Name.Local == "reaction" {
				rx := Reaction{Emoji: attrOf(v, "emoji"), Who: attrOf(v, "who")}
				r.Reactions = append(r.Reactions, rx)
				if err := skipElement(dec, v.Name.Local); err != nil {
					return r, err
				}
			} else {
				if err := skipElement(dec, v.Name.Local); err != nil {
					return r, err
				}
			}
		case xml.CharData:
			text.Write(v)
		case xml.EndElement:
			if v.Name.Local == "reply" {
				r.Text = strings.TrimSpace(text.String())
				return r, nil
			}
		}
	}
}

// skipElement consumes the subtree opened by a start element the model does
// not name, so unknown children do not break parsing.
func skipElement(dec *xml.Decoder, name string) error {
	depth := 1
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return io.ErrUnexpectedEOF
		}
		if err != nil {
			return err
		}
		switch tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
			if depth == 0 {
				return nil
			}
		}
	}
}

// RenderThreads serializes the threads as a DocxXML <comments> block. It
// returns an empty string when there is nothing to write, so a document
// without comments never gains an empty <comments/> element.
func RenderThreads(threads []*Thread) string {
	var active []*Thread
	for _, t := range threads {
		if t != nil && len(t.Replies) > 0 {
			active = append(active, t)
		}
	}
	if len(active) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("<comments>\n")
	for _, t := range active {
		fmt.Fprintf(&b, `  <comment id="%s"`, escAttr(t.ID))
		if t.Quote != "" {
			fmt.Fprintf(&b, ` quote="%s"`, escAttr(t.Quote))
		}
		if t.Whole {
			b.WriteString(` whole="true"`)
		}
		if t.Solved {
			b.WriteString(` solved="true"`)
		}
		if t.SolvedBy != "" {
			fmt.Fprintf(&b, ` solved-by="%s"`, escAttr(t.SolvedBy))
		}
		if t.SolvedAt > 0 {
			fmt.Fprintf(&b, ` solved-at="%d"`, t.SolvedAt)
		}
		if t.Anchor != nil {
			fmt.Fprintf(&b, ` block-index="%d"`, t.Anchor.BlockIndex)
			if t.Anchor.BlockTag != "" {
				fmt.Fprintf(&b, ` block-tag="%s"`, escAttr(t.Anchor.BlockTag))
			}
			fmt.Fprintf(&b, ` range-start="%d" range-end="%d"`, t.Anchor.RangeStart, t.Anchor.RangeEnd)
			fmt.Fprintf(&b, ` quote-hash="%s"`, t.Anchor.QuoteHash)
			if t.Anchor.EndBlock > 0 || t.Anchor.StartBlock > 0 {
				fmt.Fprintf(&b, ` start-block="%d" end-block="%d" start-offset="%d" end-offset="%d"`,
					t.Anchor.StartBlock, t.Anchor.EndBlock, t.Anchor.StartOffset, t.Anchor.EndOffset)
			}
		}
		if t.Orphaned {
			b.WriteString(` orphaned="true"`)
		}
		for _, a := range t.Extra {
			fmt.Fprintf(&b, ` %s="%s"`, escAttr(a.Name), escAttr(a.Value))
		}
		b.WriteString(">\n")
		for _, rx := range t.Reactions {
			fmt.Fprintf(&b, `    <reaction emoji="%s" who="%s"/>`+"\n", escAttr(rx.Emoji), escAttr(rx.Who))
		}
		for _, r := range t.Replies {
			fmt.Fprintf(&b, `    <reply id="%s" by="%s" at="%d"`, escAttr(r.ID), escAttr(r.Author), r.At)
			if r.Edited > 0 {
				fmt.Fprintf(&b, ` edited="%d"`, r.Edited)
			}
			for _, a := range r.Extra {
				fmt.Fprintf(&b, ` %s="%s"`, escAttr(a.Name), escAttr(a.Value))
			}
			b.WriteString(">")
			for _, rx := range r.Reactions {
				fmt.Fprintf(&b, `<reaction emoji="%s" who="%s"/>`, escAttr(rx.Emoji), escAttr(rx.Who))
			}
			b.WriteString(escText(r.Text))
			b.WriteString("</reply>\n")
		}
		b.WriteString("  </comment>\n")
	}
	b.WriteString("</comments>\n")
	return b.String()
}

// InjectXML returns src with its existing <comments> block replaced by the
// serialization of threads. When threads are empty the existing block is
// removed and no new block is added. The result is parsed once before it
// returns, so a broken comment cannot replace a valid page.
func InjectXML(src string, threads []*Thread) (string, error) {
	cleaned, _, found := splitComments(src)
	block := RenderThreads(threads)
	if block == "" {
		if found {
			// The old block was the only thing removed: keep the rest of
			// the page byte for byte, but still validate it parses.
			if _, err := checkXML(cleaned); err != nil {
				return "", err
			}
		}
		return cleaned, nil
	}
	out := insertBlock(cleaned, block)
	if _, err := checkXML(out); err != nil {
		return "", fmt.Errorf("comments: %w", err)
	}
	return out, nil
}

// splitComments removes every <comments> element from src and returns the
// cleaned source, the removed block, and whether one was found.
func splitComments(src string) (string, string, bool) {
	dec := xml.NewDecoder(strings.NewReader(src))
	var spans [][2]int64
	open := 0
	for {
		off := dec.InputOffset()
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return src, "", false
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "comments" {
				spans = append(spans, [2]int64{off, 0})
				open++
			}
		case xml.EndElement:
			if t.Name.Local == "comments" && open > 0 {
				spans[len(spans)-1][1] = dec.InputOffset()
				open--
			}
		}
	}
	if len(spans) == 0 {
		return src, "", false
	}
	var removed strings.Builder
	var b strings.Builder
	last := int64(0)
	for _, span := range spans {
		if span[1] == 0 {
			span[1] = int64(len(src))
		}
		b.WriteString(src[last:span[0]])
		removed.WriteString(src[span[0]:span[1]])
		last = span[1]
	}
	b.WriteString(src[last:])
	return b.String(), removed.String(), true
}

func insertBlock(cleaned, block string) string {
	trimmed := strings.TrimSpace(cleaned)
	if trimmed == "" {
		return block
	}
	if name, ok := wrapperName(trimmed); ok {
		close := "</" + name + ">"
		idx := strings.LastIndex(trimmed, close)
		if idx >= 0 {
			return trimmed[:idx] + block + trimmed[idx:]
		}
	}
	return strings.TrimRight(cleaned, "\n") + "\n" + block
}

var wrappers = map[string]bool{
	"doc": true, "document": true, "fragment": true, "page": true,
}

func wrapperName(src string) (string, bool) {
	dec := xml.NewDecoder(strings.NewReader(src))
	count := 0
	var first string
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", false
		}
		if s, ok := tok.(xml.StartElement); ok {
			count++
			if count == 1 {
				first = s.Name.Local
			}
		}
	}
	if count == 1 && wrappers[first] {
		return first, true
	}
	return "", false
}

func checkXML(src string) (interface{}, error) {
	dec := xml.NewDecoder(strings.NewReader(src))
	for {
		if _, err := dec.Token(); err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func attrsOf(atrs []xml.Attr) []Attr {
	out := make([]Attr, 0, len(atrs))
	for _, a := range atrs {
		out = append(out, Attr{Name: a.Name.Local, Value: a.Value})
	}
	return out
}

func attrOf(s xml.StartElement, name string) string {
	for _, a := range s.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func parseInt(s string) int64 {
	if s == "" {
		return 0
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

func escText(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

func escAttr(s string) string {
	s = escText(s)
	s = strings.ReplaceAll(s, `"`, "&quot;")
	return s
}
