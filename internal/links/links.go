// Package links resolves [[wiki links]] in a library: the link target forms
// the editor understands, and which documents link to a given page. The
// matching rules are shared by the GUI backlink pane and the CLI backlinks
// command so both report the same set.
package links

import (
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/gexiaosen/gedit/internal/library"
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
// case-insensitive and trims surrounding whitespace, mirroring the editor's
// link resolution.
func Match(target string, doc library.File) bool {
	t := cleanTarget(target)
	if t == "" {
		return false
	}
	lt := strings.ToLower(collapseSpace(t))
	if lt == strings.ToLower(collapseSpace(doc.Title)) {
		return true
	}
	for _, alias := range doc.Aliases {
		if lt == strings.ToLower(collapseSpace(alias)) {
			return true
		}
	}
	return matchPath(t, doc.Rel, doc.Name, doc.Ext)
}

// cleanTarget strips the display alias and anchor from a [[...]] target.
func cleanTarget(target string) string {
	t := strings.TrimSpace(target)
	if i := strings.IndexByte(t, '|'); i >= 0 {
		t = t[:i]
	}
	if i := strings.IndexByte(t, '#'); i >= 0 {
		t = t[:i]
	}
	return strings.TrimSpace(t)
}

// matchPath compares a link target against a document's relative path and
// file name. An extensionless spelling matches an extensioned one; a target
// carrying a different document extension does not.
func matchPath(target, rel, name, ext string) bool {
	tl := strings.ToLower(filepath.ToSlash(strings.TrimSpace(target)))
	relL := strings.ToLower(filepath.ToSlash(strings.TrimSpace(rel)))
	nameL := strings.ToLower(filepath.ToSlash(strings.TrimSpace(name)))
	if tl == relL || tl == nameL {
		return true
	}
	tExt := filepath.Ext(tl)
	if tExt != "" && tExt != ext {
		return false
	}
	return strings.TrimSuffix(relL, ext) == strings.TrimSuffix(tl, ext) ||
		strings.TrimSuffix(nameL, ext) == strings.TrimSuffix(tl, ext)
}

func collapseSpace(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\r", " ")), " ")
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
