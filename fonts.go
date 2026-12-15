package main

import (
	"context"
	"os/exec"
	"strings"
	"sync"

	"github.com/gexiaosen/gedit/internal/fontstore"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/prefs"
)

// Font discovery: the panel offers a curated list of common families,
// filtered to what fontconfig reports as installed. No font package or
// third-party dependency is bundled; a family that is missing on the
// current platform simply falls back to the system default at apply time.

var fontCache struct {
	once     sync.Once
	families map[string]bool
	probed   bool
}

// installedFontFamilies parses `fc-list : family` once. When fontconfig is
// absent or fails, the cache stays empty and callers trust the curated
// list instead of hiding every choice.
func installedFontFamilies() map[string]bool {
	fontCache.once.Do(func() {
		fontCache.families = map[string]bool{}
		out, err := exec.Command("fc-list", ":", "family").Output()
		if err != nil {
			return
		}
		fontCache.probed = true
		for _, line := range strings.Split(string(out), "\n") {
			for _, f := range strings.Split(line, ",") {
				f = strings.TrimSpace(f)
				if f != "" {
					fontCache.families[strings.ToLower(f)] = true
				}
			}
		}
	})
	return fontCache.families
}

// fontAvailable reports whether family is installed. A missing probe means
// fontconfig is unavailable; the choice is kept and left to the system
// font fallback.
func fontAvailable(name string) bool {
	fams := installedFontFamilies()
	if len(fams) == 0 {
		return true
	}
	return fams[strings.ToLower(name)]
}

// fontOptions builds the appearance panel's choices: the follow-system
// entry first, then the curated families reported as installed.
func fontOptions(curated []string) []string {
	out := []string{systemFontLabel()}
	fams := installedFontFamilies()
	for _, f := range curated {
		if len(fams) == 0 || fams[strings.ToLower(f)] {
			out = append(out, f)
		}
	}
	return out
}

// resolveFamily returns the stored family when installed, otherwise "" so
// the text falls back to the platform default font.
func resolveFamily(pref string) string {
	if pref == "" {
		return ""
	}
	if fontAvailable(pref) {
		return pref
	}
	return ""
}

// fontCJK reports whether the family name looks CJK-capable. The panel uses
// it to warn when a non-CJK face is picked in a Chinese interface.
func fontCJK(name string) bool {
	return fontstore.IsCJK(name)
}

// downloadCJKFont fetches the bundled-free Noto Sans SC face into the user
// font directory and records the outcome on the app status field. A skipped
// install means the file is already present.
func (a *app) downloadCJKFont() {
	src, ok := fontstore.Find("noto-sans-sc")
	if !ok {
		a.fontStatus = i18n.T("ap.fontDownloadFailed", map[string]any{"Error": "unknown font"})
		return
	}
	res, err := fontstore.Download(context.Background(), src, fontstore.DefaultDir(), nil)
	if err != nil {
		a.fontStatus = i18n.T("ap.fontDownloadFailed", map[string]any{"Error": err.Error()})
		return
	}
	if res.Status == fontstore.StatusSkipped {
		a.fontStatus = i18n.T("ap.fontDownloadSkipped")
		return
	}
	a.fontStatus = i18n.T("ap.fontDownloadDone")
}

// nonCJKSelected reports whether any of the stored proportional families is
// neither empty (follow system) nor name-recognized as CJK-capable.
func nonCJKSelected(families ...string) bool {
	for _, f := range families {
		if f != "" && !fontCJK(f) {
			return true
		}
	}
	return false
}

// systemFontLabel is the panel entry mapped to the empty stored family.
func systemFontLabel() string { return i18n.T("ap.followSystem") }

// fontDisplay maps a stored family to its panel label.
func fontDisplay(stored string) string {
	if stored == "" {
		return systemFontLabel()
	}
	return stored
}

// fontFromDisplay maps a panel choice back to the stored family; anything
// outside the curated common list is treated as follow system.
func fontFromDisplay(label string) string {
	if label == "" || label == systemFontLabel() {
		return ""
	}
	for _, f := range prefs.CommonFontsProportional {
		if f == label {
			return f
		}
	}
	for _, f := range prefs.CommonFontsMono {
		if f == label {
			return f
		}
	}
	return ""
}
