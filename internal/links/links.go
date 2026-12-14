// Package links resolves [[wiki links]] in a library: the link target forms
// the editor understands, and which documents link to a given page. The
// matching rules are shared by the GUI backlink pane and the CLI backlinks
// command so both report the same set.
package links

import (
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/eason/gedit/internal/library"
)

// wikiLinkRe matches [[target]] and [[target|alias]] up to 180 characters.
var wikiLinkRe = regexp.MustCompile(`\[\[([^\[\]]{1,180})\]\]`)

// Backlink is one source document that links to the queried page, with a
// short readable excerpt around the link.
type Backlink struct {
	File    library.File
	Context string
}

// Match reports whether a raw link target (the text between [[ and ]]) refers
// to doc. The target may be a title, a library-relative path (with or without
// extension), or a path/title followed by |alias and #anchor. Matching is
// case-insensitive, mirroring the editor's link resolution.
func Match(target string, doc library.File) bool {
	t := strings.TrimSpace(target)
	if i := strings.IndexByte(t, '|'); i >= 0 {
		t = t[:i]
	}
	if i := strings.IndexByte(t, '#'); i >= 0 {
		t = t[:i]
	}
	t = strings.TrimSpace(t)
	if t == "" {
		return false
	}
	t = strings.ToLower(t)
	t = strings.TrimSuffix(t, ".md")
	t = strings.TrimSuffix(t, ".markdown")
	title := strings.ToLower(doc.Title)
	rel := strings.ToLower(strings.TrimSuffix(doc.Rel, doc.Ext))
	name := strings.ToLower(strings.TrimSuffix(doc.Name, doc.Ext))
	if t == title || t == rel || t == name {
		return true
	}
	for _, alias := range doc.Aliases {
		if t == strings.ToLower(strings.TrimSpace(alias)) {
			return true
		}
	}
	return false
}

// Find returns the inner target text of every wiki link in src, in order.
func Find(src string) []string {
	var out []string
	for _, m := range wikiLinkRe.FindAllStringSubmatch(src, -1) {
		if len(m) == 2 {
			out = append(out, m[1])
		}
	}
	return out
}

// Incoming returns the documents in docs whose textOf-provided source links to
// target. A source contributes at most one backlink, even when it links to
// the target several times. Results are sorted by relative path, lowercase.
// textOf supplies the readable source text (Markdown body, XML plain text);
// the target itself and unsupported kinds are skipped.
func Incoming(target library.File, docs []library.File, textOf func(library.File) string) []Backlink {
	var out []Backlink
	for _, f := range docs {
		if f.Path == target.Path || f.Kind == library.Unsupported {
			continue
		}
		text := textOf(f)
		matched := false
		raw := ""
		for _, m := range wikiLinkRe.FindAllStringSubmatchIndex(text, -1) {
			if len(m) < 4 || !Match(text[m[2]:m[3]], target) {
				continue
			}
			matched = true
			raw = text[m[0]:m[1]]
			break
		}
		if matched {
			out = append(out, Backlink{File: f, Context: excerpt(text, raw)})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].File.Rel) < strings.ToLower(out[j].File.Rel)
	})
	return out
}

// excerpt returns a short readable excerpt around token, cut on rune
// boundaries, with whitespace collapsed. It mirrors the GUI backlink context.
func excerpt(text, token string) string {
	text = collapseSpace(text)
	if text == "" {
		return ""
	}
	runes := []rune(text)
	lower := strings.ToLower(string(runes))
	byteAt := strings.Index(lower, strings.ToLower(token))
	if byteAt < 0 {
		if len(runes) > 96 {
			return string(runes[:96]) + "…"
		}
		return text
	}
	at := utf8.RuneCountInString(lower[:byteAt])
	start := at - 36
	if start < 0 {
		start = 0
	}
	end := at + 64
	if end > len(runes) {
		end = len(runes)
	}
	out := string(runes[start:end])
	if start > 0 {
		out = "…" + out
	}
	if end < len(runes) {
		out += "…"
	}
	return out
}

func collapseSpace(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\r", " ")), " ")
}
