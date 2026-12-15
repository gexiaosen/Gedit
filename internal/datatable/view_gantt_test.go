package datatable

import "testing"

func TestGanttBars(t *testing.T) {
	tbl := newTable("g.csv", []Field{
		{Name: "任务", Type: TypeText},
		{Name: "开始", Type: TypeDate},
		{Name: "结束", Type: TypeDate},
	}, [][]string{
		{"A", "2026-12-01", "2026-12-03"},
		{"B", "2026-12-05", ""},
		{"C", "not-a-date", "2026-12-09"},
	}, nil)

	v := ViewMeta{Type: ViewGantt, GanttStart: "开始", GanttEnd: "结束"}
	out := tbl.RenderView(v)
	if len(out.Gantt) != 2 {
		t.Fatalf("bars = %d, want 2（非法起始日期的行被丢弃）", len(out.Gantt))
	}
	byTitle := map[string]GanttBar{}
	for _, b := range out.Gantt {
		byTitle[b.Title] = b
	}
	a := byTitle["A"]
	if a.Start != "2026-12-01" || a.End != "2026-12-03" {
		t.Errorf("bar A = %+v", a)
	}
	b := byTitle["B"]
	if b.Start != "2026-12-05" || b.End != "2026-12-05" {
		t.Errorf("无结束日期的里程碑应收缩为一天: %+v", b)
	}
	if out.GanttSpan != [2]string{"2026-12-01", "2026-12-05"} {
		t.Errorf("span = %+v", out.GanttSpan)
	}

	// 未显式指定字段时，回退到前两个日期列。
	v2 := ViewMeta{Type: ViewGantt}
	out2 := tbl.RenderView(v2)
	if len(out2.Gantt) != 2 {
		t.Fatalf("fallback bars = %d", len(out2.Gantt))
	}
}

func TestGanttNoDateField(t *testing.T) {
	tbl := newTable("g.csv", []Field{
		{Name: "任务", Type: TypeText},
		{Name: "状态", Type: TypeSelect, Options: []string{"open"}},
	}, [][]string{{"A", "open"}}, nil)
	out := tbl.RenderView(ViewMeta{Type: ViewGantt})
	if len(out.Gantt) != 0 {
		t.Errorf("无日期列时甘特应为空, bars = %d", len(out.Gantt))
	}
}
