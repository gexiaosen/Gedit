package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gexiaosen/gedit/internal/datatable"
)

// seedSchemaCLI builds a four-column table with one saved board view grouped
// on 状态 and sorted on 工时, so delete/rename guards have real references.
func seedSchemaCLI(t *testing.T, root string) string {
	t.Helper()
	rel := "项目.csv"
	content := strings.Join([]string{
		"任务,工时,状态,截止日期",
		"首页改版,8,进行中,2026-12-18",
		"接口联调,5,已完成,2026-12-10",
	}, "\n") + "\n"
	writeDoc(t, root, rel, content)
	meta := &datatable.Meta{
		Fields: []datatable.FieldMeta{
			{Name: "任务", Type: "text"},
			{Name: "工时", Type: "number"},
			{Name: "状态", Type: "select", Options: []string{"进行中", "已完成"}},
			{Name: "截止日期", Type: "date"},
		},
		Views: []datatable.ViewMeta{{
			ID: "board", Name: "看板", Type: datatable.ViewBoard, BoardField: "状态",
			Sort: []datatable.SortRule{{Column: "工时"}},
		}},
	}
	if err := datatable.SaveMeta(root, rel, meta); err != nil {
		t.Fatal(err)
	}
	return rel
}

func TestCmdDatatableRenameFieldKeepsViewRefs(t *testing.T) {
	root := t.TempDir()
	rel := seedSchemaCLI(t, root)
	before, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))

	// Dry-run: CSV and metadata untouched.
	code, out, _ := runCLI(t, root, "--json", "datatable", "rename-field", rel,
		"--field", "工时", "--name", "预估工时")
	if code != 0 {
		t.Fatalf("rename dry-run: %s", out)
	}
	var plan map[string]any
	_ = json.Unmarshal([]byte(out), &plan)
	if plan["dry_run"] != true {
		t.Fatalf("dry-run payload = %+v", plan)
	}
	after, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if string(after) != string(before) {
		t.Fatal("dry-run 修改了 CSV")
	}

	// Apply: field renamed; the board view's sort follows the new name.
	code, out, _ = runCLI(t, root, "--json", "datatable", "rename-field", rel, "--apply",
		"--field", "工时", "--name", "预估工时")
	if code != 0 {
		t.Fatalf("rename apply: %s", out)
	}
	show := jsonPayloadMust(t, root, rel)
	found := false
	for _, f := range show["fields"].([]any) {
		m := f.(map[string]any)
		if m["name"] == "预估工时" {
			found = true
		}
		if m["name"] == "工时" {
			t.Fatal("旧字段名仍在 schema")
		}
	}
	if !found {
		t.Fatalf("重命名字段缺失: %+v", show["fields"])
	}
	views := show["views"].([]any)
	board := views[0].(map[string]any)
	sort := board["sort"].([]any)
	if sort[0].(map[string]any)["column"] != "预估工时" {
		t.Fatalf("视图排序引用未跟随改名: %+v", board["sort"])
	}

	// Boundary: missing field and duplicate new name are business failures.
	code, _, _ = runCLI(t, root, "datatable", "rename-field", rel, "--field", "不存在", "--name", "x")
	if code != exitBusiness {
		t.Fatalf("缺失字段应退出 1, got %d", code)
	}
	code, _, _ = runCLI(t, root, "datatable", "rename-field", rel, "--apply",
		"--field", "状态", "--name", "任务")
	if code != exitBusiness {
		t.Fatalf("重名应退出 1, got %d", code)
	}
}

func TestCmdDatatableDeleteFieldGuardsViewRefs(t *testing.T) {
	root := t.TempDir()
	rel := seedSchemaCLI(t, root)

	// 状态 is the board grouping column: delete is refused and lists refs.
	code, _, stderr := runCLI(t, root, "datatable", "delete-field", rel, "--field", "状态")
	if code != exitBusiness {
		t.Fatalf("被引用字段删除应退出 1, got %d", code)
	}
	if !strings.Contains(stderr, "视图") {
		t.Fatalf("拒绝信息未列出视图引用: %s", stderr)
	}
	show := jsonPayloadMust(t, root, rel)
	if len(show["fields"].([]any)) != 4 {
		t.Fatalf("拒绝后 schema 被改动: %+v", show["fields"])
	}

	// Forced delete drops the column and cleans the stale view reference.
	code, out, _ := runCLI(t, root, "--json", "datatable", "delete-field", rel, "--apply",
		"--field", "状态", "--force")
	if code != 0 {
		t.Fatalf("force delete: %s", out)
	}
	show = jsonPayloadMust(t, root, rel)
	if len(show["fields"].([]any)) != 3 {
		t.Fatalf("删除后字段数 = %+v", show["fields"])
	}
	board := show["views"].([]any)[0].(map[string]any)
	if bf, _ := board["boardField"].(string); bf != "" {
		t.Fatalf("视图分组引用未清理: %+v", board["boardField"])
	}

	// delete-col is the physical-column alias of delete-field.
	code, out, _ = runCLI(t, root, "--json", "datatable", "delete-col", rel, "--apply",
		"--field", "截止日期")
	if code != 0 {
		t.Fatalf("delete-col: %s", out)
	}
	show = jsonPayloadMust(t, root, rel)
	if len(show["fields"].([]any)) != 2 {
		t.Fatalf("delete-col 后字段数 = %+v", show["fields"])
	}

	// Boundary: unknown field is a business failure, not a usage error.
	code, _, _ = runCLI(t, root, "datatable", "delete-field", rel, "--field", "不存在")
	if code != exitBusiness {
		t.Fatalf("缺失字段应退出 1, got %d", code)
	}
}

func TestCmdDatatableReorderFieldAndAddField(t *testing.T) {
	root := t.TempDir()
	rel := seedSchemaCLI(t, root)

	// add-field is the schema alias of add-col; a new select column lands on apply.
	code, out, _ := runCLI(t, root, "--json", "datatable", "add-field", rel, "--apply",
		"--name", "优先级", "--type", "select", "--options", "高,中,低")
	if code != 0 {
		t.Fatalf("add-field: %s", out)
	}
	show := jsonPayloadMust(t, root, rel)
	if len(show["fields"].([]any)) != 5 {
		t.Fatalf("add-field 后字段数 = %+v", show["fields"])
	}

	// Reorder 任务 (index 0) to the end; physical cells follow the field move.
	code, out, _ = runCLI(t, root, "--json", "datatable", "reorder-field", rel, "--apply",
		"--field", "任务", "--index", "4")
	if code != 0 {
		t.Fatalf("reorder: %s", out)
	}
	show = jsonPayloadMust(t, root, rel)
	names := make([]string, 0, 5)
	for _, f := range show["fields"].([]any) {
		names = append(names, f.(map[string]any)["name"].(string))
	}
	want := []string{"工时", "状态", "截止日期", "优先级", "任务"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("字段顺序 = %v, want %v", names, want)
	}
	rows := jsonPayloadMustRows(t, root, rel)
	first := rows[0].([]any)
	// The 任务 cell moved with its field; the first row still pairs correctly.
	if last := first[len(first)-1].(string); last != "首页改版" {
		t.Fatalf("移动后首列单元格错位: %+v", first)
	}

	// Boundary: index out of range is a usage failure (exit 2), missing field
	// a business failure (exit 1).
	code, _, _ = runCLI(t, root, "datatable", "reorder-field", rel, "--field", "任务", "--index", "99")
	if code != exitUsage {
		t.Fatalf("越界位置应退出 2, got %d", code)
	}
	code, _, _ = runCLI(t, root, "datatable", "reorder-field", rel, "--field", "不存在", "--index", "1")
	if code != exitBusiness {
		t.Fatalf("缺失字段应退出 1, got %d", code)
	}
}

func TestCmdDatatableAddNoteField(t *testing.T) {
	root := t.TempDir()
	rel := seedSchemaCLI(t, root)

	code, out, _ := runCLI(t, root, "--json", "datatable", "add-field", rel, "--apply",
		"--name", "关联笔记", "--type", "note")
	if code != 0 {
		t.Fatalf("add-field note: %s", out)
	}
	show := jsonPayloadMust(t, root, rel)
	found := false
	for _, f := range show["fields"].([]any) {
		m := f.(map[string]any)
		if m["name"] == "关联笔记" && m["type"] == "note" {
			found = true
		}
	}
	if !found {
		t.Fatalf("note 字段未持久化: %+v", show["fields"])
	}
}

// jsonPayloadMust returns the `show` payload, failing the test on any CLI error.
func jsonPayloadMust(t *testing.T, root, rel string) map[string]any {
	t.Helper()
	code, out := jsonPayload(t, root, "datatable", "show", rel)
	if code != 0 {
		t.Fatalf("show: %s", out)
	}
	return out
}

func jsonPayloadMustRows(t *testing.T, root, rel string) []any {
	t.Helper()
	code, out := jsonPayload(t, root, "datatable", "rows", rel, "--limit", "10")
	if code != 0 {
		t.Fatalf("rows: %s", out)
	}
	return out["rows"].([]any)
}
