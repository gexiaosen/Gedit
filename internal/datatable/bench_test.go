package datatable

// Benchmarks for CSV parsing and serialisation on a medium-sized table.

import (
	"fmt"
	"strings"
	"testing"
)

func benchCSVSource(rows int) string {
	var b strings.Builder
	b.WriteString("名称,数量,备注,日期\n")
	for i := 0; i < rows; i++ {
		fmt.Fprintf(&b, "项目-%d,%d,备注含逗号,2026-12-%02d\n", i, i%100, (i%28)+1)
	}
	return b.String()
}

// BenchmarkParseCSV parses a 200-row CSV into header and padded rows.
func BenchmarkParseCSV(b *testing.B) {
	src := benchCSVSource(200)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := ParseCSV(src); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkSerializeCSV rebuilds a table from parsed rows and serialises it.
func BenchmarkSerializeCSV(b *testing.B) {
	header, rows, err := ParseCSV(benchCSVSource(200))
	if err != nil {
		b.Fatal(err)
	}
	fields := make([]Field, len(header))
	for i := range header {
		fields[i] = Field{Name: header[i], Type: TypeText}
	}
	tab := &Table{Fields: fields, Rows: rows}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := tab.SerializeCSV(); err != nil {
			b.Fatal(err)
		}
	}
}
