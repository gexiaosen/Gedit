package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/i18n"
)

// This file holds the DocxXML rich-block toolbar: Callout insertion, image
// properties, attachment insert/open and text colors. The structured editor
// calls richBlockBar from docxRichEditor; every handler here keeps the app
// state in this file so app.go only adds the one call.

type calloutPreset struct {
	label  string
	emoji  string
	bg     string
	border string
	text   string
}

var calloutPresets = []calloutPreset{
	{"提示", "💡", "light-orange", "orange", "orange"},
	{"注意", "⚠️", "light-yellow", "yellow", "yellow"},
	{"警告", "❗", "light-red", "red", "red"},
	{i18n.T("dp.infoButton"), "ℹ️", "light-blue", "blue", "blue"},
}

// imgProps keeps the image-property popover's draft until it closes; only one
// properties panel is open at a time.
var imgProps = struct {
	open    bool
	caption string
	meta    *docxml.BlockMeta
}{}

// specialProps keeps the countdown / button / reminder block popover's draft.
var specialProps = struct {
	open   bool
	meta   *docxml.BlockMeta
	at     *richtext.Attachment
	label  string
	src    string
	date   string
	clock  string
	expire string
}{}

var bgColorNames = []string{
	"light-red", "light-orange", "light-yellow", "light-green",
	"light-blue", "light-purple", "light-pink", "light-gray",
}

func (a *app) richBlockBar(c *ui.Context) {
	if a.xmlRich == nil {
		return
	}
	a.applyAttachmentLayouts()
	ui.Row(c).WidthPercent(100).Padding(0, 52, 6, 52).Gap(6).Children(func() {
		a.calloutButton(c)
		a.imagePropsButton(c)
		a.specialPropsButton(c)
		a.attachButton(c)
		a.openAttachmentButton(c)
		a.colorButton(c)
	})
}

// --- Callout ---------------------------------------------------------------

func (a *app) calloutButton(c *ui.Context) {
	b := ui.Button(c, i18n.T("rb.calloutButton")).Label(i18n.T("rb.calloutButton")).Tooltip("插入 Callout").FontSize(12)
	b.PopoverMenuButton(func(m *ui.Menu) {
		for _, p := range calloutPresets {
			if m.Item(p.label).Chosen() {
				a.insertCallout(p)
			}
		}
	})
}

func (a *app) insertCallout(p calloutPreset) {
	text := a.xmlRich.Text()
	count := text.ParagraphCount()
	var paras []richtext.Paragraph
	for _, para := range text.Paragraphs() {
		paras = append(paras, para)
	}
	paras = append(paras, richtext.Paragraph{Runs: []richtext.Run{{Text: "提示"}}})
	a.xmlRich.SetText(richtext.TextOf(paras...))
	attrs := map[string]string{
		"emoji":            p.emoji,
		"background-color": p.bg,
		"border-color":     p.border,
		"text-color":       p.text,
	}
	a.xmlExtras = append(a.xmlExtras, docxml.Extra{
		Kind:  "callout",
		After: count,
		Body:  1,
		Attrs: attrs,
		Order: []string{"emoji", "background-color", "border-color", "text-color"},
	})
	a.markXMLDirty()
	a.status = i18n.T("rb.calloutInserted")
}

// --- image properties ------------------------------------------------------

func (a *app) imagePropsButton(c *ui.Context) {
	at := a.caretAttachment()
	meta := docxml.AttachmentMeta(at)
	disabled := meta == nil || meta.Kind != "img"
	btn := ui.Button(c, i18n.T("rb.imageProps")).Label(i18n.T("rb.imageProps")).Tooltip(i18n.T("rb.imagePropsTooltip")).FontSize(12).Disabled(disabled)
	if btn.Clicked() {
		if !disabled {
			imgProps.meta = meta
			imgProps.caption = meta.Attrs["caption"]
			imgProps.open = !imgProps.open
		}
	}
	ui.Popover(c, btn, &imgProps.open, func() {
		ui.Column(c).Padding(12).Gap(8).Children(func() {
			ui.Text(c, i18n.T("rb.caption")).FontSize(11.5).TextColor(c.Theme().TextMuted)
			ui.TextInput(c, &imgProps.caption)
			ui.Row(c).Gap(6).Children(func() {
				for _, w := range []struct{ label, value string }{
					{"小", "240"}, {"中", "360"}, {"大", "520"}, {"原始", ""},
				} {
					if ui.Button(c, w.label).FontSize(11).Clicked() {
						imgProps.meta.SetAttr("width", w.value)
						a.applyAttachmentLayouts()
						a.markXMLDirty()
					}
				}
			})
			ui.Row(c).Gap(6).Children(func() {
				for _, al := range []struct{ label, value string }{
					{"左", "left"}, {"中", "center"}, {"右", "right"},
				} {
					if ui.Button(c, al.label).FontSize(11).Clicked() {
						imgProps.meta.SetAttr("align", al.value)
						a.markXMLDirty()
					}
				}
			})
		})
	})
	if imgProps.meta != nil {
		imgProps.meta.SetAttr("caption", strings.TrimSpace(imgProps.caption))
	}
}

// specialPropsButton edits the label and recognized attributes of a
// countdown, button or reminder attachment. Unknown attributes stay on the
// preserved meta record and are written back untouched.
func (a *app) specialPropsButton(c *ui.Context) {
	at := a.caretAttachment()
	meta := docxml.AttachmentMeta(at)
	disabled := meta == nil || (meta.Kind != "countdown" && meta.Kind != "button" && meta.Kind != "time")
	btn := ui.Button(c, i18n.T("rb.blockProps")).Label(i18n.T("rb.blockProps")).Tooltip(i18n.T("rb.blockPropsTooltip")).FontSize(12).Disabled(disabled)
	if btn.Clicked() && !disabled {
		specialProps.meta = meta
		specialProps.at = at
		specialProps.label = meta.Text
		specialProps.src = meta.Attrs["src"]
		specialProps.date = meta.Attrs["date"]
		specialProps.clock = meta.Attrs["time"]
		specialProps.expire = meta.Attrs["expire-time"]
		specialProps.open = !specialProps.open
	}
	ui.Popover(c, btn, &specialProps.open, func() {
		ui.Column(c).Padding(12).Gap(8).Children(func() {
			ui.Text(c, i18n.T("rb.textLabel")).FontSize(11.5).TextColor(c.Theme().TextMuted)
			ui.TextInput(c, &specialProps.label)
			if specialProps.meta == nil {
				return
			}
			switch specialProps.meta.Kind {
			case "button":
				ui.Text(c, i18n.T("rb.linkAddress")).FontSize(11.5).TextColor(c.Theme().TextMuted)
				ui.TextInput(c, &specialProps.src)
			case "countdown":
				ui.Text(c, i18n.T("rb.targetDate")).FontSize(11.5).TextColor(c.Theme().TextMuted)
				ui.TextInput(c, &specialProps.date)
				ui.Text(c, i18n.T("rb.targetTime")).FontSize(11.5).TextColor(c.Theme().TextMuted)
				ui.TextInput(c, &specialProps.clock)
			case "time":
				ui.Text(c, i18n.T("rb.deadlineStamp")).FontSize(11.5).TextColor(c.Theme().TextMuted)
				ui.TextInput(c, &specialProps.expire)
			}
		})
	})
	if specialProps.meta != nil {
		specialProps.meta.Text = strings.TrimSpace(specialProps.label)
		if specialProps.at != nil {
			specialProps.at.Name = specialProps.meta.Text
		}
		specialProps.meta.SetAttr("src", strings.TrimSpace(specialProps.src))
		specialProps.meta.SetAttr("date", strings.TrimSpace(specialProps.date))
		specialProps.meta.SetAttr("time", strings.TrimSpace(specialProps.clock))
		specialProps.meta.SetAttr("expire-time", strings.TrimSpace(specialProps.expire))
		a.markXMLDirty()
	}
}

// applyAttachmentLayouts sizes image attachments from their width attribute.
// Percent widths are left to the editor's fit; pixel widths keep the aspect
// ratio of the decoded image.
func (a *app) applyAttachmentLayouts() {
	if a.xmlRich == nil {
		return
	}
	text := a.xmlRich.Text()
	for _, r := range text.Runs(0, text.Len()) {
		at := r.Attributes.Attachment
		meta := docxml.AttachmentMeta(at)
		if meta == nil || meta.Kind != "img" || at.Image == nil {
			continue
		}
		width := meta.Attrs["width"]
		if percent := strings.HasSuffix(width, "%"); percent {
			continue
		}
		var px float32
		fmt.Sscanf(strings.TrimSuffix(width, "px"), "%f", &px)
		if px <= 0 {
			continue
		}
		iw, ih := ui.ImageSize(at.Image)
		if iw > 0 && ih > 0 {
			at.Width = px
			at.Height = px * ih / iw
		}
	}
}

// --- attachments -----------------------------------------------------------

func (a *app) attachButton(c *ui.Context) {
	if ui.Button(c, i18n.T("rb.insertAttachment")).Label(i18n.T("rb.insertAttachment")).Tooltip(i18n.T("rb.attachmentTooltip")).FontSize(12).Clicked() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择附件", Multiple: true})
		if err != nil {
			a.status = "选择附件失败：" + err.Error()
			return
		}
		for _, path := range paths {
			a.insertDocxAttachment(path)
		}
	}
}

func (a *app) openAttachmentButton(c *ui.Context) {
	at := a.caretAttachment()
	meta := docxml.AttachmentMeta(at)
	if meta == nil || meta.Kind != "source" {
		return
	}
	if !ui.Button(c, i18n.T("rb.openAttachment")).Label(i18n.T("rb.openAttachment")).Tooltip(i18n.T("rb.openAttachmentTooltip")).FontSize(12).Clicked() {
		return
	}
	abs, ok := a.localImagePath(a.openPath, at.URL)
	if !ok {
		a.status = "附件路径：" + at.URL
		return
	}
	if err := mygo.Shell.OpenPath(abs); err != nil {
		a.status = "无法打开：" + err.Error()
	} else {
		a.status = "已打开 " + filepath.Base(abs)
	}
}

func (a *app) insertDocxAttachment(path string) {
	if a.openPath == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		a.status = "读取附件失败：" + err.Error()
		return
	}
	name := filepath.Base(path)
	dir := filepath.Join(filepath.Dir(a.openPath), ".assets")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		a.status = "创建 .assets 失败：" + err.Error()
		return
	}
	filename := uniqueAssetName(dir, name)
	rel := ".assets/" + filename
	if err := writeBytesFile(filepath.Join(dir, filename), data); err != nil {
		a.status = "保存附件失败：" + err.Error()
		return
	}
	kind := "source"
	if isImageName(name) {
		kind = "img"
	}
	attrs := map[string]string{"path": rel}
	order := []string{"path"}
	if kind == "source" {
		attrs["name"] = name
		order = append(order, "name")
	}
	meta := docxml.NewBlockMeta(kind, attrs, order, false)
	a.appendRichAttachment(a.blockAttachment(name, rel, meta, data))
	a.markXMLDirty()
	a.status = "已插入 " + name
}

func (a *app) blockAttachment(name, url string, meta *docxml.BlockMeta, data []byte) *richtext.Attachment {
	at := &richtext.Attachment{Name: name, URL: url, Data: meta}
	if meta.Kind == "img" {
		if img, err := ui.DecodeImage(data); err == nil {
			at.Image = img
			w, h := fitImage(img)
			at.Width, at.Height = w, h
		}
		return at
	}
	sourceChip(at, fmt.Sprintf("%s · %s", name, sizeText(int64(len(data)))))
	return at
}

// sourceChip turns a source attachment into a file chip with its name and
// size, sized from the label with a headless-safe fallback estimate.
func sourceChip(at *richtext.Attachment, label string) {
	font := ui.Font{Size: 12}
	w, _ := ui.ShapeText(label, font, 0).Size()
	if w < 24 {
		w = float32(utf8.RuneCountInString(label)) * 7.5
	}
	at.Width, at.Height = w+28, 20
	at.Draw = func(p *ui.Painter, r ui.Rect) {
		t := p.Theme()
		p.Fill(r, t.Accent.Alpha(0.12), r.H/2)
		p.Fill(ui.Rect{X: r.X + 8, Y: r.Y + 6, W: 7, H: 8}, t.Accent, 1.5)
		l := ui.ShapeText(label, font, 0)
		_, lh := l.Size()
		p.TextLayout(l, r.X+20, r.Y+(r.H-lh)/2, t.Accent)
	}
}

func (a *app) appendRichAttachment(at *richtext.Attachment) {
	text := a.xmlRich.Text()
	var paras []richtext.Paragraph
	for _, p := range text.Paragraphs() {
		paras = append(paras, p)
	}
	paras = append(paras, richtext.Paragraph{Runs: []richtext.Run{{
		Text:       string(richtext.ObjectReplacement),
		Attributes: richtext.Attributes{Attachment: at},
	}}})
	a.xmlRich.SetText(richtext.TextOf(paras...))
}

func uniqueAssetName(dir, name string) string {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	candidate := name
	for i := 1; ; i++ {
		if _, err := os.Stat(filepath.Join(dir, candidate)); err != nil {
			return candidate
		}
		candidate = fmt.Sprintf("%s-%d%s", base, i, ext)
	}
}

func isImageName(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".svg":
		return true
	}
	return false
}

// --- text color ------------------------------------------------------------

func (a *app) colorButton(c *ui.Context) {
	b := ui.Button(c, i18n.T("rb.textColor")).Label(i18n.T("rb.textColor")).Tooltip("文字与背景颜色").FontSize(12)
	b.PopoverMenuButton(func(m *ui.Menu) {
		for _, n := range docxml.ColorNames() {
			if m.Item("文字 · " + n).Chosen() {
				a.applyRichColor(n, false, false)
			}
		}
		m.Separator()
		for _, n := range bgColorNames {
			if m.Item("背景 · " + n).Chosen() {
				a.applyRichColor(n, true, false)
			}
		}
		m.Separator()
		if m.Item(i18n.T("rb.clearColor")).Chosen() {
			a.applyRichColor("", false, true)
		}
	})
}

func (a *app) applyRichColor(name string, background, clear bool) {
	doc := a.xmlRich
	if doc == nil {
		return
	}
	anchor, caret := doc.Selection()
	apply := func(a *richtext.Attributes) {
		tc, bc := docxml.SplitColorTag(a.Tag)
		if clear {
			tc, bc = "", ""
		} else if background {
			bc = name
		} else {
			tc = name
		}
		if tc != "" {
			a.Color = docxml.ColorOf(tc)
		} else {
			a.Color = ui.Color{}
		}
		if bc != "" {
			a.Background = docxml.ColorOf(bc)
		} else {
			a.Background = ui.Color{}
		}
		a.Tag = docxml.ColorTag(tc, bc)
	}
	if anchor == caret {
		attr := doc.TypingAttributes()
		apply(&attr)
		doc.SetTypingAttributes(attr)
		return
	}
	doc.Edit(func(e *richtext.Edit) {
		e.Format(anchor, caret, apply)
	})
	a.markXMLDirty()
}

// caretAttachment returns the attachment at or before the caret, if any.
func (a *app) caretAttachment() *richtext.Attachment {
	doc := a.xmlRich
	if doc == nil {
		return nil
	}
	text := doc.Text()
	_, caret := doc.Selection()
	var found *richtext.Attachment
	for _, r := range text.Runs(0, min(caret, text.Len())) {
		if at := r.Attributes.Attachment; at != nil {
			found = at
		}
	}
	return found
}
