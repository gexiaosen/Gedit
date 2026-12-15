package datatable

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeQueryTable(t *testing.T, root string) string {
	t.Helper()
	rel := "任务表.csv"
	csv := strings.Join([]string{
		"任务,状态,到期,负责人,工时",
		"任务A,open,2026-03-01,张三,5",
		"任务B,closed,2026-01-01,李四,3",
		"任务C,open,2026-02-01,王五,8",
		"任务D,open,2026-01-15,赵六,2",
	}, "\n")
	if err := os.MkdirAll(filepath.Join(root, filepath.Dir(rel)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, rel), []byte(csv), 0o644); err != nil {
		t.Fatal(err)
	}
	return rel
}

func TestParseQueryBlock(t *testing.T) {
	body := strings.Join([]string{
		"table: tasks",
		"filter: status = open",
		"columns: title, due, owner",
		"sort: due asc",
		"group: owner",
		"limit: 20",
		"# comment line",
		"",
	}, "\n")
	spec, err := ParseQueryBlock(body)
	if err != nil {
		t.Fatal(err)
	}
	if spec.Source != "tasks" || !spec.HasFilter || spec.Filter.Column != "status" || spec.Filter.Op != OpEqual {
		t.Fatalf("spec = %+v", spec)
	}
	if strings.Join(spec.Columns, ",") != "title,due,owner" {
		t.Fatalf("columns = %v", spec.Columns)
	}
	if len(spec.Sort) != 1 || spec.Sort[0].Column != "due" || spec.Sort[0].Desc {
		t.Fatalf("sort = %+v", spec.Sort)
	}
	if spec.GroupBy != "owner" || spec.Limit != 20 {
		t.Fatalf("group/limit = %q %d", spec.GroupBy, spec.Limit)
	}

	if _, err := ParseQueryBlock("filter: weird op x"); err == nil {
		t.Fatal("预期筛选解析错误")
	}
	if _, err := ParseQueryBlock("limit: abc"); err == nil {
		t.Fatal("预期 limit 错误")
	}
}

func TestExtractQueryBodies(t *testing.T) {
	md := "前言\n\n```query\ntable: a\n```\n\n正文\n\n```query\ntable: b\nlimit: 3\n```\n"
	bodies := ExtractQueryBodies(md)
	if len(bodies) != 2 {
		t.Fatalf("bodies = %d", len(bodies))
	}
	if !strings.Contains(bodies[0], "table: a") || !strings.Contains(bodies[1], "limit: 3") {
		t.Fatalf("bodies = %q", bodies)
	}
}

func TestRunQueryMemory(t *testing.T) {
	root := t.TempDir()
	rel := writeQueryTable(t, root)

	spec := QuerySpec{
		Source:    rel,
		HasFilter: true,
		Filter:    ColumnFilter{Column: "状态", Op: OpEqual, Value: "open"},
		Columns:   []string{"任务", "到期", "负责人"},
		Sort:      []SortRule{{Column: "到期"}},
		Limit:     2,
	}
	res, err := RunQuery(root, spec)
	if err != nil {
		t.Fatal(err)
	}
	if res.Backend != BackendCSV {
		t.Fatalf("backend = %s", res.Backend)
	}
	if res.Total != 3 {
		t.Fatalf("total = %d", res.Total)
	}
	if len(res.Rows) != 2 {
		t.Fatalf("rows = %d", len(res.Rows))
	}
	// Sorted by due ascending, limited to two: 2026-01-15 then 2026-02-01.
	want := [][]string{
		{"任务D", "2026-01-15", "赵六"},
		{"任务C", "2026-02-01", "王五"},
	}
	for i, row := range want {
		if strings.Join(res.Rows[i], "|") != strings.Join(row, "|") {
			t.Errorf("row %d = %q, want %q", i, res.Rows[i], row)
		}
	}
	if strings.Join(res.Columns, ",") != "任务,到期,负责人" {
		t.Fatalf("columns = %v", res.Columns)
	}
}

func TestRunQueryNoFilterAll(t *testing.T) {
	root := t.TempDir()
	rel := writeQueryTable(t, root)
	res, err := RunQuery(root, QuerySpec{Source: rel})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 4 || len(res.Rows) != 4 {
		t.Fatalf("total/rows = %d/%d", res.Total, len(res.Rows))
	}
}

func TestCSVStoreRoundtrip(t *testing.T) {
	root := t.TempDir()
	rel := writeQueryTable(t, root)
	store := NewStore(root, rel)
	if store.Kind() != BackendCSV {
		t.Fatalf("kind = %s", store.Kind())
	}
	rows, err := store.Rows(root, rel)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 || len(rows[0].Cells) != 5 {
		t.Fatalf("rows = %+v", rows)
	}
	tbl, err := store.Load(root, rel)
	if err != nil {
		t.Fatal(err)
	}
	tbl.AddRow()
	if err := store.Save(root, rel, tbl); err != nil {
		t.Fatal(err)
	}
	rows2, err := store.Rows(root, rel)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows2) != 5 {
		t.Fatalf("after save rows = %d", len(rows2))
	}
}
