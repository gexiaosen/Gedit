package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/docinfo"
	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/export"
	"github.com/gexiaosen/gedit/internal/importer"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/props"
)

// --- Document properties (tags, aliases, icon, cover) ----------------------

// openPropsPanel fills the edit modal from the current document's front
// matter. The panel only edits Markdown pages: their properties live in the
// front matter, which the property setters rewrite line by line.
func (a *app) openPropsPanel() {
	if a.kind != library.Markdown {
		return
	}
	p := props.Parse(a.content)
	a.propsTags = strings.Join(p.Tags, ", ")
	a.propsAliases = strings.Join(p.Aliases, ", ")
	a.propsIcon = p.Icon
	a.propsCover = p.Cover
	a.propsErr = ""
	a.propsOpen = true
}

// applyProps writes the edited properties back through the existing atomic
// write and snapshot path, then resyncs the editors and the backlink pane.
func (a *app) applyProps() {
	if a.openPath == "" {
		return
	}
	src := props.SetTags(a.content, splitListText(a.propsTags))
	src = props.SetAliases(src, splitListText(a.propsAliases))
	src = props.SetIcon(src, strings.TrimSpace(a.propsIcon))
	src = props.SetCover(src, strings.TrimSpace(a.propsCover))
	if src == a.content {
		a.propsOpen = false
		return
	}
	a.snapshotBeforeWrite(a.openPath, src)
	if err := writeFileAtomic(a.openPath, src); err != nil {
		a.propsErr = "保存失败：" + err.Error()
		return
	}
	a.content = src
	a.dirty = false
	a.saveErr = ""
	a.savedAt = time.Now()
	a.frontmatter, _ = splitFrontmatter(src)
	if a.mdEditor != nil {
		a.mdEditor.Buffer.Reset(src)
		a.mdSeen = a.mdEditor.Buffer.Version()
		a.mdEditor.Buffer.MarkSaved()
	}
	a.buildMarkdown(a.openPath)
	a.backlinks = a.findBacklinks(a.currentFile())
	a.propsOpen = false
	a.status = "属性已保存"
}

// propsModal draws the tag / alias / icon / cover editor over the window.
func (a *app) propsModal(c *ui.Context) {
	if !a.propsOpen {
		return
	}
	ui.Modal(c, &a.propsOpen, func() {
		ui.Column(c).Width(380).Gap(10).Children(func() {
			ui.Text(c, "文档属性").FontSize(15).Bold()
			propsField(c, "标签（逗号分隔）", &a.propsTags)
			propsField(c, "别名（逗号分隔）", &a.propsAliases)
			propsField(c, "图标（emoji）", &a.propsIcon)
			propsField(c, "封面图路径（相对路径）", &a.propsCover)
			if a.propsErr != "" {
				ui.Text(c, a.propsErr).FontSize(11).TextColor(c.Theme().Danger).MaxLines(2)
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.propsOpen = false
				}
				if ui.PrimaryButton(c, "保存").Clicked() {
					a.applyProps()
				}
			})
		})
	})
}

func propsField(c *ui.Context, label string, value *string) {
	ui.Column(c).Gap(2).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(c.Theme().TextMuted)
		ui.TextInput(c, value).Label(label)
	})
}

func splitListText(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// headerTitleAndTags draws the icon, title, relative path and the clickable
// property row in the document header.
func (a *app) headerTitleAndTags(c *ui.Context) {
	t := c.Theme()
	title := a.title
	if title == "" {
		title = "Gedit"
	}
	icon := ""
	if a.kind == library.Markdown {
		icon = props.Parse(a.content).Icon
	}
	ui.Row(c).Gap(6).Children(func() {
		if icon != "" {
			ui.Text(c, icon).FontSize(16)
		}
		ui.Text(c, title).FontSize(16).Bold().MaxLines(1)
	})
	if a.rel != "" {
		ui.Text(c, a.rel).FontSize(11).TextColor(t.TextMuted).MaxLines(1)
	}
	if a.kind == library.Markdown {
		p := props.Parse(a.content)
		label := strings.Join(p.Tags, " · ")
		if label == "" {
			label = "属性"
		}
		row := ui.Row(c).Padding(2, 4).Radius(5).Gap(4)
		if row.Hovered() {
			row.Background(t.SurfaceHover)
		}
		if row.Clicked() {
			a.openPropsPanel()
		}
		row.Children(func() {
			ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).MaxLines(1)
		})
	}
}

// renderCover shows the cover image at the top of the reading pane. A cover
// that fails to resolve or decode is skipped silently, as the other image
// loaders do.
func (a *app) renderCover(c *ui.Context) {
	if a.kind != library.Markdown || a.openPath == "" {
		return
	}
	cover := props.Parse(a.content).Cover
	if cover == "" {
		return
	}
	path, ok := a.localImagePath(a.openPath, cover)
	if !ok {
		return
	}
	img, ok := a.imageSource(path)
	if !ok {
		return
	}
	iw, ih := ui.ImageSize(img)
	w := float32(800)
	if iw < w {
		w = iw
	}
	h := float32(ih) * (w / float32(iw))
	ui.Row(c).WidthPercent(100).Justify(ui.Center).PaddingBottom(10).Children(func() {
		ui.Image(c, img).Size(w, h).Radius(8)
	})
}

// --- Export, import and template actions ----------------------------------

// exportMenu groups the export formats and the save-as-template entry.
func (a *app) exportMenu(c *ui.Context) {
	if a.openPath == "" || (a.kind != library.Markdown && a.kind != library.DocxXML) {
		return
	}
	ui.PopoverMenuButton(c, "导出", func(m *ui.Menu) {
		if m.Item("导出 HTML").Chosen() {
			a.exportHTML()
		}
		if m.Item("导出 Markdown").Chosen() {
			a.exportMarkdown()
		}
		if m.Item("导出 PDF…").Chosen() {
			a.exportPDF()
		}
		m.Separator()
		if m.Item("打印…").Chosen() {
			a.printDocument()
		}
		m.Separator()
		if m.Item("保存为模板").Chosen() {
			a.saveAsTemplate()
		}
	}, ui.PopoverMenuButtonOptions{Open: &a.exportMenuOpen})
}

// importMenu offers the source format the folder came from; the importer
// detects the same markers when the user leaves it on the generic entry.
func (a *app) importMenu(c *ui.Context) {
	ui.PopoverMenuButton(c, "导入", func(m *ui.Menu) {
		if m.Item("Markdown 文件夹").Chosen() {
			a.importSource(importer.SourceGeneric)
		}
		if m.Item("Obsidian 库").Chosen() {
			a.importSource(importer.SourceObsidian)
		}
		if m.Item("Typora 目录").Chosen() {
			a.importSource(importer.SourceTypora)
		}
		if m.Item("Logseq").Chosen() {
			a.importSource(importer.SourceLogseq)
		}
	}, ui.PopoverMenuButtonOptions{Open: &a.importMenuOpen})
}

func (a *app) importSource(kind importer.Source) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:       "导入目录",
		Directory:   true,
		DefaultPath: a.root,
	})
	if err != nil {
		a.opErr = "导入失败：" + err.Error()
		return
	}
	if len(paths) == 0 {
		return
	}
	rep, err := importer.Import(paths[0], a.root, kind)
	if err != nil {
		a.opErr = "导入失败：" + err.Error()
		return
	}
	if !a.rescan() {
		return
	}
	a.status = fmt.Sprintf("导入 %d 篇，跳过 %d 项，附件 %d 个",
		len(rep.Imported), len(rep.Skipped), len(rep.Attachments))
}

// exportMarkdown writes the current document to a Markdown file chosen in the
// save panel; cancelling leaves the library untouched.
func (a *app) exportMarkdown() {
	if a.rel == "" {
		return
	}
	def := filepath.Join(a.root, strings.TrimSuffix(filepath.Base(a.rel), filepath.Ext(a.rel))+".md")
	out, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: "导出 Markdown", DefaultPath: def})
	if err != nil {
		a.opErr = "导出失败：" + err.Error()
		return
	}
	if out == "" {
		return
	}
	if err := export.ExportMarkdown(a.root, a.rel, out); err != nil {
		a.opErr = "导出失败：" + err.Error()
		return
	}
	a.status = "已导出 Markdown"
}

// saveAsTemplate writes the current document's body to
// .gedit/templates/<标题>.md, adding a sequence number on a name collision.
func (a *app) saveAsTemplate() {
	if a.openPath == "" {
		return
	}
	body, err := a.templateBody()
	if err != nil {
		a.opErr = "保存模板失败：" + err.Error()
		return
	}
	dir := filepath.Join(a.root, ".gedit", "templates")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		a.opErr = "保存模板失败：" + err.Error()
		return
	}
	name := sanitizeFileName(a.title)
	if name == "" {
		name = "未命名"
	}
	base := name
	path := filepath.Join(dir, name+".md")
	for n := 2; ; n++ {
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			break
		} else if err != nil {
			a.opErr = "保存模板失败：" + err.Error()
			return
		}
		path = filepath.Join(dir, fmt.Sprintf("%s %d.md", base, n))
	}
	a.snapshotBeforeWrite(path, body)
	if err := writeFileAtomic(path, body); err != nil {
		a.opErr = "保存模板失败：" + err.Error()
		return
	}
	a.status = "已保存为模板：" + base
}

// templateBody returns the text a saved template should keep: the Markdown
// body without its document-specific front matter, or the DocxXML page
// rendered to Markdown.
func (a *app) templateBody() (string, error) {
	switch a.kind {
	case library.DocxXML:
		view, err := docxml.ToMarkdown(a.content)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(view.Markdown) + "\n", nil
	default:
		body, _ := splitFrontmatter(a.content)
		if strings.TrimSpace(body) == "" {
			body = a.content
		}
		return body, nil
	}
}

func sanitizeFileName(name string) string {
	name = strings.TrimSpace(name)
	for _, bad := range []string{"/", "\\", ":", "*", "?", "\"", "<", ">", "|"} {
		name = strings.ReplaceAll(name, bad, "")
	}
	return strings.TrimSpace(name)
}

// --- Document information popover ------------------------------------------

// infoButton toggles the document information popover next to the header.
func (a *app) infoButton(c *ui.Context) {
	if a.openPath == "" {
		return
	}
	anchor := ui.Button(c, "信息")
	if anchor.Clicked() {
		a.infoOpen = !a.infoOpen
	}
	ui.Popover(c, anchor, &a.infoOpen, func() {
		stats := docinfo.Compute(a.infoText())
		f := a.currentFile()
		modified := "—"
		if !f.ModTime.IsZero() {
			modified = f.ModTime.Format("2006-01-02 15:04")
		}
		ui.Column(c).Width(240).Gap(6).Padding(12).Children(func() {
			ui.Text(c, "文档信息").FontSize(13).Bold()
			infoRow(c, "字数", fmt.Sprintf("%d（中文 %d · 英文 %d）", stats.Words, stats.CJK, stats.Latin))
			infoRow(c, "段落", fmt.Sprintf("%d", stats.Paragraphs))
			infoRow(c, "阅读时长", readingLabel(stats.Minutes))
			infoRow(c, "修改时间", modified)
		})
	})
}

func infoRow(c *ui.Context, label, value string) {
	ui.Row(c).Gap(8).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(c.Theme().TextMuted).Width(64)
		ui.Text(c, value).FontSize(12).MaxLines(1)
	})
}

func readingLabel(minutes int) string {
	if minutes <= 0 {
		return "—"
	}
	if minutes < 1 {
		return "不足 1 分钟"
	}
	return fmt.Sprintf("%d 分钟", minutes)
}

// infoText returns the text the statistics are counted over: the Markdown
// source, or the DocxXML page rendered to Markdown.
func (a *app) infoText() string {
	switch a.kind {
	case library.DocxXML:
		if view, err := docxml.ToMarkdown(a.content); err == nil {
			return view.Markdown
		}
	}
	return a.content
}

// currentFile returns the open file's library record, or a fallback built
// from the header state when the scan no longer lists it.
func (a *app) currentFile() library.File {
	for _, f := range a.lib.Files {
		if f.Path == a.openPath {
			return f
		}
	}
	return library.File{Path: a.openPath, Rel: a.rel, Title: a.title, Kind: a.kind}
}
