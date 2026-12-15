// Package prefs persists appearance and typography settings beside a
// library, in <library>/.gedit/settings.json. The package is pure Go: it
// must not import MyGo, and a corrupt or missing file falls back to defaults
// instead of failing the editor.
package prefs

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Defaults applied when a field is missing, unreadable, or out of range.
const (
	DefaultTheme       = "light"
	DefaultFontSize    = 15.5
	DefaultLineHeight  = 1.62
	MinFontSize        = 13
	MaxFontSize        = 20
	MinLineHeight      = 1.4
	MaxLineHeight      = 1.9
	PageWidthUnlimited = 0

	DefaultVersionRetention = 20
	MinVersionRetention     = 5
	MaxVersionRetention     = 30
	DefaultTrashDays        = 0 // keep forever until the user chooses a window
	MaxTrashDays            = 30

	// Snapshot library budget: 0 means unlimited; a positive cap evicts the
	// oldest snapshots library-wide when the total byte count passes it.
	DefaultVersionBudgetBytes = 0
	MaxVersionBudgetBytes     = 200 * 1024 * 1024

	// Quick-note defaults. An empty NoteTemplate keeps the legacy single-file
	// inbox append; placeholders are {date}, {time}, {seq} and {title}.
	DefaultNoteClearAttachments = false
	MaxNoteTemplateRunes        = 80

	// Editor behavior defaults and bounds. Missing or illegal values fall
	// back to the factory defaults, which preserve the old behavior:
	// punctuation was left as typed, brackets auto-closed, source wrapped.
	DefaultAutoSaveMs = 700
	MinAutoSaveMs     = 300
	MaxAutoSaveMs     = 3000
	DefaultTabWidth   = 2
	DefaultSoftWrap   = true
	DefaultAutoPair   = true
	DefaultCodeIndent = true

	// Body zoom scales the prose and editor text only; the sidebar, top
	// bar and popovers keep their own sizes. It multiplies the font size
	// and stays orthogonal to the page-width and font-size preferences.
	DefaultZoom = 1.0
	MinZoom     = 0.8
	MaxZoom     = 1.6
	ZoomStep    = 0.1

	// Typography (Z10): paragraphGap is the blank line between two body
	// paragraphs, in the theme's own spacing unit; headingScale multiplies
	// the six built-in heading sizes before the body zoom applies, so zoom
	// and the heading scale stay orthogonal.
	DefaultParagraphGap = 0.55
	MinParagraphGap     = 0.2
	MaxParagraphGap     = 1.5
	DefaultHeadingScale = 1.0
	MinHeadingScale     = 0.8
	MaxHeadingScale     = 1.4

	// Emoji rendering style (A05): "native" draws the platform emoji font;
	// "text" inserts the plain shortcode so a built-in text style stands in
	// when the platform has no emoji face.
	DefaultEmojiStyle = "native"
	EmojiStyleNative  = "native"
	EmojiStyleText    = "text"
)

// validPageWidths are the body widths in DIPs the page-width setting allows;
// 0 means the existing fill behavior.
var validPageWidths = map[int]bool{0: true, 620: true, 720: true, 820: true}

// CommonFontsProportional are the proportional families the appearance
// panel offers for the interface and body text. The empty string means
// "follow the system"; this list is a curated common set, not the full
// set of installed fonts. A family absent on the current platform falls
// back to the system font when applied.
var CommonFontsProportional = []string{
	"PingFang SC",
	"Noto Sans CJK SC",
	"Source Han Sans SC",
	"Microsoft YaHei",
	"Noto Sans",
	"Roboto",
	"Helvetica Neue",
	"Arial",
	"Source Han Serif SC",
	"Songti SC",
	"Georgia",
	"Times New Roman",
}

// CommonFontsMono are the monospaced families offered for code.
var CommonFontsMono = []string{
	"SF Mono",
	"Menlo",
	"JetBrains Mono",
	"Fira Code",
	"Source Code Pro",
	"Noto Sans Mono",
	"Consolas",
	"Courier New",
}

// validFont reports whether family is "" (follow system) or one of the
// curated common families. Unknown names fall back to "".
func validFont(family string) bool {
	if family == "" {
		return true
	}
	for _, f := range CommonFontsProportional {
		if f == family {
			return true
		}
	}
	for _, f := range CommonFontsMono {
		if f == family {
			return true
		}
	}
	return false
}

// Settings is the on-disk preference set. JSON keys are fixed by the
// settings file and must stay stable across releases.
type Settings struct {
	Theme          string  `json:"theme"`
	FontSize       float64 `json:"fontSize"`
	LineHeight     float64 `json:"lineHeight"`
	PageWidth      int     `json:"pageWidth"`
	Typewriter     bool    `json:"typewriter"`
	ParagraphFocus bool    `json:"paragraphFocus"`
	// UIFont, BodyFont and MonoFont are the family choices for interface
	// chrome, prose and code respectively; "" follows the system font.
	UIFont   string `json:"uiFont"`
	BodyFont string `json:"bodyFont"`
	MonoFont string `json:"monoFont"`
	// HighlightFollowTheme switches the code token colors between the
	// palette paired with the active theme (true) and the fixed neutral
	// scheme (false).
	HighlightFollowTheme bool `json:"highlightFollowTheme"`
	// VersionRetention is how many snapshots one document keeps.
	VersionRetention int `json:"versionRetention"`
	// VersionMinIntervalSec is the least time between two snapshots of the
	// same document; 0 snapshots on every save whose content changed.
	VersionMinIntervalSec int `json:"versionMinIntervalSec"`
	// VersionBudgetBytes caps the total size of all snapshots in the library;
	// 0 leaves the budget unlimited. Over the cap, the oldest snapshot is
	// evicted first and the eviction is recorded in the versions directory.
	VersionBudgetBytes int64 `json:"versionBudgetBytes"`
	// TrashRetentionDays purges deleted items after that many days; 0 keeps
	// them until the user empties the trash.
	TrashRetentionDays int `json:"trashRetentionDays"`

	// Quick-note targets: NoteFolder is a library-relative subfolder; empty
	// writes into the inbox root. NoteTemplate names a per-note file with the
	// {date}/{time}/{seq}/{title} placeholders; empty keeps the inbox append.
	// NoteClearAttachments clears dropped attachments after a note submits.
	NoteFolder           string `json:"noteFolder"`
	NoteTemplate         string `json:"noteTemplate"`
	NoteClearAttachments bool   `json:"noteClearAttachments"`
	// Author is the display name attached to new comments.
	Author string `json:"author"`
	// SpellCheck turns the English spelling checker on. It is off by
	// default: the built-in list is small and prefers missing a rare word
	// over flagging a common one.
	SpellCheck bool `json:"spellCheck"`
	// SpellLang picks the checker's language. "en" checks English words;
	// "zh" disables correction: Chinese has no segmentation here and every
	// word is skipped.
	SpellLang string `json:"spellLang"`
	// VimKeys turns the Vim key-binding state machine on for the rich text
	// and Markdown source editors.
	VimKeys bool `json:"vimKeys"`
	// VimClipboard shares the Vim yank/put register with the system
	// clipboard; off keeps Vim's register inside the app only.
	VimClipboard bool `json:"vimClipboard"`
	// ChildPages renders the incoming-link "子页面" block at the end of a
	// document and expands child pages under the sidebar tree node. It is on
	// by default; turning it off hides both without dropping the links.
	ChildPages bool `json:"childPages"`
	// Language is the interface locale code ("zh-Hans", "en", "ja", "ar").
	// The empty string follows the LANG / LC_ALL environment, then the
	// default locale. Switching it takes effect after a restart.
	Language string `json:"language"`

	// Editor behavior (Z09): autoSaveMs is the quiet delay before the
	// debounced save fires; smartPunctuation replaces -- and straight
	// quotes as they are typed in the source editors; tabWidth is the
	// source editor's indent columns; softWrap wraps long source lines;
	// pastePlainText inserts plain text in the rich editor (⌘⇧V still
	// pastes the rich clipboard); autoPair closes brackets and quotes;
	// codeWrapIndent continues the previous line's indent on Enter.
	AutoSaveMs       int  `json:"autoSaveMs"`
	SmartPunctuation bool `json:"smartPunctuation"`
	TabWidth         int  `json:"tabWidth"`
	SoftWrap         bool `json:"softWrap"`
	PastePlainText   bool `json:"pastePlainText"`
	AutoPair         bool `json:"autoPair"`
	CodeWrapIndent   bool `json:"codeWrapIndent"`

	// BodyZoom scales prose and source text by this factor, independent of
	// the font-size and page-width preferences. 1.0 is the unscaled body.
	BodyZoom float64 `json:"bodyZoom"`

	// CustomTheme names a file under <library>/.gedit/themes (without the
	// .css extension) whose custom properties patch the built-in theme. An
	// empty string means no custom theme.
	CustomTheme string `json:"customTheme"`
	// FolderLayout is the main-area folder page layout: "card" or "list"; an
	// empty value keeps the factory default (list).
	FolderLayout string `json:"folderLayout"`
	// FolderSort is the folder page sort column: "name", "modified", "size"
	// or "tags".
	FolderSort string `json:"folderSort"`
	// FolderSortDesc reverses the folder page sort order.
	FolderSortDesc bool `json:"folderSortDesc"`
	// Autostart mirrors the "launch on login" switch. The registration file
	// itself lives outside the library; this preference remembers the intent
	// so a move or reinstall can be reconciled on the next launch.
	Autostart bool `json:"autostart"`
	// RemoteImages switches whether http/https images load automatically.
	// Off, a remote image renders as a placeholder with a load action; the
	// per-block `remote` attribute overrides this default on one image.
	RemoteImages bool `json:"remoteImages"`

	// OutlineVisible shows or hides the outline pane; OutlineSide places it
	// on the "left" or "right" of the reading pane. Both survive a restart.
	OutlineVisible bool   `json:"outlineVisible"`
	OutlineSide    string `json:"outlineSide"`

	// PanelWidth, PanelReading, PanelBacklinks, PanelOutline and PanelInfoRow
	// show or hide the five property-panel blocks: page width, reading
	// settings, backlinks, outline and the document information row. A
	// hidden block is simply not drawn; the panel layout keeps its minimum
	// size and scrolls. Every block defaults to visible.
	PanelWidth     bool `json:"panelWidth"`
	PanelReading   bool `json:"panelReading"`
	PanelBacklinks bool `json:"panelBacklinks"`
	PanelOutline   bool `json:"panelOutline"`
	PanelInfoRow   bool `json:"panelInfoRow"`

	// SpellLangFrontMatter (Z06) lets a note override the checker language
	// through its front matter (spellLang / lang); off follows SpellLang.
	SpellLangFrontMatter bool `json:"spellLangFrontMatter"`

	// CJKSpacing inserts a space between CJK characters and adjacent Latin
	// letters or digits as text is normalized; AutoCalculate evaluates a
	// trailing "=" arithmetic line and replaces it with the result (Z09).
	CJKSpacing    bool `json:"cjkSpacing"`
	AutoCalculate bool `json:"autoCalculate"`

	// ParagraphGap and HeadingScale are the Z10 typography sliders; both are
	// persisted and apply under, not instead of, BodyZoom.
	ParagraphGap float64 `json:"paragraphGap"`
	HeadingScale float64 `json:"headingScale"`

	// EmojiStyle selects the A05 insertion/rendering style: native platform
	// emoji glyphs, or the plain shortcode rendered with a built-in text
	// style.
	EmojiStyle string `json:"emojiStyle"`
}

// Default returns the factory settings.
func Default() Settings {
	return Settings{
		Theme:                 DefaultTheme,
		FontSize:              DefaultFontSize,
		LineHeight:            DefaultLineHeight,
		PageWidth:             PageWidthUnlimited,
		Typewriter:            false,
		ParagraphFocus:        false,
		HighlightFollowTheme:  true,
		VersionRetention:      DefaultVersionRetention,
		VersionMinIntervalSec: 0,
		VersionBudgetBytes:    DefaultVersionBudgetBytes,
		TrashRetentionDays:    DefaultTrashDays,
		NoteClearAttachments:  DefaultNoteClearAttachments,
		SpellLang:             DefaultSpellLang,
		ChildPages:            true,
		AutoSaveMs:            DefaultAutoSaveMs,
		TabWidth:              DefaultTabWidth,
		SoftWrap:              DefaultSoftWrap,
		AutoPair:              DefaultAutoPair,
		CodeWrapIndent:        DefaultCodeIndent,
		BodyZoom:              DefaultZoom,
		RemoteImages:          true,
		OutlineVisible:        true,
		OutlineSide:           "right",
		PanelWidth:            true,
		PanelReading:          true,
		PanelBacklinks:        true,
		PanelOutline:          true,
		PanelInfoRow:          true,
		ParagraphGap:          DefaultParagraphGap,
		HeadingScale:          DefaultHeadingScale,
		EmojiStyle:            DefaultEmojiStyle,
	}
}

// Spellcheck and Vim defaults and supported language values.
const (
	DefaultSpellLang = "en"
	SpellLangEn      = "en"
	SpellLangZh      = "zh"
)

// Dir returns the per-library preferences directory.
func Dir(root string) string { return filepath.Join(root, ".gedit") }

// Path returns the settings file for a library root.
func Path(root string) string { return filepath.Join(Dir(root), "settings.json") }

// rawSettings uses pointers so a missing field can be told apart from an
// explicit zero value; each missing field keeps the default.
type rawSettings struct {
	Theme                 *string  `json:"theme"`
	FontSize              *float64 `json:"fontSize"`
	LineHeight            *float64 `json:"lineHeight"`
	PageWidth             *int     `json:"pageWidth"`
	Typewriter            *bool    `json:"typewriter"`
	ParagraphFocus        *bool    `json:"paragraphFocus"`
	UIFont                *string  `json:"uiFont"`
	BodyFont              *string  `json:"bodyFont"`
	MonoFont              *string  `json:"monoFont"`
	HighlightFollowTheme  *bool    `json:"highlightFollowTheme"`
	VersionRetention      *int     `json:"versionRetention"`
	VersionMinIntervalSec *int     `json:"versionMinIntervalSec"`
	VersionBudgetBytes    *int64   `json:"versionBudgetBytes"`
	TrashRetentionDays    *int     `json:"trashRetentionDays"`
	NoteFolder            *string  `json:"noteFolder"`
	NoteTemplate          *string  `json:"noteTemplate"`
	NoteClearAttachments  *bool    `json:"noteClearAttachments"`
	Author                *string  `json:"author"`
	SpellCheck            *bool    `json:"spellCheck"`
	SpellLang             *string  `json:"spellLang"`
	VimKeys               *bool    `json:"vimKeys"`
	VimClipboard          *bool    `json:"vimClipboard"`
	ChildPages            *bool    `json:"childPages"`
	Language              *string  `json:"language"`
	AutoSaveMs            *int     `json:"autoSaveMs"`
	SmartPunctuation      *bool    `json:"smartPunctuation"`
	TabWidth              *int     `json:"tabWidth"`
	SoftWrap              *bool    `json:"softWrap"`
	PastePlainText        *bool    `json:"pastePlainText"`
	AutoPair              *bool    `json:"autoPair"`
	CodeWrapIndent        *bool    `json:"codeWrapIndent"`
	BodyZoom              *float64 `json:"bodyZoom"`
	CustomTheme           *string  `json:"customTheme"`
	FolderLayout          *string  `json:"folderLayout"`
	FolderSort            *string  `json:"folderSort"`
	FolderSortDesc        *bool    `json:"folderSortDesc"`
	Autostart             *bool    `json:"autostart"`
	RemoteImages          *bool    `json:"remoteImages"`
	OutlineVisible        *bool    `json:"outlineVisible"`
	OutlineSide           *string  `json:"outlineSide"`
	PanelWidth            *bool    `json:"panelWidth"`
	PanelReading          *bool    `json:"panelReading"`
	PanelBacklinks        *bool    `json:"panelBacklinks"`
	PanelOutline          *bool    `json:"panelOutline"`
	PanelInfoRow          *bool    `json:"panelInfoRow"`
	SpellLangFrontMatter  *bool    `json:"spellLangFrontMatter"`
	CJKSpacing            *bool    `json:"cjkSpacing"`
	AutoCalculate         *bool    `json:"autoCalculate"`
	ParagraphGap          *float64 `json:"paragraphGap"`
	HeadingScale          *float64 `json:"headingScale"`
	EmojiStyle            *string  `json:"emojiStyle"`
}

// Load reads the settings file. A missing file, corrupt JSON, or an out of
// range value falls back to the default for that field; it never panics or
// returns an error to the caller.
func Load(root string) Settings {
	out := Default()
	data, err := os.ReadFile(Path(root))
	if err != nil {
		return out
	}
	var raw rawSettings
	if err := json.Unmarshal(data, &raw); err != nil {
		return out
	}
	if raw.Theme != nil {
		out.Theme = normalizeTheme(*raw.Theme)
	}
	if raw.FontSize != nil {
		out.FontSize = normalizeFontSize(*raw.FontSize)
	}
	if raw.LineHeight != nil {
		out.LineHeight = normalizeLineHeight(*raw.LineHeight)
	}
	if raw.PageWidth != nil {
		out.PageWidth = normalizePageWidth(*raw.PageWidth)
	}
	if raw.Typewriter != nil {
		out.Typewriter = *raw.Typewriter
	}
	if raw.ParagraphFocus != nil {
		out.ParagraphFocus = *raw.ParagraphFocus
	}
	if raw.UIFont != nil {
		out.UIFont = normalizeFont(*raw.UIFont)
	}
	if raw.BodyFont != nil {
		out.BodyFont = normalizeFont(*raw.BodyFont)
	}
	if raw.MonoFont != nil {
		out.MonoFont = normalizeFont(*raw.MonoFont)
	}
	if raw.HighlightFollowTheme != nil {
		out.HighlightFollowTheme = *raw.HighlightFollowTheme
	}
	if raw.VersionRetention != nil {
		out.VersionRetention = normalizeRetention(*raw.VersionRetention)
	}
	if raw.VersionMinIntervalSec != nil {
		out.VersionMinIntervalSec = normalizeInterval(*raw.VersionMinIntervalSec)
	}
	if raw.VersionBudgetBytes != nil {
		out.VersionBudgetBytes = normalizeBudgetBytes(*raw.VersionBudgetBytes)
	}
	if raw.TrashRetentionDays != nil {
		out.TrashRetentionDays = normalizeTrashDays(*raw.TrashRetentionDays)
	}
	if raw.NoteFolder != nil {
		out.NoteFolder = normalizeNoteFolder(*raw.NoteFolder)
	}
	if raw.NoteTemplate != nil {
		out.NoteTemplate = normalizeNoteTemplate(*raw.NoteTemplate)
	}
	if raw.NoteClearAttachments != nil {
		out.NoteClearAttachments = *raw.NoteClearAttachments
	}
	if raw.Author != nil {
		out.Author = strings.TrimSpace(*raw.Author)
	}
	if raw.SpellCheck != nil {
		out.SpellCheck = *raw.SpellCheck
	}
	if raw.SpellLang != nil {
		out.SpellLang = normalizeSpellLang(*raw.SpellLang)
	}
	if raw.VimKeys != nil {
		out.VimKeys = *raw.VimKeys
	}
	if raw.VimClipboard != nil {
		out.VimClipboard = *raw.VimClipboard
	}
	if raw.ChildPages != nil {
		out.ChildPages = *raw.ChildPages
	} else {
		out.ChildPages = true
	}
	if raw.Language != nil {
		out.Language = normalizeLanguage(*raw.Language)
	}
	if raw.AutoSaveMs != nil {
		out.AutoSaveMs = normalizeAutoSaveMs(*raw.AutoSaveMs)
	}
	if raw.SmartPunctuation != nil {
		out.SmartPunctuation = *raw.SmartPunctuation
	}
	if raw.TabWidth != nil {
		out.TabWidth = normalizeTabWidth(*raw.TabWidth)
	}
	if raw.SoftWrap != nil {
		out.SoftWrap = *raw.SoftWrap
	}
	if raw.PastePlainText != nil {
		out.PastePlainText = *raw.PastePlainText
	}
	if raw.AutoPair != nil {
		out.AutoPair = *raw.AutoPair
	}
	if raw.CodeWrapIndent != nil {
		out.CodeWrapIndent = *raw.CodeWrapIndent
	}
	if raw.BodyZoom != nil {
		out.BodyZoom = NormalizeZoom(*raw.BodyZoom)
	}
	if raw.CustomTheme != nil {
		out.CustomTheme = normalizeThemeName(*raw.CustomTheme)
	}
	if raw.FolderLayout != nil {
		out.FolderLayout = normalizeFolderLayout(*raw.FolderLayout)
	}
	if raw.FolderSort != nil {
		out.FolderSort = normalizeFolderSort(*raw.FolderSort)
	}
	if raw.FolderSortDesc != nil {
		out.FolderSortDesc = *raw.FolderSortDesc
	}
	if raw.Autostart != nil {
		out.Autostart = *raw.Autostart
	}
	if raw.RemoteImages != nil {
		out.RemoteImages = *raw.RemoteImages
	}
	if raw.OutlineVisible != nil {
		out.OutlineVisible = *raw.OutlineVisible
	}
	if raw.OutlineSide != nil {
		out.OutlineSide = normalizeOutlineSide(*raw.OutlineSide)
	} else {
		out.OutlineSide = "right"
	}
	if raw.PanelWidth != nil {
		out.PanelWidth = *raw.PanelWidth
	} else {
		out.PanelWidth = true
	}
	if raw.PanelReading != nil {
		out.PanelReading = *raw.PanelReading
	} else {
		out.PanelReading = true
	}
	if raw.PanelBacklinks != nil {
		out.PanelBacklinks = *raw.PanelBacklinks
	} else {
		out.PanelBacklinks = true
	}
	if raw.PanelOutline != nil {
		out.PanelOutline = *raw.PanelOutline
	} else {
		out.PanelOutline = true
	}
	if raw.PanelInfoRow != nil {
		out.PanelInfoRow = *raw.PanelInfoRow
	} else {
		out.PanelInfoRow = true
	}
	if raw.SpellLangFrontMatter != nil {
		out.SpellLangFrontMatter = *raw.SpellLangFrontMatter
	}
	if raw.CJKSpacing != nil {
		out.CJKSpacing = *raw.CJKSpacing
	}
	if raw.AutoCalculate != nil {
		out.AutoCalculate = *raw.AutoCalculate
	}
	if raw.ParagraphGap != nil {
		out.ParagraphGap = normalizeParagraphGap(*raw.ParagraphGap)
	}
	if raw.HeadingScale != nil {
		out.HeadingScale = normalizeHeadingScale(*raw.HeadingScale)
	}
	if raw.EmojiStyle != nil {
		out.EmojiStyle = normalizeEmojiStyle(*raw.EmojiStyle)
	}
	return out
}

// normalizeOutlineSide keeps the two supported outline positions; anything
// else falls back to the right-hand side.
func normalizeOutlineSide(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "left":
		return "left"
	default:
		return "right"
	}
}

// normalizeLanguage validates a stored locale against the supported set.
// Unknown or empty values keep the environment / default resolution.
func normalizeLanguage(v string) string {
	for _, code := range []string{"zh-Hans", "en", "ja", "ar"} {
		if strings.EqualFold(strings.TrimSpace(v), code) {
			return code
		}
	}
	return ""
}

// Save writes the settings atomically: a temporary file in the preferences
// directory is written, synced and renamed over the old file, so a crash
// mid-write cannot leave a truncated settings file. Out of range values are
// normalized first.
func (s Settings) Save(root string) error {
	clean := s.Normalize()
	data, err := json.MarshalIndent(clean, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(Dir(root), 0o755); err != nil {
		return err
	}
	return writeAtomic(Path(root), data)
}

// Normalize returns a copy with every field clamped to a valid value.
func (s Settings) Normalize() Settings {
	return Settings{
		Theme:                 normalizeTheme(s.Theme),
		FontSize:              normalizeFontSize(s.FontSize),
		LineHeight:            normalizeLineHeight(s.LineHeight),
		PageWidth:             normalizePageWidth(s.PageWidth),
		Typewriter:            s.Typewriter,
		ParagraphFocus:        s.ParagraphFocus,
		UIFont:                normalizeFont(s.UIFont),
		BodyFont:              normalizeFont(s.BodyFont),
		MonoFont:              normalizeFont(s.MonoFont),
		HighlightFollowTheme:  s.HighlightFollowTheme,
		VersionRetention:      normalizeRetention(s.VersionRetention),
		VersionMinIntervalSec: normalizeInterval(s.VersionMinIntervalSec),
		VersionBudgetBytes:    normalizeBudgetBytes(s.VersionBudgetBytes),
		TrashRetentionDays:    normalizeTrashDays(s.TrashRetentionDays),
		NoteFolder:            normalizeNoteFolder(s.NoteFolder),
		NoteTemplate:          normalizeNoteTemplate(s.NoteTemplate),
		NoteClearAttachments:  s.NoteClearAttachments,
		Author:                strings.TrimSpace(s.Author),
		SpellCheck:            s.SpellCheck,
		SpellLang:             normalizeSpellLang(s.SpellLang),
		VimKeys:               s.VimKeys,
		VimClipboard:          s.VimClipboard,
		ChildPages:            s.ChildPages,
		Language:              normalizeLanguage(s.Language),
		AutoSaveMs:            normalizeAutoSaveMs(s.AutoSaveMs),
		SmartPunctuation:      s.SmartPunctuation,
		TabWidth:              normalizeTabWidth(s.TabWidth),
		SoftWrap:              s.SoftWrap,
		PastePlainText:        s.PastePlainText,
		AutoPair:              s.AutoPair,
		CodeWrapIndent:        s.CodeWrapIndent,
		BodyZoom:              NormalizeZoom(s.BodyZoom),
		CustomTheme:           normalizeThemeName(s.CustomTheme),
		FolderLayout:          normalizeFolderLayout(s.FolderLayout),
		FolderSort:            normalizeFolderSort(s.FolderSort),
		FolderSortDesc:        s.FolderSortDesc,
		Autostart:             s.Autostart,
		RemoteImages:          s.RemoteImages,
		OutlineVisible:        s.OutlineVisible,
		OutlineSide:           normalizeOutlineSide(s.OutlineSide),
		PanelWidth:            s.PanelWidth,
		PanelReading:          s.PanelReading,
		PanelBacklinks:        s.PanelBacklinks,
		PanelOutline:          s.PanelOutline,
		PanelInfoRow:          s.PanelInfoRow,
		SpellLangFrontMatter:  s.SpellLangFrontMatter,
		CJKSpacing:            s.CJKSpacing,
		AutoCalculate:         s.AutoCalculate,
		ParagraphGap:          normalizeParagraphGap(s.ParagraphGap),
		HeadingScale:          normalizeHeadingScale(s.HeadingScale),
		EmojiStyle:            normalizeEmojiStyle(s.EmojiStyle),
	}
}

// normalizeAutoSaveMs keeps one of the four supported delays; anything else
// falls back to the 700 ms factory default.
func normalizeAutoSaveMs(v int) int {
	switch v {
	case 300, 700, 1500, 3000:
		return v
	}
	return DefaultAutoSaveMs
}

// normalizeTabWidth keeps 2, 4 or 8 columns; anything else falls back to 2.
func normalizeTabWidth(v int) int {
	switch v {
	case 2, 4, 8:
		return v
	}
	return DefaultTabWidth
}

// NormalizeZoom clamps a stored zoom to [MinZoom, MaxZoom] and rounds it to
// the 0.1 step, so an out of range or non-numeric value never escapes.
func NormalizeZoom(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return DefaultZoom
	}
	v = math.Round(v*10) / 10
	if v < MinZoom {
		return MinZoom
	}
	if v > MaxZoom {
		return MaxZoom
	}
	return v
}

// ZoomIn / ZoomOut move the zoom one 0.1 step, clamped by NormalizeZoom.
func ZoomIn(v float64) float64  { return NormalizeZoom(v + ZoomStep) }
func ZoomOut(v float64) float64 { return NormalizeZoom(v - ZoomStep) }

func normalizeSpellLang(v string) string {
	switch v {
	case SpellLangEn, SpellLangZh:
		return v
	}
	return DefaultSpellLang
}

// AuthorName resolves the comment author: the configured author, then the
// USER environment variable, then the fallback "我".
func (s Settings) AuthorName() string {
	if s.Author != "" {
		return s.Author
	}
	if u := os.Getenv("USER"); u != "" {
		return u
	}
	return "我"
}

func normalizeTheme(v string) string {
	switch v {
	case "light", "dark", "paper", "midnight", "system":
		return v
	}
	return DefaultTheme
}

// normalizeFont trims the family and rejects anything outside the curated
// common list; the empty string (follow system) always survives.
func normalizeFont(v string) string {
	v = strings.TrimSpace(v)
	if validFont(v) {
		return v
	}
	return ""
}

// NormalizedTheme returns the stored theme after normalization, so callers
// outside the package can validate a theme choice without duplicating the
// legal set.
func NormalizedTheme(v string) string { return normalizeTheme(v) }

func normalizeFontSize(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < MinFontSize || v > MaxFontSize {
		return DefaultFontSize
	}
	return v
}

func normalizeLineHeight(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < MinLineHeight || v > MaxLineHeight {
		return DefaultLineHeight
	}
	return v
}

func normalizePageWidth(v int) int {
	if validPageWidths[v] {
		return v
	}
	return PageWidthUnlimited
}

// writeAtomic writes data to path through a temporary file and rename, so
// readers never see a half-written settings file.
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".settings.json.tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// normalizeRetention clamps the snapshot count to the supported window.
func normalizeRetention(v int) int {
	if v < MinVersionRetention || v > MaxVersionRetention {
		return DefaultVersionRetention
	}
	return v
}

// normalizeInterval clamps the least gap between snapshots to an hour.
func normalizeInterval(v int) int {
	if v < 0 || v > 3600 {
		return 0
	}
	return v
}

// normalizeBudgetBytes clamps the snapshot library budget: 0 is unlimited,
// anything negative falls back to unlimited, and the upper bound keeps one
// library from exhausting the disk through history.
func normalizeBudgetBytes(v int64) int64 {
	if v < 0 {
		return DefaultVersionBudgetBytes
	}
	if v > MaxVersionBudgetBytes {
		return MaxVersionBudgetBytes
	}
	return v
}

// normalizeNoteFolder keeps a library-relative subfolder only when it cannot
// escape the root; absolute paths and ".." segments fall back to the root.
func normalizeNoteFolder(v string) string {
	v = strings.TrimSpace(filepath.ToSlash(filepath.Clean(v)))
	if v == "." || v == "" || filepath.IsAbs(v) || strings.HasPrefix(v, "../") ||
		v == ".." || strings.ContainsAny(v, `\`) {
		return ""
	}
	return v
}

// normalizeNoteTemplate trims and length-caps the note name template; the
// placeholder syntax itself is validated when a note is written.
func normalizeNoteTemplate(v string) string {
	v = strings.TrimSpace(v)
	if len([]rune(v)) > MaxNoteTemplateRunes {
		v = string([]rune(v)[:MaxNoteTemplateRunes])
	}
	return v
}

// normalizeTrashDays clamps the trash retention to the supported window.
func normalizeTrashDays(v int) int {
	if v < 0 || v > MaxTrashDays {
		return DefaultTrashDays
	}
	return v
}

var safeThemeName = regexp.MustCompile(`^[A-Za-z0-9 _.-]+$`)

// normalizeThemeName keeps a custom theme base name only when it cannot
// escape the themes directory; anything suspicious falls back to "no theme".
func normalizeThemeName(v string) string {
	v = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), ".css"))
	if v == "" || strings.Contains(v, "..") || strings.ContainsAny(v, `/\`) ||
		!safeThemeName.MatchString(v) {
		return ""
	}
	return v
}

func normalizeFolderLayout(v string) string {
	switch v {
	case "card", "list":
		return v
	}
	return ""
}

func normalizeParagraphGap(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < MinParagraphGap || v > MaxParagraphGap {
		return DefaultParagraphGap
	}
	return math.Round(v*20) / 20
}

func normalizeHeadingScale(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < MinHeadingScale || v > MaxHeadingScale {
		return DefaultHeadingScale
	}
	return math.Round(v*20) / 20
}

func normalizeEmojiStyle(v string) string {
	switch v {
	case EmojiStyleNative, EmojiStyleText:
		return v
	}
	return DefaultEmojiStyle
}

func normalizeFolderSort(v string) string {
	if v == "" {
		return ""
	}
	switch v {
	case "name", "modified", "size", "tags":
		return v
	}
	return "name"
}
