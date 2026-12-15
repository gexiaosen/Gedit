package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/datatable"
)

func TestGFMTableRecordsHeaderEmptyAndEscapedPipe(t *testing.T) {
	paras := []tablePara{
		{cells: []string{"姓名", "城市"}},
		{cells: []string{"张三", "上海\\|浦东"}},
		{cells: []string{"", "  "}},
	}
	header, rows, csvText := gfmTableRecords(paras)
	if strings.Join(header, ",") != "姓名,城市" {
		t.Errorf("header = %v", header)
	}
	if rows[0][1] != "上海|浦东" {
		t.Errorf("escaped pipe = %q", rows[0][1])
	}
	if rows[1][0] != "" || rows[1][1] != "" {
		t.Errorf("empty cells = %q", rows[1])
	}
	// The CSV round-trips through the data table parser with the same shape.
	h2, r2, err := datatable.ParseCSV(csvText)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(h2, ",") != strings.Join(header, ",") {
		t.Errorf("roundtrip header = %v", h2)
	}
	if len(r2) != len(rows) || r2[0][1] != rows[0][1] || r2[1][0] != rows[1][0] {
		t.Errorf("roundtrip rows = %v", r2)
	}
}

func TestConvertedTableCommentNamesCSV(t *testing.T) {
	comment := convertedTableComment("项目清单.csv")
	if !strings.Contains(comment, "项目清单.csv") {
		t.Errorf("comment = %q", comment)
	}
	if strings.Contains(comment, "{{.Name}}") {
		t.Errorf("placeholder was not substituted: %q", comment)
	}
}

func TestTableParasExportEscapedCell(t *testing.T) {
	doc := "| A | B |\n| --- | --- |\n| x\\|y |  |\n"
	text := richtext.ParseMarkdown(doc)
	at := runeIndexOf(text.String(), "x")
	info, ok := tableAt(text, at)
	if !ok {
		t.Fatal("table not found")
	}
	paras := tableParas(text, info)
	_, rows, _ := gfmTableRecords(paras)
	if len(rows) != 1 || rows[0][0] != "x|y" || rows[0][1] != "" {
		t.Errorf("exported row = %v", rows)
	}
}
