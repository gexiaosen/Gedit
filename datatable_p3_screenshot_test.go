package main

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/datatable"
)

// TestDatatableP3Screenshots renders the P3 datatable surfaces: type closure
// table, in-place cell editor, board, calendar, gantt and form. It is skipped
// unless GEDIT_WRITE_SHOTS=1 so the normal gate stays headless and fast.
func TestDatatableP3Screenshots(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the P3 datatable screenshots")
	}
	root := t.TempDir()
	rel := "任务.csv"
	writeSeedFile(t, root, rel, strings.Join([]string{
		"任务,状态,标签,工时,开始,结束,完成,链接,成本",
		"首页改版,进行中,后端|前端,8,2026-12-01,2026-12-03,true,https://example.com/home,",
		"接口联调,已完成,独立,5,2026-12-05,,false,#api,",
		"评审会议,进行中,前端,3,2026-12-09,2026-12-10,true,https://example.com/review,",
	}, "\n")+"\n")

	meta := &datatable.Meta{Fields: []datatable.FieldMeta{
		{Name: "任务", Type: "text"},
		{Name: "状态", Type: "select", Options: []string{"进行中", "已完成"}},
		{Name: "标签", Type: "multiselect", Options: []string{"后端", "前端", "独立"}},
		{Name: "工时", Type: "number"},
		{Name: "开始", Type: "date"},
		{Name: "结束", Type: "date"},
		{Name: "完成", Type: "checkbox"},
		{Name: "链接", Type: "url"},
		{Name: "成本", Type: "formula", Expression: "{工时}*2"},
	}, Views: []datatable.ViewMeta{
		{ID: "board", Name: "看板", Type: datatable.ViewBoard, BoardField: "状态"},
		{ID: "calendar", Name: "日历", Type: datatable.ViewCalendar, CalendarField: "开始"},
		{ID: "gantt", Name: "甘特", Type: datatable.ViewGantt, GanttStart: "开始", GanttEnd: "结束"},
		{ID: "form", Name: "表单", Type: datatable.ViewForm},
	}}
	if err := datatable.SaveMeta(root, rel, meta); err != nil {
		t.Fatal(err)
	}

	a := newApp(root)
	openSeedDoc(t, a, rel)
	if a.dt == nil {
		t.Fatal("datatable did not open")
	}

	shots := []struct {
		view   string
		name   string
		editor bool
	}{
		{"", "p3-types.png", false},
		{"", "p3-table-edit.png", true},
		{"看板", "p3-board.png", false},
		{"日历", "p3-calendar.png", false},
		{"甘特", "p3-gantt.png", false},
		{"表单", "p3-form.png", false},
	}
	for _, s := range shots {
		if s.view != "" {
			if v, ok := a.dt.ViewByName(s.view); ok {
				a.dtWorking = v
				a.dtViewPick = s.view
			}
		} else {
			a.dtWorking = a.dt.LegacyView()
		}
		a.invalidatePrepared()
		if s.editor {
			a.dtSelRow, a.dtSelCol = 0, 0
			a.dtBeginEditSelected()
			a.dtEditDraft = "首页改版（编辑中）"
		}
		tt := ui.NewTester(a.view, 1200, 800)
		saveScreenshot(t, tt, s.name)
	}
}
