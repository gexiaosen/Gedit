package main

import (
	"strings"
	"testing"

	"github.com/gexiaosen/gedit/internal/datatable"
)

func seedDtP3App(t *testing.T) (*app, string) {
	t.Helper()
	root := t.TempDir()
	rel := "任务.csv"
	writeSeedFile(t, root, rel, strings.Join([]string{
		"任务,工时,开始,结束,状态",
		"首页,8,2026-12-01,2026-12-03,进行中",
		"接口,5,2026-12-05,,已完成",
	}, "\n")+"\n")
	meta := &datatable.Meta{Fields: []datatable.FieldMeta{
		{Name: "任务", Type: "text"},
		{Name: "工时", Type: "number"},
		{Name: "开始", Type: "date"},
		{Name: "结束", Type: "date"},
		{Name: "状态", Type: "select", Options: []string{"进行中", "已完成"}},
	}}
	if err := datatable.SaveMeta(root, rel, meta); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)
	openSeedDoc(t, a, rel)
	if a.dt == nil {
		t.Fatal("数据表未打开")
	}
	return a, rel
}

func TestDtNavigationClampsAndEditsSelected(t *testing.T) {
	a, _ := seedDtP3App(t)

	a.dtSelRow, a.dtSelCol = 0, 0
	a.dtNav(0, 1)
	if a.dtSelCol != 1 {
		t.Fatalf("列选择 = %d, want 1", a.dtSelCol)
	}
	a.dtNav(1, 0)
	if a.dtSelRow != 1 {
		t.Fatalf("行选择 = %d, want 1", a.dtSelRow)
	}
	// 越界导航夹在边界内。
	a.dtNav(100, 100)
	if a.dtSelRow != 1 || a.dtSelCol != 4 {
		t.Fatalf("夹取后选择 = (%d,%d)", a.dtSelRow, a.dtSelCol)
	}

	a.dtSelCol = 1
	a.dtBeginEditSelected()
	if a.dtEditRow != 1 || a.dtEditCol != 1 {
		t.Fatalf("编辑器定位 = (%d,%d)", a.dtEditRow, a.dtEditCol)
	}
}

func TestDtCellCommitValidationAndCancel(t *testing.T) {
	a, _ := seedDtP3App(t)

	a.dtSelRow, a.dtSelCol = 1, 1
	a.dtBeginEditSelected()

	// 非法数字：拒绝提交，保留原值，编辑器保持打开等待修正。
	a.dtEditDraft = "abc"
	a.dtCommitPending()
	if a.dtEditRow < 0 {
		t.Fatal("非法输入不应关闭编辑器")
	}
	if a.dtEditErr == "" {
		t.Fatal("应记录拒绝原因")
	}
	if got := a.dt.Rows[1][1]; got != "5" {
		t.Fatalf("原值被改写: %q", got)
	}

	// 合法提交：规范化编码写入，编辑器关闭。
	a.dtEditDraft = "6.00"
	a.dtCommitPending()
	if a.dtEditRow >= 0 {
		t.Fatal("合法提交应关闭编辑器")
	}
	if got := a.dt.Rows[1][1]; got != "6" {
		t.Fatalf("规范化单元格 = %q, want 6", got)
	}

	// Esc 取消草稿，不落盘。
	a.dtBeginEditSelected()
	a.dtEditDraft = "99"
	a.dtCancelEdit()
	if got := a.dt.Rows[1][1]; got != "6" {
		t.Fatalf("取消后单元格被修改: %q", got)
	}
}

func TestDtFormAddRecord(t *testing.T) {
	a, _ := seedDtP3App(t)
	a.dtWorking = datatable.ViewMeta{Type: datatable.ViewForm}

	before := len(a.dt.RenderView(a.dtWorking).Flat)
	if i := a.dt.AddRow(); i >= 0 {
		a.dtFormIdx = before
		a.tableDirty()
	}
	after := len(a.dt.RenderView(a.dtWorking).Flat)
	if after != before+1 {
		t.Fatalf("表单记录数 %d → %d", before, after)
	}
}

func TestDtGanttAppView(t *testing.T) {
	a, _ := seedDtP3App(t)
	a.dtWorking = datatable.ViewMeta{Type: datatable.ViewGantt, GanttStart: "开始", GanttEnd: "结束"}

	out := a.dt.RenderView(a.dtWorking)
	if len(out.Gantt) != 2 {
		t.Fatalf("甘特条 = %d, want 2", len(out.Gantt))
	}
	byTitle := map[string]datatable.GanttBar{}
	for _, b := range out.Gantt {
		byTitle[b.Title] = b
	}
	if byTitle["接口"].End != byTitle["接口"].Start {
		t.Fatalf("无结束日期的里程碑应收缩为一天: %+v", byTitle["接口"])
	}
	if out.GanttSpan[0] != "2026-12-01" || out.GanttSpan[1] != "2026-12-05" {
		t.Fatalf("甘特时间轴 = %+v", out.GanttSpan)
	}
}
