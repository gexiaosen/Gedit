package main

// Auxiliary blocks (B08–B12) and the shared insert-command list (B16). The
// preview hooks render the ```sub-page-list and ```datatable fences the
// DocxXML Markdown writer emits; the insert actions stand behind the same
// command items the command palette lists, so the slash menu and the
// palette never keep two copies of the block list.

import (
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/datatable"
	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
)

// auxState keeps session-only flags; reminders fire once per document and
// target while the app stays open.
var auxState = struct {
	notified map[string]bool
}{notified: map[string]bool{}}

// codeHooks merges the query-block hook with the auxiliary-block fence hooks.
// Both DocxXML-derived Markdown and plain Markdown documents render through
// this one map.
func (a *app) codeHooks() map[string]func(*ui.Context, *markdown.CodeBlockView) {
	hooks := a.queryCodeHook()
	hooks["sub-page-list"] = a.renderSubPageList
	hooks["datatable"] = a.renderDataTable
	return hooks
}

// --- B08: sub-page-list ------------------------------------------------------

// childDocs returns the documents stored directly under the open document's
// folder, in library order. The block lists them with title and relative path;
// an empty result draws the empty-state hint.
func (a *app) childDocs() []library.File {
	dir := filepath.Dir(a.rel)
	var out []library.File
	for _, f := range a.lib.Files {
		if f.Rel == a.rel {
			continue
		}
		if filepath.Dir(f.Rel) == dir {
			out = append(out, f)
		}
	}
	return out
}

func (a *app) renderSubPageList(c *ui.Context, _ *markdown.CodeBlockView) {
	children := a.childDocs()
	ui.Column(c).Padding(8).Gap(4).Children(func() {
		if len(children) == 0 {
			ui.Text(c, i18n.T("aux.subpagesEmpty")).FontSize(12).TextColor(c.Theme().TextMuted)
			return
		}
		for _, f := range children {
			f := f
			label := f.Title
			if label == "" {
				label = f.Name
			}
			row := ui.Row(c).Gap(8).Padding(4).Children(func() {
				ui.Text(c, "📄 "+label).FontSize(13)
				ui.Text(c, f.Rel).FontSize(11).TextColor(c.Theme().TextMuted)
			})
			if row.Clicked() {
				a.open(f)
			}
		}
	})
}

// --- B12: embedded data table ------------------------------------------------

func (a *app) renderDataTable(c *ui.Context, view *markdown.CodeBlockView) {
	spec, err := docxml.ParseDataBlockText(view.Code())
	if err != nil {
		ui.Column(c).Padding(8).Children(func() {
			ui.Text(c, i18n.T("aux.datatableError", map[string]any{"Error": err.Error()}))
		})
		return
	}
	var header []string
	var rows [][]string
	if spec.Src != "" {
		table, err := datatable.Open(a.root, spec.Src)
		if err != nil {
			ui.Column(c).Padding(8).Children(func() {
				ui.Text(c, i18n.T("aux.datatableError", map[string]any{"Error": err.Error()}))
			})
			return
		}
		header = make([]string, len(table.Fields))
		for i, f := range table.Fields {
			header[i] = f.Name
		}
		rows = table.Rows
	} else {
		header, rows = spec.Header, spec.Rows
	}

	ui.Column(c).Padding(8).Gap(6).Children(func() {
		if spec.Src != "" {
			link := ui.Button(c, i18n.T("aux.datatableOpen")).FontSize(12)
			if link.Clicked() {
				if f, ok := a.fileByRel(spec.Src); ok {
					a.open(f)
				} else {
					a.status = i18n.T("dl.missingChild", map[string]any{"Target": spec.Src})
				}
			}
		}
		if len(header) > 0 {
			ui.Row(c).Gap(12).Children(func() {
				for _, h := range header {
					ui.Text(c, h).Bold().FontSize(12)
				}
			})
			for _, row := range rows {
				ui.Row(c).Gap(12).Children(func() {
					for _, cell := range row {
						ui.Text(c, cell).FontSize(12)
					}
				})
			}
		}
	})
}

// --- B10: reminder notification ---------------------------------------------

// reminderCheckInterval throttles the background reminder scan: the active
// document is rechecked at most once a minute, without a busy frame poll.
const reminderCheckInterval = 60 * time.Second

// scanReminders returns the labels of every due reminder that has not fired
// yet in this session, marking them notified. It owns the dedup key so tests
// can exercise the once-only rule without going through the notification
// path.
func (a *app) scanReminders(now time.Time) []string {
	if a.xmlRich == nil {
		return nil
	}
	var fired []string
	text := a.xmlRich.Text()
	for _, r := range text.Runs(0, text.Len()) {
		meta := docxml.AttachmentMeta(r.Attributes.Attachment)
		if meta == nil || meta.Kind != "time" {
			continue
		}
		if !docxml.ReminderShouldNotify(meta.Attrs) || !docxml.ReminderDue(meta.Attrs, now) {
			continue
		}
		key := a.openPath + "|" + meta.Attrs["expire-time"] + "|" + meta.Text
		if auxState.notified[key] {
			continue
		}
		auxState.notified[key] = true
		fired = append(fired, meta.Text)
	}
	return fired
}

// checkReminders fires every due reminder once. Notification failure (no
// desktop capability, denied permission) degrades to an in-app status line;
// a notify path must never panic into the editor. The scan is throttled to
// reminderCheckInterval so a running app rechecks due reminders without a
// high-CPU per-frame poll.
func (a *app) checkReminders() {
	now := docxml.Now()
	if !a.lastReminderCheck.IsZero() && now.Sub(a.lastReminderCheck) < reminderCheckInterval {
		return
	}
	a.lastReminderCheck = now
	for _, label := range a.scanReminders(now) {
		a.fireReminder(label)
	}
}

func (a *app) fireReminder(label string) {
	defer func() { _ = recover() }()
	body := label
	if body == "" {
		body = i18n.T("rb.reminderDefault")
	}
	if mygo.NotificationsSupported() {
		n := mygo.NewNotification(mygo.NotificationOptions{
			Title: i18n.T("aux.reminderTitle"),
			Body:  body,
		})
		if n != nil && n.Show() == nil {
			return
		}
	}
	a.status = i18n.T("aux.reminderDue", map[string]any{"Label": body})
}

// --- shared insert command list (B16) ---------------------------------------

// insertItem describes one block the slash menu and the command palette
// insert. ID prefix "block:" is shared by both surfaces; there is no second
// list.
type insertItem struct {
	kind     string
	titleKey string
	detail   string
}

func insertCatalog() []insertItem {
	return []insertItem{
		{"callout", "block.callout", "💡"},
		{"countdown", "block.countdown", "⏳"},
		{"reminder", "block.reminder", "📅"},
		{"button", "block.button", "🔘"},
		{"sub-page-list", "block.subpages", "📑"},
		{"datatable", "block.datatable", "▦"},
		{"todo", "block.todo", "☑️"},
		{"code", "block.code", "```"},
		{"image", "block.image", "🖼"},
		{"divider", "block.divider", "―"},
	}
}

// insertItems maps the catalog onto the palette command items. The command
// palette appends these; the slash overlay lists the same slice.
func (a *app) insertItems() []command.Item {
	items := make([]command.Item, 0, len(insertCatalog()))
	for _, it := range insertCatalog() {
		items = append(items, command.Item{
			ID:       "block:" + it.kind,
			Title:    i18n.T(it.titleKey),
			Detail:   it.detail,
			Keywords: it.kind + " " + i18n.T(it.titleKey),
		})
	}
	return items
}

// runInsert performs one insert-catalog action. It returns false for blocks
// the structured editor has no form for yet; the caller keeps the status hint.
func (a *app) runInsert(kind string) bool {
	switch kind {
	case "callout":
		a.insertCallout(calloutPresets[0])
	case "countdown", "reminder", "button", "sub-page-list", "datatable":
		a.insertAuxAttachment(kind)
	case "todo":
		a.appendRichParagraph(richtextTaskParagraph())
		a.markXMLDirty()
	case "code":
		a.appendRichParagraph(richtextCodeParagraph())
		a.markXMLDirty()
	case "image":
		a.pickInsertImage()
	case "divider":
		a.status = i18n.T("aux.dividerSourceOnly")
		return false
	default:
		return false
	}
	return true
}

// insertAuxAttachment appends a special block as a meta-carrying attachment,
// mirroring the existing countdown / button / reminder attachments.
func (a *app) insertAuxAttachment(kind string) {
	if a.xmlRich == nil {
		a.status = i18n.T("aux.needRich")
		return
	}
	metaKind := kind
	if kind == "reminder" {
		metaKind = "time"
	}
	attrs := map[string]string{}
	order := []string{}
	label := ""
	now := time.Now()
	switch kind {
	case "countdown":
		target := now.AddDate(0, 0, 7)
		attrs["timing"] = "date"
		attrs["date"] = target.Format("2006-01-02")
		attrs["time"] = "23:59"
		order = []string{"timing", "date", "time"}
		label = i18n.T("block.countdown")
	case "reminder":
		attrs["expire-time"] = now.AddDate(0, 0, 1).Format("2006-01-02 15:04")
		attrs["is-whole-day"] = "true"
		attrs["should-notify"] = "true"
		order = []string{"expire-time", "is-whole-day", "should-notify"}
		label = i18n.T("block.reminder")
	case "button":
		label = i18n.T("block.button")
	case "datatable":
		order = []string{"src", "caption"}
	}
	meta := docxml.NewBlockMeta(metaKind, attrs, order, false)
	meta.Text = label
	at := a.blockAttachment(label, attrs["src"], meta, nil)
	a.appendRichAttachment(at)
	a.markXMLDirty()
	a.status = i18n.T("aux.inserted", map[string]any{"Name": label})
}

// pickInsertImage opens the attachment dialog and reuses the existing image
// attachment path; non-image files land as source chips as before.
func (a *app) pickInsertImage() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择图片", Multiple: false})
	if err != nil || len(paths) == 0 {
		return
	}
	a.insertDocxAttachment(paths[0])
}

// buttonTargetClass exposes the docxml classifier for the props popover.
func buttonTargetClass(src string) (docxml.ButtonTargetKind, string) {
	return docxml.ButtonTarget(src)
}

// appendRichParagraph appends one paragraph to the structured document and
// marks the XML dirty; the block writers above keep the rich text in charge.
func (a *app) appendRichParagraph(p richtext.Paragraph) {
	text := a.xmlRich.Text()
	var paras []richtext.Paragraph
	for _, para := range text.Paragraphs() {
		paras = append(paras, para)
	}
	paras = append(paras, p)
	a.xmlRich.SetText(richtext.TextOf(paras...))
}

func richtextTaskParagraph() richtext.Paragraph {
	return richtext.Paragraph{
		Style: richtext.ParagraphStyle{List: richtext.Tasks},
		Runs:  []richtext.Run{{Text: " "}},
	}
}

func richtextCodeParagraph() richtext.Paragraph {
	return richtext.Paragraph{
		Style: richtext.ParagraphStyle{CodeBlock: true},
		Runs:  []richtext.Run{{Text: " "}},
	}
}
