package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gexiaosen/gedit/internal/datatable"
)

func seedDatatableCLI(t *testing.T, root string) string {
	t.Helper()
	rel := "项目.csv"
	content := strings.Join([]string{
		"任务,工时,状态,截止日期",
		"首页改版,8,进行中,2026-12-18",
		"接口联调,5,已完成,2026-12-10",
	}, "\n") + "\n"
	writeDoc(t, root, rel, content)
	meta := &datatable.Meta{Fields: []datatable.FieldMeta{
		{Name: "任务", Type: "text"},
		{Name: "工时", Type: "number"},
		{Name: "状态", Type: "select", Options: []string{"进行中", "已完成"}},
		{Name: "截止日期", Type: "date"},
	}}
	if err := datatable.SaveMeta(root, rel, meta); err != nil {
		t.Fatal(err)
	}
	return rel
}

func TestCmdDatatableListShowRows(t *testing.T) {
	root := t.TempDir()
	rel := seedDatatableCLI(t, root)

	code, out := jsonPayload(t, root, "datatable", "list")
	if code != 0 {
		t.Fatalf("list: %s", out)
	}
	tables, _ := out["tables"].([]any)
	if len(tables) != 1 {
		t.Fatalf("tables = %+v", tables)
	}

	code, out = jsonPayload(t, root, "datatable", "show", rel)
	if code != 0 {
		t.Fatalf("show: %s", out)
	}
	if out["rows"].(float64) != 2 {
		t.Fatalf("rows = %v", out["rows"])
	}
	fields, _ := out["fields"].([]any)
	if len(fields) != 4 {
		t.Fatalf("fields = %d", len(fields))
	}

	code, out = jsonPayload(t, root, "datatable", "rows", rel, "--limit", "1")
	if code != 0 {
		t.Fatalf("rows: %s", out)
	}
	if out["total"].(float64) != 2 || len(out["rows"].([]any)) != 1 {
		t.Fatalf("rows payload = %+v", out)
	}

	code, out = jsonPayload(t, root, "datatable", "types")
	if code != 0 {
		t.Fatalf("types: %s", out)
	}
	types, _ := out["types"].([]any)
	if len(types) != 10 {
		t.Fatalf("type count = %d", len(types))
	}
}

func TestCmdDatatableInsertUpdateDeleteRoundtrip(t *testing.T) {
	root := t.TempDir()
	rel := seedDatatableCLI(t, root)
	before, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))

	// Dry-run: nothing lands on disk.
	code, out, _ := runCLI(t, root, "--json", "datatable", "insert-row", rel,
		"--set", "任务=CLI 任务", "--set", "工时=9")
	if code != 0 {
		t.Fatalf("insert dry-run: %s", out)
	}
	var payload map[string]any
	_ = json.Unmarshal([]byte(out), &payload)
	if payload["dry_run"] != true {
		t.Fatalf("dry-run payload = %+v", payload)
	}
	after, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if string(after) != string(before) {
		t.Fatal("dry-run 修改了 CSV")
	}

	// Apply: row appears with canonical number encoding.
	code, out, _ = runCLI(t, root, "--json", "datatable", "insert-row", rel, "--apply",
		"--set", "任务=CLI 任务", "--set", "工时=9.00")
	if code != 0 {
		t.Fatalf("insert apply: %s", out)
	}
	code, rowsOut := jsonPayload(t, root, "datatable", "rows", rel)
	if code != 0 || rowsOut["total"].(float64) != 3 {
		t.Fatalf("rows after insert = %+v", rowsOut)
	}
	last := rowsOut["rows"].([]any)[2].([]any)
	if last[0].(string) != "CLI 任务" || last[1].(string) != "9" {
		t.Fatalf("inserted row = %+v", last)
	}

	// Update by key, dry-run then apply.
	code, _, stderr := runCLI(t, root, "datatable", "update-cell", rel,
		"--row", "key:CLI 任务", "--col", "工时", "--value", "12")
	if code != 0 {
		t.Fatalf("update dry-run: %s", stderr)
	}
	code, out, _ = runCLI(t, root, "--json", "datatable", "update-cell", rel, "--apply",
		"--row", "key:CLI 任务", "--col", "工时", "--value", "12")
	if code != 0 {
		t.Fatalf("update apply: %s", out)
	}

	// Illegal input and missing targets are business failures, no partial write.
	code, _, _ = runCLI(t, root, "datatable", "update-cell", rel, "--apply",
		"--row", "key:CLI 任务", "--col", "工时", "--value", "abc")
	if code != exitBusiness {
		t.Fatalf("非法数字应退出 1, got %d", code)
	}
	code, _, _ = runCLI(t, root, "datatable", "update-cell", rel, "--apply",
		"--row", "key:不存在", "--col", "工时", "--value", "1")
	if code != exitBusiness {
		t.Fatalf("缺失行应退出 1, got %d", code)
	}
	code, _, _ = runCLI(t, root, "datatable", "update-cell", rel, "--apply",
		"--row", "1", "--col", "不存在列", "--value", "1")
	if code != exitBusiness {
		t.Fatalf("缺失列应退出 1, got %d", code)
	}

	// Delete by key.
	code, out, _ = runCLI(t, root, "--json", "datatable", "delete-row", rel, "--apply", "--row", "key:CLI 任务")
	if code != 0 {
		t.Fatalf("delete: %s", out)
	}
	code, rowsAfterDelete := jsonPayload(t, root, "datatable", "rows", rel)
	if rowsAfterDelete["total"].(float64) != 2 {
		t.Fatalf("rows after delete = %v", rowsAfterDelete["total"])
	}
}

func TestCmdDatatableAddColSetView(t *testing.T) {
	root := t.TempDir()
	rel := seedDatatableCLI(t, root)

	code, out, _ := runCLI(t, root, "--json", "datatable", "add-col", rel, "--apply",
		"--name", "优先级", "--type", "select", "--options", "高,中,低")
	if code != 0 {
		t.Fatalf("add-col: %s", out)
	}
	code, showOut := jsonPayload(t, root, "datatable", "show", rel)
	if code != 0 {
		t.Fatalf("show: %+v", showOut)
	}
	found := false
	for _, f := range showOut["fields"].([]any) {
		m := f.(map[string]any)
		if m["name"] == "优先级" && m["type"] == "select" {
			found = true
		}
	}
	if !found {
		t.Fatalf("新列未出现在 schema: %+v", showOut["fields"])
	}

	// set-view dry-run leaves metadata untouched; apply persists the view.
	code, out, _ = runCLI(t, root, "--json", "datatable", "set-view", rel,
		"--name", "看板", "--type", "board", "--board-field", "状态")
	if code != 0 {
		t.Fatalf("set-view dry-run: %s", out)
	}
	var plan map[string]any
	_ = json.Unmarshal([]byte(out), &plan)
	if plan["dry_run"] != true {
		t.Fatalf("set-view dry-run = %+v", plan)
	}

	code, out, _ = runCLI(t, root, "--json", "datatable", "set-view", rel, "--apply",
		"--name", "看板", "--type", "board", "--board-field", "状态",
		"--sort-col", "工时", "--filter-col", "状态", "--filter-op", "eq", "--filter-value", "进行中")
	if code != 0 {
		t.Fatalf("set-view apply: %s", out)
	}
	code, viewOut := jsonPayload(t, root, "datatable", "show", rel)
	if code != 0 {
		t.Fatalf("show after view: %+v", viewOut)
	}
	views, _ := viewOut["views"].([]any)
	if len(views) != 1 {
		t.Fatalf("views = %+v", views)
	}

	// Referencing an unknown field is a business error even on dry-run.
	code, _, _ = runCLI(t, root, "datatable", "set-view", rel, "--name", "坏视图", "--board-field", "缺失列")
	if code != exitBusiness {
		t.Fatalf("未知字段应退出 1, got %d", code)
	}
}
