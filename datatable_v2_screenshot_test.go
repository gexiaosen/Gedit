package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/datatable"
)

func writeSeedFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestDatatableV2Screenshots renders every v2 view through the headless
// tester and saves one bitmap per view, covering the grouped/filtered table,
// board, calendar, form, formula column and relation chip.
func TestDatatableV2Screenshots(t *testing.T) {
	root := t.TempDir()
	rel := "任务.csv"
	writeSeedFile(t, root, rel, strings.Join([]string{
		"任务,负责人,工时,状态,截止日期,对接人",
		"首页改版,张三,8,进行中,2026-12-18,员工.csv@张三",
		"接口联调,李四,5,已完成,2026-12-10,员工.csv@李四",
		"评审会议,张三,3,进行中,2026-12-19,员工.csv@不存在",
		"数据备份,王五,2,进行中,2026-12-17,离职.csv@王五",
	}, "\n")+"\n")
	writeSeedFile(t, root, "员工.csv", "姓名,部门\n张三,平台\n李四,后端\n")

	meta := &datatable.Meta{Fields: []datatable.FieldMeta{
		{Name: "任务", Type: "text"},
		{Name: "负责人", Type: "text"},
		{Name: "工时", Type: "number"},
		{Name: "状态", Type: "select", Options: []string{"进行中", "已完成"}},
		{Name: "截止日期", Type: "date"},
		{Name: "成本", Type: "formula", Expression: "{工时}*100"},
		{Name: "对接人", Type: "relation"},
	}, Views: []datatable.ViewMeta{
		{ID: "group", Name: "分组表", Type: datatable.ViewTable, GroupBy: "负责人",
			Filter: FilterSetOneColumn("状态", datatable.OpEqual, "进行中"),
			Sort:   []datatable.SortRule{{Column: "工时"}}},
		{ID: "board", Name: "看板", Type: datatable.ViewBoard, BoardField: "状态"},
		{ID: "calendar", Name: "日历", Type: datatable.ViewCalendar, CalendarField: "截止日期"},
		{ID: "form", Name: "表单", Type: datatable.ViewForm},
		{ID: "formula", Name: "公式列", Type: datatable.ViewTable, VisibleFields: []string{"任务", "工时", "成本"}},
		{ID: "relation", Name: "关联列", Type: datatable.ViewTable, VisibleFields: []string{"任务", "对接人"}},
	}}
	if err := datatable.SaveMeta(root, rel, meta); err != nil {
		t.Fatal(err)
	}

	a := newApp(root)
	for i := range a.lib.Files {
		if a.lib.Files[i].Rel == rel {
			a.open(a.lib.Files[i])
			break
		}
	}
	if a.dt == nil {
		t.Fatal("datatable did not open")
	}

	shots := []struct{ view, name string }{
		{"分组表", "v2-table-group-filter.png"},
		{"看板", "v2-board.png"},
		{"日历", "v2-calendar.png"},
		{"表单", "v2-form.png"},
		{"公式列", "v2-formula.png"},
		{"关联列", "v2-relation.png"},
	}
	for _, s := range shots {
		if v, ok := a.dt.ViewByName(s.view); ok {
			a.dtWorking = v
			a.dtViewPick = s.view
		}
		tt := ui.NewTester(a.view, 1120, 760)
		if !tt.HasText(s.view) {
			t.Logf("view %q: texts %q", s.view, tt.Texts())
		}
		saveScreenshot(t, tt, s.name)
	}
}

// FilterSetOneColumn is a small helper so the seed metadata reads clearly.
func FilterSetOneColumn(column, op, value string) datatable.FilterSet {
	return datatable.FilterSet{Columns: []datatable.ColumnFilter{
		{Column: column, Op: op, Value: value},
	}}
}
