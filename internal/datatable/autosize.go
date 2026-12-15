package datatable

import "unicode"

// Column width bounds for the auto-fit estimate. Widths are persisted in the
// metadata FieldMeta.Width; the CSV itself stays raw and holds no layout.
const (
	MinColumnWidth float32 = 80
	MaxColumnWidth float32 = 420
)

// SuggestColumnWidths estimates one display width per column from the header
// and the sample rows, clamped to [MinColumnWidth, MaxColumnWidth]. It is a
// pure function: it never touches the persisted metadata or the table cache.
// Wide scripts (CJK) count as two columns, narrow content as one; long cells
// are capped so one oversized entry cannot blow up the whole column.
func SuggestColumnWidths(header []string, rows [][]string) []float32 {
	widths := make([]float32, len(header))
	for i := range header {
		w := displayWidth(header[i])
		for _, row := range rows {
			if i < len(row) {
				if cell := displayWidth(row[i]); cell > w {
					w = cell
				}
			}
		}
		w += 18 // header and cell padding.
		if w < int(MinColumnWidth) {
			w = int(MinColumnWidth)
		}
		if w > int(MaxColumnWidth) {
			w = int(MaxColumnWidth)
		}
		widths[i] = float32(w)
	}
	return widths
}

// SetColumnWidth stores an estimated or adjusted column width on the field,
// clamped to the persisted bounds. It returns false for an out-of-range
// column and leaves the table otherwise untouched.
func (t *Table) SetColumnWidth(i int, w float32) bool {
	if i < 0 || i >= len(t.Fields) {
		return false
	}
	if w < MinColumnWidth {
		w = MinColumnWidth
	}
	if w > MaxColumnWidth {
		w = MaxColumnWidth
	}
	t.Fields[i].Width = w
	return true
}

// displayWidth estimates the on-screen column width of one cell string.
func displayWidth(s string) int {
	w := 0
	for _, r := range s {
		switch {
		case r == '\t':
			w += 4
		case isWide(r):
			w += 2
		default:
			w++
		}
	}
	if w > 40 {
		w = 40
	}
	return w
}

func isWide(r rune) bool {
	return unicode.Is(unicode.Han, r) ||
		unicode.Is(unicode.Katakana, r) ||
		unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Hangul, r)
}
