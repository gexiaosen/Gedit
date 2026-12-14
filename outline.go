package main

import (
	"regexp"
	"strings"

	"github.com/eason/gedit/internal/library"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// outlineItem is one heading in the document. Para is its paragraph index
// in the rich text, when the document is shown as rich text; Line is its
// 0-based source line for the source views.
type outlineItem struct {
	Level int
	Text  string
	Para  int
	Line  int
}

type backlink struct {
	File    library.File
	Context string
}

func headingText(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, "#")
	s = strings.TrimSpace(s)
	r := strings.NewReplacer("**", "", "__", "", "`", "", "*", "", "_", "", "~~", "")
	return r.Replace(s)
}

func markdownOutlineText(src string) []outlineItem {
	body, front := splitFrontmatter(src)
	base := 0
	if front != "" {
		base = strings.Count(front, "\n")
	}
	var out []outlineItem
	inFence := false
	for line, raw := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if len(raw)-len(strings.TrimLeft(raw, " ")) >= 4 {
			continue
		}
		n := 0
		for n < len(trimmed) && trimmed[n] == '#' {
			n++
		}
		if n == 0 || n > 6 || n == len(trimmed) {
			continue
		}
		if trimmed[n] != ' ' && trimmed[n] != '\t' {
			continue
		}
		text := headingText(trimmed[n:])
		if text == "" {
			continue
		}
		out = append(out, outlineItem{Level: n, Text: text, Line: line + base, Para: -1})
	}
	return out
}

var xmlHeadingRe = regexp.MustCompile(`<h([1-6])[^>]*>(.*?)</h[1-6]>`)

func xmlOutlineText(src string) []outlineItem {
	var out []outlineItem
	for _, m := range xmlHeadingRe.FindAllStringSubmatchIndex(src, -1) {
		if len(m) < 6 {
			continue
		}
		level := int(src[m[2]] - '0')
		text := headingText(xmlPlainText(src[m[4]:m[5]]))
		if text == "" {
			continue
		}
		line := strings.Count(src[:m[0]], "\n")
		out = append(out, outlineItem{Level: level, Text: text, Line: line})
	}
	return out
}

func paragraphText(p richtext.Paragraph) string {
	var b strings.Builder
	for _, r := range p.Runs {
		b.WriteString(r.Text)
	}
	return headingText(b.String())
}

func richOutline(doc *richtext.Document, lines []outlineItem) []outlineItem {
	if doc == nil {
		return nil
	}
	var out []outlineItem
	idx, li := 0, 0
	for _, p := range doc.Text().Paragraphs() {
		if p.Style.Heading >= 1 && p.Style.Heading <= 6 {
			text := paragraphText(p)
			if text != "" {
				it := outlineItem{Level: p.Style.Heading, Text: text, Para: idx, Line: -1}
				if li < len(lines) && lines[li].Line >= 0 {
					it.Line = lines[li].Line
				}
				out = append(out, it)
				li++
			}
		}
		idx++
	}
	return out
}

func (a *app) outlineItems() []outlineItem {
	switch a.kind {
	case library.Markdown:
		if a.mdCodeEditing && a.mdEditor != nil {
			return markdownOutlineText(a.mdEditor.Buffer.String())
		}
		lines := markdownOutlineText(a.content)
		if a.mdSource || a.rt == nil {
			return lines
		}
		return richOutline(a.rt, lines)
	case library.DocxXML:
		if a.xmlSource || a.xmlRich == nil {
			return xmlOutlineText(a.content)
		}
		return richOutline(a.xmlRich, xmlOutlineText(a.content))
	default:
		return nil
	}
}

func editorLineOffset(src string, line int) int {
	if line <= 0 {
		return 0
	}
	off := 0
	for i := 0; i < line; i++ {
		n := strings.IndexByte(src[off:], '\n')
		if n < 0 {
			return len(src)
		}
		off += n + 1
	}
	return off
}

func (a *app) jumpToOutline(it outlineItem) {
	switch a.kind {
	case library.Markdown:
		if a.editing && a.rt != nil && it.Para >= 0 {
			start, _ := a.rt.Text().ParagraphRange(it.Para)
			a.rt.SetSelection(start, start)
			a.rt.ScrollToParagraph(it.Para, ui.ScrollStart)
			return
		}
		if !a.mdSource && !a.mdCodeEditing {
			a.mdSource = true
			a.shown = a.content
			if a.mdEditor != nil {
				a.mdEditor.Buffer.Reset(a.content)
				a.mdSeen = a.mdEditor.Buffer.Version()
				a.mdEditor.ReadOnly = true
			}
		}
		if a.mdEditor != nil {
			a.mdEditor.ReadOnly = !a.mdCodeEditing
			if a.mdCodeEditing {
				off := editorLineOffset(a.mdEditor.Buffer.String(), it.Line)
				a.mdEditor.Select(off, off)
			}
			a.mdEditor.ScrollTo(it.Line)
		}
	case library.DocxXML:
		if a.xmlEditing && a.xmlRich != nil && it.Para >= 0 {
			start, _ := a.xmlRich.Text().ParagraphRange(it.Para)
			a.xmlRich.SetSelection(start, start)
			a.xmlRich.ScrollToParagraph(it.Para, ui.ScrollStart)
			return
		}
		if !a.xmlSource {
			a.xmlSource = true
		}
		if a.xmlEditor != nil {
			a.xmlEditor.ReadOnly = true
			a.xmlEditor.ScrollTo(it.Line)
		}
	}
}

var wikiLinkRe = regexp.MustCompile(`\[\[([^\[\]]{1,180})\]\]`)

func linkMatches(target string, cur library.File) bool {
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
	title := strings.ToLower(cur.Title)
	rel := strings.ToLower(strings.TrimSuffix(cur.Rel, cur.Ext))
	name := strings.ToLower(strings.TrimSuffix(cur.Name, cur.Ext))
	return t == title || t == rel || t == name
}

func (a *app) findBacklinks(cur library.File) []backlink {
	var out []backlink
	for _, f := range a.lib.Files {
		if f.Path == cur.Path || f.Kind == library.Unsupported {
			continue
		}
		text := a.searchText(f)
		for _, m := range wikiLinkRe.FindAllStringSubmatchIndex(text, -1) {
			if len(m) < 4 || !linkMatches(text[m[2]:m[3]], cur) {
				continue
			}
			raw := text[m[0]:m[1]]
			out = append(out, backlink{File: f, Context: snippet(text, raw)})
			break
		}
	}
	sortBacklinks(out)
	if len(out) > 20 {
		out = out[:20]
	}
	return out
}

func sortBacklinks(b []backlink) {
	for i := 1; i < len(b); i++ {
		for j := i; j > 0 && strings.ToLower(b[j].File.Rel) < strings.ToLower(b[j-1].File.Rel); j-- {
			b[j], b[j-1] = b[j-1], b[j]
		}
	}
}

func cleanContext(s string) string {
	return strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(s), "#> "))
}

// outgoingLink is one [[...]] target the current document references. File
// is the library document the target resolves to, or nil when no page matches.
type outgoingLink struct {
	Target string
	File   *library.File
}

// currentSourceText returns the source the outline and link lists read: the
// source editor buffer while it is being edited, otherwise the saved content.
func (a *app) currentSourceText() string {
	if a.mdCodeEditing && a.mdEditor != nil {
		return a.mdEditor.Buffer.String()
	}
	return a.content
}

// outgoingLinks collects the [[...]] targets the current document references,
// de-duplicated in source order, each matched against the open library.
func (a *app) outgoingLinks() []outgoingLink {
	text := a.currentSourceText()
	var out []outgoingLink
	seen := map[string]bool{}
	for _, m := range wikiLinkRe.FindAllStringSubmatchIndex(text, -1) {
		if len(m) < 4 {
			continue
		}
		target := cleanWikiTarget(text[m[2]:m[3]])
		if target == "" || seen[target] {
			continue
		}
		seen[target] = true
		link := outgoingLink{Target: target}
		for i := range a.lib.Files {
			f := a.lib.Files[i]
			if f.Path == a.openPath || f.Kind == library.Unsupported {
				continue
			}
			if linkMatches(target, f) {
				link.File = &a.lib.Files[i]
				break
			}
		}
		out = append(out, link)
	}
	return out
}

func cleanWikiTarget(t string) string {
	t = strings.TrimSpace(t)
	if i := strings.IndexByte(t, '|'); i >= 0 {
		t = t[:i]
	}
	if i := strings.IndexByte(t, '#'); i >= 0 {
		t = t[:i]
	}
	return strings.TrimSpace(t)
}

func (a *app) outlinePane(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Background).Padding(0, 14, 8, 14).Children(func() {
		ui.Row(c).Height(58).Children(func() {
			ui.Text(c, "大纲").FontSize(14).Bold().Grow(1)
			ui.Text(c, strings.TrimSpace(a.rel)).FontSize(10).TextColor(t.TextMuted).MaxLines(1)
		})
		ui.Segmented(c, &a.outlineTab, "大纲", "反向链接", "引用")
		ui.Scroll(c).Grow(1).Children(func() {
			switch a.outlineTab {
			case 1:
				a.backlinkList(c)
			case 2:
				a.outgoingList(c)
			default:
				a.outlineList(c)
			}
		})
	})
}

func (a *app) outlineList(c *ui.Context) {
	t := c.Theme()
	items := a.outlineItems()
	ui.Column(c).WidthPercent(100).Gap(1).Children(func() {
		if len(items) == 0 {
			ui.Text(c, "暂无标题").FontSize(11.5).TextColor(t.TextMuted).Padding(6, 4)
		}
		for _, it := range items {
			it := it
			row := ui.Row(c).WidthPercent(100).Padding(4, 6).Radius(5).Gap(6)
			row.PaddingLeft(4 + float32(it.Level-1)*10)
			if row.Hovered() {
				row.Background(t.SurfaceHover)
			}
			if row.Clicked() {
				a.jumpToOutline(it)
			}
			row.Children(func() {
				switch {
				case it.Level == 1:
					ui.Text(c, it.Text).FontSize(12.5).Bold().MaxLines(2)
				case it.Level == 2:
					ui.Text(c, it.Text).FontSize(12).MaxLines(2)
				case it.Level == 3:
					ui.Text(c, it.Text).FontSize(11.5).TextColor(t.TextMuted).MaxLines(2)
				default:
					ui.Text(c, it.Text).FontSize(11).TextColor(t.TextMuted).MaxLines(2)
				}
			})
		}
	})
}

func (a *app) backlinkList(c *ui.Context) {
	t := c.Theme()
	if len(a.backlinks) == 0 {
		ui.Text(c, "这篇文档暂时没有反向链接").FontSize(11).TextColor(t.TextMuted).Padding(6, 4)
		return
	}
	ui.Column(c).WidthPercent(100).Gap(1).Children(func() {
		for _, b := range a.backlinks {
			b := b
			row := ui.Row(c).WidthPercent(100).Padding(5, 6).Radius(5).Gap(6)
			if row.Hovered() {
				row.Background(t.SurfaceHover)
			}
			if row.Clicked() {
				a.open(b.File)
			}
			row.Children(func() {
				ui.Column(c).Gap(1).Children(func() {
					ui.Text(c, b.File.Title).FontSize(12).MaxLines(1)
					ui.Text(c, cleanContext(b.Context)).FontSize(10).TextColor(t.TextMuted).MaxLines(1)
				})
			})
		}
	})
}

func (a *app) outgoingList(c *ui.Context) {
	t := c.Theme()
	links := a.outgoingLinks()
	if len(links) == 0 {
		ui.Text(c, "本文档暂无 [[引用]]").FontSize(11.5).TextColor(t.TextMuted).Padding(6, 4)
		return
	}
	ui.Column(c).WidthPercent(100).Gap(1).Children(func() {
		for _, l := range links {
			l := l
			row := ui.Row(c).WidthPercent(100).Padding(5, 6).Radius(5).Gap(6)
			if row.Hovered() {
				row.Background(t.SurfaceHover)
			}
			if l.File != nil && row.Clicked() {
				a.open(*l.File)
			}
			row.Children(func() {
				ui.Column(c).Gap(1).Children(func() {
					ui.Text(c, l.Target).FontSize(12).MaxLines(1)
					sub := "未链接到库内文档"
					if l.File != nil {
						sub = l.File.Title
					}
					ui.Text(c, sub).FontSize(10).TextColor(t.TextMuted).MaxLines(1)
				})
			})
		}
	})
}
