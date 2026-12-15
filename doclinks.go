package main

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
)

// This file wires DocxXML document links (Quiet's <cite type="doc">, kept by
// the <doc-link> alias) into the app: the reading pane opens the target in
// place, the backlink and outgoing lists recognize the reference, and the
// header insert menu adds one. The DocxXML parsing and round trip live in
// internal/docxml; here only the app-side resolution and UI are kept.

// resolveDocLink matches a link target against the open library. The target
// may be a title, an alias, a library-relative path, or a path relative to
// the current document; it returns nil when no page matches.
func (a *app) resolveDocLink(target string) *library.File {
	t := strings.TrimSpace(target)
	if i := strings.IndexByte(t, '|'); i >= 0 {
		t = t[:i]
	}
	if i := strings.IndexByte(t, '#'); i >= 0 {
		t = t[:i]
	}
	t = strings.TrimSpace(t)
	if t == "" {
		return nil
	}
	for i := range a.lib.Files {
		f := &a.lib.Files[i]
		if f.Path == a.openPath || f.Kind == library.Unsupported {
			continue
		}
		if linkMatches(t, *f) {
			return f
		}
	}
	clean := filepath.Clean(filepath.FromSlash(t))
	dir := filepath.Dir(a.openPath)
	for i := range a.lib.Files {
		f := &a.lib.Files[i]
		if f.Path == a.openPath || f.Kind == library.Unsupported {
			continue
		}
		rel, err := filepath.Rel(dir, f.Path)
		if err != nil {
			continue
		}
		rel = filepath.ToSlash(rel)
		candidates := []string{
			rel, strings.TrimSuffix(rel, f.Ext),
			f.Rel, strings.TrimSuffix(f.Rel, f.Ext),
			f.Name, strings.TrimSuffix(f.Name, f.Ext),
		}
		for _, c := range candidates {
			if c == clean {
				return f
			}
		}
	}
	return nil
}

// openDocLinkURL handles a click in the reading pane. A document link opens
// the target in place; a missing target leaves a status message instead of
// opening an external handler. http(s) and mailto links fall back to the
// system default, as the reader did before the handler existed.
func (a *app) openDocLinkURL(raw string) {
	target := raw
	switch {
	case strings.HasPrefix(raw, "gedit-doc-id://"):
		target = strings.TrimPrefix(raw, "gedit-doc-id://")
	case strings.HasPrefix(raw, "gedit-doc://"):
		target = strings.TrimPrefix(raw, "gedit-doc://")
	case strings.HasPrefix(raw, "http://"), strings.HasPrefix(raw, "https://"), strings.HasPrefix(raw, "mailto:"):
		_ = mygo.Shell.OpenExternal(raw)
		return
	case strings.HasPrefix(raw, "#fn-"):
		// B14: footnote definition fragment; jump to the matching definition
		// paragraph inside the current document instead of opening a URL.
		if a.jumpToFootnote(strings.TrimPrefix(raw, "#fn-")) {
			return
		}
	default:
		return
	}
	if dec, err := url.QueryUnescape(target); err == nil {
		target = dec
	}
	if f := a.resolveDocLink(target); f != nil {
		a.open(*f)
		return
	}
	a.status = i18n.T("dl.missingChild", map[string]any{"Target": target})
}

// jumpToFootnote moves the caret to the paragraph carrying the [^id]:
// definition inside the current document. It returns false when the document
// is not in the structured editor or the definition is absent; a missing
// definition degrades to the plain superscript already produced by the
// renderer instead of a broken jump.
func (a *app) jumpToFootnote(id string) bool {
	if a.xmlRich == nil || !docxml.FootnoteID(id) {
		return false
	}
	text := a.xmlRich.Text()
	var offset int
	for _, p := range text.Paragraphs() {
		body := runsText(p.Runs)
		if strings.HasPrefix(strings.TrimSpace(body), "[^"+id+"]:") {
			a.xmlRich.SetSelection(offset, offset)
			a.status = i18n.T("dl.footnoteJump", map[string]any{"ID": id})
			return true
		}
		offset += len([]rune(body)) + 1
	}
	return false
}

// insertDocLinkMenu is the header "插入" entry: it lists the library's other
// documents and inserts a document-link element for the chosen one.
func (a *app) insertDocLinkMenu(c *ui.Context) {
	if a.kind != library.DocxXML || a.openPath == "" {
		return
	}
	btn := ui.Button(c, i18n.T("dl.insert")).Label(i18n.T("dl.insert")).Tooltip(i18n.T("dl.insertTooltip")).FontSize(12)
	btn.PopoverMenuButton(func(m *ui.Menu) {
		n := 0
		for i := range a.lib.Files {
			f := a.lib.Files[i]
			if f.Path == a.openPath || f.Kind == library.Unsupported {
				continue
			}
			if n >= 30 {
				break
			}
			if m.Item(f.Title + " · " + f.Rel).Chosen() {
				a.insertDocLink(f)
			}
			n++
		}
	})
}

// insertDocLink adds a link to f to the current DocxXML page. In the
// structured editor it becomes an attachment card; in source or reading mode
// the <cite> element is spliced into the source and the view refreshes.
func (a *app) insertDocLink(f library.File) {
	if a.openPath == "" {
		return
	}
	rel, err := filepath.Rel(filepath.Dir(a.openPath), f.Path)
	if err != nil {
		rel = f.Rel
	}
	href := strings.TrimPrefix(filepath.ToSlash(rel), "./")
	title := f.Title
	if title == "" {
		title = strings.TrimSuffix(f.Name, f.Ext)
	}
	if a.xmlStructured && a.xmlRich != nil {
		attrs := map[string]string{"type": "doc", "href": href, "file-type": "docx"}
		order := []string{"type", "href", "file-type"}
		meta := docxml.NewBlockMeta("cite", attrs, order, false)
		meta.Text = title
		at := &richtext.Attachment{Name: title, URL: href, Data: meta}
		sourceChip(at, "📄 "+title+" · "+href)
		a.appendRichAttachment(at)
		a.markXMLDirty()
		a.status = i18n.T("dl.inserted", map[string]any{"Title": title})
		return
	}
	snippet := fmt.Sprintf(`<cite type="doc" href="%s" file-type="docx">%s</cite>`,
		xmlAttrEscape(href), xmlTextEscape(title))
	a.insertXMLSnippet(snippet)
	a.status = i18n.T("dl.inserted", map[string]any{"Title": title})
}

// insertXMLSnippet splices an element into the current source text, refreshes
// the rich model and the rendered view, and marks the page dirty.
func (a *app) insertXMLSnippet(snippet string) {
	a.content = strings.TrimSuffix(a.content, "\n") + "\n" + snippet + "\n"
	if a.xmlEditor != nil {
		a.xmlEditor.Buffer.Reset(a.content)
	}
	a.buildRichXML(a.content)
	if view, err := docxml.ToMarkdown(a.content); err == nil {
		a.shown = view.Markdown
		if a.title == "" {
			a.title = view.Title
		}
	}
	a.markXMLDirty()
}

func xmlAttrEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", `<`, "&lt;", `>`, "&gt;", `"`, "&quot;").Replace(s)
}

func xmlTextEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", `<`, "&lt;", `>`, "&gt;").Replace(s)
}
