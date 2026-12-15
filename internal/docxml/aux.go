package docxml

import (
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
