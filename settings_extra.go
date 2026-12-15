package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/autostart"
	"github.com/gexiaosen/gedit/internal/ctheme"
	"github.com/gexiaosen/gedit/internal/i18n"
)

// customThemePanel lists the built-in fallback and every CSS file in the
// themes directory, applies the chosen patch, and offers reload and
// reveal-directory actions.
func (a *app) customThemePanel(c *ui.Context) {
	ui.Text(c, i18n.T("theme.section")).FontSize(12).Bold()
	names, _ := ctheme.List(a.themeDir())
	noneLabel := i18n.T("theme.customNone")
	opts := []string{noneLabel}
	matched := false
	choice := noneLabel
	for _, n := range names {
		label := i18n.T("theme.customPrefix", map[string]any{"Name": n})
		opts = append(opts, label)
		if n == a.prefs.CustomTheme {
			choice = label
			matched = true
		}
	}
	// A deleted theme still shows its name in the dropdown, marked by the
	// load-error warning below; choosing the built-in entry clears it.
	if a.prefs.CustomTheme != "" && !matched {
		label := i18n.T("theme.customPrefix", map[string]any{"Name": a.prefs.CustomTheme})
		opts = append(opts, label)
		choice = label
	}
	if ui.Combobox(c, &choice, opts).Label(i18n.T("theme.section")).Changed() {
		idx := 0
		for i, o := range opts {
			if o == choice {
				idx = i
				break
			}
		}
		switch {
		case idx == 0:
			a.prefs.CustomTheme = ""
		case idx-1 < len(names):
			a.prefs.CustomTheme = names[idx-1]
		}
		a.themeCacheName = ""
		a.commitAppearance()
	}
	ui.Row(c).Gap(8).Children(func() {
		if ui.Button(c, i18n.T("theme.reload")).Clicked() {
			a.themeReloadTick++
			a.commitAppearance()
		}
		if ui.Button(c, i18n.T("theme.openDir")).Clicked() {
			openInFileManager(a.themeDir())
		}
	})
	if a.themeLoadErr != "" {
		ui.Text(c, i18n.T("theme.loadError", map[string]any{"Err": a.themeLoadErr})).
			FontSize(10.5).TextColor(c.Theme().Danger).MaxLines(2)
	}
}

// autostartPanel draws the "launch on login" switch. Unsupported platforms
// keep the switch off and explain why instead of writing a registration.
func (a *app) autostartPanel(c *ui.Context) {
	mgr := a.autostartMgr
	if mgr == nil {
		mgr = autostart.Default()
	}
	supported := mgr.Supported()
	ui.Text(c, i18n.T("app.autostartSection")).FontSize(12).Bold()
	ui.Row(c).Gap(12).Children(func() {
		ui.Text(c, i18n.T("app.autostart")).Grow(1)
		sw := ui.Switch(c, &a.prefs.Autostart).Label(i18n.T("app.autostart")).Disabled(!supported)
		if sw.Changed() {
			if supported {
				_ = mgr.Reconcile(a.prefs.Autostart)
			} else {
				a.prefs.Autostart = false
			}
			a.commitAppearance()
		}
	})
	if !supported {
		ui.Text(c, i18n.T("app.autostartUnsupported")).FontSize(10.5).TextColor(c.Theme().TextMuted)
	}
}
