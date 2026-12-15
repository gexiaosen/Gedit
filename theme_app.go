package main

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/ctheme"
	"github.com/gexiaosen/gedit/internal/i18n"
)

// themeDir returns the per-library custom CSS theme directory.
func (a *app) themeDir() string { return ctheme.ThemesDir(a.root) }

// loadCustomTheme reads the selected custom theme and caches the parsed
// overlay until the name or the reload tick changes. A missing or corrupt
// file falls back to nil (the built-in theme), and the reason lands in
// themeLoadErr for the settings panel and status bar.
func (a *app) loadCustomTheme() *ctheme.Theme {
	name := strings.TrimSpace(a.prefs.CustomTheme)
	a.resetOverlayExtras()
	if name == "" {
		a.themeLoadErr = ""
		return nil
	}
	cacheKey := name + "#" + strconv.Itoa(a.themeReloadTick)
	if a.themeCache != nil && a.themeCacheName == cacheKey {
		a.applyOverlayExtras(a.themeCache)
		return a.themeCache
	}
	th, err := ctheme.Load(a.themeDir(), name)
	if err != nil {
		a.themeCache = nil
		a.themeCacheName = ""
		if errors.Is(err, ctheme.ErrNotFound) {
			a.themeLoadErr = i18n.T("theme.loadMissing", map[string]any{"Name": name})
		} else {
			a.themeLoadErr = err.Error()
		}
		return nil
	}
	a.themeCache = th
	a.themeCacheName = cacheKey
	if len(th.Warnings) > 0 {
		a.themeLoadErr = strings.Join(th.Warnings, "; ")
	} else {
		a.themeLoadErr = ""
	}
	a.applyOverlayExtras(th)
	return th
}

func (a *app) resetOverlayExtras() {
	a.themeHasCodeBG = false
	a.themeMonoFont = ""
	a.themeBodyScale = 1
}

func (a *app) applyOverlayExtras(th *ctheme.Theme) {
	a.resetOverlayExtras()
	if th == nil {
		return
	}
	if th.CodeBG != nil {
		a.themeCodeBG = themeColor(*th.CodeBG)
		a.themeHasCodeBG = true
	}
	a.themeMonoFont = th.MonoFont
	if th.BodyScale != nil {
		a.themeBodyScale = *th.BodyScale
	}
}

// applyThemeOverlay copies the built-in theme and patches only the colors and
// radius the custom theme declared; every unspecified field keeps the
// built-in value, so a custom theme is a patch on top of the base theme.
func applyThemeOverlay(t *ui.Theme, th *ctheme.Theme) *ui.Theme {
	cp := *t
	if th.BG != nil {
		cp.Background = themeColor(*th.BG)
	}
	if th.Paper != nil {
		cp.Surface = themeColor(*th.Paper)
	}
	if th.Text != nil {
		cp.Text = themeColor(*th.Text)
	}
	if th.Muted != nil {
		cp.TextMuted = themeColor(*th.Muted)
	}
	if th.Accent != nil {
		cp.Accent = themeColor(*th.Accent)
	}
	if th.Radius != nil {
		cp.Radius = *th.Radius
	}
	if th.UIFont != "" {
		cp.Font = th.UIFont
	}
	return &cp
}

func themeColor(c ctheme.Color) ui.Color {
	return ui.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}

// openInFileManager reveals the themes directory in the desktop file manager.
// The directory is created first; a missing or unsupported opener is ignored.
func openInFileManager(dir string) {
	_ = os.MkdirAll(dir, 0o755)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", dir)
	case "linux":
		cmd = exec.Command("xdg-open", dir)
	}
	if cmd != nil {
		_ = cmd.Start()
	}
}

// reconcileAutostart writes or removes the login registration to match the
// persisted preference. It runs only on the real launch path; tests build
// the app without reconciling, so no registration file touches a real home.
func (a *app) reconcileAutostart() {
	if a.autostartMgr == nil {
		return
	}
	_ = a.autostartMgr.Reconcile(a.prefs.Autostart)
}
