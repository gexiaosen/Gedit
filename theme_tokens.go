package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// tokenPalette groups the syntax colors of one theme. The seven roles the
// panel and tests treat as primary are keyword, type, function, number,
// string, comment and punctuation; the rest refine the default scheme and
// may stay empty to inherit the editor default for that kind.
type tokenPalette struct {
	Keyword     string
	Type        string
	Function    string
	Number      string
	String      string
	Comment     string
	Punctuation string

	Operator  string
	Constant  string
	Property  string
	Attribute string
	Escape    string
	Regexp    string
	Tag       string
	Meta      string
	Heading   string
	Link      string
	Code      string
	Inserted  string
	Deleted   string
	Invalid   string
}

// tokenPalettes pairs each built-in theme with its code token colors. The
// light and dark entries track the neutral GitHub schemes the editor used
// before; paper and midnight are tuned to their warm and cool surfaces so
// code stays in the same color world as the chrome and prose.
var tokenPalettes = map[string]tokenPalette{
	themeLight: {
		Keyword: "#cf222e", Type: "#953800", Function: "#8250df", Number: "#0550ae",
		String: "#0a3069", Comment: "#6e7781", Punctuation: "#57606a",
		Operator: "#cf222e", Constant: "#0550ae", Property: "#0550ae", Attribute: "#0550ae",
		Escape: "#0550ae", Regexp: "#116329", Tag: "#116329", Meta: "#8250df",
		Heading: "#0550ae", Link: "#0a3069", Code: "#0a3069", Inserted: "#116329",
		Deleted: "#82071e", Invalid: "#d1242f",
	},
	themeDark: {
		Keyword: "#ff7b72", Type: "#ffa657", Function: "#d2a8ff", Number: "#79c0ff",
		String: "#a5d6ff", Comment: "#8b949e", Punctuation: "#8b949e",
		Operator: "#ff7b72", Constant: "#79c0ff", Property: "#79c0ff", Attribute: "#79c0ff",
		Escape: "#79c0ff", Regexp: "#7ee787", Tag: "#7ee787", Meta: "#d2a8ff",
		Heading: "#79c0ff", Link: "#a5d6ff", Code: "#a5d6ff", Inserted: "#7ee787",
		Deleted: "#ffa198", Invalid: "#f85149",
	},
	themePaper: {
		Keyword: "#a63a2e", Type: "#8a6d1d", Function: "#6b5196", Number: "#9a5a1c",
		String: "#2f6b4f", Comment: "#8c8073", Punctuation: "#6f6457",
		Operator: "#a63a2e", Constant: "#9a5a1c", Property: "#9a5a1c", Attribute: "#9a5a1c",
		Escape: "#9a5a1c", Regexp: "#2f6b4f", Tag: "#2f6b4f", Meta: "#6b5196",
		Heading: "#6f5a2e", Link: "#2f6b4f", Code: "#2f6b4f", Inserted: "#2f6b4f",
		Deleted: "#a63a2e", Invalid: "#b3372f",
	},
	themeMidnight: {
		Keyword: "#82c8e6", Type: "#e8b478", Function: "#b49be0", Number: "#7fb8d8",
		String: "#9ecf9a", Comment: "#6b7a8d", Punctuation: "#8fa3b8",
		Operator: "#82c8e6", Constant: "#7fb8d8", Property: "#7fb8d8", Attribute: "#7fb8d8",
		Escape: "#7fb8d8", Regexp: "#9ecf9a", Tag: "#9ecf9a", Meta: "#b49be0",
		Heading: "#7fb8d8", Link: "#9ecf9a", Code: "#9ecf9a", Inserted: "#9ecf9a",
		Deleted: "#e08a8a", Invalid: "#e06c75",
	},
}

// neutralTokenPalette is the fixed scheme used when "highlight follows
// theme" is off: one light-friendly set regardless of the window appearance.
var neutralTokenPalette = tokenPalettes[themeLight]

// codeTheme builds the editor code theme for the active window theme. It
// starts from the editor default (background, gutter, selection, caret and
// diagnostics stay theme-aware) and overrides the token colors with the
// palette paired to key, or with the neutral scheme when follow is false.
func codeTheme(t *ui.Theme, key string, follow bool) *editor.Theme {
	ct := editor.DefaultTheme(t)
	pal, ok := tokenPalettes[key]
	if !ok {
		pal = tokenPalettes[themeLight]
	}
	if !follow {
		pal = neutralTokenPalette
	}
	applyTokenPalette(ct, pal)
	return ct
}

// applyTokenPalette writes the palette's non-empty colors onto the editor
// theme; an empty color leaves the editor default in place.
func applyTokenPalette(ct *editor.Theme, pal tokenPalette) {
	set := func(k editor.TokenKind, hex string) {
		if hex != "" {
			ct.Tokens[k].Color = ui.Hex(hex)
		}
	}
	set(editor.TokenKeyword, pal.Keyword)
	set(editor.TokenType, pal.Type)
	set(editor.TokenFunction, pal.Function)
	set(editor.TokenNumber, pal.Number)
	set(editor.TokenString, pal.String)
	set(editor.TokenComment, pal.Comment)
	set(editor.TokenPunctuation, pal.Punctuation)
	set(editor.TokenOperator, pal.Operator)
	set(editor.TokenConstant, pal.Constant)
	set(editor.TokenProperty, pal.Property)
	set(editor.TokenAttribute, pal.Attribute)
	set(editor.TokenEscape, pal.Escape)
	set(editor.TokenRegexp, pal.Regexp)
	set(editor.TokenTag, pal.Tag)
	set(editor.TokenMeta, pal.Meta)
	set(editor.TokenHeading, pal.Heading)
	set(editor.TokenLink, pal.Link)
	set(editor.TokenCode, pal.Code)
	set(editor.TokenInserted, pal.Inserted)
	set(editor.TokenDeleted, pal.Deleted)
	set(editor.TokenInvalid, pal.Invalid)
}
