package docxml

import (
	"regexp"
	"strings"
)

// B14 footnotes: the Markdown `[^id]` reference / `[^id]: body` definition
// pair, and the DocxXML `<footnote-ref id="id">` / `<footnote id="id">`
// elements, share one id namespace. The resolver below is pure: it maps each
// reference to its definition so the reading view can superscript the
// reference and link it to the definition line; a reference without a
// definition degrades to a plain superscript instead of a broken link.

var (
	footnoteRefRe   = regexp.MustCompile(`\[\^([^\[\]\s:]+)\]`)
	footnoteDefRe   = regexp.MustCompile(`^\s*\[\^([^\[\]\s:]+)\]\s*:\s?(.*)$`)
	footnoteIDKeyRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

// FootnoteRef is one inline reference occurrence in document order.
type FootnoteRef struct {
	ID      string
	Defined bool
}

// Footnotes is the parsed footnote map for one document. Defs carries the
// definition body keyed by id; Refs keeps the occurrence order and whether a
// definition was found for the id.
type Footnotes struct {
	Refs []FootnoteRef
	Defs map[string]string
}

// FootnoteID reports whether id is a safe footnote identifier (used as an
// HTML fragment and a lookup key).
func FootnoteID(id string) bool {
	return footnoteIDKeyRe.MatchString(strings.TrimSpace(id))
}

// ParseFootnotes scans Markdown source for reference and definition pairs.
// A definition line `[^id]: body` is matched once; repeated definitions keep
// the first body. References with no definition still appear in Refs with
// Defined=false, so the renderer can degrade instead of dropping the ref.
func ParseFootnotes(src string) Footnotes {
	out := Footnotes{Defs: map[string]string{}}
	seenRef := map[string]bool{}
	for _, line := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		if m := footnoteDefRe.FindStringSubmatch(line); m != nil {
			id := strings.TrimSpace(m[1])
			if !FootnoteID(id) {
				continue
			}
			if _, ok := out.Defs[id]; !ok {
				out.Defs[id] = strings.TrimSpace(m[2])
			}
			continue
		}
		for _, m := range footnoteRefRe.FindAllStringSubmatch(line, -1) {
			id := strings.TrimSpace(m[1])
			if !FootnoteID(id) {
				continue
			}
			if !seenRef[id] {
				seenRef[id] = true
				out.Refs = append(out.Refs, FootnoteRef{ID: id, Defined: false})
			}
		}
	}
	for i := range out.Refs {
		_, ok := out.Defs[out.Refs[i].ID]
		out.Refs[i].Defined = ok
	}
	return out
}

// Defined reports whether a definition exists for id.
func (f Footnotes) Defined(id string) bool {
	_, ok := f.Defs[id]
	return ok
}
