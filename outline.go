package main

import (
	"strings"

	"github.com/eason/gedit/internal/library"
	linkspkg "github.com/eason/gedit/internal/links"
	outlinepkg "github.com/eason/gedit/internal/outline"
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

func markdownOutlineText(src string) []outlineItem {
	var out []outlineItem
	for _, it := range outlinepkg.Markdown(src) {
		out = append(out, outlineItem{Level: it.Level, Text: it.Text, Line: it.Line, Para: -1})
	}
	return out
}

func xmlOutlineText(src string) []outlineItem {
	var out []outlineItem
	for _, it := range outlinepkg.DocxXML(src) {
		out = append(out, outlineItem{Level: it.Level, Text: it.Text, Line: it.Line})
	}
	return out
}

func paragraphText(p richtext.Paragraph) string {
	var b strings.Builder
	for _, r := range p.Runs {
		b.WriteString(r.Text)
	}
	return outlinepkg.HeadingText(b.String())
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

func (a *app) findBacklinks(cur library.File) []backlink {
	got := linkspkg.Incoming(cur, a.lib.Files, a.searchText)
	out := make([]backlink, 0, len(got))
	for _, b := range got {
		out = append(out, backlink{File: b.File, Context: b.Context})
	}
	if len(out) > 20 {
		out = out[:20]
	}
	return out
}

func cleanContext(s string) string {
	return strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(s), "#> "))
}

func (a *app) outlinePane(c *ui.Context) {
	t := c.Theme()
	items := a.outlineItems()
	ui.Column(c).Fill().Background(t.Background).Padding(0, 14, 8, 14).Children(func() {
		ui.Row(c).Height(58).Children(func() {
			ui.Text(c, "大纲").FontSize(14).Bold().Grow(1)
			ui.Text(c, strings.TrimSpace(a.rel)).FontSize(10).TextColor(t.TextMuted).MaxLines(1)
		})
		ui.Scroll(c).Grow(1).Children(func() {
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
				if len(a.backlinks) > 0 {
					ui.Row(c).Height(1).Background(t.Border).Margin(8, 0)
					ui.Text(c, "反向链接").FontSize(10.5).Bold().TextColor(t.TextMuted).Padding(6, 4)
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
				}
				if len(items) == 0 && len(a.backlinks) == 0 {
					ui.Text(c, "这篇文档暂时没有反向链接").FontSize(11).TextColor(t.TextMuted).Padding(6, 4)
				}
			})
		})
	})
}
