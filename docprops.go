package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/docinfo"
	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/export"
	"github.com/gexiaosen/gedit/internal/i18n"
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
		a.propsErr = i18n.T("dp.propsSaveFailed", map[string]any{"Error": err.Error()})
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
	a.status = i18n.T("dp.propsSaved")
}

// propsModal draws the tag / alias / icon / cover editor over the window.
func (a *app) propsModal(c *ui.Context) {
	if !a.propsOpen {
		return
	}
	ui.Modal(c, &a.propsOpen, func() {
		ui.Column(c).Width(380).Gap(10).Children(func() {
			ui.Text(c, i18n.T("dp.title")).FontSize(15).Bold()
			propsField(c, i18n.T("dp.fieldTags"), &a.propsTags)
			propsField(c, i18n.T("dp.fieldAliases"), &a.propsAliases)
			propsField(c, i18n.T("dp.fieldIcon"), &a.propsIcon)
			propsField(c, i18n.T("dp.fieldCover"), &a.propsCover)
			ui.Text(c, i18n.T("p10.title")).FontSize(12).Bold().PaddingTop(4)
			panelSwitch(c, i18n.T("p10.width"), &a.prefs.PanelWidth, a.savePanePrefs)
			panelSwitch(c, i18n.T("p10.reading"), &a.prefs.PanelReading, a.savePanePrefs)
			panelSwitch(c, i18n.T("p10.backlinks"), &a.prefs.PanelBacklinks, a.savePanePrefs)
			panelSwitch(c, i18n.T("p10.outline"), &a.prefs.PanelOutline, a.savePanePrefs)
			panelSwitch(c, i18n.T("p10.infoRow"), &a.prefs.PanelInfoRow, a.savePanePrefs)
			if a.propsErr != "" {
				ui.Text(c, a.propsErr).FontSize(11).TextColor(c.Theme().Danger).MaxLines(2)
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, i18n.T("ext.cancel")).Clicked() {
					a.propsOpen = false
				}
				if ui.PrimaryButton(c, i18n.T("app.btnSave")).Clicked() {
					a.applyProps()
				}
			})
		})
	})
}

// panelSwitch draws one P10 property-panel visibility switch. The bound bool
// is the persisted prefs field; Changed saves through the same atomic write as
// the other appearance panels.
func panelSwitch(c *ui.Context, label string, shown *bool, save func()) {
	ui.Row(c).Gap(12).Children(func() {
		ui.Text(c, label).Grow(1)
		sw := ui.Switch(c, shown).Label(label)
		if sw.Changed() {
			save()
		}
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
	if a.rel != "" && a.panelShown(panelInfoRow) {
		ui.Text(c, a.rel).FontSize(11).TextColor(t.TextMuted).MaxLines(1)
	}
	if a.kind == library.Markdown {
		p := props.Parse(a.content)
		label := strings.Join(p.Tags, " · ")
		if label == "" {
			label = i18n.T("dp.propButton")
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
	ui.PopoverMenuButton(c, i18n.T("dp.menuExport"), func(m *ui.Menu) {
		if m.Item(i18n.T("dp.exportHTML")).Chosen() {
			a.exportHTML()
		}
		if m.Item(i18n.T("dp.exportMD")).Chosen() {
			a.exportMarkdown()
		}
		if m.Item(i18n.T("dp.exportPDF")).Chosen() {
			a.exportPDF()
		}
		m.Separator()
		if m.Item(i18n.T("dp.print")).Chosen() {
			a.printDocument()
		}
		m.Separator()
		if m.Item(i18n.T("dp.saveTemplate")).Chosen() {
			a.saveAsTemplate()
		}
	}, ui.PopoverMenuButtonOptions{Open: &a.exportMenuOpen})
}

// importMenu offers the source format the folder came from; the importer
// detects the same markers when the user leaves it on the generic entry.
func (a *app) importMenu(c *ui.Context) {
	ui.PopoverMenuButton(c, i18n.T("dp.menuImport"), func(m *ui.Menu) {
		if m.Item(i18n.T("dp.importMD")).Chosen() {
			a.importSource(importer.SourceGeneric)
		}
		if m.Item(i18n.T("dp.importObsidian")).Chosen() {
			a.importSource(importer.SourceObsidian)
		}
		if m.Item(i18n.T("dp.importTypora")).Chosen() {
			a.importSource(importer.SourceTypora)
		}
		if m.Item(i18n.T("dp.importLogseq")).Chosen() {
			a.importSource(importer.SourceLogseq)
		}
		if m.Item(i18n.T("dp.importIAWriter")).Chosen() {
			a.importSource(importer.SourceIWriter)
		}
		if m.Item(i18n.T("dp.importSiyuan")).Chosen() {
			a.importSiyuan()
		}
	}, ui.PopoverMenuButtonOptions{Open: &a.importMenuOpen})
}

// importSiyuan converts a SiYuan workspace (.sy block trees) into Markdown
// documents in the current library; the plan is applied directly because the
// folder dialog already confirmed the source.
func (a *app) importSiyuan() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:       i18n.T("dp.importTitle"),
		Directory:   true,
		DefaultPath: a.root,
	})
	if err != nil {
		a.opErr = i18n.T("dp.importFailed", map[string]any{"Error": err.Error()})
		return
	}
	if len(paths) == 0 {
		return
	}
	rep, err := importer.ImportSiyuan(paths[0], a.root, true)
	if err != nil {
		a.opErr = i18n.T("dp.importFailed", map[string]any{"Error": err.Error()})
		return
	}
	if !a.rescan() {
		return
	}
	a.status = i18n.T("dp.importResult", map[string]any{
		"Docs": len(rep.Docs), "Skipped": len(rep.Skipped) + len(rep.Failed), "Assets": len(rep.Attachments),
	})
}

func (a *app) importSource(kind importer.Source) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:       i18n.T("dp.importTitle"),
		Directory:   true,
		DefaultPath: a.root,
	})
	if err != nil {
		a.opErr = i18n.T("dp.importFailed", map[string]any{"Error": err.Error()})
		return
	}
	if len(paths) == 0 {
		return
	}
	rep, err := importer.Import(paths[0], a.root, kind)
	if err != nil {
		a.opErr = i18n.T("dp.importFailed", map[string]any{"Error": err.Error()})
		return
	}
	if !a.rescan() {
		return
	}
	a.status = i18n.T("dp.importResult", map[string]any{
		"Docs": len(rep.Imported), "Skipped": len(rep.Skipped), "Assets": len(rep.Attachments),
	})
}

// exportMarkdown writes the current document to a Markdown file chosen in the
// save panel; cancelling leaves the library untouched.
func (a *app) exportMarkdown() {
	if a.rel == "" {
		return
	}
	def := filepath.Join(a.root, strings.TrimSuffix(filepath.Base(a.rel), filepath.Ext(a.rel))+".md")
	out, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: i18n.T("dp.exportMDTitle"), DefaultPath: def})
	if err != nil {
		a.opErr = i18n.T("dp.exportFailed", map[string]any{"Error": err.Error()})
		return
	}
	if out == "" {
		return
	}
	if err := export.ExportMarkdown(a.root, a.rel, out); err != nil {
		a.opErr = i18n.T("dp.exportFailed", map[string]any{"Error": err.Error()})
		return
	}
	a.status = i18n.T("dp.exportedMD")
}

// saveAsTemplate opens the save-as-template dialog. The default name is the
// current document's title; a DocxXML page is converted to Markdown first and
// its name carries a "来自 XML" marker.
func (a *app) saveAsTemplate() {
	if a.openPath == "" {
		return
	}
	a.templateName = sanitizeFileName(a.title)
	if a.templateName == "" {
		a.templateName = i18n.T("tpl.defaultName")
	}
	if a.kind == library.DocxXML {
		a.templateName += i18n.T("tpl.fromXML")
	}
	a.templateErr = ""
	a.templateExisted = templateExists(a.root, a.templateName)
	a.templateOpen = true
}

// writeTemplate commits the dialog's name and body to the templates
// directory. overwrite replaces a same-name template; a false value picks a
// fresh suffixed name instead of touching the old file.
func (a *app) writeTemplate(overwrite bool) {
	body, err := a.templateBody()
	if err != nil {
		a.templateErr = i18n.T("tpl.bodyError", map[string]any{"Error": err.Error()})
		return
	}
	name := sanitizeFileName(a.templateName)
	if name == "" {
		a.templateErr = i18n.T("tpl.nameEmpty")
		return
	}
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	path, _, err := props.SaveTemplate(a.root, name, body, overwrite)
	if err != nil {
		a.templateErr = i18n.T("tpl.writeError", map[string]any{"Error": err.Error()})
		return
	}
	a.snapshotBeforeWrite(path, body)
	a.templateOpen = false
	a.status = i18n.T("tpl.saved", map[string]any{"Name": name})
}

// templateModal names the template and resolves a name collision by letting
// the user overwrite the old template or save under a suffixed copy.
func (a *app) templateModal(c *ui.Context) {
	if !a.templateOpen {
		return
	}
	a.templateExisted = templateExists(a.root, a.templateName)
	ui.Modal(c, &a.templateOpen, func() {
		ui.Column(c).Width(380).Gap(10).Children(func() {
			ui.Text(c, i18n.T("tpl.dialogTitle")).FontSize(15).Bold()
			propsField(c, i18n.T("tpl.nameLabel"), &a.templateName)
			if a.templateExisted {
				ui.Text(c, i18n.T("tpl.existsWarning")).FontSize(11).TextColor(c.Theme().TextMuted).MaxLines(2)
			}
			if a.templateErr != "" {
				ui.Text(c, a.templateErr).FontSize(11).TextColor(c.Theme().Danger).MaxLines(2)
			}
			ui.Row(c).WidthPercent(100).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, i18n.T("ext.cancel")).Clicked() {
					a.templateOpen = false
				}
				if a.templateExisted {
					if ui.Button(c, i18n.T("tpl.saveCopy")).Clicked() {
						a.writeTemplate(false)
					}
					if ui.PrimaryButton(c, i18n.T("tpl.overwrite")).Clicked() {
						a.writeTemplate(true)
					}
				} else if ui.PrimaryButton(c, i18n.T("tpl.save")).Clicked() {
					a.writeTemplate(false)
				}
			})
		})
	})
}

// templateExists reports whether a template with the sanitized display name
// already lives in the library's templates directory.
func templateExists(root, name string) bool {
	_, err := os.Stat(props.TemplatePath(root, sanitizeFileName(name)))
	return err == nil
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
	anchor := ui.Button(c, i18n.T("dp.infoButton"))
	if anchor.Clicked() {
		a.infoOpen = !a.infoOpen
	}
	ui.Popover(c, anchor, &a.infoOpen, func() {
		stats := docinfo.Compute(a.infoText())
		f := a.currentFile()
		modified := "—"
		if !f.ModTime.IsZero() {
			modified = i18n.FormatDateTime(f.ModTime, i18n.Active())
		}
		ui.Column(c).Width(240).Gap(6).Padding(12).Children(func() {
			ui.Text(c, i18n.T("dp.infoTitle")).FontSize(13).Bold()
			infoRow(c, i18n.T("dp.infoWords"), i18n.T("dp.infoWordsDetail", map[string]any{"Words": stats.Words, "CJK": stats.CJK, "Latin": stats.Latin}))
			infoRow(c, i18n.T("dp.infoParagraphs"), i18n.FormatNumber(int64(stats.Paragraphs), i18n.Active()))
			infoRow(c, i18n.T("dp.infoReading"), readingLabel(stats.Minutes))
			infoRow(c, i18n.T("dp.infoModified"), modified)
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
		return i18n.T("dp.readingShort")
	}
	return i18n.T("dp.readingMinutes", map[string]any{"Minutes": minutes})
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
