package datatable

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gexiaosen/gedit/internal/safety"
)

func TestParseSerializeRoundtrip(t *testing.T) {
	src := strings.Join([]string{
		`名称,数量,备注`,
		`"项目, 一期",3,"含逗号,备注"`,
		`"引号""测试",1,"字段内` + "\n" + `换行"`,
		`,,空值行`,
		`中文,2,"价格 "" 引号"`,
	}, "\n")

	header, rows, err := ParseCSV(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(header) != 3 || header[0] != "名称" {
		t.Fatalf("header = %q", header)
	}
	want := [][]string{
		{"项目, 一期", "3", "含逗号,备注"},
		{"引号\"测试", "1", "字段内\n换行"},
		{"", "", "空值行"},
		{"中文", "2", "价格 \" 引号"},
	}
	if len(rows) != len(want) {
		t.Fatalf("rows = %d: %+v", len(rows), rows)
	}
	for i := range want {
		for j := range want[i] {
			if rows[i][j] != want[i][j] {
				t.Errorf("row %d col %d = %q, want %q", i, j, rows[i][j], want[i][j])
			}
		}
	}

	tbl := &Table{Rel: "r.csv", Fields: []Field{
		{Name: header[0], Type: TypeText},
		{Name: header[1], Type: TypeNumber},
		{Name: header[2], Type: TypeText},
	}, Rows: rows}
	out, err := tbl.SerializeCSV()
	if err != nil {
		t.Fatal(err)
	}
	header2, rows2, err := ParseCSV(out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(header2, "|") != strings.Join(header, "|") {
		t.Fatalf("header roundtrip = %q", header2)
	}
	if len(rows2) != len(rows) {
		t.Fatalf("row count roundtrip = %d", len(rows2))
	}
	for i := range rows {
		for j := range rows[i] {
			if rows2[i][j] != rows[i][j] {
				t.Errorf("roundtrip row %d col %d = %q, want %q", i, j, rows2[i][j], rows[i][j])
			}
		}
	}
}

func TestParseStripsBOM(t *testing.T) {
	src := BOM + "名称,数量\n甲,1\n"
	header, _, err := ParseCSV(src)
	if err != nil {
		t.Fatal(err)
	}
	if header[0] != "名称" {
		t.Fatalf("header[0] = %q (BOM not stripped)", header[0])
	}
}

func TestInferType(t *testing.T) {
	cases := []struct {
		name   string
		sample []string
		want   FieldType
	}{
		{"number", []string{"1", "2.5", "", " -3 "}, TypeNumber},
		{"date", []string{"2026-01-02", "2026/12/31", ""}, TypeDate},
		{"checkbox", []string{"true", "false", "是", "否"}, TypeCheckbox},
		{"text", []string{"甲", "乙", ""}, TypeText},
		{"empty stays text", nil, TypeText},
		{"mixed number text", []string{"1", "甲"}, TypeText},
	}
	for _, tc := range cases {
		if got := InferType(tc.sample); got != tc.want {
			t.Errorf("%s: infer = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestCompare(t *testing.T) {
	cases := []struct {
		typ  FieldType
		a, b string
		want int
	}{
		{TypeNumber, "10", "2", 1},
		{TypeNumber, "2.5", "2.5", 0},
		{TypeNumber, "2", "10", -1},
		{TypeDate, "2026-01-02", "2025-12-31", 1},
		{TypeText, "apple", "banana", -1},
		{TypeText, "abc", "ABC", 0},
		{TypeCheckbox, "true", "false", 1},
	}
	for _, tc := range cases {
		got := Compare(tc.a, tc.b, tc.typ)
		if got != tc.want {
			t.Errorf("Compare(%q,%q,%s) = %d, want %d", tc.a, tc.b, tc.typ, got, tc.want)
		}
	}
}

func TestMetaRoundtripAndCorruptFallback(t *testing.T) {
	root := t.TempDir()
	rel := "表格/项目清单.csv"

	meta := &Meta{Fields: []FieldMeta{
		{Name: "数量", Type: "number", Width: 120},
		{Name: "状态", Type: "select", Options: []string{"进行中", "完成"}},
	}, SortColumn: "数量", SortDesc: true}
	if err := SaveMeta(root, rel, meta); err != nil {
		t.Fatal(err)
	}
	got, err := LoadMeta(root, rel)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Fields) != 2 || got.Fields[1].Type != "select" || len(got.Fields[1].Options) != 2 {
		t.Fatalf("meta roundtrip = %+v", got)
	}
	if got.SortColumn != "数量" || !got.SortDesc {
		t.Fatalf("sort = %+v", got)
	}

	// The metadata file name is path-hashed and stable for the same rel.
	p1 := MetaPath(root, rel)
	p2 := MetaPath(root, "表格/项目清单.csv")
	if p1 != p2 {
		t.Fatalf("meta path unstable: %q vs %q", p1, p2)
	}

	// Corrupt JSON falls back to an empty default instead of failing.
	if err := os.WriteFile(p1, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	bad, err := LoadMeta(root, rel)
	if err != nil {
		t.Fatalf("corrupt meta must not error: %v", err)
	}
	if len(bad.Fields) != 0 || bad.SortColumn != "" {
		t.Fatalf("corrupt meta fallback = %+v", bad)
	}
}

func TestAtomicWriteReadableByEncodingCSV(t *testing.T) {
	tbl := &Table{Rel: "r.csv", Fields: []Field{
		{Name: "名称", Type: TypeText},
		{Name: "备注", Type: TypeText},
	}, Rows: [][]string{
		{"项目, 一期", "含 \"引号\" 和\n换行"},
		{"普通", ""},
	}}
	data, err := tbl.SerializeCSV()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "r.csv")
	if err := safety.WriteFileAtomic(path, []byte(data)); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	records, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatalf("atomic CSV not readable by encoding/csv: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("records = %d", len(records))
	}
	if records[1][0] != "项目, 一期" || records[1][1] != "含 \"引号\" 和\n换行" {
		t.Fatalf("record 1 = %+v", records[1])
	}
}

func TestViewFilterAndSort(t *testing.T) {
	tbl := &Table{Rel: "r.csv", Fields: []Field{
		{Name: "名称", Type: TypeText},
		{Name: "数量", Type: TypeNumber},
	}, Rows: [][]string{
		{"苹果", "3"},
		{"香蕉", "1"},
		{"橙子", "2"},
	}}

	asc := tbl.View("", 1, false)
	if asc[0].Cells[1] != "1" || asc[2].Cells[1] != "3" {
		t.Fatalf("ascending = %+v", asc)
	}
	desc := tbl.View("", 1, true)
	if desc[0].Cells[1] != "3" {
		t.Fatalf("descending = %+v", desc)
	}
	filtered := tbl.View("蕉", -1, false)
	if len(filtered) != 1 || filtered[0].Cells[0] != "香蕉" {
		t.Fatalf("filter = %+v", filtered)
	}
	if got := FilterRows(tbl.Rows, ""); len(got) != 3 {
		t.Fatalf("empty filter = %v", got)
	}
}

func TestMutatorsKeepRowsAligned(t *testing.T) {
	tbl := &Table{Rel: "r.csv", Fields: []Field{{Name: "A", Type: TypeText}}, Rows: [][]string{{"x"}, {"y"}}}
	if err := tbl.AddField("B", "number", nil, 0); err != nil {
		t.Fatal(err)
	}
	if len(tbl.Rows[0]) != 2 || len(tbl.Fields) != 2 {
		t.Fatalf("after add field: %+v", tbl.Rows)
	}
	_ = tbl.AddRow()
	if len(tbl.Rows[2]) != 2 {
		t.Fatalf("new row width = %d", len(tbl.Rows[2]))
	}
	if err := tbl.RemoveField(0); err != nil {
		t.Fatal(err)
	}
	if len(tbl.Fields) != 1 || tbl.Fields[0].Name != "B" {
		t.Fatalf("after remove field = %+v", tbl.Fields)
	}
	for _, row := range tbl.Rows {
		if len(row) != 1 {
			t.Fatalf("row misaligned: %+v", row)
		}
	}
}
