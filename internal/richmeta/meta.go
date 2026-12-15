// Package richmeta carries the optional block attributes that plain GFM
// Markdown cannot hold: callout type/title/collapsed/color, code caption/
// wrap/line-numbers/label, table caption/header row/column widths and
// per-cell background and vertical alignment, and image width/align/caption/
// crop/remote override.
//
// The Markdown channel keeps this data in one HTML comment per block, on its
// own line immediately before the block, in the shape
//
//	<!-- gedit:<kind> <compact JSON> -->
//
// where <kind> is one of callout, code, table or image. Comments Gedit does
// not recognize, and malformed Gedit payloads, are preserved verbatim by the
// reader instead of being dropped; StripMetadata removes only Gedit's own
// comments, for a plain export. The JSON schema below is the only contract
// between the DocxXML bridge, the renderer and the CLI: unknown keys are
// ignored, missing keys mean "follow the default", and an explicit false
// stays distinguishable from an unset value where it matters (table header,
// remote image load).
package richmeta

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Block kinds carried in a gedit metadata comment.
const (
	KindCallout = "callout"
	KindCode    = "code"
	KindTable   = "table"
	KindImage   = "image"
)

// Normalized allowed values. An out-of-range value falls back to the empty
// string, which means "follow the block's or document's default"; the
// structured editor never invents an attribute the source did not set.
var (
	CalloutTypes = []string{"note", "info", "tip", "warning", "danger", "quote"}
	Alignments   = []string{"left", "center", "right", "full"}
	VAlignments  = []string{"top", "middle", "bottom"}
)

// Callout is the B02 structured callout metadata. Type is one of
// note/info/tip/warning/danger/quote; Title is the optional heading;
// Collapsed records the folded state; Color is "" to follow the type's preset
// palette, otherwise a named color or hex value.
type Callout struct {
	Type      string `json:"type,omitempty"`
	Title     string `json:"title,omitempty"`
	Collapsed bool   `json:"collapsed,omitempty"`
	Color     string `json:"color,omitempty"`
}

// Code is the B03 code block metadata: a heading (Caption), an optional
// reference name (Label), long-line wrap, the line-number gutter switch, the
// show-code switch (whether the code text is displayed) and the raw switch
// (whether the block is emitted verbatim instead of formatted). ShowCode is a
// tri-state pointer so an explicit false survives the round trip; a nil
// pointer means "follow the default (display)".
type Code struct {
	Caption     string `json:"caption,omitempty"`
	Label       string `json:"label,omitempty"`
	Wrap        bool   `json:"wrap,omitempty"`
	LineNumbers bool   `json:"lines,omitempty"`
	ShowCode    *bool  `json:"showCode,omitempty"`
	Raw         bool   `json:"raw,omitempty"`
}

// TableCellMeta is one cell's background color and vertical alignment, the
// two per-cell properties GFM has no syntax for.
type TableCellMeta struct {
	Bg      string `json:"bg,omitempty"`
	VAlign  string `json:"valign,omitempty"`
	RowSpan int    `json:"rowSpan,omitempty"`
	ColSpan int    `json:"colSpan,omitempty"`
}

// Table is the B04 table metadata. Header is a tri-state: nil means follow
// the source (first row rendered as header), an explicit false marks a
// headerless table. Cols carries the per-column width as written (pixel or
// percent string); Cells is keyed "row,col".
type Table struct {
	Caption string                   `json:"caption,omitempty"`
	Header  *bool                    `json:"header,omitempty"`
	Cols    []string                 `json:"cols,omitempty"`
	Cells   map[string]TableCellMeta `json:"cells,omitempty"`
}

// Image is the B05 image metadata. Width is a pixel or percent string;
// Align is left/center/right/full; Caption is the figure caption; Crop is
// [left, top, right, bottom] fractions of the source image to keep; Remote
// is the optional per-block override of the global remote-image switch.
type Image struct {
	Width   string    `json:"width,omitempty"`
	Align   string    `json:"align,omitempty"`
	Caption string    `json:"caption,omitempty"`
	Crop    []float64 `json:"crop,omitempty"`
	Remote  *bool     `json:"remote,omitempty"`
}

// --- normalization ---------------------------------------------------------

// NormalizeCalloutType keeps one of the six supported types; anything else
// returns "" (follow the preset's default type).
func NormalizeCalloutType(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, t := range CalloutTypes {
		if t == s {
			return t
		}
	}
	return ""
}

// NormalizeAlign keeps left/center/right/full; "wide" and "justify" map to
// full, any other value returns "".
func NormalizeAlign(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "left":
		return "left"
	case "center", "centre":
		return "center"
	case "right":
		return "right"
	case "full", "wide", "justify", "fill":
		return "full"
	}
	return ""
}

// NormalizeVAlign keeps top/middle/bottom; "center" maps to middle.
func NormalizeVAlign(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "top":
		return "top"
	case "middle", "center", "centre":
		return "middle"
	case "bottom":
		return "bottom"
	}
	return ""
}

// NormalizeCrop clamps four fractions to [0,1] and drops an all-zero crop.
// A short slice is padded with zeros; an over-long one is truncated.
func NormalizeCrop(crop []float64) []float64 {
	if len(crop) == 0 {
		return nil
	}
	out := make([]float64, 4)
	allZero := true
	for i := 0; i < 4; i++ {
		v := 0.0
		if i < len(crop) {
			v = crop[i]
		}
		if v < 0 {
			v = 0
		}
		if v > 1 {
			v = 1
		}
		if v != 0 {
			allZero = false
		}
		out[i] = v
	}
	if allZero {
		return nil
	}
	return out
}

// SanitizeFreeText keeps a heading/label safe inside an HTML comment and a
// JSON string: trim space and newlines, collapse a run of hyphens to one,
// and fold interior whitespace runs to single spaces.
func SanitizeFreeText(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	fields := strings.Fields(s)
	return strings.Join(fields, " ")
}

// BoolPtr returns a tri-state pointer for an explicit boolean.
func BoolPtr(v bool) *bool { return &v }

// CodeEmpty reports whether the code metadata carries nothing worth saving.
func CodeEmpty(m Code) bool {
	return m.Caption == "" && m.Label == "" && !m.Wrap && !m.LineNumbers &&
		m.ShowCode == nil && !m.Raw
}

// LabelAnchor turns a code-block reference name into a safe HTML id segment:
// alphanumerics, underscore and dash survive; everything else collapses to a
// dash. An empty or fully-stripped label returns "". The caller prefixes the
// segment if it needs a namespace.
func LabelAnchor(label string) string {
	label = SanitizeFreeText(label)
	var b strings.Builder
	lastDash := false
	for _, r := range label {
		switch {
		case r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-':
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

// TableEmpty reports whether the table metadata carries nothing worth saving.
func TableEmpty(m Table) bool {
	return m.Caption == "" && m.Header == nil && len(m.Cols) == 0 && len(m.Cells) == 0
}

// ImageEmpty reports whether the image metadata carries nothing worth saving.
func ImageEmpty(m Image) bool {
	return m.Width == "" && m.Align == "" && m.Caption == "" && len(m.Crop) == 0 && m.Remote == nil
}

// EncodeIf renders the metadata comment only when the payload is non-empty;
// an empty block keeps plain GFM without a gedit comment.
func EncodeIf(kind string, v any, empty bool) (string, bool) {
	if empty {
		return "", false
	}
	line, err := Encode(kind, v)
	if err != nil {
		return "", false
	}
	return line, true
}

// backgroundTokens maps Quiet's light color names to the CSS hex used when
// the standalone HTML renderer paints a cell background. It mirrors
// internal/docxml/colors.go without importing the UI package.
var backgroundTokens = map[string]string{
	"red":          "#dc2626",
	"orange":       "#ea580c",
	"yellow":       "#ca8a04",
	"green":        "#16a34a",
	"blue":         "#2563eb",
	"purple":       "#7c3aed",
	"gray":         "#6b7280",
	"light-red":    "#fecaca",
	"light-orange": "#fed7aa",
	"light-yellow": "#fef08a",
	"light-green":  "#bbf7d0",
	"light-blue":   "#bfdbfe",
	"light-purple": "#ddd6fe",
	"light-gray":   "#e5e7eb",
}

// BackgroundCSS resolves a stored cell background to a CSS color. A theme
// token maps to its hex; a sanitized #rrggbb passes through; anything else
// returns "", leaving the theme default.
func BackgroundCSS(bg string) string {
	bg = strings.TrimSpace(bg)
	if bg == "" {
		return ""
	}
	if strings.HasPrefix(bg, "#") {
		if len(bg) == 7 || len(bg) == 4 {
			return bg
		}
		return ""
	}
	return backgroundTokens[bg]
}

// IsRemoteURL reports whether url points at an http/https/data remote image,
// as opposed to a library-relative or absolute local file.
func IsRemoteURL(url string) bool {
	u := strings.TrimSpace(url)
	if strings.HasPrefix(u, "data:") {
		return true
	}
	return strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")
}

// --- comment codec ----------------------------------------------------------

func validKind(kind string) bool {
	switch kind {
	case KindCallout, KindCode, KindTable, KindImage:
		return true
	}
	return false
}

// Encode renders one block's metadata as its own comment line. It returns an
// error for an unknown kind or an unserializable payload; the caller keeps
// the source comment untouched in that case.
func Encode(kind string, v any) (string, error) {
	if !validKind(kind) {
		return "", fmt.Errorf("richmeta: unknown block kind %q", kind)
	}
	data, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("<!-- gedit:%s %s -->", kind, string(data)), nil
}

// Parse splits a metadata comment line. A line that is not a Gedit comment
// reports ok=false; the line itself is left to the reader untouched.
func Parse(line string) (kind, payload string, ok bool) {
	s := strings.TrimSpace(line)
	if !strings.HasPrefix(s, "<!-- gedit:") || !strings.HasSuffix(s, "-->") {
		return "", "", false
	}
	body := strings.TrimSuffix(strings.TrimPrefix(s, "<!-- gedit:"), "-->")
	body = strings.TrimSpace(body)
	space := strings.Index(body, " ")
	if space < 0 {
		return "", "", false
	}
	k := strings.TrimSpace(body[:space])
	p := strings.TrimSpace(body[space+1:])
	if !validKind(k) || p == "" {
		return "", "", false
	}
	return k, p, true
}

// Decode parses one comment line into v. A non-Gedit comment reports
// ok=false; a Gedit comment with bad JSON reports err so the caller can
// preserve the raw comment instead of silently losing it.
func Decode(line string, v any) (kind string, ok bool, err error) {
	k, p, ok2 := Parse(line)
	if !ok2 {
		return "", false, nil
	}
	if err := json.Unmarshal([]byte(p), v); err != nil {
		return k, false, err
	}
	return k, true, nil
}

// Comment is one recognized metadata comment, with its zero-based source line.
type Comment struct {
	Kind    string
	Payload string
	Line    int
}

// Scan returns the Gedit metadata comments of src in source order.
func Scan(src string) []Comment {
	var out []Comment
	for i, line := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		if k, p, ok := Parse(line); ok {
			out = append(out, Comment{Kind: k, Payload: p, Line: i})
		}
	}
	return out
}

// DecodeN decodes the n-th (0-based) metadata comment of one kind into v. A
// missing comment, an unknown kind or a bad payload leaves v at its zero
// value and reports ok=false; it never panics.
func DecodeN(src, kind string, n int, v any) (ok bool) {
	if n < 0 || !validKind(kind) {
		return false
	}
	idx := 0
	for _, c := range Scan(src) {
		if c.Kind != kind {
			continue
		}
		if idx == n {
			if err := json.Unmarshal([]byte(c.Payload), v); err != nil {
				return false
			}
			return true
		}
		idx++
	}
	return false
}

// StripMetadata removes Gedit's own metadata comments line by line, keeping
// every other HTML comment and every body line intact. This backs the CLI
// `cat --plain` plain export; it never drops an unknown or malformed comment
// from the document itself.
func StripMetadata(src string) string {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var out []string
	for _, line := range lines {
		if _, _, ok := Parse(line); ok {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// --- table cell coordinates --------------------------------------------------

// CellKey is the JSON map key for one table cell: "row,col".
func CellKey(row, col int) string {
	return strconv.Itoa(row) + "," + strconv.Itoa(col)
}

// ParseCellKey splits a CellKey back into row and column.
func ParseCellKey(key string) (row, col int, ok bool) {
	r, c, found := strings.Cut(key, ",")
	if !found {
		return 0, 0, false
	}
	ri, errR := strconv.Atoi(strings.TrimSpace(r))
	ci, errC := strconv.Atoi(strings.TrimSpace(c))
	if errR != nil || errC != nil || ri < 0 || ci < 0 {
		return 0, 0, false
	}
	return ri, ci, true
}
