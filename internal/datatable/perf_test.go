package datatable

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const perfRows = 100_000

func perfCSV() string {
	var b strings.Builder
	b.WriteString("任务,负责人,工时,状态,日期\n")
	status := []string{"进行中", "已完成"}
	for i := 0; i < perfRows; i++ {
		fmt.Fprintf(&b, "任务-%d,负责人-%d,%d,%s,2026-01-%02d\n", i, i%7, i%100, status[i%2], (i%28)+1)
	}
	return b.String()
}

func perfTable() *Table {
	_, rows, err := ParseCSV(perfCSV())
	if err != nil {
		panic(err)
	}
	fields := []Field{
		{Name: "任务", Type: TypeText},
		{Name: "负责人", Type: TypeText},
		{Name: "工时", Type: TypeNumber},
		{Name: "状态", Type: TypeText},
		{Name: "日期", Type: TypeDate},
	}
	return &Table{Rel: "perf.csv", Fields: fields, Rows: rows, cacheValid: true, meta: &Meta{}}
}

var perfSort = []SortRule{{Column: "工时"}}

// TestV3PerformanceReport measures the v3 acceptance numbers for a 100k-row
// table: open, first and repeated sort, and a window jump to row 50k, plus
// the heap growth after load and after scrolling. Run with -v to see them.
func TestV3PerformanceReport(t *testing.T) {
	var before, afterLoad, afterScroll runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)

	start := time.Now()
	tbl := perfTable()
	loadElapsed := time.Since(start)

	view := ViewMeta{Sort: perfSort}
	runtime.GC()
	runtime.ReadMemStats(&afterLoad)

	start = time.Now()
	first := tbl.PrepareView(view)
	firstSort := time.Since(start)

	start = time.Now()
	second := tbl.PrepareView(view)
	secondSort := time.Since(start)

	if first.Len() != perfRows || second.Len() != perfRows {
		t.Fatalf("prepared len = %d / %d", first.Len(), second.Len())
	}

	// Warm the column keys for the jump, then measure the window fetch.
	_ = second.Window(0, 20)
	jumps := make([]time.Duration, 5)
	start = time.Now()
	for k := 0; k < 5; k++ {
		j := time.Now()
		rows := second.Window(50_000, 20)
		jumps[k] = time.Since(j)
		if len(rows) != 20 {
			t.Fatalf("window at 50k = %d rows", len(rows))
		}
	}
	_ = start
	median := jumps[len(jumps)/2]
	runtime.GC()
	runtime.ReadMemStats(&afterScroll)

	// HeapAlloc is uint64; convert before subtracting so a GC-driven drop
	// cannot underflow the difference. Both deltas use the pre-load baseline:
	// the prepared caches survive the final GC, while window rows are transient.
	heapLoad := int64(afterLoad.HeapAlloc) - int64(before.HeapAlloc)
	heapScroll := int64(afterScroll.HeapAlloc) - int64(before.HeapAlloc)

	fmt.Printf("perf 100k: load=%s first-sort=%s second-sort=%s window@50k(median)=%s heap-load=%dMiB heap-scroll=%+dMiB\n",
		loadElapsed.Round(time.Millisecond), firstSort.Round(time.Microsecond),
		secondSort.Round(time.Microsecond), median.Round(time.Microsecond),
		heapLoad/1024/1024, heapScroll/1024/1024)

	t.Logf("load=%v firstSort=%v secondSort=%v window=%v heapLoad=%dMiB heapScroll=%+dMiB",
		loadElapsed, firstSort, secondSort, median,
		heapLoad/1024/1024, heapScroll/1024/1024)
}

func BenchmarkLoad100k(b *testing.B) {
	src := perfCSV()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := ParseCSV(src); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPrepareSortWarm100k(b *testing.B) {
	tbl := perfTable()
	view := ViewMeta{Sort: perfSort}
	_ = tbl.PrepareView(view)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pv := tbl.PrepareView(view)
		if pv.Len() != perfRows {
			b.Fatalf("len = %d", pv.Len())
		}
	}
}

func BenchmarkWindow100k(b *testing.B) {
	tbl := perfTable()
	pv := tbl.PrepareView(ViewMeta{Sort: perfSort})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rows := pv.Window(50_000, 20)
		if len(rows) != 20 {
			b.Fatalf("window = %d", len(rows))
		}
	}
}

// TestCacheRebuiltAfterExternalReload simulates an external CSV edit: the
// second Load is a fresh Table whose indexes start empty, and its prepared
// view reflects the edited row instead of the stale cache.
func TestCacheRebuiltAfterExternalReload(t *testing.T) {
	root := t.TempDir()
	rel := "a.csv"
	path := filepath.Join(root, rel)
	original := "名称,数量\n甲,1\n乙,2\n"
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := Load(root, rel)
	if err != nil {
		t.Fatal(err)
	}
	view := ViewMeta{Sort: []SortRule{{Column: "数量"}}}
	_ = first.PrepareView(view)
	if first.rankCache == nil || first.colKeys == nil {
		t.Fatal("first load should have populated the cache")
	}

	// External rewrite: the file on disk changes without going through the
	// table mutators.
	edited := "名称,数量\n甲,9\n乙,2\n"
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(root, rel)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.colKeys != nil || reloaded.rankCache != nil || !reloaded.cacheValid {
		t.Fatal("reloaded table should start with empty indexes")
	}
	pv := reloaded.PrepareView(view)
	last, ok := pv.RowAt(pv.Len() - 1)
	if !ok || last.Raw[1] != "9" {
		t.Fatalf("reloaded prepared row = %+v, want edited 9", last)
	}
}
