package docxml

import (
	"encoding/csv"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/datatable"
)

// This file holds the B08–B13 / B17 auxiliary block model that lives outside
// the richtext document: countdown clock injection, reminder evaluation,
// button target classification, embedded data-table parsing and the ordered
// list numbering (seq / seq_auto) resolver. Everything here is pure: the
// reminder and countdown never read the wall clock unless a now value is
// injected, and bad attributes degrade to a zero/invalid result instead of
// panicking.

// SetNow pins the clock countdown and reminder blocks evaluate against. Tests
// pass a fixed time; a nil argument is ignored so the wall clock stays the
// default. The reader and export use whatever clock is installed.
func SetNow(now func() time.Time) {
	if now != nil {
		docNow = now
	}
}

// Now reports the clock the auxiliary blocks evaluate against.
func Now() time.Time { return docNow() }

// --- countdown -------------------------------------------------------------

// CountdownStatus reports a countdown block's remaining time in whole days and
// whether the target has passed. ok is false when the block has no usable
// target date; the day count may be negative once past.
func CountdownStatus(n *node, now time.Time) (days int, past bool, ok bool) {
	if strings.TrimSpace(n.Attrs["timing"]) != "date" {
		// Duration countdowns keep their hh:mm:ss rendering; only the date
		// target exposes a whole-day count.
		return 0, false, false
	}
	t, err := countdownTarget(n, now)
	if err != nil {
		return 0, false, false
	}
	remain := t.Sub(now)
	days = int(remain / (24 * time.Hour))
	if remain <= 0 {
		return days, true, true
	}
	return days, false, true
}

// CountdownTarget resolves a countdown block's target instant from its
// attributes. It mirrors countdownTarget but works on the attribute map so
// the UI hook can reuse the same resolution without a parsed node.
func CountdownTarget(attrs map[string]string, now time.Time) (time.Time, error) {
	date := strings.TrimSpace(attrs["date"])
	if date == "" {
		return time.Time{}, fmt.Errorf("docxml: countdown has no date")
	}
	day, err := time.ParseInLocation("2006-01-02", date, now.Location())
	if err != nil {
		return time.Time{}, err
	}
	clock := strings.TrimSpace(attrs["time"])
	if clock == "" {
		clock = "23:59"
	}
	layout := "15:04"
	if len(clock) >= 8 {
		layout = "15:04:05"
	}
	hm, err := time.ParseInLocation(layout, clock, now.Location())
	if err != nil {
		return day, nil
	}
	return time.Date(day.Year(), day.Month(), day.Day(), hm.Hour(), hm.Minute(), hm.Second(), 0, now.Location()), nil
}

// CountdownRemaining renders the live countdown text and the adaptive repaint
// cadence for an attribute map against now. ok is false when the block has no
// usable target; interval is 0 in that case and once the countdown has passed,
// so no timer keeps running for a finished block. The cadence follows the
// remaining bucket: more than a day refreshes hourly (day granularity), more
// than an hour refreshes each minute, otherwise once a second.
func CountdownRemaining(attrs map[string]string, now time.Time) (text string, interval time.Duration, ok bool) {
	if strings.TrimSpace(attrs["timing"]) == "date" {
		t, err := CountdownTarget(attrs, now)
		if err != nil {
			return "", 0, false
		}
		if d := t.Sub(now); d > 0 {
			return formatRemain(d), countdownInterval(d), true
		}
		return "已结束", 0, true
	}
	start, _ := strconv.ParseInt(strings.TrimSpace(attrs["start-time"]), 10, 64)
	dur, _ := strconv.ParseFloat(strings.TrimSpace(attrs["duration"]), 64)
	var rem time.Duration
	if start > 0 {
		end := time.UnixMilli(start).Add(time.Duration(dur * float64(time.Second)))
		rem = end.Sub(now)
	} else {
		rem = time.Duration(dur * float64(time.Second))
	}
	if rem <= 0 {
		return "已结束", 0, true
	}
	return formatRemain(rem), countdownInterval(rem), true
}

// countdownInterval picks the repaint cadence for a positive remaining gap.
func countdownInterval(d time.Duration) time.Duration {
	switch {
	case d > 24*time.Hour:
		return time.Hour
	case d > time.Hour:
		return time.Minute
	default:
		return time.Second
	}
}

// CountdownColor returns the normalized countdown block color, or "" when the
// block carries no valid color. It reuses the B13 shared color normalization so
// the countdown picker and inline colors accept the same named / hex values.
func CountdownColor(attrs map[string]string) string {
	if v, ok := NormalizeColor(strings.TrimSpace(attrs["color"])); ok {
		return v
	}
	return ""
}

// --- reminder (<time>) ------------------------------------------------------

// ReminderTime parses a reminder's target instant. Accepted shapes are an
// RFC3339 stamp, "2006-01-02 15:04:05", "2006-01-02 15:04" or a plain day.
// An unparsable or empty attribute reports ok=false; the caller treats that
// as "never due" instead of failing.
func ReminderTime(attrs map[string]string) (time.Time, bool) {
	s := strings.TrimSpace(attrs["expire-time"])
	if s == "" {
		return time.Time{}, false
	}
	layouts := []string{
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// ReminderWholeDay reports whether the reminder fires for the whole day
// (midnight-based) instead of at an instant.
func ReminderWholeDay(attrs map[string]string) bool {
	return attrs["is-whole-day"] == "true"
}

// ReminderShouldNotify reports whether the reminder asks for a notification.
// An unset flag keeps the Quiet default (notify on).
func ReminderShouldNotify(attrs map[string]string) bool {
	v := strings.TrimSpace(attrs["should-notify"])
	return v == "" || v == "true"
}

// ReminderDue reports whether the reminder's target has passed relative to
// now. A whole-day reminder is due from the start of its target day; a missing
// or unparsable target is never due.
func ReminderDue(attrs map[string]string, now time.Time) bool {
	t, ok := ReminderTime(attrs)
	if !ok {
		return false
	}
	if ReminderWholeDay(attrs) {
		day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
		return !now.Before(day)
	}
	return !now.Before(t)
}

// --- button -----------------------------------------------------------------

// ButtonTargetKind classifies a button's link target.
type ButtonTargetKind string

const (
	// ButtonExternal opens through the OS: http(s), mailto, tel, ftp.
	ButtonExternal ButtonTargetKind = "external"
	// ButtonInternal jumps to a document inside the current library.
	ButtonInternal ButtonTargetKind = "internal"
	// ButtonInvalid is an empty, malformed or unsupported target; the button
	// is greyed out and reports why.
	ButtonInvalid ButtonTargetKind = "invalid"
)

// ButtonTarget classifies src. reason is a short non-localized diagnostic for
// the invalid case; it never surfaces raw user input as an error.
func ButtonTarget(src string) (kind ButtonTargetKind, reason string) {
	src = strings.TrimSpace(src)
	if src == "" {
		return ButtonInvalid, "empty"
	}
	if strings.ContainsAny(src, " \t\r\n") {
		return ButtonInvalid, "space"
	}
	u, err := url.Parse(src)
	if err != nil {
		return ButtonInvalid, "parse"
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "mailto", "tel", "ftp":
		return ButtonExternal, ""
	case "":
		if strings.ContainsAny(src, " \t\r\n") {
			return ButtonInvalid, "space"
		}
		return ButtonInternal, ""
	}
	return ButtonInvalid, "scheme"
}

// --- button action dispatch (B11) -------------------------------------------

// ButtonActionKind classifies a button's action target. The legacy src-only
// button falls back to the external/internal doc-link classification; an empty
// action with an invalid src still lands in ActionInvalid instead of failing
// silently at click time.
type ButtonActionKind string

const (
	// ActionExternalURL opens an http(s)/mailto/tel/ftp URL through the OS.
	ActionExternalURL ButtonActionKind = "url"
	// ActionInternalDoc opens a document inside the current library.
	ActionInternalDoc ButtonActionKind = "doc"
	// ActionCommand runs a registered palette command by its command name.
	ActionCommand ButtonActionKind = "command"
	// ActionInvalid is an empty, malformed or unsupported action; the UI
	// greys the button and surfaces `reason` instead of failing silently.
	ActionInvalid ButtonActionKind = "invalid"
)

// ButtonAction resolves the `action` attribute and the legacy `src` attribute
// into one dispatch target. An explicit action wins over src; an empty action
// keeps the old src classification. reason is a short non-localized diagnostic
// for the invalid case.
func ButtonAction(action, src string) (kind ButtonActionKind, target, reason string) {
	action = strings.TrimSpace(action)
	if action != "" {
		if t, ok := strings.CutPrefix(action, "open-doc:"); ok {
			t = strings.TrimSpace(t)
			if t == "" {
				return ActionInvalid, "", "empty-doc"
			}
			return ActionInternalDoc, t, ""
		}
		if t, ok := strings.CutPrefix(action, "open-url:"); ok {
			t = strings.TrimSpace(t)
			if k, reason := ButtonTarget(t); k == ButtonExternal {
				return ActionExternalURL, t, ""
			} else if k == ButtonInternal {
				// open-url: with a bare relative path is a doc, not a URL.
				return ActionInternalDoc, t, ""
			} else {
				return ActionInvalid, "", reason
			}
		}
		if t, ok := strings.CutPrefix(action, "command:"); ok {
			t = strings.TrimSpace(t)
			if t == "" {
				return ActionInvalid, "", "empty-command"
			}
			return ActionCommand, t, ""
		}
		return ActionInvalid, "", "action"
	}
	switch k, reason := ButtonTarget(src); k {
	case ButtonExternal:
		return ActionExternalURL, strings.TrimSpace(src), ""
	case ButtonInternal:
		return ActionInternalDoc, strings.TrimSpace(src), ""
	default:
		return ActionInvalid, "", reason
	}
}

// --- inline color normalization (B13) ----------------------------------------

// NormalizeColor validates a text-color / background-color value and returns
// the canonical stored form: a supported named color keeps its name; a hex
// color is normalized to "#rrggbb" lowercase with a leading #. An empty or
// unknown value returns "", false so the caller can reject it instead of
// writing garbage onto the run.
func NormalizeColor(input string) (string, bool) {
	s := strings.TrimSpace(input)
	if s == "" {
		return "", false
	}
	if ColorNameValid(s) {
		return s, true
	}
	if !strings.HasPrefix(s, "#") {
		s = "#" + s
	}
	if h, ok := ColorHexValue(s); ok {
		return h, true
	}
	return "", false
}

// --- embedded data table -----------------------------------------------------

// DataBlock is the parsed shape of an embedded data-table block. Either Src
// names a library CSV / data-table the view opens on click, or Header/Rows
// carry inline CSV data.
type DataBlock struct {
	Src     string
	Caption string
	Header  []string
	Rows    [][]string
}

// ParseDataBlockText parses the Markdown fence body: an optional `src: <path>`
// first line, then CSV rows. A src-only block leaves Header/Rows empty; the
// caller loads the table through internal/datatable instead of this parser.
func ParseDataBlockText(body string) (*DataBlock, error) {
	block := &DataBlock{}
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	if len(lines) > 0 && strings.HasPrefix(strings.TrimSpace(lines[0]), "src:") {
		block.Src = strings.TrimSpace(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[0]), "src:")))
		lines = lines[1:]
	}
	csv := strings.Join(lines, "\n")
	if strings.TrimSpace(csv) == "" {
		return block, nil
	}
	header, rows, err := datatable.ParseCSV(csv)
	if err != nil {
		return nil, err
	}
	block.Header = header
	block.Rows = rows
	return block, nil
}

// ParseDataBlockNode reads a `<datatable>` DocxXML block. Inline CSV rows are
// its `<p>` children; the source document path rides on the src attribute.
func ParseDataBlockNode(n *node) *DataBlock {
	block := &DataBlock{Src: strings.TrimSpace(n.Attrs["src"]), Caption: strings.TrimSpace(n.Attrs["caption"])}
	var rows [][]string
	for _, p := range n.Children {
		if p.Name != "p" {
			continue
		}
		cells, _, err := datatable.ParseCSV(textOf(p))
		if err != nil {
			continue
		}
		if block.Header == nil {
			block.Header = cells
			continue
		}
		rows = append(rows, cells)
	}
	block.Rows = rows
	return block
}

// --- ordered list numbering (B17: seq / seq_auto) -----------------------------

// ListNumbering is an ordered list's numbering expression. Mode is "" (plain
// markdown list), "seq" (fixed start number) or "seq_auto" (continue the
// previous ordered list).
type ListNumbering struct {
	Mode  string
	Start int
}

// ParseListNumbering reads the `numbering` and `start` attributes an ol block
// keeps. An unparsable start falls back to no fixed number; a start without a
// numbering defaults to seq.
func ParseListNumbering(attrs map[string]string) ListNumbering {
	n := ListNumbering{Mode: strings.TrimSpace(attrs["numbering"])}
	switch n.Mode {
	case "seq", "seq_auto":
	default:
		n.Mode = ""
	}
	if start, err := strconv.Atoi(strings.TrimSpace(attrs["start"])); err == nil && start > 0 {
		n.Start = start
		if n.Mode == "" {
			n.Mode = "seq"
		}
	}
	return n
}

// Numbers returns the display number for each of count list items. prevLast is
// the previous ordered list's last displayed number (0 when none); prevActive
// reports whether a list was active immediately before this one. A paragraph
// between two lists resets prevActive to false, so seq_auto restarts at 1.
//
// seq starts at Start (or 1) and increments; seq_auto continues prevLast+1
// when the previous list was active, otherwise starts at 1. Recomputing the
// whole list after an item is inserted in the middle renumbers every item from
// the head, which keeps the inserted item's neighbors consecutive.
func (n ListNumbering) Numbers(count, prevLast int, prevActive bool) []int {
	start := 1
	switch n.Mode {
	case "seq":
		if n.Start > 0 {
			start = n.Start
		}
	case "seq_auto":
		if prevActive && prevLast > 0 {
			start = prevLast + 1
		}
	}
	out := make([]int, count)
	for i := range out {
		out[i] = start + i
	}
	return out
}

// --- ordered-list numbering comment (B17) ------------------------------------

// OLCommentFormat renders the gedit:ol metadata comment for a numbering
// expression. An empty mode strips the comment (plain GFM list); seq_auto
// ignores Start; a zero start is omitted. The shape matches the writer in
// internal/docxml/docxml.go so a round trip keeps the same comment text.
func OLCommentFormat(n ListNumbering) string {
	if n.Mode != "seq" && n.Mode != "seq_auto" {
		return ""
	}
	s := `<!-- gedit:ol numbering="` + n.Mode + `"`
	if n.Mode == "seq" && n.Start > 0 {
		s += ` start="` + strconv.Itoa(n.Start) + `"`
	}
	return s + " -->"
}

// OLCommentParse reads a `<!-- gedit:ol ... -->` comment line. ok is false
// for anything else; an unparsable start falls back to no fixed number.
func OLCommentParse(line string) (ListNumbering, bool) {
	trim := strings.TrimSpace(line)
	if !strings.HasPrefix(trim, "<!-- gedit:ol ") || !strings.HasSuffix(trim, "-->") {
		return ListNumbering{}, false
	}
	body := strings.TrimSuffix(strings.TrimPrefix(trim, "<!-- gedit:ol "), "-->")
	num := ParseListNumbering(map[string]string{
		"numbering": regexpOLAttr(body, "numbering"),
		"start":     regexpOLAttr(body, "start"),
	})
	return num, true
}

var olAttrRe = map[string]*regexp.Regexp{}

func regexpOLAttr(body, key string) string {
	re, ok := olAttrRe[key]
	if !ok {
		re = regexp.MustCompile(`(?:^|\s)` + regexp.QuoteMeta(key) + `\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s]*))`)
		olAttrRe[key] = re
	}
	m := re.FindStringSubmatch(body)
	if m == nil {
		return ""
	}
	for _, g := range m[1:] {
		if g != "" {
			return g
		}
	}
	return ""
}

// PatchOLMarkdown replaces or inserts the gedit:ol comment before the first
// ordered list in a Markdown source. A plain (Mode "") numbering removes the
// existing comment instead of writing an empty one.
func PatchOLMarkdown(src string, num ListNumbering) string {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	comment := OLCommentFormat(num)
	out := make([]string, 0, len(lines)+1)
	inserted := false
	for _, line := range lines {
		if _, ok := OLCommentParse(line); ok {
			// Drop the previous numbering comment; the new one goes before
			// the first list (or stays out when the list itself is plain).
			continue
		}
		if !inserted && isOrderedListLine(line) {
			if comment != "" {
				out = append(out, comment)
			}
			inserted = true
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

var olXMLRe = regexp.MustCompile(`<ol\b[^>]*>`)

// PatchOLXML rewrites the first <ol> element's numbering / start attributes
// to match num. Mode "" strips both attributes, restoring a plain GFM list.
func PatchOLXML(src string, num ListNumbering) string {
	return olXMLRe.ReplaceAllStringFunc(src, func(tag string) string {
		attrs := olAttrsFromTag(tag)
		order := olAttrOrder(tag)
		set := func(k, v string) {
			if v == "" {
				delete(attrs, k)
			} else {
				attrs[k] = v
			}
			if v != "" && !olHasAttr(order, k) {
				order = append(order, k)
			}
		}
		switch num.Mode {
		case "seq":
			set("numbering", "seq")
			if num.Start > 0 {
				set("start", strconv.Itoa(num.Start))
			} else {
				set("start", "")
			}
		case "seq_auto":
			set("numbering", "seq_auto")
			set("start", "")
		default:
			set("numbering", "")
			set("start", "")
		}
		return "<ol" + olAttrString(attrs, order) + ">"
	})
}

func olAttrsFromTag(tag string) map[string]string {
	attrs := map[string]string{}
	body := strings.TrimSuffix(strings.TrimPrefix(tag, "<ol"), ">")
	for _, m := range regexp.MustCompile(`(\w[\w-]*)\s*=\s*"([^"]*)"`).FindAllStringSubmatch(body, -1) {
		attrs[m[1]] = m[2]
	}
	return attrs
}

func olAttrOrder(tag string) []string {
	body := strings.TrimSuffix(strings.TrimPrefix(tag, "<ol"), ">")
	var order []string
	for _, m := range regexp.MustCompile(`(\w[\w-]*)\s*=`).FindAllStringSubmatch(body, -1) {
		order = append(order, m[1])
	}
	return order
}

func olHasAttr(order []string, k string) bool {
	for _, o := range order {
		if o == k {
			return true
		}
	}
	return false
}

func olAttrString(attrs map[string]string, order []string) string {
	var b strings.Builder
	for _, k := range order {
		if v, ok := attrs[k]; ok {
			fmt.Fprintf(&b, ` %s="%s"`, k, v)
		}
	}
	return b.String()
}

// isOrderedListLine reports whether a Markdown line starts a numbered item.
func isOrderedListLine(line string) bool {
	t := strings.TrimSpace(line)
	dot := strings.Index(t, ". ")
	if dot <= 0 {
		return false
	}
	for i := 0; i < dot; i++ {
		if t[i] < '0' || t[i] > '9' {
			return false
		}
	}
	return true
}

// Color hex validation: named colors keep their existing meaning; a custom
// color rides as a #rgb / #rrggbb value on the run's color tag.
var hexColorRe = regexp.MustCompile(`^#[0-9a-fA-F]{3}([0-9a-fA-F]{3})?$`)

// ColorValid reports whether name is a supported named color or a #hex color.
func ColorValid(name string) bool {
	name = strings.TrimSpace(name)
	return ColorNameValid(name) || hexColorRe.MatchString(name)
}

// ColorHexValue resolves a named or hex color to its #rrggbb form. Unknown
// values return "" and false.
func ColorHexValue(name string) (string, bool) {
	if h, ok := ColorHex(name); ok {
		return h, true
	}
	name = strings.TrimSpace(name)
	if hexColorRe.MatchString(name) {
		if len(name) == 4 {
			return "#" + string(name[1]) + string(name[1]) + string(name[2]) + string(name[2]) + string(name[3]) + string(name[3]), true
		}
		return strings.ToLower(name), true
	}
	return "", false
}

// --- embedded data table editing (B12) -------------------------------------

// EditDataCell sets one inline fence cell. Out-of-range row or column, or a
// line-break value, is rejected with an error; a valid edit pads the row to
// the header width first so a short row never shifts later cells.
func EditDataCell(header []string, rows [][]string, row, col int, value string) error {
	if row < 0 || row >= len(rows) {
		return fmt.Errorf("docxml: row %d out of range", row)
	}
	if col < 0 || col >= len(header) {
		return fmt.Errorf("docxml: column %d out of range", col)
	}
	if strings.ContainsAny(value, "\r\n") {
		return fmt.Errorf("docxml: cell value must not contain a line break")
	}
	r := append([]string(nil), rows[row]...)
	for len(r) < len(header) {
		r = append(r, "")
	}
	r[col] = value
	rows[row] = r
	return nil
}

// AppendDataRow adds an empty row padded to the header width and returns the
// slice with the new row appended.
func AppendDataRow(header []string, rows [][]string) [][]string {
	row := make([]string, len(header))
	return append(rows, row)
}

// RemoveDataRow drops the given row; an out-of-range index is rejected.
func RemoveDataRow(rows [][]string, row int) ([][]string, error) {
	if row < 0 || row >= len(rows) {
		return rows, fmt.Errorf("docxml: row %d out of range", row)
	}
	return append(rows[:row], rows[row+1:]...), nil
}

// EncodeInlineCSV serializes a header and rows back to CSV text. Rows are
// padded to the header width; an empty header yields an empty string.
func EncodeInlineCSV(header []string, rows [][]string) (string, error) {
	if len(header) == 0 {
		return "", nil
	}
	var buf strings.Builder
	w := csv.NewWriter(&buf)
	if err := w.Write(header); err != nil {
		return "", err
	}
	for _, row := range rows {
		r := append([]string(nil), row...)
		for len(r) < len(header) {
			r = append(r, "")
		}
		if err := w.Write(r[:len(header)]); err != nil {
			return "", err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// PatchDataBlockFence replaces the body of the fenceIdx-th ```datatable fence
// in src with body (CSV text). An existing `src:` first line is preserved so a
// source-referencing fence keeps its reference. ok reports whether a fence was
// replaced; src is returned unchanged otherwise.
func PatchDataBlockFence(src string, fenceIdx int, body string) (string, bool) {
	lines := strings.Split(src, "\n")
	out := make([]string, 0, len(lines))
	inFence := false
	current := 0
	var bodyLines []string
	replaced := false
	for _, ln := range lines {
		if !inFence && strings.HasPrefix(strings.TrimSpace(ln), "```datatable") {
			inFence = true
			bodyLines = nil
			out = append(out, ln)
			continue
		}
		if inFence && strings.TrimSpace(ln) == "```" {
			if current == fenceIdx {
				var kept []string
				for _, b := range bodyLines {
					if strings.HasPrefix(strings.TrimSpace(b), "src:") {
						kept = append(kept, b)
					}
				}
				var fresh []string
				for _, b := range strings.Split(strings.TrimSpace(body), "\n") {
					fresh = append(fresh, b)
				}
				out = append(out, kept...)
				out = append(out, fresh...)
				replaced = true
			} else {
				out = append(out, bodyLines...)
			}
			out = append(out, ln)
			inFence = false
			current++
			continue
		}
		if inFence {
			bodyLines = append(bodyLines, ln)
			continue
		}
		out = append(out, ln)
	}
	if !replaced {
		return src, false
	}
	return strings.Join(out, "\n"), true
}
