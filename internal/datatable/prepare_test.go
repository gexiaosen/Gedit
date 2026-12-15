package datatable

import (
	"reflect"
	"testing"
)

func testPreparedTable() *Table {
	rows := [][]string{
		{"甲", "3", "进行中"},
		{"乙", "1", "已完成"},
		{"丙", "2", "进行中"},
		{"丁", "5", "已完成"},
		{"戊", "4", "进行中"},
	}
	fields := []Field{
		{Name: "名称", Type: TypeText},
		{Name: "数量", Type: TypeNumber},
		{Name: "状态", Type: TypeText},
	}
	return &Table{Rel: "t.csv", Fields: fields, Rows: rows, cacheValid: true}
}

func TestPreparedWindowBoundaries(t *testing.T) {
	tbl := testPreparedTable()
	pv := tbl.PrepareView(ViewMeta{})

	if pv.Len() != 5 {
		t.Fatalf("Len = %d, want 5", pv.Len())
	}
	// First window.
	first := pv.Window(0, 2)
	if len(first) != 2 || first[0].Idx != 0 || first[1].Idx != 1 {
		t.Fatalf("Window(0,2) = %+v", first)
	}
	// Last row alone.
	last := pv.Window(4, 1)
	if len(last) != 1 || last[0].Idx != 4 {
		t.Fatalf("Window(4,1) = %+v", last)
	}
	// Offset past the end yields an empty slice, not a panic.
	if over := pv.Window(10, 5); len(over) != 0 {
		t.Fatalf("Window(10,5) = %d rows, want 0", len(over))
	}
	// Negative offset clamps to the start; negative limit yields no rows.
	if clamped := pv.Window(-3, 2); len(clamped) != 2 || clamped[0].Idx != 0 {
		t.Fatalf("Window(-3,2) = %+v", clamped)
	}
	if none := pv.Window(0, -1); len(none) != 0 {
		t.Fatalf("Window(0,-1) = %d rows, want 0", len(none))
	}
	// RowAt range checks.
	if _, ok := pv.RowAt(-1); ok {
		t.Fatal("RowAt(-1) should be out of range")
	}
	if _, ok := pv.RowAt(5); ok {
		t.Fatal("RowAt(5) should be out of range")
	}
	if idx := pv.RowIndex(2); idx != 2 {
		t.Fatalf("RowIndex(2) = %d, want 2", idx)
	}
	if idx := pv.RowIndex(99); idx != -1 {
		t.Fatalf("RowIndex(99) = %d, want -1", idx)
	}
}

func TestPreparedMatchesRenderView(t *testing.T) {
	tbl := testPreparedTable()
	view := ViewMeta{
		Type: ViewTable,
		Filter: FilterSet{Columns: []ColumnFilter{
			{Column: "状态", Op: OpEqual, Value: "进行中"},
		}},
		Sort: []SortRule{{Column: "数量", Desc: true}},
	}
	pv := tbl.PrepareView(view)
	rendered := tbl.RenderView(view)

	if pv.Len() != len(rendered.Flat) {
		t.Fatalf("prepared %d rows, rendered %d", pv.Len(), len(rendered.Flat))
	}
	for i, want := range rendered.Flat {
		got, ok := pv.RowAt(i)
		if !ok {
			t.Fatalf("RowAt(%d) missing", i)
		}
		if got.Idx != want.Idx {
			t.Fatalf("row %d index = %d, want %d", i, got.Idx, want.Idx)
		}
		if !reflect.DeepEqual(got.Cells, want.Cells) {
			t.Fatalf("row %d cells = %v, want %v", i, got.Cells, want.Cells)
		}
	}
}

func TestRankCacheReuseAndInvalidation(t *testing.T) {
	tbl := testPreparedTable()
	view := ViewMeta{Sort: []SortRule{{Column: "数量"}}}

	first := tbl.PrepareView(view)
	firstOrder := append([]int(nil), first.order...)

	// A repeated sort of the same rules reuses the cached rank order.
	second := tbl.PrepareView(view)
	if !reflect.DeepEqual(firstOrder, second.order) {
		t.Fatalf("repeated sort order = %v, want %v", second.order, firstOrder)
	}
	if tbl.rankCache == nil {
		t.Fatal("rank cache should be populated after a cached sort")
	}

	// Editing a cell drops the column keys and rank order: the next prepare
	// rebuilds from the edited raw row.
	if err := tbl.SetCell(0, 1, "9"); err != nil {
		t.Fatal(err)
	}
	if tbl.cacheValid || tbl.colKeys != nil || tbl.rankCache != nil {
		t.Fatal("cache should be invalidated after SetCell")
	}
	third := tbl.PrepareView(view)
	firstRow, ok := third.RowAt(0)
	if !ok || firstRow.Idx != 1 {
		t.Fatalf("smallest row after edit = %+v, want original 乙 row", firstRow)
	}
	lastRow, ok := third.RowAt(third.Len() - 1)
	if !ok || lastRow.Raw[1] != "9" {
		t.Fatalf("edited row value = %v, want 9", lastRow.Raw)
	}
}

func TestPreparedFilterFormulaFallback(t *testing.T) {
	// A formula filter still renders through the prepared path without
	// panicking; formula cells evaluate lazily per matched row.
	tbl := testPreparedTable()
	tbl.Fields = append(tbl.Fields, Field{Name: "成本", Type: TypeFormula, Expression: "{数量}*10"})
	view := ViewMeta{Filter: FilterSet{Columns: []ColumnFilter{
		{Column: "成本", Op: OpGreater, Value: "20"},
	}}}
	pv := tbl.PrepareView(view)
	if pv.Len() == 0 {
		t.Fatal("formula filter should keep rows whose computed value matches")
	}
	for i := 0; i < pv.Len(); i++ {
		row, _ := pv.RowAt(i)
		if len(row.Cells) != len(tbl.Fields) {
			t.Fatalf("cells width = %d, want %d", len(row.Cells), len(tbl.Fields))
		}
	}
}
