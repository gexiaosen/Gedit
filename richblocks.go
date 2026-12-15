package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/richmeta"
)

// This file holds the DocxXML rich-block toolbar: Callout insertion, image
// properties, attachment insert/open and text colors. The structured editor
// calls richBlockBar from docxRichEditor; every handler here keeps the app
// state in this file so app.go only adds the one call.

type calloutPreset struct {
	label  string
	typ    string
	emoji  string
	bg     string
	border string
	text   string
}

var calloutPresets = []calloutPreset{
	{"提示", "tip", "💡", "light-orange", "orange", "orange"},
	{"笔记", "note", "📝", "light-blue", "blue", "blue"},
	{"信息", "info", "ℹ️", "light-blue", "blue", "blue"},
	{"警告", "warning", "⚠️", "light-yellow", "yellow", "yellow"},
	{"危险", "danger", "❗", "light-red", "red", "red"},
	{"引用", "quote", "❝", "light-gray", "gray", "gray"},
}

// imgProps keeps the image-property popover's draft until it closes; only one
// properties panel is open at a time.
var imgProps = struct {
	open                       bool
	caption                    string
	at                         *richtext.Attachment
	meta                       *docxml.BlockMeta
	cropL, cropT, cropR, cropB string
	remoteSet                  bool
	remoteOff                  bool
}{}

// calloutProps keeps the callout-property popover draft. The edited block is
// the Extra whose paragraph range contains the caret.
var calloutProps = struct {
	open      bool
	meta      *docxml.Extra
	title     string
	color     string
	typ       string
	collapsed bool
}{}

// codeProps keeps the code-block property popover draft. blockIdx is the
// zero-based index of the caret code block in document order, aligned 1:1
// with app.xmlPreMetas.
var codeProps = struct {
	open     bool
	blockIdx int
	caption  string
	label    string
	wrap     int // -1 off, 0 unset, 1 on
	lines    int
	showCode int
	raw      int
}{}

// specialProps keeps the countdown / button / reminder block popover's draft.
var specialProps = struct {
	open     bool
	meta     *docxml.BlockMeta
	at       *richtext.Attachment
	label    string
	src      string
	date     string
	clock    string
	expire   string
	wholeDay bool
	notify   bool
	action   string
	color    string
}{}

// colorProps keeps the custom-hex color popover draft (B13).
var colorProps = struct {
	open bool
	hex  string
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
		a.calloutPropsButton(c)
		a.codePropsButton(c)
		a.listPropsButton(c)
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
		"type":             p.typ,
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
		Order: []string{"type", "emoji", "background-color", "border-color", "text-color"},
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
			imgProps.at = at
			imgProps.caption = meta.Attrs["caption"]
			imgProps.cropL, imgProps.cropT, imgProps.cropR, imgProps.cropB = cropPercentFields(meta.Attrs["crop"])
			switch meta.Attrs["remote"] {
			case "true":
				imgProps.remoteSet, imgProps.remoteOff = true, false
			case "false":
				imgProps.remoteSet, imgProps.remoteOff = true, true
			default:
				imgProps.remoteSet, imgProps.remoteOff = false, false
			}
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
					{"左", "left"}, {"中", "center"}, {"右", "right"}, {i18n.T("rb.imageFull"), "full"},
				} {
					if ui.Button(c, al.label).FontSize(11).Clicked() {
						imgProps.meta.SetAttr("align", al.value)
						a.markXMLDirty()
					}
				}
			})
			ui.Text(c, i18n.T("rb.imageCrop")).FontSize(11.5).TextColor(c.Theme().TextMuted)
			ui.Row(c).Gap(6).Children(func() {
				ui.TextInput(c, &imgProps.cropL)
				ui.TextInput(c, &imgProps.cropT)
				ui.TextInput(c, &imgProps.cropR)
				ui.TextInput(c, &imgProps.cropB)
			})
			ui.Text(c, i18n.T("rb.remoteImages")).FontSize(11.5).TextColor(c.Theme().TextMuted)
			ui.Row(c).Gap(6).Children(func() {
				if ui.Button(c, "默认").FontSize(11).Clicked() {
					imgProps.remoteSet = false
				}
				if ui.Button(c, i18n.T("rb.remoteLoad")).FontSize(11).Clicked() {
					imgProps.remoteSet, imgProps.remoteOff = true, false
				}
				if ui.Button(c, i18n.T("rb.remoteOff")).FontSize(11).Clicked() {
					imgProps.remoteSet, imgProps.remoteOff = true, true
				}
			})
			if imgProps.at != nil && richmeta.IsRemoteURL(imgProps.at.URL) {
				if ui.Button(c, i18n.T("rb.remoteLoadOnce")).FontSize(11).Clicked() {
					if a.remoteOnce == nil {
						a.remoteOnce = map[string]bool{}
					}
					a.remoteOnce[imgProps.at.URL] = true
					if a.loadRemoteImage(imgProps.at, imgProps.at.URL) {
						a.reloadRichImages()
					} else {
						a.status = i18n.T("rb.remoteLoadFailed")
					}
				}
			}
		})
	})
	if imgProps.open && imgProps.meta != nil {
		imgProps.meta.SetAttr("caption", strings.TrimSpace(imgProps.caption))
		imgProps.meta.SetAttr("crop", cropAttrFromFields(imgProps.cropL, imgProps.cropT, imgProps.cropR, imgProps.cropB))
		if !imgProps.remoteSet {
			imgProps.meta.SetAttr("remote", "")
		} else if imgProps.remoteOff {
			imgProps.meta.SetAttr("remote", "false")
		} else {
			imgProps.meta.SetAttr("remote", "true")
		}
		a.markDirty()
	}
}

// cropPercentFields splits a fraction crop box into percent draft fields; an
// empty or invalid crop leaves all four fields empty.
func cropPercentFields(attr string) (l, t, r, b string) {
	parts := strings.Split(attr, ",")
	if len(parts) != 4 {
		return "", "", "", ""
	}
	out := make([]string, 4)
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || v < 0 || v > 1 {
			return "", "", "", ""
		}
		out[i] = strconv.Itoa(int(v*100 + 0.5))
	}
	return out[0], out[1], out[2], out[3]
}

// cropAttrFromFields turns percent draft fields back into the fraction crop
// attribute; an all-zero or empty crop removes the attribute instead of
// writing an all-zero box.
func cropAttrFromFields(l, t, r, b string) string {
	pct := []string{l, t, r, b}
	vals := make([]float64, 4)
	for i, p := range pct {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			v = 0
		}
		if v < 0 {
			v = 0
		}
		if v > 100 {
			v = 100
		}
		vals[i] = v / 100
	}
	crop := richmeta.NormalizeCrop(vals)
	if crop == nil {
		return ""
	}
	return fmt.Sprintf("%g,%g,%g,%g", crop[0], crop[1], crop[2], crop[3])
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
		specialProps.wholeDay = docxml.ReminderWholeDay(meta.Attrs)
		specialProps.notify = docxml.ReminderShouldNotify(meta.Attrs)
		specialProps.action = meta.Attrs["action"]
		colorAttr := "background-color"
		if meta.Kind == "countdown" {
			colorAttr = "color"
		}
		specialProps.color = meta.Attrs[colorAttr]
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
				ui.Text(c, i18n.T("rb.buttonAction")).FontSize(11.5).TextColor(c.Theme().TextMuted)
				ui.TextInput(c, &specialProps.action)
				ui.Text(c, i18n.T("rb.linkAddress")).FontSize(11.5).TextColor(c.Theme().TextMuted)
				ui.TextInput(c, &specialProps.src)
				ui.Text(c, i18n.T("rb.buttonColor")).FontSize(11.5).TextColor(c.Theme().TextMuted)
				ui.Row(c).Gap(6).Children(func() {
					for _, n := range bgColorNames {
						if ui.Button(c, n).FontSize(11).Clicked() {
							specialProps.color = n
						}
					}
				})
				kind, _, _ := docxml.ButtonAction(strings.TrimSpace(specialProps.action), strings.TrimSpace(specialProps.src))
				if kind == docxml.ActionInvalid {
					ui.Text(c, i18n.T("rb.buttonInvalid")).FontSize(11).TextColor(c.Theme().Danger)
				}
				runBtn := ui.Button(c, i18n.T("rb.buttonRun")).FontSize(12).Disabled(kind == docxml.ActionInvalid)
				if runBtn.Clicked() {
					a.runButtonAction(specialProps.meta)
				}
			case "countdown":
				ui.Text(c, i18n.T("rb.targetDate")).FontSize(11.5).TextColor(c.Theme().TextMuted)
				ui.TextInput(c, &specialProps.date)
				ui.Text(c, i18n.T("rb.targetTime")).FontSize(11.5).TextColor(c.Theme().TextMuted)
				ui.TextInput(c, &specialProps.clock)
				ui.Text(c, i18n.T("rb.countdownColor")).FontSize(11.5).TextColor(c.Theme().TextMuted)
				ui.TextInput(c, &specialProps.color)
				ui.Row(c).Gap(6).Children(func() {
					for _, n := range docxml.ColorNames() {
						if ui.Button(c, n).FontSize(10).Clicked() {
							specialProps.color = n
						}
					}
				})
			case "time":
				ui.Text(c, i18n.T("rb.deadlineStamp")).FontSize(11.5).TextColor(c.Theme().TextMuted)
				ui.TextInput(c, &specialProps.expire)
				if ui.Button(c, i18n.T("rb.reminderWholeDay")+": "+onOffLabel(specialProps.wholeDay)).FontSize(11).Clicked() {
					specialProps.wholeDay = !specialProps.wholeDay
				}
				if ui.Button(c, i18n.T("rb.reminderNotify")+": "+onOffLabel(specialProps.notify)).FontSize(11).Clicked() {
					specialProps.notify = !specialProps.notify
				}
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
		specialProps.meta.SetAttr("action", strings.TrimSpace(specialProps.action))
		if specialProps.meta.Kind == "countdown" {
			if v, ok := docxml.NormalizeColor(strings.TrimSpace(specialProps.color)); ok {
				specialProps.meta.SetAttr("color", v)
			} else if strings.TrimSpace(specialProps.color) != "" {
				a.status = i18n.T("rb.badColor", map[string]any{"Color": specialProps.color})
			}
		} else {
			specialProps.meta.SetAttr("background-color", strings.TrimSpace(specialProps.color))
		}
		if specialProps.meta.Kind == "time" {
			specialProps.meta.SetAttr("is-whole-day", onOffLabel(specialProps.wholeDay))
			specialProps.meta.SetAttr("should-notify", onOffLabel(specialProps.notify))
		}
		a.markXMLDirty()
	}
}

// onOffLabel renders a tri-state attribute as "true" / "false" for the popover
// toggle buttons.
func onOffLabel(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

// runButtonAction dispatches a B11 button's action: open a library document,
// open an external URL, or run a registered palette command. An unsupported
// action reports a status message instead of failing silently.
func (a *app) runButtonAction(meta *docxml.BlockMeta) {
	if meta == nil {
		return
	}
	kind, target, _ := docxml.ButtonAction(meta.Attrs["action"], meta.Attrs["src"])
	switch kind {
	case docxml.ActionInternalDoc:
		if f, ok := a.fileByRel(target); ok {
			a.open(f)
			return
		}
		a.status = i18n.T("rb.actionMissingDoc", map[string]any{"Target": target})
	case docxml.ActionExternalURL:
		a.openDocLinkURL(target)
	case docxml.ActionCommand:
		if !a.hasCommand(target) {
			a.status = i18n.T("rb.actionUnknownCommand", map[string]any{"Target": target})
			return
		}
		a.runCommand(target)
	default:
		a.status = i18n.T("rb.actionInvalid")
	}
}

// hasCommand reports whether id is one of the palette's registered cmd:
// actions, so a button command: target that does not match anything fails
// visibly instead of being dropped by runCommand.
func (a *app) hasCommand(id string) bool {
	for _, it := range a.commandItems() {
		if it.ID == "cmd:"+id {
			return true
		}
	}
	return false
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
	if meta.Kind == "countdown" {
		a.countdownChip(at, meta)
		return at
	}
	sourceChip(at, fmt.Sprintf("%s · %s", name, sizeText(int64(len(data)))))
	return at
}

// countdownChip draws the live B09 countdown attachment: the remaining time is
// recomputed against the injected clock on every paint and the chip reschedules
// itself through Painter.After on the adaptive cadence, so it ticks without a
// busy per-frame poll. The block color rides the normalized color attribute.
func (a *app) countdownChip(at *richtext.Attachment, meta *docxml.BlockMeta) {
	font := ui.Font{Size: 12}
	summary := "⏳ " + meta.Text
	if rem, _, ok := docxml.CountdownRemaining(meta.Attrs, docxml.Now()); ok && rem != "" {
		summary += " · " + rem
	}
	w, _ := ui.ShapeText(summary, font, 0).Size()
	if w < 24 {
		w = float32(utf8.RuneCountInString(summary)) * 7.5
	}
	at.Width, at.Height = w+28, 20
	at.Draw = func(p *ui.Painter, r ui.Rect) {
		rem, interval, ok := docxml.CountdownRemaining(meta.Attrs, docxml.Now())
		text := "⏳ " + meta.Text
		if ok && rem != "" {
			text += " · " + rem
		}
		t := p.Theme()
		fg := t.Accent
		if color := docxml.CountdownColor(meta.Attrs); color != "" {
			fg = docxml.ColorOf(color)
		}
		p.Fill(r, t.Accent.Alpha(0.12), r.H/2)
		p.Fill(ui.Rect{X: r.X + 8, Y: r.Y + 6, W: 7, H: 8}, fg, 1.5)
		l := ui.ShapeText(text, font, 0)
		_, lh := l.Size()
		p.TextLayout(l, r.X+20, r.Y+(r.H-lh)/2, fg)
		if ok && interval > 0 {
			p.After(interval)
		}
	}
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
	disabled := a.xmlRich == nil
	btn := ui.Button(c, i18n.T("rb.textColor")).Label(i18n.T("rb.textColor")).Tooltip("文字与背景颜色").FontSize(12).Disabled(disabled)
	if btn.Clicked() && !disabled {
		colorProps.open = !colorProps.open
	}
	ui.Popover(c, btn, &colorProps.open, func() {
		ui.Column(c).Padding(12).Gap(8).Children(func() {
			ui.Text(c, i18n.T("rb.customColor")).FontSize(11.5).TextColor(c.Theme().TextMuted)
			ui.TextInput(c, &colorProps.hex)
			ui.Row(c).Gap(6).Children(func() {
				if ui.Button(c, i18n.T("rb.colorText")).FontSize(11).Clicked() {
					a.applyRichColor(colorProps.hex, false, false)
				}
				if ui.Button(c, i18n.T("rb.colorBackground")).FontSize(11).Clicked() {
					a.applyRichColor(colorProps.hex, true, false)
				}
				if ui.Button(c, i18n.T("rb.clearColor")).FontSize(11).Clicked() {
					a.applyRichColor("", false, true)
				}
			})
			ui.Row(c).Gap(6).Children(func() {
				for _, n := range docxml.ColorNames() {
					if ui.Button(c, n).FontSize(10).Clicked() {
						a.applyRichColor(n, false, false)
					}
				}
			})
			ui.Row(c).Gap(6).Children(func() {
				for _, n := range bgColorNames {
					if ui.Button(c, n).FontSize(10).Clicked() {
						a.applyRichColor(n, true, false)
					}
				}
			})
		})
	})
}

func (a *app) applyRichColor(name string, background, clear bool) {
	doc := a.xmlRich
	if doc == nil {
		return
	}
	if !clear && name != "" {
		norm, ok := docxml.NormalizeColor(name)
		if !ok {
			a.status = i18n.T("rb.badColor", map[string]any{"Color": name})
			return
		}
		name = norm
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

// caretParaIndex returns the paragraph index holding the caret, -1 when the
// structured document is not open.
func (a *app) caretParaIndex() int {
	if a.xmlRich == nil {
		return -1
	}
	text := a.xmlRich.Text()
	_, caret := a.xmlRich.Selection()
	var paras []richtext.Paragraph
	for _, p := range text.Paragraphs() {
		paras = append(paras, p)
	}
	off := 0
	for i, p := range paras {
		n := len([]rune(runsText(p.Runs)))
		if caret >= off && caret <= off+n {
			return i
		}
		off += n + 1
	}
	return len(paras) - 1
}

// extrasAtPara returns the structured extra whose paragraph range contains
// paragraph idx, or nil when the caret sits in plain body text.
func (a *app) extrasAtPara(idx int) *docxml.Extra {
	for i := range a.xmlExtras {
		ex := &a.xmlExtras[i]
		if ex.After <= idx && idx < ex.After+ex.Body {
			return ex
		}
	}
	return nil
}

// calloutPropsButton edits the type, title, folded state and color of the
// callout block the caret sits in. The attributes ride the Extra record and
// are written back to the DocxXML block byte for byte.
func (a *app) calloutPropsButton(c *ui.Context) {
	disabled := true
	var ex *docxml.Extra
	if a.xmlRich != nil {
		if e := a.extrasAtPara(a.caretParaIndex()); e != nil && e.Kind == "callout" {
			ex, disabled = e, false
		}
	}
	btn := ui.Button(c, i18n.T("rb.blockProps")).Label(i18n.T("rb.calloutType")).Tooltip(i18n.T("rb.calloutColor")).FontSize(12).Disabled(disabled)
	if btn.Clicked() && !disabled {
		calloutProps.meta = ex
		calloutProps.title = ex.Attrs["title"]
		calloutProps.color = ex.Attrs["color"]
		calloutProps.typ = ex.Attrs["type"]
		calloutProps.collapsed = ex.Attrs["collapsed"] == "true"
		calloutProps.open = !calloutProps.open
	}
	ui.Popover(c, btn, &calloutProps.open, func() {
		ui.Column(c).Padding(12).Gap(8).Children(func() {
			ui.Text(c, i18n.T("rb.calloutTitle")).FontSize(11.5).TextColor(c.Theme().TextMuted)
			ui.TextInput(c, &calloutProps.title)
			ui.Row(c).Gap(6).Children(func() {
				for _, p := range calloutPresets {
					if ui.Button(c, p.label).FontSize(11).Clicked() {
						calloutProps.typ = p.typ
					}
				}
			})
			if ui.Button(c, i18n.T("rb.calloutCollapsed")).FontSize(11).Clicked() {
				calloutProps.collapsed = !calloutProps.collapsed
			}
			ui.Text(c, i18n.T("rb.calloutColor")).FontSize(11.5).TextColor(c.Theme().TextMuted)
			ui.TextInput(c, &calloutProps.color)
		})
	})
	if calloutProps.meta != nil {
		m := calloutProps.meta
		m.SetAttr("title", strings.TrimSpace(calloutProps.title))
		m.SetAttr("type", richmeta.NormalizeCalloutType(calloutProps.typ))
		m.SetAttr("color", strings.TrimSpace(calloutProps.color))
		collapsed := "false"
		if calloutProps.collapsed {
			collapsed = "true"
		}
		m.SetAttr("collapsed", collapsed)
		a.markXMLDirty()
	}
}

// caretCodeBlockIndex returns the zero-based index of the caret code block
// among the document's code blocks, aligned 1:1 with app.xmlPreMetas.
func (a *app) caretCodeBlockIndex() (int, bool) {
	if a.xmlRich == nil {
		return -1, false
	}
	text := a.xmlRich.Text()
	_, caret := a.xmlRich.Selection()
	var paras []richtext.Paragraph
	for _, p := range text.Paragraphs() {
		paras = append(paras, p)
	}
	codeIdx := -1
	off := 0
	found := false
	for _, p := range paras {
		n := len([]rune(runsText(p.Runs)))
		if p.Style.CodeBlock {
			codeIdx++
		}
		if caret >= off && caret <= off+n {
			found = p.Style.CodeBlock
			break
		}
		off += n + 1
	}
	return codeIdx, found
}

func triStatePtr(v int) *bool {
	switch v {
	case 1:
		b := true
		return &b
	case -1:
		b := false
		return &b
	}
	return nil
}

func triStateFromPtr(p *bool) int {
	if p == nil {
		return 0
	}
	if *p {
		return 1
	}
	return -1
}

func triStateNext(v int) int {
	switch v {
	case 0:
		return 1
	case 1:
		return -1
	}
	return 0
}

func triStateLabel(v int) string {
	switch v {
	case 1:
		return i18n.T("rb.stateOn")
	case -1:
		return i18n.T("rb.stateOff")
	}
	return i18n.T("rb.stateDefault")
}

// codePropsButton edits the caret code block's caption, reference name, wrap
// and line-number gutter. The metadata rides app.xmlPreMetas, aligned with the
// code blocks in document order, and is written back to the <pre> element.
func (a *app) codePropsButton(c *ui.Context) {
	disabled := true
	idx := -1
	if a.xmlRich != nil {
		if i, ok := a.caretCodeBlockIndex(); ok {
			idx, disabled = i, false
		}
	}
	btn := ui.Button(c, i18n.T("rb.codeProps")).Label(i18n.T("rb.codeProps")).Tooltip(i18n.T("rb.codePropsTooltip")).FontSize(12).Disabled(disabled)
	if btn.Clicked() && !disabled {
		codeProps.blockIdx = idx
		var m docxml.PreMeta
		if idx >= 0 && idx < len(a.xmlPreMetas) {
			m = a.xmlPreMetas[idx]
		}
		codeProps.caption = m.Caption
		codeProps.label = m.Label
		codeProps.wrap = triStateFromPtr(m.Wrap)
		codeProps.lines = triStateFromPtr(m.LineNumbers)
		codeProps.showCode = triStateFromPtr(m.ShowCode)
		codeProps.raw = triStateFromPtr(m.Raw)
		codeProps.open = !codeProps.open
	}
	ui.Popover(c, btn, &codeProps.open, func() {
		ui.Column(c).Padding(12).Gap(8).Children(func() {
			ui.Text(c, i18n.T("rb.codeCaption")).FontSize(11.5).TextColor(c.Theme().TextMuted)
			ui.TextInput(c, &codeProps.caption)
			ui.Text(c, i18n.T("rb.codeLabel")).FontSize(11.5).TextColor(c.Theme().TextMuted)
			ui.TextInput(c, &codeProps.label)
			ui.Row(c).Gap(6).Children(func() {
				if ui.Button(c, i18n.T("rb.codeWrap")+": "+triStateLabel(codeProps.wrap)).FontSize(11).Clicked() {
					codeProps.wrap = triStateNext(codeProps.wrap)
				}
				if ui.Button(c, i18n.T("rb.codeLines")+": "+triStateLabel(codeProps.lines)).FontSize(11).Clicked() {
					codeProps.lines = triStateNext(codeProps.lines)
				}
			})
			ui.Row(c).Gap(6).Children(func() {
				if ui.Button(c, i18n.T("rb.codeShowCode")+": "+triStateLabel(codeProps.showCode)).FontSize(11).Clicked() {
					codeProps.showCode = triStateNext(codeProps.showCode)
				}
				if ui.Button(c, i18n.T("rb.codeRaw")+": "+triStateLabel(codeProps.raw)).FontSize(11).Clicked() {
					codeProps.raw = triStateNext(codeProps.raw)
				}
			})
		})
	})
	if codeProps.blockIdx >= 0 {
		for len(a.xmlPreMetas) <= codeProps.blockIdx {
			a.xmlPreMetas = append(a.xmlPreMetas, docxml.PreMeta{})
		}
		m := a.xmlPreMetas[codeProps.blockIdx]
		m.Caption = strings.TrimSpace(codeProps.caption)
		m.Label = strings.TrimSpace(codeProps.label)
		m.Wrap = triStatePtr(codeProps.wrap)
		m.LineNumbers = triStatePtr(codeProps.lines)
		m.ShowCode = triStatePtr(codeProps.showCode)
		m.Raw = triStatePtr(codeProps.raw)
		a.xmlPreMetas[codeProps.blockIdx] = m
		a.markXMLDirty()
	}
}

// listProps keeps the ordered-list numbering popover draft (B17).
var listProps = struct {
	open  bool
	start string
}{}

// caretIsNumberedList reports whether the caret paragraph is a numbered list
// item, so the numbering popover stays disabled on plain body text.
func (a *app) caretIsNumberedList() bool {
	if a.xmlRich == nil {
		return false
	}
	idx := a.caretParaIndex()
	if idx < 0 {
		return false
	}
	var paras []richtext.Paragraph
	for _, p := range a.xmlRich.Text().Paragraphs() {
		paras = append(paras, p)
	}
	if idx >= len(paras) {
		return false
	}
	return paras[idx].Style.List == richtext.Numbers
}

// listPropsButton exposes the B17 numbering operations: continue the previous
// list (seq_auto), reset to a plain list, or fix a starting value (seq start).
// The numbering rides the gedit:ol Markdown comment (or the ol attributes in
// DocxXML); the rich text itself keeps the plain list marker.
func (a *app) listPropsButton(c *ui.Context) {
	disabled := true
	if a.xmlRich != nil {
		disabled = !a.caretIsNumberedList()
	}
	btn := ui.Button(c, i18n.T("rb.listProps")).Label(i18n.T("rb.listProps")).Tooltip(i18n.T("rb.listPropsTooltip")).FontSize(12).Disabled(disabled)
	if btn.Clicked() && !disabled {
		listProps.open = !listProps.open
	}
	ui.Popover(c, btn, &listProps.open, func() {
		ui.Column(c).Padding(12).Gap(8).Children(func() {
			if ui.Button(c, i18n.T("rb.listContinue")).FontSize(11).Clicked() {
				a.applyListNumbering(docxml.ListNumbering{Mode: "seq_auto"})
			}
			if ui.Button(c, i18n.T("rb.listReset")).FontSize(11).Clicked() {
				a.applyListNumbering(docxml.ListNumbering{})
			}
			ui.Row(c).Gap(6).Children(func() {
				ui.TextInput(c, &listProps.start)
				if ui.Button(c, i18n.T("rb.listStart")).FontSize(11).Clicked() {
					start, err := strconv.Atoi(strings.TrimSpace(listProps.start))
					if err != nil || start <= 0 {
						a.status = i18n.T("rb.listBadStart", map[string]any{"Value": listProps.start})
						return
					}
					a.applyListNumbering(docxml.ListNumbering{Mode: "seq", Start: start})
				}
			})
		})
	})
}

// applyListNumbering patches the current document's source with the numbering
// expression and reloads the in-memory model. A plain Mode strips the numbering
// comment / attributes entirely.
func (a *app) applyListNumbering(num docxml.ListNumbering) {
	if a.content == "" {
		return
	}
	patched := a.content
	switch a.kind {
	case library.DocxXML:
		patched = docxml.PatchOLXML(patched, num)
	default:
		patched = docxml.PatchOLMarkdown(patched, num)
	}
	if patched == a.content {
		a.status = i18n.T("rb.listNotFound")
		return
	}
	a.content = patched
	switch a.kind {
	case library.DocxXML:
		a.refreshXML(patched)
		a.buildRichXML(patched)
	default:
		if a.mdEditor != nil {
			a.mdEditor.Buffer.Reset(patched)
		}
		a.shown = patched
	}
	a.markXMLDirty()
	a.status = i18n.T("rb.listApplied")
}

// caretAttachment returns the attachment at or before the caret, if any.
func (a *app) caretAttachment() *richtext.Attachment {
	doc := a.activeRichDoc()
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
