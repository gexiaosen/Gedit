package main

import (
	"fmt"
	"log"
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/prefs"
)

// Appearance choice indexes shared by the prefs values and the controls in
// the appearance panel. builtinThemes is the fixed palette the swatches
// offer; "system" resolves against the desktop appearance at runtime.
var themeChoices = []string{"light", "dark", "paper", "midnight", "system"}
var builtinThemes = []string{themeLight, themeDark, themePaper, themeMidnight}
var builtinThemeLabels = []string{i18n.T("gal.themeLight"), i18n.T("gal.themeDark"), i18n.T("ap.themePaper"), i18n.T("ap.themeNight")}
var pageWidthChoices = []int{prefs.PageWidthUnlimited, 620, 720, 820}
var autoSaveChoices = []int{300, 700, 1500, 3000}
var tabWidthChoices = []int{2, 4, 8}

func autoSaveIndex(v int) int {
	for i, n := range autoSaveChoices {
		if n == v {
			return i
		}
	}
	return 1
}

func tabWidthIndex(v int) int {
	for i, n := range tabWidthChoices {
		if n == v {
			return i
		}
	}
	return 0
}

func themeIndex(theme string) int {
	for i, v := range themeChoices {
		if v == theme {
			return i
		}
	}
	return 0
}

// builtinOrDefault returns a normalized built-in theme key; a system or
// unknown preference keeps the last picked built-in, else light.
func builtinOrDefault(theme string) string {
	switch theme {
	case themeLight, themeDark, themePaper, themeMidnight:
		return theme
	}
	return themeLight
}

func pageWidthIndex(pageWidth int) int {
	for i, v := range pageWidthChoices {
		if v == pageWidth {
			return i
		}
	}
	return 0
}

// resolveTheme builds the window theme for the current preferences: one of
// the four built-ins, the desktop appearance for "system", patched by the
// selected custom CSS theme when it loads.
func (a *app) resolveTheme() *ui.Theme {
	base := themeForID(a.prefs.Theme)
	th := a.loadCustomTheme()
	if th == nil {
		return base
	}
	return applyThemeOverlay(base, th)
}

// systemIsDark reports the desktop appearance through mygo's Theme module.
// mygo.Theme.IsDark panics before App.Run (see needsApp) and has no backend
// on unsupported platforms; either case falls back to light so the editor
// never crashes on a headless or unsupported desktop.
func systemIsDark() (dark bool) {
	defer func() {
		if recover() != nil {
			dark = false
		}
	}()
	return mygo.Theme.IsDark()
}

// refreshDerived rebuilds the richtext and markdown themes after the
// theme or typography preferences changed, so the new values apply at once.
func (a *app) refreshDerived() {
	a.theme = a.resolveTheme()
	a.theme.Font = resolveFamily(a.prefs.UIFont)
	a.rtTheme = a.richtextTheme()
	if a.md.Theme != nil {
		a.md.Theme = a.markdownTheme()
	}
	a.styleSourceEditors()
}

// styleSourceEditors reapplies the monospaced font and code token theme to
// the Markdown and DocxXML source editors after the preferences change.
func (a *app) styleSourceEditors() {
	a.styleSourceEditor(a.mdEditor)
	a.styleSourceEditor(a.xmlEditor)
	a.applyEditorBehavior(a.mdEditor)
	a.applyEditorBehavior(a.xmlEditor)
}

// applyEditorBehavior maps the editor-behavior preferences onto one source
// editor: indent width, soft wrap, bracket pairing and the zoomed code size.
// The rich text editor has no per-key hook, so the source-only switches stay
// documented as such in docs/EDITING-OPTIONS.md.
func (a *app) applyEditorBehavior(st *editor.State) {
	if st == nil || a.theme == nil {
		return
	}
	st.TabSize = a.prefs.TabWidth
	st.Indent = editor.IndentSpaces
	st.SoftWrap = a.prefs.SoftWrap
	st.NoAutoClose = !a.prefs.AutoPair
	st.Font.Family = resolveFamily(a.prefs.MonoFont)
	st.Font.Size = 13 * float32(a.prefs.BodyZoom)
	st.LineHeight = 1.55
}

// styleSourceEditor applies the monospaced family and the active code
// palette to one source editor; a nil editor or theme is left untouched.
func (a *app) styleSourceEditor(st *editor.State) {
	if st == nil || a.theme == nil {
		return
	}
	st.Font.Family = resolveFamily(a.prefs.MonoFont)
	if a.themeMonoFont != "" {
		st.Font.Family = a.themeMonoFont
	}
	st.Theme = codeTheme(a.theme, themeKey(a.prefs.Theme), a.prefs.HighlightFollowTheme)
}

// syncAppearance runs each frame: it applies a changed theme or system
// appearance, tracks the caret paragraph for paragraph focus, and keeps the
// caret centered when typewriter mode is on.
func (a *app) syncAppearance() {
	t := a.resolveTheme()
	if a.appearanceDirty || a.theme == nil || t.Dark != a.theme.Dark {
		a.theme = t
		a.theme.Font = resolveFamily(a.prefs.UIFont)
		a.rtTheme = a.richtextTheme()
		if a.md.Theme != nil {
			a.md.Theme = a.markdownTheme()
		}
		a.styleSourceEditors()
		a.appearanceDirty = false
	}
	a.updateFocusPara()
	a.applyTypewriter()
}

// commitAppearance normalizes the edited preferences, persists them to
// <library>/.gedit/settings.json, and marks the derived themes dirty. The
// save is best effort: a settings write failure must not block editing.
func (a *app) commitAppearance() {
	a.prefs = a.prefs.Normalize()
	if err := a.prefs.Save(a.root); err != nil {
		log.Printf("settings save: %v", err)
	}
	a.appearanceDirty = true
}

// appearancePanel builds the popover behind the topbar "外观" button. Every
// control changes the preference in place, applies it, and writes it to disk.
func (a *app) appearancePanel(c *ui.Context) {
	ui.Column(c).Width(272).Padding(14).Gap(12).Children(func() {
		ui.Text(c, i18n.T("ap.theme")).FontSize(12).Bold()
		ui.Row(c).Gap(8).Children(func() {
			for i, key := range builtinThemes {
				tw := themeForID(key)
				swatch := ui.Button(c, builtinThemeLabels[i]).
					Background(tw.Surface).TextColor(tw.Text).Padding(8, 6)
				if a.prefs.Theme == key {
					swatch = swatch.Border(1.5, tw.Accent)
				}
				if swatch.Clicked() {
					a.prefs.Theme = key
					a.lastBuiltinTheme = key
					a.commitAppearance()
				}
			}
		})
		systemOn := a.prefs.Theme == themeSystem
		if system := ui.Switch(c, &systemOn).Label(i18n.T("ap.followSystem")); system.Changed() {
			if systemOn {
				a.prefs.Theme = themeSystem
			} else {
				a.prefs.Theme = a.lastBuiltinTheme
			}
			a.commitAppearance()
		}

		ui.Text(c, i18n.T("ed.title")).FontSize(12).Bold()
		ui.Text(c, i18n.T("ed.autoSave")).FontSize(11).TextColor(c.Theme().TextMuted)
		if row := ui.Segmented(c, &a.autoSaveChoice, "300ms", "700ms", "1.5s", "3s").FillEqually(); row.Changed() {
			a.prefs.AutoSaveMs = autoSaveChoices[a.autoSaveChoice]
			a.commitAppearance()
		}
		ui.Text(c, i18n.T("ed.tabWidth")).FontSize(11).TextColor(c.Theme().TextMuted)
		if row := ui.Segmented(c, &a.tabWidthChoice, "2", "4", "8").FillEqually(); row.Changed() {
			a.prefs.TabWidth = tabWidthChoices[a.tabWidthChoice]
			a.commitAppearance()
		}
		editorSwitch := func(label, key string, value *bool) {
			ui.Row(c).Gap(12).Children(func() {
				ui.Text(c, label).Grow(1)
				ui.Text(c, rangeLabel(key)).FontSize(10).TextColor(c.Theme().TextMuted).Width(72)
				sw := ui.Switch(c, value).Label(label)
				if sw.Changed() {
					a.commitAppearance()
				}
			})
		}
		editorSwitch(i18n.T("ed.smartPunct"), "smartPunctuation", &a.prefs.SmartPunctuation)
		editorSwitch(i18n.T("ed.softWrap"), "softWrap", &a.prefs.SoftWrap)
		editorSwitch(i18n.T("ed.autoPair"), "autoPair", &a.prefs.AutoPair)
		editorSwitch(i18n.T("ed.codeWrapIndent"), "codeWrapIndent", &a.prefs.CodeWrapIndent)
		editorSwitch(i18n.T("ed.pastePlain"), "pastePlainText", &a.prefs.PastePlainText)
		editorSwitch(i18n.T("ed.cjkSpacing"), "cjkSpacing", &a.prefs.CJKSpacing)
		editorSwitch(i18n.T("ed.autoCalculate"), "autoCalculate", &a.prefs.AutoCalculate)

		ui.Text(c, i18n.T("ap.zoom")).FontSize(12).Bold()
		ui.Row(c).Gap(12).Children(func() {
			ui.Text(c, fmt.Sprintf("%.0f%%", a.prefs.BodyZoom*100)).Grow(1).TextColor(c.Theme().TextMuted)
			if ui.Button(c, i18n.T("ap.zoomReset")).Clicked() {
				a.resetZoom()
			}
		})

		a.themePanelV2(c)
		a.autostartPanel(c)
		a.snapshotPolicyPanel(c)
		a.quickNoteSettingsPanel(c)

		a.fontPanel(c)
		if i18n.Active() == "zh-Hans" && nonCJKSelected(a.prefs.UIFont, a.prefs.BodyFont) {
			ui.Text(c, i18n.T("ap.fontCjkMissing")).FontSize(10.5).TextColor(c.Theme().TextMuted)
		}
		if ui.Button(c, i18n.T("ap.downloadCjkFont")).Clicked() {
			a.downloadCJKFont()
		}
		if a.fontStatus != "" {
			ui.Text(c, a.fontStatus).FontSize(10.5).TextColor(c.Theme().TextMuted)
		}

		ui.Text(c, i18n.T("ap.codeHighlight")).FontSize(12).Bold()
		if highlight := ui.Switch(c, &a.prefs.HighlightFollowTheme).Label(i18n.T("ap.highlightFollowTheme")); highlight.Changed() {
			a.commitAppearance()
		}

		ui.Text(c, i18n.T("em.title")).FontSize(12).Bold()
		emojiStyle := ui.Segmented(c, &a.emojiStyleChoice, i18n.T("em.styleNative"), i18n.T("em.styleText")).FillEqually()
		if emojiStyle.Changed() {
			if a.emojiStyleChoice == 1 {
				a.prefs.EmojiStyle = prefs.EmojiStyleText
			} else {
				a.prefs.EmojiStyle = prefs.EmojiStyleNative
			}
			a.commitAppearance()
		}
		if ui.Button(c, i18n.T("em.openPicker")).Clicked() {
			a.emojiPickerOpen = true
		}

		ui.Text(c, i18n.T("ap.fontSize")).FontSize(12).Bold()
		fontSize := ui.Slider(c, &a.prefs.FontSize, prefs.MinFontSize, prefs.MaxFontSize).Label(i18n.T("ap.fontSize"))
		if fontSize.Changed() {
			a.prefs.FontSize = math.Round(a.prefs.FontSize*2) / 2
			a.commitAppearance()
		}

		ui.Text(c, i18n.T("ap.lineHeight")).FontSize(12).Bold()
		lineHeight := ui.Slider(c, &a.prefs.LineHeight, prefs.MinLineHeight, prefs.MaxLineHeight).Label(i18n.T("ap.lineHeight"))
		if lineHeight.Changed() {
			a.prefs.LineHeight = math.Round(a.prefs.LineHeight*20) / 20
			a.commitAppearance()
		}

		if a.panelShown(panelWidth) {
			ui.Text(c, i18n.T("ap.pageWidth")).FontSize(12).Bold()
			pageWidth := ui.Segmented(c, &a.pageChoice, i18n.T("ap.pageUnlimited"), "620", "720", "820").FillEqually()
			if pageWidth.Changed() {
				a.prefs.PageWidth = pageWidthChoices[a.pageChoice]
				a.commitAppearance()
			}
		}

		a.typographyPanel(c)

		if a.panelShown(panelReading) {
			ui.Row(c).Gap(12).Children(func() {
				ui.Text(c, i18n.T("ap.typewriter")).Grow(1)
				typewriter := ui.Switch(c, &a.prefs.Typewriter).Label(i18n.T("ap.typewriter"))
				if typewriter.Changed() {
					a.commitAppearance()
				}
			})
			ui.Row(c).Gap(12).Children(func() {
				ui.Text(c, i18n.T("ap.paragraphFocus")).Grow(1)
				focus := ui.Switch(c, &a.prefs.ParagraphFocus).Label(i18n.T("ap.paragraphFocus"))
				if focus.Changed() {
					a.commitAppearance()
				}
			})
		}

		ui.Text(c, i18n.T("ap.spellCheck")).FontSize(12).Bold()
		ui.Row(c).Gap(12).Children(func() {
			ui.Text(c, i18n.T("ap.spellEnglish")).Grow(1)
			spell := ui.Switch(c, &a.prefs.SpellCheck).Label(i18n.T("ap.spellEnglish"))
			if spell.Changed() {
				a.commitAppearance()
			}
		})
		lang := ui.Segmented(c, &a.spellLangChoice, i18n.T("ap.spellEn"), i18n.T("ap.spellZh")).FillEqually()
		if lang.Changed() {
			if a.spellLangChoice == 1 {
				a.prefs.SpellLang = "zh"
			} else {
				a.prefs.SpellLang = "en"
			}
			a.commitAppearance()
		}
		ui.Row(c).Gap(12).Children(func() {
			ui.Text(c, i18n.T("ed.spellFrontMatter")).Grow(1)
			fm := ui.Switch(c, &a.prefs.SpellLangFrontMatter).Label(i18n.T("ed.spellFrontMatter"))
			if fm.Changed() {
				a.commitAppearance()
			}
		})

		ui.Text(c, i18n.T("ap.vimKeys")).FontSize(12).Bold()
		ui.Row(c).Gap(12).Children(func() {
			ui.Text(c, i18n.T("ap.vimKeysLabel")).Grow(1)
			vimKeys := ui.Switch(c, &a.prefs.VimKeys).Label(i18n.T("ap.vimKeysLabel"))
			if vimKeys.Changed() {
				a.commitAppearance()
			}
		})
		ui.Row(c).Gap(12).Children(func() {
			ui.Text(c, i18n.T("ap.vimClipboard")).Grow(1)
			shared := ui.Switch(c, &a.prefs.VimClipboard).Label(i18n.T("ap.vimClipboard"))
			if shared.Changed() {
				a.commitAppearance()
			}
		})

		ui.Text(c, i18n.T("ap.language")).FontSize(12).Bold()
		langs := i18n.Supported
		langNames := make([]string, len(langs))
		langChoice := 0
		for i, loc := range langs {
			langNames[i] = loc.NativeName
			if loc.Code == a.prefs.Language {
				langChoice = i
			}
		}
		langSeg := ui.Segmented(c, &langChoice, langNames...).FillEqually()
		if langSeg.Changed() {
			a.prefs.Language = langs[langChoice].Code
			a.commitAppearance()
		}
		ui.Text(c, i18n.T("ap.langRestart")).FontSize(10.5).TextColor(c.Theme().TextMuted)
	})
}

// markdownTheme builds the Markdown reading theme, applying a custom theme's
// code background on top of the built-in palette.
func (a *app) markdownTheme() *markdown.Theme {
	th := buildMarkdownTheme(a.theme, a.prefs)
	if a.themeHasCodeBG {
		th.CodeBlockBackground = a.themeCodeBG
	}
	return th
}

// richtextTheme builds the rich text editor theme, applying the custom
// theme's code background on top of the built-in palette.
func (a *app) richtextTheme() *richtext.Theme {
	th := buildRichtextTheme(a.theme, a.prefs)
	if a.themeHasCodeBG {
		th.CodeBlockBackground = a.themeCodeBG
	}
	return th
}

func buildMarkdownTheme(t *ui.Theme, s prefs.Settings) *markdown.Theme {
	th := markdown.DefaultTheme(t)
	key := themeKey(s.Theme)
	th.FontSize = float32(s.FontSize * s.BodyZoom)
	th.LineHeight = float32(s.LineHeight)
	th.CodeSize = 0.9
	th.BlockSpacing = float32(s.ParagraphGap)
	th.Font = resolveFamily(s.BodyFont)
	th.CodeFont = resolveFamily(s.MonoFont)
	th.CodeColors = codeTheme(t, key, s.HighlightFollowTheme)
	switch key {
	case themePaper:
		th.TableBorder = ui.Hex("#ddd2c4")
		th.TableHeader = ui.Hex("#f4eee5")
		th.TableStripe = ui.Transparent
		th.CodeBlockBackground = ui.Hex("#f3ece1")
		th.CodeBlockBorder = ui.Hex("#e3d8c8")
	case themeMidnight:
		th.TableBorder = ui.Hex("#2a3441")
		th.TableHeader = ui.Hex("#212a34")
		th.TableStripe = ui.Transparent
		th.CodeBlockBackground = ui.Hex("#151b22")
		th.CodeBlockBorder = ui.Hex("#2a3441")
	case themeDark:
		th.TableBorder = t.Border
		th.TableHeader = t.SurfaceHover
		th.TableStripe = ui.Transparent
		th.CodeBlockBackground = ui.Hex("#262626")
		th.CodeBlockBorder = t.Border
	default:
		th.TableBorder = ui.Hex("#e5e5e5")
		th.TableHeader = ui.Hex("#f7f7f7")
		th.TableStripe = ui.Transparent
		th.CodeBlockBackground = ui.Hex("#f7f7f7")
		th.CodeBlockBorder = ui.Hex("#ececec")
	}
	th.CodeBlockRadius = 8
	th.Headings = [6]markdown.HeadingStyle{
		{Size: 1.9, Weight: 650, Top: 0.2, Bottom: 0.62},
		{Size: 1.55, Weight: 650, Top: 1.25, Bottom: 0.45},
		{Size: 1.3, Weight: 600, Top: 1.15, Bottom: 0.35},
		{Size: 1.12, Weight: 600, Top: 1.0, Bottom: 0.3},
		{Size: 1.0, Weight: 600, Top: 0.9, Bottom: 0.2},
		{Size: 0.92, Weight: 600, Top: 0.8, Bottom: 0.2},
	}
	// Heading scale multiplies the built-in heading ratios; the body zoom
	// multiplies the base font size downstream, so the two stay orthogonal.
	for i := range th.Headings {
		th.Headings[i].Size *= float32(s.HeadingScale)
	}
	return th
}

func buildRichtextTheme(t *ui.Theme, s prefs.Settings) *richtext.Theme {
	th := richtext.DefaultTheme(t)
	th.Padding = [2]float32{0, 0}
	th.CodeBlockRadius = 0.35
	th.CodeBlockPadding = [2]float32{0.85, 0.55}
	th.ParagraphSpacing = float32(s.ParagraphGap)
	th.Indent = 1.55
	th.CodeFont = resolveFamily(s.MonoFont)
	switch themeKey(s.Theme) {
	case themePaper:
		th.CodeBackground = ui.Hex("#f0e9de")
		th.CodeBlockBackground = ui.Hex("#f3ece1")
	case themeMidnight:
		th.CodeBackground = t.Text.Alpha(0.08)
		th.CodeBlockBackground = ui.Hex("#151b22")
	}
	if t.Dark {
		th.CodeBackground = t.Text.Alpha(0.08)
		th.CodeBlockBackground = t.Text.Alpha(0.06)
		th.TableBorder = t.Border
		th.TableHeaderBackground = t.SurfaceHover
		th.QuoteBar = t.TextMuted
		th.QuoteText = t.TextMuted
		th.Marker = t.TextMuted
	} else {
		th.CodeBackground = ui.Hex("#f1f1ef")
		th.CodeBlockBackground = ui.Hex("#f7f7f7")
		th.TableBorder = ui.Hex("#e5e5e5")
		th.TableHeaderBackground = ui.Hex("#f7f7f7")
		th.QuoteBar = ui.Hex("#d4d4d4")
		th.QuoteText = ui.Hex("#525252")
		th.Marker = ui.Hex("#525252")
	}
	return th
}

// editorFont applies the preferred body size and leading to a rich text
// editor.
func (a *app) editorFont() ui.Font {
	scale := float32(a.themeBodyScale)
	if scale <= 0 {
		scale = 1
	}
	return ui.Font{
		Family:     resolveFamily(a.prefs.BodyFont),
		Size:       float32(a.prefs.FontSize) * scale * float32(a.prefs.BodyZoom),
		LineHeight: float32(a.prefs.LineHeight),
	}
}

// contentMax returns the body's maximum width: the preferred page width when
// set, otherwise the layout's existing fallback width (the fill-ish behavior
// the page had before page width was a preference).
func (a *app) contentMax(fallback float32) float32 {
	if a.prefs.PageWidth > 0 {
		return float32(a.prefs.PageWidth)
	}
	return fallback
}

// rowSelected is the theme-aware background of a selected sidebar row or
// toolbar toggle, replacing the light-only #e9e9e7 chip.
func rowSelected(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.Hex("#2c2c2c")
	}
	return ui.Hex("#e9e9e7")
}

// bannerColor is the background of the neutral inline note banners. The
// warning/error banner keeps its own tint.
func bannerColor(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.Hex("#262626")
	}
	return ui.Hex("#f7f7f7")
}

// chipColor is the neutral toolbar state chip background, replacing the
// light-only #f5f5f5 chip that would stay white in dark mode.
func chipColor(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.Hex("#262626")
	}
	return ui.Hex("#f5f5f5")
}

// listState builds the list selection colors for the active theme.
func listState(t *ui.Theme) ui.ListState {
	if t.Dark {
		return ui.ListState{
			SelectionColor:     ui.Hex("#2c2c2c"),
			SelectionTextColor: ui.Hex("#f4f4f5"),
			KeepAccent:         true,
		}
	}
	return ui.ListState{
		SelectionColor:     ui.Hex("#e9e9e7"),
		SelectionTextColor: ui.Hex("#0a0a0a"),
		KeepAccent:         true,
	}
}

// paragraphIndex returns the paragraph holding rune caret, using the public
// Text paragraph-range and paragraph iteration APIs.
func paragraphIndex(doc *richtext.Document, caret int) int {
	text := doc.Text()
	start, _ := text.ParagraphRange(caret)
	p := 0
	for s := range text.Paragraphs() {
		if s == start {
			return p
		}
		p++
	}
	return 0
}

// updateFocusPara records the paragraph under the caret, which paragraph
// focus keeps at full contrast.
func (a *app) updateFocusPara() {
	doc := a.activeRichDoc()
	if doc == nil {
		a.focusPara = 0
		return
	}
	_, caret := doc.Selection()
	a.focusPara = paragraphIndex(doc, caret)
}

// dimFocusParagraphs is the richtext Spans hook: paragraphs other than the
// caret paragraph lose contrast when paragraph focus is on. The framework
// colors whole runs through this hook; there is no per-paragraph opacity, so
// the muted text color stands in for dimming.
func (a *app) dimFocusParagraphs(p int, _ richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
	if !a.prefs.ParagraphFocus || p == a.focusPara || a.rtTheme == nil {
		return spans
	}
	for i := range spans {
		spans[i].Color = a.rtTheme.Muted
	}
	return spans
}

// applyTypewriter keeps the caret line near the middle of the viewport. The
// rich text path uses the public Document.ScrollToParagraph centering; the
// source editors center the caret line through the public State scroll API.
func (a *app) applyTypewriter() {
	if !a.prefs.Typewriter {
		a.typePara, a.typeVersion = -1, 0
		a.srcTypeLine, a.srcTypeVersion = -1, 0
		return
	}
	if doc := a.activeRichDoc(); doc != nil {
		_, caret := doc.Selection()
		p := paragraphIndex(doc, caret)
		if p != a.typePara || doc.Version() != a.typeVersion {
			doc.ScrollToParagraph(p, ui.ScrollCenter)
			a.typePara, a.typeVersion = p, doc.Version()
		}
		return
	}

	var st *editor.State
	switch {
	case a.kind == library.Markdown && a.mdCodeEditing:
		st = a.mdEditor
	case a.kind == library.DocxXML && a.xmlSource:
		st = a.xmlEditor
	}
	if st == nil || !st.Focused() {
		a.srcTypeLine, a.srcTypeVersion = -1, 0
		return
	}
	pos := st.CursorPos()
	version := st.Buffer.Version()
	if pos.Line == a.srcTypeLine && version == a.srcTypeVersion {
		return
	}
	target := st.LineTop(pos.Line) - st.ViewportHeight()/2
	if target < 0 {
		target = 0
	}
	st.SetScrollY(target)
	a.srcTypeLine, a.srcTypeVersion = pos.Line, version
}
