package datatable

import (
	"strings"
	"testing"
)

func TestSuggestColumnWidthsClampAndEstimate(t *testing.T) {
	header := []string{"名称", "数量", "备注"}
	rows := [][]string{
		{"北京", "3", ""},
		{"上海浦东新区", "12", "a moderately long note that is capped"},
	}
	widths := SuggestColumnWidths(header, rows)
	if len(widths) != len(header) {
		t.Fatalf("widths = %d columns, want %d", len(widths), len(header))
	}
	for i, w := range widths {
		if w < MinColumnWidth || w > MaxColumnWidth {
			t.Errorf("width %d = %.0f outside [%.0f, %.0f]", i, w, MinColumnWidth, MaxColumnWidth)
		}
	}
	// A very long cell cannot push the column past the maximum width.
	long := SuggestColumnWidths([]string{"A"}, [][]string{
		{strings.Repeat("x", 200)},
	})
	if long[0] > MaxColumnWidth || long[0] < MinColumnWidth {
		t.Errorf("overflow width = %.0f outside [%.0f, %.0f]", long[0], MinColumnWidth, MaxColumnWidth)
	}
	// Empty cells still keep the minimum width.
	empty := SuggestColumnWidths([]string{"A"}, nil)
	if empty[0] != MinColumnWidth {
		t.Errorf("empty column width = %.0f, want min %.0f", empty[0], MinColumnWidth)
	}
}

func TestSetColumnWidthClampsAndGuardsIndex(t *testing.T) {
	tbl := &Table{Fields: []Field{{Name: "A"}, {Name: "B"}}}
	if !tbl.SetColumnWidth(0, 10) || tbl.Fields[0].Width != MinColumnWidth {
		t.Errorf("low width should clamp to min: %v", tbl.Fields[0].Width)
	}
	if !tbl.SetColumnWidth(1, 9999) || tbl.Fields[1].Width != MaxColumnWidth {
		t.Errorf("high width should clamp to max: %v", tbl.Fields[1].Width)
	}
	if tbl.SetColumnWidth(4, 120) {
		t.Error("out-of-range column should be rejected")
	}
}
