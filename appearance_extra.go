package main

// Appearance-panel extensions for Z09/Z10/A02/A03/A05: range-labeled behavior
// switches, typography sliders with a live preview, the metadata-aware theme
// list, font favorites / recent / filtered options, and the emoji picker.
// The pure rules and persistence live in internal/typo, internal/ctheme,
// internal/fontprefs and internal/emoji; this file binds them to MyGo widgets.

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/ctheme"
	"github.com/gexiaosen/gedit/internal/emoji"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/prefs"
	"github.com/gexiaosen/gedit/internal/typo"
)

// rangeLabel renders where a behavior switch applies, matching the range the
// settings documentation lists.
func rangeLabel(key string) string {
	switch typo.RangeOf(key) {
	case "rich":
		return i18n.T("ed.rangeRich")
	case "both":
		return i18n.T("ed.rangeBoth")
	}
	return i18n.T("ed.rangeSource")
}

// typographyPanel draws the Z10 paragraph gap and heading scale sliders over a
// small live preview. Both apply under the body zoom, so zoom and these
// settings stay orthogonal.
func (a *app) typographyPanel(c *ui.Context) {
	s := a.prefs
	gap := ui.Slider(c, &s.ParagraphGap, prefs.MinParagraphGap, prefs.MaxParagraphGap)
	if gap.Changed() {
		a.commitAppearance()
	}
	heading := ui.Slider(c, &s.HeadingScale, prefs.MinHeadingScale, prefs.MaxHeadingScale)
	if heading.Changed() {
		a.commitAppearance()
	}

	t := c.Theme()
	base := float32(s.FontSize * s.BodyZoom)
	headingSize := base * 1.9 * float32(s.HeadingScale)
	ui.Column(c).Gap(6).Background(t.Surface).Padding(10).Children(func() {
		ui.Text(c, i18n.T("tg.previewTitle")).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, i18n.T("tg.previewHeading")).FontSize(headingSize).Bold()
		ui.Text(c, i18n.T("tg.previewBody")).FontSize(base).TextColor(t.Text)
	})
}

// themePanelV2 lists installed themes with their comment-header metadata, an
// inline dark-variant marker, preview-on-select, delete and open-folder
// actions. It replaces the plain custom-theme combobox for A02.
func (a *app) themePanelV2(c *ui.Context) {
	t := c.Theme()
	infos, _ := ctheme.ListFiles(a.themeDir())

	apply := func(base string) {
		a.prefs.CustomTheme = base
		a.themeCacheName = ""
		a.commitAppearance()
	}

	ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
		none := ui.Button(c, i18n.T("ct.noneLabel"))
		if a.prefs.CustomTheme == "" {
			none.Background(t.Accent).TextColor(t.AccentText)
		}
		if none.Clicked() {
			apply("")
		}
		if ui.Button(c, i18n.T("ct.openFolder")).Clicked() {
			openInFileManager(a.themeDir())
		}
	})

	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			for _, info := range infos {
				info := info
				ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
					selected := a.prefs.CustomTheme == info.Base
					btn := ui.Button(c, info.DisplayName)
					if selected {
						btn.Background(t.Accent).TextColor(t.AccentText)
					}
					if btn.Clicked() {
						apply(info.Base)
					}
					detail := info.Author
					if info.Version != "" {
						detail += " · v" + info.Version
					}
					if info.DarkFile {
						detail += " · " + i18n.T("ct.darkVariant")
					}
					if detail != "" {
						ui.Text(c, detail).FontSize(11).TextColor(t.TextMuted).Grow(1)
					} else {
						ui.Text(c, " ").Grow(1)
					}
					if ui.Button(c, i18n.T("ct.delete")).Clicked() {
						if _, err := ctheme.Delete(a.themeDir(), info.Base); err == nil {
							if a.prefs.CustomTheme == info.Base {
								apply("")
							} else {
								a.themeCacheName = ""
								a.commitAppearance()
							}
						}
					}
				})
			}
		})
	})
}

// fontPanel draws the UI / body / code font selectors with search, favorite
// stars and the recently used families. Favorites and recents persist to
// <library>/.gedit/fonts.json; the CJK annotation comes from internal/fontstore.
func (a *app) fontPanel(c *ui.Context) {
	var query string
	ui.SearchField(c, &query).Placeholder(i18n.T("ft.searchPlaceholder"))
	a.fontRow(c, "ap.uiFont", &a.prefs.UIFont, prefs.CommonFontsProportional, &query)
	a.fontRow(c, "ap.bodyFont", &a.prefs.BodyFont, prefs.CommonFontsProportional, &query)
	a.fontRow(c, "ap.monoFont", &a.prefs.MonoFont, prefs.CommonFontsMono, &query)
}

func (a *app) fontRow(c *ui.Context, labelKey string, current *string, curated []string, query *string) {
	t := c.Theme()
	display := fontDisplay(*current)
	options := a.fontOptionList(curated, display, *query)
	f := ui.Combobox(c, &display, options).Label(i18n.T(labelKey))
	if f.Changed() {
		*current = fontFromDisplay(display)
		a.fontStore.NoteRecent(*current)
		_ = a.fontStore.Save()
		a.commitAppearance()
	}
	fav := a.fontStore.IsFavorite(*current)
	star := "☆"
	if fav {
		star = "★"
	}
	if ui.Button(c, star).Clicked() {
		if fav {
			a.fontStore.RemoveFavorite(*current)
		} else {
			a.fontStore.AddFavorite(*current)
		}
		_ = a.fontStore.Save()
	}
	if *current != "" && !fontAvailable(*current) {
		ui.Text(c, i18n.T("ft.unavailable")).FontSize(10).TextColor(t.Warning)
	}
}

// fontOptionList merges the system default, favorites, recents and the
// curated installed families, filtered by the search query, with the current
// choice always present.
func (a *app) fontOptionList(curated []string, currentDisplay, query string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(family string) {
		label := fontDisplay(family)
		if label == "" || seen[label] {
			return
		}
		if q := strings.ToLower(strings.TrimSpace(query)); q != "" &&
			!strings.Contains(strings.ToLower(label), q) {
			return
		}
		seen[label] = true
		out = append(out, label)
	}
	add(fontFromDisplay(currentDisplay))
	for _, f := range a.fontStore.Favorites {
		add(f)
	}
	for _, f := range a.fontStore.Recent {
		add(f)
	}
	for _, f := range fontOptions(curated) {
		add(fontFromDisplay(f))
	}
	return out
}

// emojiOverlay draws the A05 picker: search, category browsing, recent first,
// and insert-at-caret in the configured style.
func (a *app) emojiOverlay(c *ui.Context) {
	if !a.emojiPickerOpen {
		return
	}
	t := c.Theme()
	ui.Modal(c, &a.emojiPickerOpen, func() {
		ui.Column(c).Width(440).Gap(10).Children(func() {
			ui.Text(c, i18n.T("em.title")).FontSize(15).Bold()
			ui.SearchField(c, &a.emojiQuery).Placeholder(i18n.T("em.searchPlaceholder"))

			cats := []string{"recent"}
			cats = append(cats, emoji.Categories[1:]...)
			ui.Row(c).Gap(6).Wrap().Children(func() {
				for _, cat := range cats {
					cat := cat
					btn := ui.Button(c, shortcutCategoryName(cat))
					if a.emojiCategory == cat {
						btn.Background(t.Accent).TextColor(t.AccentText)
					}
					if btn.Clicked() {
						a.emojiCategory = cat
					}
				}
			})

			entries := a.emojiEntries()
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Column(c).Gap(6).Children(func() {
					for row := 0; row*6 < len(entries); row++ {
						start := row * 6
						end := start + 6
						if end > len(entries) {
							end = len(entries)
						}
						ui.Row(c).Gap(6).Children(func() {
							for _, e := range entries[start:end] {
								e := e
								if ui.Button(c, e.Char).Clicked() {
									a.insertEmoji(e)
								}
							}
						})
					}
				})
			})
		})
	})
}

func (a *app) emojiEntries() []emoji.Entry {
	recent := a.emojiStore.Recent
	all := emoji.Search(a.emojiQuery, recent, 60)
	if a.emojiCategory == "" || a.emojiCategory == "recent" {
		return all
	}
	var out []emoji.Entry
	for _, e := range all {
		if e.Category == a.emojiCategory {
			out = append(out, e)
		}
	}
	return out
}

func (a *app) insertEmoji(e emoji.Entry) {
	text := emoji.Insert(a.prefs.EmojiStyle, e)
	if s := a.activeSurface(); s != nil {
		head, _ := s.caret()
		s.replace(head, head, text)
	}
	a.emojiStore.NoteRecent(e.Char)
	_ = a.emojiStore.Save()
}

func shortcutCategoryName(cat string) string {
	switch cat {
	case "recent":
		return i18n.T("em.recent")
	case "smileys":
		return i18n.T("em.catSmileys")
	case "people":
		return i18n.T("em.catPeople")
	case "animals":
		return i18n.T("em.catAnimals")
	case "food":
		return i18n.T("em.catFood")
	case "activities":
		return i18n.T("em.catActivities")
	case "travel":
		return i18n.T("em.catTravel")
	case "objects":
		return i18n.T("em.catObjects")
	case "symbols":
		return i18n.T("em.catSymbols")
	case "hearts":
		return i18n.T("em.catHearts")
	}
	return cat
}

// fenceCommonLangs is the B16 quick-pick list for the fence language picker.
var fenceCommonLangs = []string{
	"go", "python", "javascript", "typescript", "rust", "c", "cpp",
	"java", "kotlin", "swift", "markdown", "json", "yaml", "bash",
	"shell", "sql", "html", "css", "plaintext",
}

// fenceLangOverlay draws the B16 language picker shown right after a fence
// skeleton is created: common languages plus a free-text entry, written into
// the fence opening line on apply.
func (a *app) fenceLangOverlay(c *ui.Context) {
	if !a.fenceLangOpen {
		return
	}
	ui.Modal(c, &a.fenceLangOpen, func() {
		ui.Column(c).Width(380).Gap(10).Children(func() {
			ui.Text(c, i18n.T("fence.langTitle")).FontSize(15).Bold()
			ui.Row(c).Gap(6).Wrap().Children(func() {
				for _, l := range fenceCommonLangs {
					l := l
					if ui.Button(c, l).Clicked() {
						a.chooseFenceLang(l)
					}
				}
			})
			ui.Row(c).Gap(6).Children(func() {
				ui.TextInput(c, &a.fenceLangDraft)
				if ui.Button(c, i18n.T("fence.langApply")).Clicked() {
					a.chooseFenceLang(strings.TrimSpace(a.fenceLangDraft))
				}
			})
		})
	})
}

func (a *app) chooseFenceLang(lang string) {
	if lang == "" {
		return
	}
	if s := a.activeSurface(); s != nil {
		snap := s.plain()
		_, head := s.caret()
		if out, ok := InsertFenceLanguage(snap, head, lang); ok {
			s.replace(0, len(snap), out)
		}
	}
	a.fenceLangOpen = false
}
