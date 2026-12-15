package datatable

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// procRSS reads the process RSS and high-water mark from /proc/self/status.
// The two are process-level figures: they include the Go runtime, the data
// backend and whatever else the process mapped, unlike HeapAlloc which counts
// only live Go heap objects.
func procRSS() (rssKB, hwmKB int64) {
	data, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0, 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		kb, _ := strconv.ParseInt(fields[1], 10, 64)
		switch fields[0] {
		case "VmRSS:":
			rssKB = kb
		case "VmHWM:":
			hwmKB = kb
		}
	}
	return rssKB, hwmKB
}

func liveHeap() runtime.MemStats {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m
}

// TestMemoryReport100k measures the 100k-row flat-table footprint and the
// three hot paths: CSV parse/load, prepared view (filter + sort, the first
// frame's data), and a window jump to row 50k. HeapAlloc / HeapInuse are
// Go-heap figures in KiB; RSS and HWM are process figures from /proc/self/status.
func TestMemoryReport100k(t *testing.T) {
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	start := time.Now()
	tbl := perfTable()
	loadElapsed := time.Since(start)
	afterLoad := liveHeap()

	view := ViewMeta{Sort: perfSort}
	start = time.Now()
	pv := tbl.PrepareView(view)
	prepareElapsed := time.Since(start)
	if pv.Len() != perfRows {
		t.Fatalf("prepared len = %d", pv.Len())
	}
	afterPrepare := liveHeap()

	_ = pv.Window(0, 20)
	start = time.Now()
	rows := pv.Window(50_000, 20)
	windowElapsed := time.Since(start)
	if len(rows) != 20 {
		t.Fatalf("window = %d rows", len(rows))
	}
	afterWindow := liveHeap()
	rss, hwm := procRSS()

	t.Logf("mem100k: load=%s prepare=%s window@50k=%s",
		loadElapsed.Round(time.Millisecond), prepareElapsed.Round(time.Microsecond),
		windowElapsed.Round(time.Microsecond))
	t.Logf("mem100k heap KiB after load=%d prepare=%d window=%d (baseline=%d); heapInuse prepare=%d heapSys=%d",
		afterLoad.HeapAlloc/1024, afterPrepare.HeapAlloc/1024, afterWindow.HeapAlloc/1024, before.HeapAlloc/1024,
		afterPrepare.HeapInuse/1024, afterPrepare.HeapSys/1024)
	t.Logf("mem100k process: rss=%dKiB hwm=%dKiB", rss, hwm)
}
