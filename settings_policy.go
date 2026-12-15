package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/prefs"
)

// snapshotPolicyPanel exposes the history retention, minimum interval and
// library byte budget. Every change persists through the shared preferences
// so the CLI (`prefs set versionBudgetBytes ...`) and GUI stay in sync.
func (a *app) snapshotPolicyPanel(c *ui.Context) {
	ui.Text(c, i18n.T("ap.snapshotSection")).FontSize(12).Bold()

	retain := float64(a.prefs.VersionRetention)
	if el := ui.NumberInput(c, &retain, prefs.MinVersionRetention, prefs.MaxVersionRetention, 1).
		Label(i18n.T("ap.versionRetention")); el.Changed() {
		a.prefs.VersionRetention = int(retain)
		a.savePrefs()
	}

	interval := float64(a.prefs.VersionMinIntervalSec)
	if el := ui.NumberInput(c, &interval, 0, 3600, 10).
		Label(i18n.T("ap.versionInterval")); el.Changed() {
		a.prefs.VersionMinIntervalSec = int(interval)
		a.savePrefs()
	}

	budgetMB := float64(a.prefs.VersionBudgetBytes) / (1024 * 1024)
	if el := ui.NumberInput(c, &budgetMB, 0, prefs.MaxVersionBudgetBytes/(1024*1024), 1).
		Label(i18n.T("ap.versionBudget")); el.Changed() {
		a.prefs.VersionBudgetBytes = int64(budgetMB * 1024 * 1024)
		a.savePrefs()
	}
	ui.Text(c, i18n.T("ap.versionBudgetHint")).FontSize(10.5).TextColor(c.Theme().TextMuted).MaxLines(2)

	suggestMB := suggestedBudgetBytes(a.root) / (1024 * 1024)
	ui.Text(c, i18n.T("hk.budgetSuggestion", map[string]any{"MB": suggestMB})).
		FontSize(10.5).TextColor(c.Theme().TextMuted).MaxLines(2)
}

// quickNoteSettingsPanel exposes the quick-note target folder, file-name
// template and the attachment-clearing switch. An empty template keeps the
// legacy single inbox append; {date}/{time}/{seq}/{title} placeholders apply
// to per-note files.
func (a *app) quickNoteSettingsPanel(c *ui.Context) {
	ui.Text(c, i18n.T("ap.noteSection")).FontSize(12).Bold()
	if el := ui.TextInput(c, &a.prefs.NoteFolder).
		Label(i18n.T("ap.noteFolder")).
		Placeholder(i18n.T("ap.noteFolderHint")); el.Changed() {
		a.savePrefs()
	}
	if el := ui.TextInput(c, &a.prefs.NoteTemplate).
		Label(i18n.T("ap.noteTemplate")).
		Placeholder(i18n.T("ap.noteTemplateHint")); el.Changed() {
		a.savePrefs()
	}
	if sw := ui.Switch(c, &a.prefs.NoteClearAttachments).Label(i18n.T("ap.noteClearAttachments")); sw.Changed() {
		a.savePrefs()
	}
}
