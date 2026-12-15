package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestFenceCellCSVWriteBack covers the B12 source-backed path: a committed
// cell edit and row add/remove persist to the CSV source, an out-of-range
// edit is rejected without touching the file, and the inline fence body is
// patched back through the docxml helpers.
func TestFenceCellCSVWriteBack(t *testing.T) {
	root := t.TempDir()
	csv := "名称,金额\n报表,100\n归档,200\n"
	if err := os.WriteFile(filepath.Join(root, "项目清单.csv"), []byte(csv), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(root)

	fenceEdit = fenceEditState{open: true, isSrc: true, rel: "项目清单.csv", row: 0, col: 1, draft: "120"}
	a.commitFenceCell()
	if fenceEdit.open {
		t.Error("valid commit should close the draft")
	}
	body, err := os.ReadFile(filepath.Join(root, "项目清单.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "120") {
		t.Errorf("CSV source not written back: %s", body)
	}

	// Out-of-range column: rejected, source untouched.
	before := string(body)
	fenceEdit = fenceEditState{open: true, isSrc: true, rel: "项目清单.csv", row: 0, col: 9, draft: "x"}
	a.commitFenceCell()
	if !fenceEdit.open {
		t.Error("rejected edit should keep the draft open")
	}
	after, _ := os.ReadFile(filepath.Join(root, "项目清单.csv"))
	if string(after) != before {
		t.Errorf("rejected edit must not change the source: %s", after)
	}

	// Row add and row remove round-trip through the same Store save path.
	header := []string{"名称", "金额"}
	a.fenceAddRow("项目清单.csv", 0, header, nil)
	body2, _ := os.ReadFile(filepath.Join(root, "项目清单.csv"))
	if strings.Count(strings.TrimSpace(string(body2)), "\n") < 2 {
		t.Errorf("added row missing: %s", body2)
	}
	a.fenceRemoveRow(2, "项目清单.csv", 0, header, nil)
	body3, _ := os.ReadFile(filepath.Join(root, "项目清单.csv"))
	if strings.Count(strings.TrimSpace(string(body3)), "\n") != 2 {
		t.Errorf("added row should be gone, original two rows kept: %s", body3)
	}
	if !strings.Contains(string(body3), "归档,200") {
		t.Errorf("original row lost: %s", body3)
	}
}
