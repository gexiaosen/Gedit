package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/gexiaosen/gedit/internal/prefs"
)

// prefAccessor reads or writes one Settings field. The setters only parse the
// raw string; normalization and range clamping happen through Settings.Save.
type prefAccessor struct {
	kind string
	get  func(p prefs.Settings) any
	set  func(p *prefs.Settings, raw string) error
}

var prefOrder = []string{
	"theme", "fontSize", "lineHeight", "pageWidth", "typewriter", "paragraphFocus",
	"uiFont", "bodyFont", "monoFont", "highlightFollowTheme", "versionRetention",
	"versionMinIntervalSec", "versionBudgetBytes", "trashRetentionDays",
	"noteFolder", "noteTemplate", "noteClearAttachments",
	"author", "spellCheck", "spellLang",
	"vimKeys", "vimClipboard", "childPages", "language",
	"autoSaveMs", "smartPunctuation", "tabWidth", "softWrap", "pastePlainText",
	"autoPair", "codeWrapIndent", "bodyZoom",
	"customTheme", "folderLayout", "folderSort", "folderSortDesc", "autostart",
	"remoteImages",
	"outlineVisible", "outlineSide",
	"panelWidth", "panelReading", "panelBacklinks", "panelOutline", "panelInfoRow",
	"spellLangFrontMatter", "cjkSpacing", "autoCalculate", "paragraphGap", "headingScale",
	"emojiStyle",
}

var prefRegistry = map[string]prefAccessor{
	"theme":                 {kind: "string", get: func(p prefs.Settings) any { return p.Theme }, set: func(p *prefs.Settings, v string) error { p.Theme = v; return nil }},
	"fontSize":              {kind: "float", get: func(p prefs.Settings) any { return p.FontSize }, set: func(p *prefs.Settings, v string) error { return parseFloatPref(&p.FontSize, v) }},
	"lineHeight":            {kind: "float", get: func(p prefs.Settings) any { return p.LineHeight }, set: func(p *prefs.Settings, v string) error { return parseFloatPref(&p.LineHeight, v) }},
	"pageWidth":             {kind: "int", get: func(p prefs.Settings) any { return p.PageWidth }, set: func(p *prefs.Settings, v string) error { return parseIntPref(&p.PageWidth, v) }},
	"typewriter":            {kind: "bool", get: func(p prefs.Settings) any { return p.Typewriter }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.Typewriter, v) }},
	"paragraphFocus":        {kind: "bool", get: func(p prefs.Settings) any { return p.ParagraphFocus }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.ParagraphFocus, v) }},
	"uiFont":                {kind: "string", get: func(p prefs.Settings) any { return p.UIFont }, set: func(p *prefs.Settings, v string) error { p.UIFont = v; return nil }},
	"bodyFont":              {kind: "string", get: func(p prefs.Settings) any { return p.BodyFont }, set: func(p *prefs.Settings, v string) error { p.BodyFont = v; return nil }},
	"monoFont":              {kind: "string", get: func(p prefs.Settings) any { return p.MonoFont }, set: func(p *prefs.Settings, v string) error { p.MonoFont = v; return nil }},
	"highlightFollowTheme":  {kind: "bool", get: func(p prefs.Settings) any { return p.HighlightFollowTheme }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.HighlightFollowTheme, v) }},
	"versionRetention":      {kind: "int", get: func(p prefs.Settings) any { return p.VersionRetention }, set: func(p *prefs.Settings, v string) error { return parseIntPref(&p.VersionRetention, v) }},
	"versionMinIntervalSec": {kind: "int", get: func(p prefs.Settings) any { return p.VersionMinIntervalSec }, set: func(p *prefs.Settings, v string) error { return parseIntPref(&p.VersionMinIntervalSec, v) }},
	"versionBudgetBytes":    {kind: "int64", get: func(p prefs.Settings) any { return p.VersionBudgetBytes }, set: func(p *prefs.Settings, v string) error { return parseInt64Pref(&p.VersionBudgetBytes, v) }},
	"trashRetentionDays":    {kind: "int", get: func(p prefs.Settings) any { return p.TrashRetentionDays }, set: func(p *prefs.Settings, v string) error { return parseIntPref(&p.TrashRetentionDays, v) }},
	"noteFolder":            {kind: "string", get: func(p prefs.Settings) any { return p.NoteFolder }, set: func(p *prefs.Settings, v string) error { p.NoteFolder = v; return nil }},
	"noteTemplate":          {kind: "string", get: func(p prefs.Settings) any { return p.NoteTemplate }, set: func(p *prefs.Settings, v string) error { p.NoteTemplate = v; return nil }},
	"noteClearAttachments":  {kind: "bool", get: func(p prefs.Settings) any { return p.NoteClearAttachments }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.NoteClearAttachments, v) }},
	"author":                {kind: "string", get: func(p prefs.Settings) any { return p.Author }, set: func(p *prefs.Settings, v string) error { p.Author = v; return nil }},
	"spellCheck":            {kind: "bool", get: func(p prefs.Settings) any { return p.SpellCheck }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.SpellCheck, v) }},
	"spellLang":             {kind: "string", get: func(p prefs.Settings) any { return p.SpellLang }, set: func(p *prefs.Settings, v string) error { p.SpellLang = v; return nil }},
	"vimKeys":               {kind: "bool", get: func(p prefs.Settings) any { return p.VimKeys }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.VimKeys, v) }},
	"vimClipboard":          {kind: "bool", get: func(p prefs.Settings) any { return p.VimClipboard }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.VimClipboard, v) }},
	"childPages":            {kind: "bool", get: func(p prefs.Settings) any { return p.ChildPages }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.ChildPages, v) }},
	"language":              {kind: "string", get: func(p prefs.Settings) any { return p.Language }, set: func(p *prefs.Settings, v string) error { p.Language = v; return nil }},
	"autoSaveMs":            {kind: "int", get: func(p prefs.Settings) any { return p.AutoSaveMs }, set: func(p *prefs.Settings, v string) error { return parseIntPref(&p.AutoSaveMs, v) }},
	"smartPunctuation":      {kind: "bool", get: func(p prefs.Settings) any { return p.SmartPunctuation }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.SmartPunctuation, v) }},
	"tabWidth":              {kind: "int", get: func(p prefs.Settings) any { return p.TabWidth }, set: func(p *prefs.Settings, v string) error { return parseIntPref(&p.TabWidth, v) }},
	"softWrap":              {kind: "bool", get: func(p prefs.Settings) any { return p.SoftWrap }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.SoftWrap, v) }},
	"pastePlainText":        {kind: "bool", get: func(p prefs.Settings) any { return p.PastePlainText }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.PastePlainText, v) }},
	"autoPair":              {kind: "bool", get: func(p prefs.Settings) any { return p.AutoPair }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.AutoPair, v) }},
	"codeWrapIndent":        {kind: "bool", get: func(p prefs.Settings) any { return p.CodeWrapIndent }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.CodeWrapIndent, v) }},
	"bodyZoom":              {kind: "float", get: func(p prefs.Settings) any { return p.BodyZoom }, set: func(p *prefs.Settings, v string) error { return parseFloatPref(&p.BodyZoom, v) }},
	"customTheme":           {kind: "string", get: func(p prefs.Settings) any { return p.CustomTheme }, set: func(p *prefs.Settings, v string) error { p.CustomTheme = v; return nil }},
	"folderLayout":          {kind: "string", get: func(p prefs.Settings) any { return p.FolderLayout }, set: func(p *prefs.Settings, v string) error { p.FolderLayout = v; return nil }},
	"folderSort":            {kind: "string", get: func(p prefs.Settings) any { return p.FolderSort }, set: func(p *prefs.Settings, v string) error { p.FolderSort = v; return nil }},
	"folderSortDesc":        {kind: "bool", get: func(p prefs.Settings) any { return p.FolderSortDesc }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.FolderSortDesc, v) }},
	"autostart":             {kind: "bool", get: func(p prefs.Settings) any { return p.Autostart }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.Autostart, v) }},
	"remoteImages":          {kind: "bool", get: func(p prefs.Settings) any { return p.RemoteImages }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.RemoteImages, v) }},
	"outlineVisible":        {kind: "bool", get: func(p prefs.Settings) any { return p.OutlineVisible }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.OutlineVisible, v) }},
	"outlineSide":           {kind: "string", get: func(p prefs.Settings) any { return p.OutlineSide }, set: func(p *prefs.Settings, v string) error { p.OutlineSide = v; return nil }},
	"panelWidth":            {kind: "bool", get: func(p prefs.Settings) any { return p.PanelWidth }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.PanelWidth, v) }},
	"panelReading":          {kind: "bool", get: func(p prefs.Settings) any { return p.PanelReading }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.PanelReading, v) }},
	"panelBacklinks":        {kind: "bool", get: func(p prefs.Settings) any { return p.PanelBacklinks }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.PanelBacklinks, v) }},
	"panelOutline":          {kind: "bool", get: func(p prefs.Settings) any { return p.PanelOutline }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.PanelOutline, v) }},
	"panelInfoRow":          {kind: "bool", get: func(p prefs.Settings) any { return p.PanelInfoRow }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.PanelInfoRow, v) }},
	"spellLangFrontMatter":  {kind: "bool", get: func(p prefs.Settings) any { return p.SpellLangFrontMatter }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.SpellLangFrontMatter, v) }},
	"cjkSpacing":            {kind: "bool", get: func(p prefs.Settings) any { return p.CJKSpacing }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.CJKSpacing, v) }},
	"autoCalculate":         {kind: "bool", get: func(p prefs.Settings) any { return p.AutoCalculate }, set: func(p *prefs.Settings, v string) error { return parseBoolPref(&p.AutoCalculate, v) }},
	"paragraphGap":          {kind: "float", get: func(p prefs.Settings) any { return p.ParagraphGap }, set: func(p *prefs.Settings, v string) error { return parseFloatPref(&p.ParagraphGap, v) }},
	"headingScale":          {kind: "float", get: func(p prefs.Settings) any { return p.HeadingScale }, set: func(p *prefs.Settings, v string) error { return parseFloatPref(&p.HeadingScale, v) }},
	"emojiStyle":            {kind: "string", get: func(p prefs.Settings) any { return p.EmojiStyle }, set: func(p *prefs.Settings, v string) error { p.EmojiStyle = v; return nil }},
}

func (c *cli) cmdPrefs(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.prefs"))
		return exitOK
	}
	if len(argv) == 0 {
		return c.prefsDump()
	}
	sub, rest := argv[0], argv[1:]
	switch sub {
	case "get":
		if len(rest) != 1 {
			return c.failUsage("prefs get 需要一个键名")
		}
		acc, ok := prefRegistry[rest[0]]
		if !ok {
			return c.failUsage("未知偏好键: %s", rest[0])
		}
		p := prefs.Load(c.root)
		value := acc.get(p)
		if c.json {
			c.emit(map[string]any{rest[0]: value})
		} else {
			fmt.Fprintf(c.stdout, "%s\t%v\n", rest[0], value)
		}
		return exitOK
	case "set":
		if len(rest) != 2 {
			return c.failUsage("prefs set 需要 <键名> 和 <值>")
		}
		acc, ok := prefRegistry[rest[0]]
		if !ok {
			return c.failUsage("未知偏好键: %s", rest[0])
		}
		p := prefs.Load(c.root)
		if err := acc.set(&p, rest[1]); err != nil {
			return c.failUsage("解析 %s 失败: %v", rest[0], err)
		}
		p = p.Normalize()
		if err := p.Save(c.root); err != nil {
			return c.failBusiness("保存偏好失败: %v", err)
		}
		if c.json {
			c.emit(map[string]any{rest[0]: acc.get(p)})
		} else {
			fmt.Fprintf(c.stdout, "%s\t%v\n", rest[0], acc.get(p))
		}
		return exitOK
	default:
		return c.failUsage("未知 prefs 子命令: %q（get / set 或无参数列出全部）", sub)
	}
}

func (c *cli) prefsDump() int {
	p := prefs.Load(c.root)
	out := map[string]any{}
	for _, k := range prefOrder {
		out[k] = prefRegistry[k].get(p)
	}
	if c.json {
		c.emit(out)
		return exitOK
	}
	keys := append([]string(nil), prefOrder...)
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(c.stdout, "%s\t%v\n", k, out[k])
	}
	return exitOK
}

func parseIntPref(dst *int, raw string) error {
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return err
	}
	*dst = v
	return nil
}

func parseInt64Pref(dst *int64, raw string) error {
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return err
	}
	*dst = v
	return nil
}

func parseFloatPref(dst *float64, raw string) error {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return err
	}
	*dst = v
	return nil
}

func parseBoolPref(dst *bool, raw string) error {
	v, err := strconv.ParseBool(strings.ToLower(strings.TrimSpace(raw)))
	if err != nil {
		return err
	}
	*dst = v
	return nil
}
