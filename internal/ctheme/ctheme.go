// Package ctheme parses Gedit custom CSS themes. A theme file only carries
// CSS custom properties on :root (or anywhere in the file): selectors,
// layout rules and scripts are ignored by design, so a theme can patch the
// built-in light / dark / paper / midnight palette without introducing a web
// renderer.
package ctheme

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Color is an RGBA color parsed from a theme variable. The zero value is
// not a valid color; callers check the pointer on Theme before reading it.
type Color struct {
	R, G, B, A uint8
}

// Theme is the validated subset of custom properties a CSS file may carry.
// Every field is optional: a nil color or number, or an empty font, means
// "keep the built-in theme's value". Warnings lists the variables that were
// present but could not be parsed; unknown variables are ignored silently.
type Theme struct {
	BG        *Color
	Paper     *Color
	Text      *Color
	Muted     *Color
	Accent    *Color
	CodeBG    *Color
	Radius    *float32
	UIFont    string
	MonoFont  string
	BodyScale *float64

	// Warnings holds human-readable reasons a known variable was rejected,
	// e.g. an unparseable color. It never includes unknown variables.
	Warnings []string
}

// Variable names recognized by the parser.
const (
	VarBG        = "bg"
	VarPaper     = "paper"
	VarText      = "text"
	VarMuted     = "muted"
	VarAccent    = "accent"
	VarCodeBG    = "code-bg"
	VarRadius    = "radius"
	VarUIFont    = "ui-font"
	VarMonoFont  = "mono-font"
	VarBodyScale = "body-scale"
)

// ErrNotFound means the theme file does not exist; the caller falls back to
// the built-in theme and shows a one-line status warning.
var ErrNotFound = errors.New("theme not found")

var commentRe = regexp.MustCompile(`(?s)/\*.*?\*/`)
var declRe = regexp.MustCompile(`--([A-Za-z0-9][A-Za-z0-9-]*)\s*:\s*([^;]*?)(?:;|$)`)

// namedColors covers the common CSS color names; anything outside this set
// is rejected rather than guessed.
var namedColors = map[string]Color{
	"black":   {0, 0, 0, 255},
	"white":   {255, 255, 255, 255},
	"gray":    {128, 128, 128, 255},
	"grey":    {128, 128, 128, 255},
	"silver":  {192, 192, 192, 255},
	"red":     {255, 0, 0, 255},
	"green":   {0, 128, 0, 255},
	"blue":    {0, 0, 255, 255},
	"yellow":  {255, 255, 0, 255},
	"orange":  {255, 165, 0, 255},
	"purple":  {128, 0, 128, 255},
	"pink":    {255, 192, 203, 255},
	"brown":   {165, 42, 42, 255},
	"cyan":    {0, 255, 255, 255},
	"magenta": {255, 0, 255, 255},
	"lime":    {0, 255, 0, 255},
	"olive":   {128, 128, 0, 255},
	"maroon":  {128, 0, 0, 255},
	"navy":    {0, 0, 128, 255},
	"teal":    {0, 128, 128, 255},
	"gold":    {255, 215, 0, 255},
	"violet":  {238, 130, 238, 255},
}

var rgbRe = regexp.MustCompile(`(?i)^rgba?\(\s*([^,]+)\s*,\s*([^,]+)\s*,\s*([^,]+)\s*(?:,\s*([^)]+)\s*)?\)$`)

// Parse reads the custom properties of a CSS theme body. It always returns
// a usable Theme: an unreadable value keeps the previous (or built-in)
// setting and lands in Warnings; an unknown variable is ignored.
func Parse(input string) *Theme {
	t := &Theme{}
	clean := commentRe.ReplaceAllString(input, "")
	for _, m := range declRe.FindAllStringSubmatch(clean, -1) {
		name := strings.ToLower(strings.TrimSpace(m[1]))
		value := strings.TrimSpace(m[2])
		t.set(name, value)
	}
	return t
}

func (t *Theme) set(name, value string) {
	switch name {
	case VarBG, VarPaper, VarText, VarMuted, VarAccent, VarCodeBG:
		c, ok := ParseColor(value)
		if !ok {
			t.warn(name, value)
			return
		}
		switch name {
		case VarBG:
			t.BG = &c
		case VarPaper:
			t.Paper = &c
		case VarText:
			t.Text = &c
		case VarMuted:
			t.Muted = &c
		case VarAccent:
			t.Accent = &c
		case VarCodeBG:
			t.CodeBG = &c
		}
	case VarRadius:
		n, ok := parseNumber(value)
		if !ok {
			t.warn(name, value)
			return
		}
		r := float32(n)
		t.Radius = &r
	case VarUIFont:
		f := parseFont(value)
		if f == "" {
			t.warn(name, value)
			return
		}
		t.UIFont = f
	case VarMonoFont:
		f := parseFont(value)
		if f == "" {
			t.warn(name, value)
			return
		}
		t.MonoFont = f
	case VarBodyScale:
		n, ok := parseNumber(value)
		if !ok || n <= 0 || n > 3 {
			t.warn(name, value)
			return
		}
		t.BodyScale = &n
	default:
		// Unknown custom property: ignored, no warning.
	}
}

func (t *Theme) warn(name, value string) {
	t.Warnings = append(t.Warnings, fmt.Sprintf("--%s: 无法解析 %q", name, value))
}

// ParseColor parses #rgb, #rrggbb, #rrggbbaa, rgb()/rgba() and the common
// named colors. The second result reports whether the value was valid.
func ParseColor(value string) (Color, bool) {
	v := strings.TrimSpace(strings.ToLower(value))
	if v == "" {
		return Color{}, false
	}
	if c, ok := namedColors[v]; ok {
		return c, true
	}
	if strings.HasPrefix(v, "#") {
		hex := v[1:]
		switch len(hex) {
		case 3:
			hex = string(hex[0]) + string(hex[0]) + string(hex[1]) + string(hex[1]) + string(hex[2]) + string(hex[2])
		case 4:
			hex = string(hex[0]) + string(hex[0]) + string(hex[1]) + string(hex[1]) + string(hex[2]) + string(hex[2]) +
				string(hex[3]) + string(hex[3])
		}
		if len(hex) != 6 && len(hex) != 8 {
			return Color{}, false
		}
		c := Color{
			R: hexByte(hex[0:2]),
			G: hexByte(hex[2:4]),
			B: hexByte(hex[4:6]),
			A: 255,
		}
		if len(hex) == 8 {
			c.A = hexByte(hex[6:8])
		}
		return c, true
	}
	m := rgbRe.FindStringSubmatch(v)
	if m == nil {
		return Color{}, false
	}
	r, ok1 := channel(m[1])
	g, ok2 := channel(m[2])
	b, ok3 := channel(m[3])
	a := uint8(255)
	if ok4 := m[4]; ok4 != "" {
		alpha, ok := channelAlpha(ok4)
		if !ok {
			return Color{}, false
		}
		a = alpha
	}
	if !ok1 || !ok2 || !ok3 {
		return Color{}, false
	}
	return Color{r, g, b, a}, true
}

func hexByte(pair string) uint8 {
	v, err := strconv.ParseUint(pair, 16, 8)
	if err != nil {
		return 0
	}
	return uint8(v)
}

func channel(s string) (uint8, bool) {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "%") {
		p, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
		if err != nil || p < 0 || p > 100 {
			return 0, false
		}
		return uint8(p*255/100 + 0.5), true
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || n < 0 || n > 255 {
		return 0, false
	}
	return uint8(n + 0.5), true
}

func channelAlpha(s string) (uint8, bool) {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "%") {
		p, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
		if err != nil || p < 0 || p > 100 {
			return 0, false
		}
		return uint8(p*255/100 + 0.5), true
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || n < 0 || n > 1 {
		return 0, false
	}
	return uint8(n*255 + 0.5), true
}

func parseNumber(s string) (float64, bool) {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "px"))
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

func parseFont(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "\"'")
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsAny(s, "{};") {
		return ""
	}
	return s
}

// ThemesDir returns the per-library directory holding custom theme files.
func ThemesDir(root string) string {
	return filepath.Join(root, ".gedit", "themes")
}

// List returns the base names (without the .css extension) of the theme
// files in dir, sorted case-insensitively. A missing directory returns an
// empty list and no error.
func List(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(strings.ToLower(name), ".css") {
			continue
		}
		out = append(out, strings.TrimSuffix(name, ".css"))
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i]) < strings.ToLower(out[j])
	})
	return out, nil
}

// sanitizeName rejects path separators, ".." and anything outside a narrow
// safe set, so a theme name can never escape the themes directory.
func sanitizeName(name string) (string, error) {
	name = strings.TrimSpace(strings.TrimSuffix(name, ".css"))
	if name == "" || name == "." || strings.Contains(name, "..") ||
		filepath.IsAbs(name) || strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("invalid theme name: %q", name)
	}
	return name, nil
}

// Path resolves a theme name to its file inside dir, after rejecting names
// that escape the directory.
func Path(dir, name string) (string, error) {
	clean, err := sanitizeName(name)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, clean+".css"), nil
}

// Load reads and parses one theme by base name. A missing file returns
// ErrNotFound; a corrupt or unreadable file returns the error to the caller,
// which falls back to the built-in theme.
func Load(dir, name string) (*Theme, error) {
	path, err := Path(dir, name)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return Parse(string(data)), nil
}
