package datatable

// Fuzz target for the CSV parse ↔ serialise round trip. Seed corpus:
// testdata/fuzz/FuzzCSVParseSerializeRoundTrip/.

import (
	"strings"
	"testing"
)

// FuzzCSVParseSerializeRoundTrip parses fuzz CSV, rebuilds a table from
// the parsed header and rows, serialises it again, and requires the second
// parse to keep the header names and every row's cell count and values.
func FuzzCSVParseSerializeRoundTrip(f *testing.F) {
	f.Add([]byte("名称,数量,备注\n苹果,3,红色\n香蕉,2,\"弯的,黄\"\n"))
	f.Fuzz(func(t *testing.T, seed []byte) {
		in := string(seed)
		header, rows, err := ParseCSV(in)
		if err != nil {
			return
		}
		hasName := false
		for _, h := range header {
			if strings.TrimSpace(h) != "" {
				hasName = true
			}
		}
		if !hasName {
			return
		}
		fields := make([]Field, len(header))
		for i := range header {
			fields[i] = Field{Name: header[i], Type: TypeText}
		}
		tab := &Table{Fields: fields, Rows: rows}

		out, err := tab.SerializeCSV()
		if err != nil {
			t.Fatalf("serialise: %v", err)
		}
		h2, r2, err := ParseCSV(out)
		if err != nil {
			t.Fatalf("reparse serialised CSV: %v\n%s", err, out)
		}
		// Go's CSV reader treats \r\n as a record separator; compare cell
		// text after dropping CR so line-ending normalisation does not
		// read as data loss.
		norm := func(s string) string { return strings.ReplaceAll(s, "\r", "") }
		if len(h2) != len(header) {
			t.Fatalf("header width changed: %v → %v\n%s", header, h2, out)
		}
		for i := range header {
			if norm(h2[i]) != norm(header[i]) {
				t.Errorf("header %d changed: %q → %q", i, header[i], h2[i])
			}
		}
		// Go's CSV reader skips blank lines, so an all-empty row does not
		// survive a round trip; compare only rows carrying a non-empty cell.
		nonEmpty := func(rows [][]string) [][]string {
			var kept [][]string
			for _, row := range rows {
				for _, cell := range row {
					if cell != "" {
						kept = append(kept, row)
						break
					}
				}
			}
			return kept
		}
		rowsKept, r2Kept := nonEmpty(rows), nonEmpty(r2)
		if len(r2Kept) != len(rowsKept) {
			t.Fatalf("non-empty row count changed: %d → %d\n%s", len(rowsKept), len(r2Kept), out)
		}
		width := len(header)
		for i, row := range r2Kept {
			if len(row) != width {
				t.Fatalf("row %d width changed: %d → %d", i, width, len(row))
			}
			for j, cell := range row {
				want := ""
				if j < len(rowsKept[i]) {
					want = rowsKept[i][j]
				}
				if norm(cell) != norm(want) {
					t.Errorf("row %d cell %d changed: %q → %q", i, j, want, cell)
				}
			}
		}
	})
}
