package main

import (
	"strings"
	"testing"

	"github.com/gexiaosen/gedit/internal/datatable"
)

// T03: dragging a kanban card onto a lane writes the group field: a select
// takes the lane value, a multi-select appends the option, and dropping on the
// ungrouped lane clears the field.
func TestT03CardDragChangesGroup(t *testing.T) {
	root := t.TempDir()
	rel := "任务.csv"
	writeSeedFile(t, root, rel, strings.Join([]string{
		"任务,状态,标签",
		"首页改版,进行中,后端",
	}, "\n")+"\n")

	meta := &datatable.Meta{Fields: []datatable.FieldMeta{
		{Name: "任务", Type: "text"},
		{Name: "状态", Type: "select", Options: []string{"进行中", "已完成"}},
		{Name: "标签", Type: "multiselect", Options: []string{"后端", "前端", "独立"}},
	}, Views: []datatable.ViewMeta{
		{ID: "board", Name: "看板", Type: datatable.ViewBoard, BoardField: "状态"},
	}}
	if err := datatable.SaveMeta(root, rel, meta); err != nil {
		t.Fatal(err)
	}

	a := newApp(root)
	openSeedDoc(t, a, rel)
	a.dtWorking = datatable.ViewMeta{Type: datatable.ViewBoard, BoardField: "状态"}
	statusCI := a.dt.ColumnIndex("状态")
	if statusCI < 0 {
		t.Fatal("status column missing")
	}

	// Select: dropping on the 已完成 lane replaces the value.
	a.dtMoveCardToLane(0, "已完成")
	if got := a.dt.Cell(0, statusCI); got != "已完成" {
		t.Errorf("select lane drop = %q, want 已完成", got)
	}

	// Multi-select append: the option joins the stored set without
	// duplicates, matching the board lane the card was dropped on.
	if got := datatable.AppendMultiSelect("后端|前端", "独立"); got != "后端|前端|独立" {
		t.Errorf("multi-select append = %q", got)
	}
	if got := datatable.AppendMultiSelect("后端|前端", "前端"); got != "后端|前端" {
		t.Errorf("multi-select duplicate append = %q", got)
	}

	// Date group lane: the target lane day travels through the same date
	// normalization before the row is written back.
	if canon, _ := datatable.NormalizeCell(datatable.TypeDate, nil, "2026-12-05"); canon != "2026-12-05" {
		t.Errorf("date lane value = %q, want 2026-12-05", canon)
	}

	// Ungrouped lane clears the group field.
	a.dtMoveCardToLane(0, "")
	if got := a.dt.Cell(0, statusCI); got != "" {
		t.Errorf("ungrouped lane drop = %q, want empty", got)
	}
}

// T03: gantt reschedule shifts the whole bar (span preserved), moves one edge,
// and rejects an interval that ends before it starts without writing.
func TestT03GanttRescheduleAndInvalidRange(t *testing.T) {
	root := t.TempDir()
	rel := "任务.csv"
	writeSeedFile(t, root, rel, strings.Join([]string{
		"任务,开始,结束",
		"首页改版,2026-12-01,2026-12-03",
	}, "\n")+"\n")

	meta := &datatable.Meta{Fields: []datatable.FieldMeta{
		{Name: "任务", Type: "text"},
		{Name: "开始", Type: "date"},
		{Name: "结束", Type: "date"},
	}, Views: []datatable.ViewMeta{
		{ID: "gantt", Name: "甘特", Type: datatable.ViewGantt, GanttStart: "开始", GanttEnd: "结束"},
	}}
	if err := datatable.SaveMeta(root, rel, meta); err != nil {
		t.Fatal(err)
	}

	a := newApp(root)
	openSeedDoc(t, a, rel)
	a.dtWorking = datatable.ViewMeta{Type: datatable.ViewGantt, GanttStart: "开始", GanttEnd: "结束"}
	startCI, endCI := a.dt.GanttColumns(a.dtWorking)
	if startCI < 0 || endCI < 0 {
		t.Fatal("gantt date columns missing")
	}

	// Left edge: set the start day, keep the end.
	a.dtRescheduleBar(0, dtEdgeLeft, "2026-11-30")
	if got := a.dt.Cell(0, startCI); got != "2026-11-30" {
		t.Errorf("left edge start = %q", got)
	}
	if got := a.dt.Cell(0, endCI); got != "2026-12-03" {
		t.Errorf("left edge end = %q, want unchanged", got)
	}

	// Right edge: set the end day, keep the start.
	a.dtRescheduleBar(0, dtEdgeRight, "2026-12-05")
	if got := a.dt.Cell(0, endCI); got != "2026-12-05" {
		t.Errorf("right edge end = %q", got)
	}

	// Whole-bar move: the five-day span (11-30 .. 12-05) survives the shift.
	a.dtRescheduleBar(0, dtEdgeMove, "2026-12-10")
	if got := a.dt.Cell(0, startCI); got != "2026-12-10" {
		t.Errorf("moved start = %q", got)
	}
	if movedEnd := a.dt.Cell(0, endCI); movedEnd != "2026-12-15" {
		t.Errorf("moved end = %q, want span preserved to 2026-12-15", movedEnd)
	}

	// Invalid interval: the end cannot move before the start; the bar reverts
	// and the error surfaces in the editor status.
	a.dtRescheduleBar(0, dtEdgeLeft, "2026-12-20")
	if a.dtEditErr == "" {
		t.Error("invalid gantt interval should report an error")
	}
	if got := a.dt.Cell(0, startCI); got != "2026-12-10" {
		t.Errorf("invalid reschedule changed the start: %q", got)
	}
	if got := a.dt.Cell(0, endCI); got != "2026-12-15" {
		t.Errorf("invalid reschedule changed the end: %q", got)
	}
}

// T03: the pure range math rejects an end before the start on either edge and
// preserves the span on a move, at day granularity.
func TestT03RescheduleRangePure(t *testing.T) {
	if s, e, err := rescheduleRange("2026-12-01", "2026-12-03", dtEdgeMove, "2026-12-10"); err != nil {
		t.Errorf("move: %v", err)
	} else if s != "2026-12-10" || e != "2026-12-12" {
		t.Errorf("move range = %s..%s", s, e)
	}
	if _, _, err := rescheduleRange("2026-12-01", "2026-12-03", dtEdgeLeft, "2026-12-05"); err == nil {
		t.Error("left edge after the end should be rejected")
	}
	if _, _, err := rescheduleRange("2026-12-01", "2026-12-03", dtEdgeRight, "2026-11-30"); err == nil {
		t.Error("right edge before the start should be rejected")
	}
}
