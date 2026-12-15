package datatable

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func writeTestCSV(t *testing.T, root, rel, src string) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestViewMetaRoundtripAndCorruptFallback(t *testing.T) {
	root := t.TempDir()
	rel := "项目.csv"
	writeTestCSV(t, root, rel, "项目,预算,状态,截止日期\n\"首页改版\",12800,进行中,2026-12-20\n")

	meta := &Meta{Fields: []FieldMeta{
		{Name: "项目", Type: "text"},
		{Name: "预算", Type: "number"},
		{Name: "状态", Type: "select", Options: []string{"进行中", "已完成"}},
	}, Views: []ViewMeta{
		{ID: "v-board", Name: "看板", Type: ViewBoard, BoardField: "状态"},
		{ID: "v-cal", Name: "日历", Type: ViewCalendar, CalendarField: "截止日期"},
	}, LastView: "日历"}
	if err := SaveMeta(root, rel, meta); err != nil {
		t.Fatal(err)
	}
	tbl, err := Load(root, rel)
	if err != nil {
		t.Fatal(err)
	}
	views := tbl.MetaViews()
	if len(views) != 2 {
		t.Fatalf("views = %+v", views)
	}
	if v, ok := tbl.ViewByName("看板"); !ok || v.Type != ViewBoard || v.BoardField != "状态" {
		t.Fatalf("board view = %+v", v)
	}
	if tbl.MetaLastView() != "日历" {
		t.Fatalf("last view = %q", tbl.MetaLastView())
	}

	// Corrupt metadata falls back to an empty default instead of failing.
	if err := os.WriteFile(MetaPath(root, rel), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	bad, err := Load(root, rel)
	if err != nil {
		t.Fatalf("corrupt meta must not error: %v", err)
	}
	if len(bad.MetaViews()) != 0 || bad.MetaLastView() != "" {
		t.Fatalf("corrupt meta fallback = %+v", bad.MetaViews())
	}
}

// TestLegacyV1Compat ensures a v1 metadata file (fields / sortColumn /
// sortDesc only, no views array) still opens with its saved sort, and the
// rendered view pipeline works on top of it.
func TestLegacyV1Compat(t *testing.T) {
	root := t.TempDir()
	rel := "老表.csv"
	writeTestCSV(t, root, rel, "项目,预算\nA,12\nB,5\n")
	legacy := `{"version":1,"fields":[{"name":"项目","type":"text"},{"name":"预算","type":"number"}],"sortColumn":"预算","sortDesc":true}`
	metaFile := MetaPath(root, rel)
	if err := os.MkdirAll(filepath.Dir(metaFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(metaFile, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	tbl, err := Load(root, rel)
	if err != nil {
		t.Fatal(err)
	}
	if len(tbl.MetaViews()) != 0 {
		t.Fatalf("legacy file must not carry views: %+v", tbl.MetaViews())
	}
	legacyView := tbl.LegacyView()
	if len(legacyView.Sort) != 1 || legacyView.Sort[0].Column != "预算" || !legacyView.Sort[0].Desc {
		t.Fatalf("legacy sort = %+v", legacyView.Sort)
	}
	out := tbl.RenderView(legacyView)
	if len(out.Flat) != 2 || out.Flat[0].Cells[1] != "12" {
		t.Fatalf("legacy render = %+v", out.Flat)
	}
}

func TestMultiColumnSort(t *testing.T) {
	tbl := &Table{Rel: "r.csv", Fields: []Field{
		{Name: "名称", Type: TypeText},
		{Name: "部门", Type: TypeText},
		{Name: "数量", Type: TypeNumber},
	}, Rows: [][]string{
		{"甲", "A", "2"},
		{"乙", "B", "2"},
		{"丙", "A", "1"},
		{"丁", "B", "1"},
	}}
	v := ViewMeta{Sort: []SortRule{
		{Column: "部门"},
		{Column: "数量", Desc: true},
	}}
	out := tbl.RenderView(v)
	want := []string{"甲", "丙", "乙", "丁"}
	for i, r := range out.Flat {
		if r.Cells[0] != want[i] {
			t.Fatalf("row %d = %q, want %q (all: %+v)", i, r.Cells[0], want[i], out.Flat)
		}
	}
}

func TestColumnFilters(t *testing.T) {
	tbl := &Table{Rel: "r.csv", Fields: []Field{
		{Name: "名称", Type: TypeText},
		{Name: "数量", Type: TypeNumber},
		{Name: "日期", Type: TypeDate},
	}, Rows: [][]string{
		{"苹果", "10", "2026-01-02"},
		{"香蕉", "2", "2026-03-01"},
		{"橙子", "20", "2026-01-15"},
		{"芒果", "7", "2026-03-02"},
		{"", "5", "2026-02-01"},
	}}
	cases := []struct {
		name string
		fl   ColumnFilter
		want int
	}{
		{"等于", ColumnFilter{Column: "名称", Op: OpEqual, Value: "香蕉"}, 1},
		{"包含", ColumnFilter{Column: "名称", Op: OpContains, Value: "果"}, 2},
		{"为空", ColumnFilter{Column: "名称", Op: OpEmpty}, 1},
		{"非空", ColumnFilter{Column: "名称", Op: OpNotEmpty}, 4},
		{"数字大于", ColumnFilter{Column: "数量", Op: OpGreater, Value: "5"}, 3},
		{"数字小于", ColumnFilter{Column: "数量", Op: OpLess, Value: "5"}, 1},
		{"日期大于", ColumnFilter{Column: "日期", Op: OpGreater, Value: "2026-02-01"}, 2},
	}
	for _, tc := range cases {
		out := tbl.RenderView(ViewMeta{Filter: FilterSet{Columns: []ColumnFilter{tc.fl}}})
		if len(out.Flat) != tc.want {
			t.Errorf("%s: matched %d, want %d (%+v)", tc.name, len(out.Flat), tc.want, out.Flat)
		}
	}
}

func TestGroupCounts(t *testing.T) {
	tbl := &Table{Rel: "r.csv", Fields: []Field{
		{Name: "名称", Type: TypeText},
		{Name: "部门", Type: TypeText},
	}, Rows: [][]string{
		{"甲", "A"},
		{"乙", "B"},
		{"丙", "A"},
		{"丁", ""},
	}}
	out := tbl.RenderView(ViewMeta{GroupBy: "部门"})
	if len(out.Groups) != 3 {
		t.Fatalf("groups = %+v", out.Groups)
	}
	want := map[string]int{"A": 2, "B": 1, emptyGroupLabel: 1}
	for _, g := range out.Groups {
		if g.Count != want[g.Key] {
			t.Errorf("group %q count = %d, want %d", g.Key, g.Count, want[g.Key])
		}
	}
}

func formulaTable() *Table {
	return &Table{Rel: "r.csv", Fields: []Field{
		{Name: "单价", Type: TypeNumber},
		{Name: "数量", Type: TypeNumber},
		{Name: "备注", Type: TypeText},
		{Name: "金额", Type: TypeFormula, Expression: "{单价}*{数量}"},
	}, Rows: [][]string{
		{"10", "3", "买"},
		{"20", "6", ""},
	}}
}

func TestFormulaEvaluation(t *testing.T) {
	tbl := formulaTable()
	// Arithmetic and computed display.
	if v, err := tbl.EvalFormula(3, tbl.Rows[0]); err != nil || v != "30" {
		t.Fatalf("金额 row0 = %q, %v", v, err)
	}
	if v, err := tbl.EvalFormula(3, tbl.Rows[1]); err != nil || v != "120" {
		t.Fatalf("金额 row1 = %q, %v", v, err)
	}

	// round, nested if, comparison, contains, date normalisation.
	roundTbl := &Table{Rel: "r.csv", Fields: []Field{
		{Name: "单价", Type: TypeNumber},
		{Name: "数量", Type: TypeNumber},
		{Name: "净额", Type: TypeFormula, Expression: "round({单价}*{数量}*0.9, 2)"},
	}, Rows: [][]string{{"20", "6"}}}
	if v, err := roundTbl.EvalFormula(2, roundTbl.Rows[0]); err != nil || v != "108" {
		t.Fatalf("round = %q, %v", v, err)
	}

	nested := &Table{Rel: "r.csv", Fields: []Field{
		{Name: "单价", Type: TypeNumber},
		{Name: "数量", Type: TypeNumber},
		{Name: "合计", Type: TypeFormula, Expression: "round(if({数量}>2, {单价}*{数量}, 0), 2)"},
	}, Rows: [][]string{{"20", "6"}}}
	if v, err := nested.EvalFormula(2, nested.Rows[0]); err != nil || v != "120" {
		t.Fatalf("nested if/round = %q, %v", v, err)
	}

	dateTbl := &Table{Rel: "r.csv", Fields: []Field{
		{Name: "D", Type: TypeFormula, Expression: "date(\"2026/1/2\")"},
	}, Rows: [][]string{{}}}
	if v, err := dateTbl.EvalFormula(0, dateTbl.Rows[0]); err != nil || v != "2026-01-02" {
		t.Fatalf("date = %q, %v", v, err)
	}
}

func TestFormulaErrors(t *testing.T) {
	errs := map[string]string{
		"除以零":   "10/0",
		"未知字段":  "{不存在}",
		"未知函数":  "foo(1)",
		"非法表达式": "1 +",
		"未闭合括号": "(1 + 2",
	}
	for name, expr := range errs {
		tbl := &Table{Rel: "r.csv", Fields: []Field{
			{Name: "X", Type: TypeFormula, Expression: expr},
		}, Rows: [][]string{{}}}
		if _, err := tbl.EvalFormula(0, tbl.Rows[0]); err == nil {
			t.Errorf("%s (%q): expected error", name, expr)
		}
		cells := tbl.ComputedCells(tbl.Rows[0])
		if cells[0] != FormulaErrorLabel {
			t.Errorf("%s: cell = %q, want %s", name, cells[0], FormulaErrorLabel)
		}
	}

	// Cyclic reference: A references B, B references A.
	cycle := &Table{Rel: "r.csv", Fields: []Field{
		{Name: "A", Type: TypeFormula, Expression: "{B}+1"},
		{Name: "B", Type: TypeFormula, Expression: "{A}+1"},
	}, Rows: [][]string{{}}}
	if _, err := cycle.EvalFormula(0, cycle.Rows[0]); err == nil {
		t.Fatal("cyclic reference must fail")
	}
}

// TestFormulaVirtualColumnKeepsCSVRaw verifies formula definitions live in
// metadata only: the serialized CSV has no formula header or stored cell.
func TestFormulaVirtualColumnKeepsCSVRaw(t *testing.T) {
	tbl := &Table{Rel: "r.csv", Fields: []Field{
		{Name: "单价", Type: TypeNumber},
		{Name: "数量", Type: TypeNumber},
		{Name: "金额", Type: TypeFormula, Expression: "{单价}*{数量}"},
	}, Rows: [][]string{{"10", "3"}}}
	out, err := tbl.SerializeCSV()
	if err != nil {
		t.Fatal(err)
	}
	header := strings.SplitN(out, "\n", 2)[0]
	if strings.Contains(header, "金额") {
		t.Fatalf("formula column leaked into CSV header: %s", header)
	}
	header2, rows, err := ParseCSV(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(header2) != 2 || len(rows[0]) != 2 {
		t.Fatalf("CSV width = %d/%d", len(header2), len(rows[0]))
	}
	if rows[0][0] != "10" || rows[0][1] != "3" {
		t.Fatalf("raw row rewritten: %+v", rows[0])
	}
}

func TestRelationResolve(t *testing.T) {
	root := t.TempDir()
	writeTestCSV(t, root, "员工.csv", "姓名,部门\n张三,平台\n李四,后端\n")
	writeTestCSV(t, root, "任务.csv", "任务,负责人\n首页,员工.csv@张三\n")

	ref, target, idx, status := ResolveRelation(root, "员工.csv@张三")
	if status != RelOK || idx != 0 || target == nil || ref.Key != "张三" {
		t.Fatalf("ok resolve = %+v idx=%d status=%v", ref, idx, status)
	}

	_, _, _, status = ResolveRelation(root, "员工.csv@王五")
	if status != RelMissingRow {
		t.Fatalf("missing row status = %v", status)
	}
	_, _, _, status = ResolveRelation(root, "不存在.csv@张三")
	if status != RelMissingTarget {
		t.Fatalf("missing target status = %v", status)
	}
	_, _, _, status = ResolveRelation(root, "不是关联")
	if status != RelInvalidFormat {
		t.Fatalf("malformed status = %v", status)
	}
	_, _, _, status = ResolveRelation(root, "")
	if status != RelUnset {
		t.Fatalf("empty status = %v", status)
	}
}

func TestBoardAndCalendarLayout(t *testing.T) {
	tbl := &Table{Rel: "r.csv", Fields: []Field{
		{Name: "任务", Type: TypeText},
		{Name: "状态", Type: TypeSelect, Options: []string{"进行中", "已完成"}},
		{Name: "截止", Type: TypeDate},
	}, Rows: [][]string{
		{"首页", "进行中", "2026-12-20"},
		{"接口", "已完成", "2026-11-30"},
		{"评审", "进行中", "2026-12-20"},
	}}
	board := tbl.RenderView(ViewMeta{Type: ViewBoard, BoardField: "状态"})
	if len(board.BoardColumns) != 2 {
		t.Fatalf("board lanes = %+v", board.BoardColumns)
	}
	byTitle := map[string]int{}
	for _, col := range board.BoardColumns {
		byTitle[col.Title] = len(col.Rows)
	}
	if byTitle["进行中"] != 2 || byTitle["已完成"] != 1 {
		t.Fatalf("lane counts = %+v", byTitle)
	}

	cal := tbl.RenderView(ViewMeta{Type: ViewCalendar, CalendarField: "截止"})
	if len(cal.Calendar["2026-12-20"]) != 2 || len(cal.Calendar["2026-11-30"]) != 1 {
		t.Fatalf("calendar buckets = %+v", cal.Calendar)
	}
}

func TestDatatable100kPerformance(t *testing.T) {
	root := t.TempDir()
	rel := "大表.csv"
	var b strings.Builder
	b.WriteString("项目,部门,数量\n")
	for i := 0; i < 100000; i++ {
		fmt.Fprintf(&b, "项目%d,部门%d,%d\n", i, i%3, i%100)
	}
	writeTestCSV(t, root, rel, b.String())
	meta := &Meta{Fields: []FieldMeta{
		{Name: "项目", Type: "text"},
		{Name: "部门", Type: "text"},
		{Name: "数量", Type: "number"},
		{Name: "成本", Type: "formula", Expression: "{数量}*2"},
	}}
	if err := SaveMeta(root, rel, meta); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	tbl, err := Load(root, rel)
	if err != nil {
		t.Fatal(err)
	}
	out := tbl.RenderView(ViewMeta{
		GroupBy: "部门",
		Sort:    []SortRule{{Column: "数量"}},
	})
	elapsed := time.Since(start)
	if len(out.Flat) != 100000 {
		t.Fatalf("rows = %d", len(out.Flat))
	}
	if len(out.Groups) != 3 {
		t.Fatalf("groups = %d", len(out.Groups))
	}
	for _, r := range out.Flat {
		if r.Cells[3] == FormulaErrorLabel {
			t.Fatalf("formula error on row %d", r.Idx)
		}
	}
	t.Logf("100k rows load + render (group, sort, formula): %v", elapsed)
	if elapsed > 5*time.Second {
		t.Fatalf("render too slow: %v", elapsed)
	}
}

func BenchmarkRender100k(b *testing.B) {
	rows := make([][]string, 100000)
	for i := range rows {
		rows[i] = []string{fmt.Sprintf("项目%d", i), strconv.Itoa(i % 3), strconv.Itoa(i % 100)}
	}
	tbl := &Table{Rel: "r.csv", Fields: []Field{
		{Name: "项目", Type: TypeText},
		{Name: "部门", Type: TypeText},
		{Name: "数量", Type: TypeNumber},
		{Name: "成本", Type: TypeFormula, Expression: "{数量}*2"},
	}, Rows: rows}
	v := ViewMeta{GroupBy: "部门", Sort: []SortRule{{Column: "数量"}}}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := tbl.RenderView(v)
		if len(out.Flat) != 100000 {
			b.Fatalf("rows = %d", len(out.Flat))
		}
	}
}
