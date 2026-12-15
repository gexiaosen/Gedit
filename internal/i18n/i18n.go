// Package i18n is Gedit's minimal, dependency-free internationalization
// layer: locale tables embedded as JSON, placeholder substitution, plural
// category selection, fallback to the default locale, RTL detection and
// locale-aware date / number formatting.
//
// It deliberately does not import MyGo or any third-party i18n library.
// The supported interface languages are fixed in Supported; new ones are
// added by dropping another JSON file into locales/ and listing it here.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// DefaultLocale is the interface language when nothing else applies. The
// owner is a Chinese speaker, so Simplified Chinese stays the baseline:
// every other locale falls back to it when a key is missing.
const DefaultLocale = "zh-Hans"

// Locale descriptions, in the order the language picker shows them.
type Locale struct {
	Code string
	// NativeName is the language's own display name, never translated.
	NativeName string
	RTL        bool
}

// Supported lists the shipped interface languages.
var Supported = []Locale{
	{Code: "zh-Hans", NativeName: "简体中文", RTL: false},
	{Code: "en", NativeName: "English", RTL: false},
	{Code: "ja", NativeName: "日本語", RTL: false},
	{Code: "ar", NativeName: "العربية", RTL: true},
}

//go:embed locales/*.json
var localeFS embed.FS

var (
	tablesMu sync.RWMutex
	tables   = map[string]map[string]string{}
	// missing records locale/key pairs looked up but not found, so a dev
	// build can print a coverage report once. It never reaches the UI.
	missing   = map[string]map[string]bool{}
	missingMu sync.Mutex
	activeMu  sync.RWMutex
	active    = DefaultLocale
)

func init() {
	for _, loc := range Supported {
		data, err := localeFS.ReadFile("locales/" + loc.Code + ".json")
		if err != nil {
			log.Printf("i18n: embedded locale %s unreadable: %v", loc.Code, err)
			continue
		}
		var table map[string]string
		if err := json.Unmarshal(data, &table); err != nil {
			log.Printf("i18n: locale %s JSON invalid: %v", loc.Code, err)
			continue
		}
		tables[loc.Code] = table
	}
}

// localeInfo returns the Supported entry for code, if any.
func localeInfo(code string) (Locale, bool) {
	for _, loc := range Supported {
		if loc.Code == code {
			return loc, true
		}
	}
	return Locale{}, false
}

// Normalize maps a user-, environment- or settings-supplied locale tag to
// one of the supported codes. It accepts aliases and territory suffixes
// (zh_CN, en-US, ar, ...); an unknown or empty tag returns "" so callers
// can apply their own fallback.
func Normalize(tag string) string {
	t := strings.ToLower(strings.TrimSpace(tag))
	if t == "" {
		return ""
	}
	// Strip encoding and modifier: en_US.UTF-8@latin → en_US.
	if i := strings.IndexAny(t, ".@"); i >= 0 {
		t = t[:i]
	}
	t = strings.ReplaceAll(t, "_", "-")
	parts := strings.Split(t, "-")
	lang := parts[0]
	switch lang {
	case "zh", "zh-hans":
		return "zh-Hans"
	case "en":
		return "en"
	case "ja":
		return "ja"
	case "ar":
		return "ar"
	}
	// A full code match, e.g. zh-hans itself.
	for _, loc := range Supported {
		if strings.ToLower(loc.Code) == t {
			return loc.Code
		}
	}
	return ""
}

// Resolve picks the active locale by precedence: an explicit --lang flag,
// the persisted setting, the LANG / LC_ALL environment, then DefaultLocale.
// getenv may be nil (os.Getenv is used then).
func Resolve(flag, pref string, getenv func(string) string) string {
	if code := Normalize(flag); code != "" {
		return code
	}
	if code := Normalize(pref); code != "" {
		return code
	}
	if getenv == nil {
		getenv = os.Getenv
	}
	if v := getenv("LC_ALL"); v != "" && v != "C" && v != "POSIX" {
		if code := Normalize(v); code != "" {
			return code
		}
	}
	if v := getenv("LANG"); v != "" && v != "C" && v != "POSIX" {
		if code := Normalize(v); code != "" {
			return code
		}
	}
	return DefaultLocale
}

// ResolveEnv resolves like Resolve, reading LANG / LC_ALL from the process
// environment. Inside a test binary the environment is ignored so the
// built-in default locale stays hermetic; Resolve with an injected getter
// covers the environment precedence in unit tests.
func ResolveEnv(flag, pref string) string {
	getenv := os.Getenv
	if testing.Testing() {
		getenv = func(string) string { return "" }
	}
	return Resolve(flag, pref, getenv)
}

// SetActive fixes the process-wide interface locale. An empty or invalid
// argument keeps the current locale (or the default on first call).
func SetActive(locale string) {
	code := Normalize(locale)
	if code == "" {
		code = DefaultLocale
	}
	activeMu.Lock()
	active = code
	activeMu.Unlock()
}

// Active returns the process-wide interface locale code.
func Active() string {
	activeMu.RLock()
	defer activeMu.RUnlock()
	return active
}

// IsRTL reports whether the locale reads right to left.
func IsRTL(locale string) bool {
	if loc, ok := localeInfo(Normalize(locale)); ok {
		return loc.RTL
	}
	return false
}

// Dir returns "rtl" or "ltr" for the locale, for callers that do not import
// the MyGo package.
func Dir(locale string) string {
	if IsRTL(locale) {
		return "rtl"
	}
	return "ltr"
}

// strict reports whether missing-key diagnostics are enabled: a dev build
// (-tags dev) or GEDIT_I18N_STRICT=1. Production builds never surface a key
// or a "missing translation" placeholder in the UI.
func strict() bool {
	if os.Getenv("GEDIT_I18N_STRICT") == "1" {
		return true
	}
	return buildStrict
}

// lookup returns the translated text for locale/key and whether it was
// found in that locale's own table.
func lookup(locale, key string) (string, bool) {
	tablesMu.RLock()
	defer tablesMu.RUnlock()
	table, ok := tables[locale]
	if !ok {
		return "", false
	}
	text, ok := table[key]
	return text, ok
}

func recordMissing(locale, key string) {
	if !strict() {
		return
	}
	missingMu.Lock()
	defer missingMu.Unlock()
	if missing[locale] == nil {
		missing[locale] = map[string]bool{}
	}
	if !missing[locale][key] {
		missing[locale][key] = true
		log.Printf("i18n: missing %q in locale %s", key, locale)
	}
}

// MissingKeys returns the locale/key pairs looked up but absent since
// startup, sorted for a stable report. Empty unless strict mode is on.
func MissingKeys() map[string][]string {
	missingMu.Lock()
	defer missingMu.Unlock()
	out := map[string][]string{}
	for loc, keys := range missing {
		list := make([]string, 0, len(keys))
		for k := range keys {
			list = append(list, k)
		}
		sort.Strings(list)
		out[loc] = list
	}
	return out
}

// translate resolves key against locale, falling back to DefaultLocale.
// It returns the text and the locale that actually supplied it.
func translate(locale, key string) (string, string) {
	if text, ok := lookup(locale, key); ok {
		return text, locale
	}
	recordMissing(locale, key)
	if locale != DefaultLocale {
		if text, ok := lookup(DefaultLocale, key); ok {
			return text, DefaultLocale
		}
	}
	recordMissing(DefaultLocale, key)
	// Unknown key: never leak the dotted key into the UI. Return an empty
	// string so the widget falls back to its structural defaults.
	return "", locale
}

var placeholderRe = regexp.MustCompile(`\{\{\s*\.\s*([A-Za-z0-9_]+)\s*\}\}`)

// substitute replaces {{.Name}} placeholders using args. Missing values
// stay as an empty placeholder rather than the literal template.
func substitute(text string, args map[string]any) string {
	if text == "" {
		return ""
	}
	return placeholderRe.ReplaceAllStringFunc(text, func(match string) string {
		name := placeholderRe.FindStringSubmatch(match)[1]
		value, ok := args[name]
		if !ok {
			return ""
		}
		switch v := value.(type) {
		case nil:
			return ""
		case string:
			return v
		case int:
			return FormatNumber(int64(v), Active())
		case int64:
			return FormatNumber(v, Active())
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64)
		default:
			return fmt.Sprint(v)
		}
	})
}

// T returns the localized text for key in the active locale, with
// placeholders filled from args. A missing key falls back to zh-Hans; an
// unknown key renders as an empty string, never as the key itself.
func T(key string, args ...map[string]any) string {
	locale := Active()
	text, _ := translate(locale, key)
	if len(args) > 0 {
		text = substitute(text, args[0])
	}
	return text
}

// In returns a T bound to an explicit locale, used by CLI and tests that
// resolve the locale without installing it process-wide.
func In(locale, key string, args ...map[string]any) string {
	code := Normalize(locale)
	if code == "" {
		code = DefaultLocale
	}
	text, _ := translate(code, key)
	if len(args) > 0 {
		text = substitute(text, args[0])
	}
	return text
}

// pluralCategory follows the simplified CLDR rules Gedit needs: English
// distinguishes one / other; Chinese and Japanese always take other;
// Arabic keeps zero / one / two / few / many / other, since its plural
// wording changes across counts.
func pluralCategory(locale string, n int64) string {
	switch Normalize(locale) {
	case "en":
		if n == 1 {
			return "one"
		}
		return "other"
	case "ar":
		switch {
		case n == 0:
			return "zero"
		case n == 1:
			return "one"
		case n == 2:
			return "two"
		case n >= 3 && n <= 10:
			return "few"
		case n >= 11 && n <= 99:
			return "many"
		default:
			return "other"
		}
	default: // zh-Hans, ja and anything unknown
		return "other"
	}
}

// N returns the plural-aware localized text for key. The table stores
// forms as sibling keys key + "#" + category (e.g. "docs.count#one"),
// falling back to key + "#other", then the plain key. count selects the
// category; args fill placeholders.
func N(key string, count int64, args ...map[string]any) string {
	locale := Active()
	return pluralIn(locale, key, count, args...)
}

// pluralIn is N bound to an explicit locale.
func pluralIn(locale, key string, count int64, args ...map[string]any) string {
	code := Normalize(locale)
	if code == "" {
		code = DefaultLocale
	}
	cat := pluralCategory(code, count)
	for _, candidate := range []string{key + "#" + cat, key + "#other", key} {
		if text, ok := lookup(code, candidate); ok {
			if len(args) > 0 {
				text = substitute(text, args[0])
			}
			return text
		}
	}
	// Fall back to the default locale's forms the same way T does.
	for _, candidate := range []string{key + "#" + cat, key + "#other", key} {
		if text, ok := lookup(DefaultLocale, candidate); ok {
			recordMissing(code, candidate)
			if len(args) > 0 {
				text = substitute(text, args[0])
			}
			return text
		}
	}
	recordMissing(code, key)
	return ""
}

// FormatDate renders a calendar date for the locale. Arabic keeps Western
// (Latin-ASCII) digits by default: Eastern-Arabic numerals are easy to
// confuse with Arabic punctuation and are offered only explicitly through
// FormatNumberDigits.
func FormatDate(t time.Time, locale string) string {
	t = t.Local()
	switch Normalize(locale) {
	case "en":
		return t.Format("Jan 2, 2006")
	case "ja":
		return t.Format("2006年1月2日")
	case "ar":
		// Numeric, Latin digits, no month-name font dependency.
		return t.Format("2006/01/02")
	default: // zh-Hans
		return t.Format("2006年1月2日")
	}
}

// FormatDateTime renders a date and time for the locale.
func FormatDateTime(t time.Time, locale string) string {
	t = t.Local()
	switch Normalize(locale) {
	case "en":
		return t.Format("Jan 2, 2006 15:04")
	case "ja":
		return t.Format("2006年1月2日 15:04")
	case "ar":
		return t.Format("2006/01/02 15:04")
	default:
		return t.Format("2006年1月2日 15:04")
	}
}

// FormatNumber groups an integer with the locale's grouping separator.
// Every shipped locale keeps Latin (Western) digits by default:
// Eastern-Arabic numerals are easy to confuse with Arabic punctuation in a
// mixed Arabic / Latin UI, and are available only through
// FormatNumberDigits when a caller opts in.
func FormatNumber(n int64, locale string) string {
	return FormatNumberDigits(n, locale, false)
}

// FormatNumberDigits groups n like FormatNumber; useArabicIndic switches
// the digits to Eastern-Arabic (Arabic-Indic) script for Arabic output.
func FormatNumberDigits(n int64, locale string, useArabicIndic bool) string {
	negative := n < 0
	if negative {
		n = -n
	}
	digits := strconv.FormatInt(n, 10)
	var b strings.Builder
	pre := len(digits) % 3
	if pre > 0 {
		b.WriteString(digits[:pre])
	}
	for i := pre; i < len(digits); i += 3 {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(digits[i : i+3])
	}
	out := b.String()
	if useArabicIndic && Normalize(locale) == "ar" {
		out = ToArabicIndicDigits(out)
	}
	if negative {
		out = "-" + out
	}
	return out
}

// arabicIndic maps Latin digits to Eastern-Arabic (Arabic-Indic) digits.
var arabicIndic = []rune("٠١٢٣٤٥٦٧٨٩")

// ToArabicIndicDigits converts the ASCII digits in s to Eastern-Arabic
// digits; other characters pass through unchanged.
func ToArabicIndicDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(arabicIndic[r-'0'])
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// CountKeys returns the number of keys per shipped locale, for the
// coverage report in docs/I18N.md.
func CountKeys() map[string]int {
	tablesMu.RLock()
	defer tablesMu.RUnlock()
	out := map[string]int{}
	for _, loc := range Supported {
		out[loc.Code] = len(tables[loc.Code])
	}
	return out
}
