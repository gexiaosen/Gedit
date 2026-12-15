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

func TestTablePagePagination(t *testing.T) {
	root := t.TempDir()
	writeDoc(t, root, "任务.csv", "任务,负责人,工时\n首页,张三,8\n接口,李四,5\n评审,张三,3\n备份,王五,2\n联调,赵六,9\n")

	code, jout, err := runCLI(t, root, "--json", "table", "page", "任务.csv", "--offset", "1", "--limit", "2")
	if code != 0 {
		t.Fatalf("table page: %s / %s", jout, err)
	}
	var page tablePageOut
	if err := json.Unmarshal([]byte(jout), &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 5 || page.Offset != 1 || page.Limit != 2 || len(page.Rows) != 2 {
		t.Fatalf("page = %+v", page)
	}
	if page.Rows[0][0] != "接口" {
		t.Fatalf("first window row = %q", page.Rows[0][0])
	}

	code, jout, _ = runCLI(t, root, "--json", "table", "page", "任务.csv", "--offset", "100", "--limit", "5")
	if code != 0 {
		t.Fatalf("page past end: %s", jout)
	}
	var past tablePageOut
	_ = json.Unmarshal([]byte(jout), &past)
	if past.Total != 5 || len(past.Rows) != 0 || past.Truncated {
		t.Fatalf("past-end page = %+v", past)
	}
}

func TestTableExportImportXLSXRoundTrip(t *testing.T) {
	root := t.TempDir()
	writeDoc(t, root, "任务.csv", "任务,工时,完成\n\"首页, 改版\",8,true\n\"接口联调\",5,false\n")

	xlsxPath := filepath.Join(t.TempDir(), "out.xlsx")
	code, out, stderr := runCLI(t, root, "table", "export-xlsx", "任务.csv", xlsxPath)
	if code != 0 {
		t.Fatalf("export-xlsx: %s / %s", out, stderr)
	}
	if _, err := os.Stat(xlsxPath); err != nil {
		t.Fatalf("xlsx not written: %v", err)
	}

	code, jout, stderr := runCLI(t, root, "--json", "table", "import-xlsx", xlsxPath, "往返.csv")
	if code != 0 {
		t.Fatalf("import-xlsx: %s / %s", jout, stderr)
	}
	var imported map[string]any
	_ = json.Unmarshal([]byte(jout), &imported)
	if imported["rows"].(float64) != 2 {
		t.Fatalf("imported rows = %v", imported["rows"])
	}

	code, jout, stderr = runCLI(t, root, "--json", "table", "page", "往返.csv")
	if code != 0 {
		t.Fatalf("page imported: %s / %s", jout, stderr)
	}
	var page tablePageOut
	if err := json.Unmarshal([]byte(jout), &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || page.Columns[0].Name != "任务" {
		t.Fatalf("imported page = %+v", page)
	}
	if page.Rows[0][0] != "首页, 改版" || page.Rows[0][1] != "8" {
		t.Fatalf("imported row = %q", page.Rows[0])
	}

	csvPath := filepath.Join(t.TempDir(), "export.csv")
	if code, out, stderr := runCLI(t, root, "table", "export-csv", "任务.csv", csvPath); code != 0 {
		t.Fatalf("export-csv: %s / %s", out, stderr)
	}
	data, err := os.ReadFile(csvPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "任务") || !strings.Contains(string(data), "工时") {
		t.Fatalf("exported csv = %q", data)
	}
}

func TestTableFolderSource(t *testing.T) {
	root := t.TempDir()
	writeDoc(t, root, "files/a.md", "笔记首行\n正文")
	writeDoc(t, root, "files/b.txt", "文本首行")
	writeDoc(t, root, "files/.hidden", "隐藏")

	code, jout, stderr := runCLI(t, root, "--json", "table", "page", "files")
	if code != 0 {
		t.Fatalf("table page folder: %s / %s", jout, stderr)
	}
	var page tablePageOut
	if err := json.Unmarshal([]byte(jout), &page); err != nil {
		t.Fatal(err)
	}
	if !page.ReadOnly || page.Total != 2 {
		t.Fatalf("folder page = %+v", page)
	}
	names := []string{page.Rows[0][0], page.Rows[1][0]}
	if names[0] != "a.md" || names[1] != "b.txt" {
		t.Fatalf("folder rows = %v", names)
	}
	if page.Rows[0][3] != "笔记首行" {
		t.Fatalf("first line = %q", page.Rows[0][3])
	}

	code, out, _ := runCLI(t, root, "table", "list", "files")
	if code != 0 || !strings.Contains(out, "文件名") {
		t.Fatalf("folder list: %s", out)
	}
}

func TestTableMigrateDryRunQueryAndSQLGuard(t *testing.T) {
	root := t.TempDir()
	writeDoc(t, root, "tasks.csv", "标题,状态,到期\n任务A,open,2026-03-01\n任务B,closed,2026-01-01\n任务C,open,2026-02-01\n")
	md := "概览\n\n```query\ntable: tasks.csv\nfilter: 状态 = open\ncolumns: 标题, 到期\nsort: 到期 asc\nlimit: 2\n```\n"
	writeDoc(t, root, "report.md", md)

	code, out, err := runCLI(t, root, "table", "migrate-sqlite", "--dry-run", "tasks.csv")
	if code != 0 {
		t.Fatalf("migrate dry-run: %s / %s", out, err)
	}
	if !strings.Contains(out, "备份") {
		t.Fatalf("dry-run output = %q", out)
	}

	code, out, err = runCLI(t, root, "table", "query", "report.md")
	if code != 0 {
		t.Fatalf("query: %s / %s", out, err)
	}
	if !strings.Contains(out, "2 行 · 来源 tasks.csv") {
		t.Fatalf("query output = %q", out)
	}
	if !strings.Contains(out, "2026-02-01") {
		t.Fatalf("query rows = %q", out)
	}

	code, jout, err := runCLI(t, root, "--json", "table", "query", "report.md")
	if code != 0 {
		t.Fatalf("query json: %s / %s", jout, err)
	}
	if !strings.Contains(jout, `"total":2`) {
		t.Fatalf("query json = %s", jout)
	}

	// SQL is only offered by the SQLite backend; a CSV-backed table reports
	// a capability failure rather than scanning rows itself.
	code, _, _ = runCLI(t, root, "table", "sql", "tasks.csv", "SELECT * FROM rows")
	if code == 0 {
		t.Fatal("CSV 后端不应支持 SQL 查询")
	}

	// Without the sqlite driver compiled, export fails clearly instead of
	// silently writing a CSV renamed to .db.
	code, _, _ = runCLI(t, root, "table", "export-sqlite", "tasks.csv", "--out", filepath.Join(root, "x.db"))
	if code == 0 {
		t.Fatal("未编译 SQLite 时导出应失败")
	}
}
