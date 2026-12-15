package datatable

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"
	"time"
)

func zipArchive(entries map[string]string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range entries {
		w, _ := zw.Create(name)
		_, _ = io.WriteString(w, body)
	}
	_ = zw.Close()
	return buf.Bytes()
}

const testSharedStrings = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" count="8" uniqueCount="8"><si><t>任务</t></si><si><t>负责人</t></si><si><t>工时</t></si><si><t>完成</t></si><si><t>日期</t></si><si><t>成本缓存</t></si><si><t>页面改版</t></si><si><t>李四</t></si></sst>`

const testStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><cellXfs count="2"><xf numFmtId="0"/><xf numFmtId="14"/></cellXfs></styleSheet>`

const testSheet = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>
<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1" t="s"><v>2</v></c><c r="D1" t="s"><v>3</v></c><c r="E1" t="s"><v>4</v></c><c r="F1" t="s"><v>5</v></c></row>
<row r="2"><c r="A2" t="s"><v>6</v></c><c r="B2" t="s"><v>7</v></c><c r="C2"><v>8</v></c><c r="D2" t="b"><v>1</v></c><c r="E2" s="1"><v>45658</v></c><c r="F2"><f>C2*10</f><v>80</v></c></row>
<row r="3"><c r="A3" t="inlineStr"><is><t>内嵌文本</t></is></c><c r="B3" t="s"><v>7</v></c><c r="C3"><v>5.5</v></c><c r="D3" t="b"><v>0</v></c><c r="E3" s="1"><v>45659.5</v></c><c r="F3"><f>C3*10</f><v>55</v></c></row>
</sheetData></worksheet>`

func TestImportXLSXReadersTypes(t *testing.T) {
	archive := zipArchive(map[string]string{
		"xl/sharedStrings.xml":     testSharedStrings,
		"xl/styles.xml":            testStyles,
		"xl/worksheets/sheet1.xml": testSheet,
	})
	r := bytes.NewReader(archive)
	header, rows, err := ImportXLSX(r, int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	wantHeader := []string{"任务", "负责人", "工时", "完成", "日期", "成本缓存"}
	if !equalStrings(header, wantHeader) {
		t.Fatalf("header = %v", header)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	wantDate := base.AddDate(0, 0, 45658).Format("2006-01-02")
	wantDateTime := base.AddDate(0, 0, 45659).Add(12 * time.Hour).Format("2006-01-02 15:04")

	checks := []struct {
		row, col int
		want     string
	}{
		{0, 0, "页面改版"}, {0, 1, "李四"}, {0, 2, "8"}, {0, 3, "true"},
		{0, 4, wantDate}, {0, 5, "80"},
		{1, 0, "内嵌文本"}, {1, 2, "5.5"}, {1, 3, "false"}, {1, 4, wantDateTime}, {1, 5, "55"},
	}
	for _, c := range checks {
		if got := rows[c.row][c.col]; got != c.want {
			t.Errorf("rows[%d][%d] = %q, want %q", c.row, c.col, got, c.want)
		}
	}
}

func TestXLSXRoundTrip(t *testing.T) {
	header := []string{"名称", "数量", "是否", "日期", "备注"}
	rows := [][]string{
		{"中文, 备注", "12", "true", "2026-03-04", "Inline 文本"},
		{"空值行", "0", "false", "", ""},
	}
	var buf bytes.Buffer
	if err := WriteXLSX(&buf, header, rows); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	gotHeader, gotRows, err := ImportXLSX(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if !equalStrings(gotHeader, header) {
		t.Fatalf("header = %v", gotHeader)
	}
	want := [][]string{
		{"中文, 备注", "12", "true", "2026-03-04", "Inline 文本"},
		{"空值行", "0", "false", "", ""},
	}
	if len(gotRows) != len(want) {
		t.Fatalf("rows = %d, want %d", len(gotRows), len(want))
	}
	for i := range want {
		if !equalStrings(gotRows[i], want[i]) {
			t.Errorf("row %d = %v, want %v", i, gotRows[i], want[i])
		}
	}
}

func TestExportXLSXFileRoundTrip(t *testing.T) {
	path := t.TempDir() + "/roundtrip.xlsx"
	header := []string{"任务", "工时"}
	rows := [][]string{{"往返", "7"}}
	if err := ExportXLSXFile(path, header, rows); err != nil {
		t.Fatal(err)
	}
	gotHeader, gotRows, err := ImportXLSXFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if gotHeader[0] != "任务" || gotRows[0][0] != "往返" || gotRows[0][1] != "7" {
		t.Fatalf("roundtrip = %v %v", gotHeader, gotRows)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
