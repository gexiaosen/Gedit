package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gexiaosen/gedit/internal/datatable"
)

func TestTableListAndAddRow(t *testing.T) {
	root := t.TempDir()
	writeDoc(t, root, "表格/项目.csv", "项目,预算,完成\n\"首页, 改版\",12,true\n")

	code, out, err := runCLI(t, root, "table", "list", "表格/项目.csv")
	if code != 0 {
		t.Fatalf("table list: %s / %s", out, err)
	}
	if !strings.Contains(out, "项目") || !strings.Contains(out, "预算") {
		t.Fatalf("list output = %q", out)
	}

	code, jout, err := runCLI(t, root, "--json", "table", "list", "表格/项目.csv")
	if code != 0 {
		t.Fatalf("table list --json: %s / %s", jout, err)
	}
	var payload tableListOut
	if err := json.Unmarshal([]byte(jout), &payload); err != nil {
		t.Fatalf("json: %v", err)
	}
	if len(payload.Columns) != 3 || payload.Total != 1 || len(payload.Rows) != 1 {
		t.Fatalf("payload = %+v", payload)
	}
	if payload.Columns[1].Type != "number" || payload.Columns[2].Type != "checkbox" {
		t.Fatalf("types = %+v", payload.Columns)
	}

	code, out, err = runCLI(t, root, "table", "add-row", "表格/项目.csv")
	if code != 0 {
		t.Fatalf("table add-row: %s / %s", out, err)
	}
	code, jout, _ = runCLI(t, root, "--json", "table", "list", "表格/项目.csv")
	if code != 0 {
		t.Fatalf("list after add-row: %s", jout)
	}
	var after tableListOut
	if err := json.Unmarshal([]byte(jout), &after); err != nil {
		t.Fatalf("json: %v", err)
	}
	if after.Total != 2 {
		t.Fatalf("rows after add-row = %d", after.Total)
	}
	if len(after.Rows[1]) != 3 {
		t.Fatalf("empty row width = %d", len(after.Rows[1]))
	}
}

func TestTableViewsAndView(t *testing.T) {
	root := t.TempDir()
	rel := "任务.csv"
	writeDoc(t, root, rel, "任务,负责人,工时,状态\n\"页面\",张三,8,进行中\n\"接口\",李四,5,已完成\n\"评审\",张三,3,进行中\n")
	meta := &datatable.Meta{Fields: []datatable.FieldMeta{
		{Name: "任务", Type: "text"},
		{Name: "负责人", Type: "text"},
		{Name: "工时", Type: "number"},
		{Name: "状态", Type: "select", Options: []string{"进行中", "已完成"}},
		{Name: "成本", Type: "formula", Expression: "{工时}*100"},
	}, Views: []datatable.ViewMeta{
		{ID: "board", Name: "看板", Type: datatable.ViewBoard, BoardField: "状态"},
		{ID: "grp", Name: "分组表", Type: datatable.ViewTable, GroupBy: "负责人", Sort: []datatable.SortRule{{Column: "工时"}}},
	}}
	if err := datatable.SaveMeta(root, rel, meta); err != nil {
		t.Fatal(err)
	}

	code, jout, stderr := runCLI(t, root, "--json", "table", "views", rel)
	if code != 0 {
		t.Fatalf("table views: %s / %s", jout, stderr)
	}
	var views tableViewsOut
	if err := json.Unmarshal([]byte(jout), &views); err != nil {
		t.Fatal(err)
	}
	if len(views.Views) != 2 || views.Views[0].Name != "看板" {
		t.Fatalf("views = %+v", views.Views)
	}

	code, jout, stderr = runCLI(t, root, "--json", "table", "view", rel, "分组表")
	if code != 0 {
		t.Fatalf("table view: %s / %s", jout, stderr)
	}
	var view tableViewOut
	if err := json.Unmarshal([]byte(jout), &view); err != nil {
		t.Fatal(err)
	}
	if view.Total != 3 || len(view.Groups) != 2 {
		t.Fatalf("view = %+v", view)
	}
	wantCost := map[string]bool{"800": false, "500": false, "300": false}
	for _, g := range view.Groups {
		for _, row := range g.Rows {
			if len(row) != 5 {
				t.Fatalf("row width = %d: %+v", len(row), row)
			}
			if _, ok := wantCost[row[4]]; ok {
				wantCost[row[4]] = true
			}
		}
	}
	for cost, found := range wantCost {
		if !found {
			t.Errorf("formula cost %q missing", cost)
		}
	}

	_, out, _ := runCLI(t, root, "table", "view", rel, "分组表")
	if !strings.Contains(out, "张三（2）") {
		t.Fatalf("group header missing: %q", out)
	}

	code, _, _ = runCLI(t, root, "table", "view", rel, "不存在")
	if code != 1 {
		t.Fatalf("unknown view exit = %d, want 1", code)
	}

	// The formula column is metadata-only: the CSV header keeps four columns.
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "成本") {
		t.Fatalf("formula column leaked into CSV: %s", raw)
	}
}
