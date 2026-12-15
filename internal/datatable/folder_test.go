package datatable

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestLoadFolderVirtualTable(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "资料")
	if err := os.MkdirAll(filepath.Join(dir, "子目录"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("第一行内容\n第二行"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.csv"), []byte("h1,h2\n1,2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".skip.md"), []byte("隐藏"), 0o644); err != nil {
		t.Fatal(err)
	}

	tbl, err := LoadFolder(root, "资料")
	if err != nil {
		t.Fatal(err)
	}
	if !tbl.ReadOnly() {
		t.Error("folder source should be read-only")
	}
	wantCols := []string{FolderColName, FolderColModTime, FolderColSize, FolderColFirstLine}
	if len(tbl.Fields) != len(wantCols) {
		t.Fatalf("fields = %v", tbl.Fields)
	}
	for i, want := range wantCols {
		if tbl.Fields[i].Name != want {
			t.Errorf("field %d = %q, want %q", i, tbl.Fields[i].Name, want)
		}
	}
	if len(tbl.Rows) != 2 {
		t.Fatalf("rows = %d, want 2 (hidden file and subdirectory skipped)", len(tbl.Rows))
	}
	if tbl.Rows[0][0] != "a.txt" || tbl.Rows[1][0] != "b.csv" {
		t.Fatalf("order = %v", [][]string{tbl.Rows[0], tbl.Rows[1]})
	}
	if tbl.Rows[0][3] != "第一行内容" {
		t.Errorf("first line = %q", tbl.Rows[0][3])
	}
	if _, err := strconv.ParseInt(tbl.Rows[0][2], 10, 64); err != nil {
		t.Errorf("size = %q, not an integer", tbl.Rows[0][2])
	}
	if _, ok := parseDate(tbl.Rows[0][1]); !ok {
		t.Errorf("mod time = %q, not a parseable date", tbl.Rows[0][1])
	}

	// Read-only guards refuse every mutation path.
	if i := tbl.AddRow(); i != -1 {
		t.Error("AddRow should refuse on a read-only table")
	}
	if err := tbl.RemoveRow(0); err == nil {
		t.Error("RemoveRow should refuse on a read-only table")
	}
	if err := tbl.SetCell(0, 0, "x"); err == nil {
		t.Error("SetCell should refuse on a read-only table")
	}
	if err := tbl.AddField("新列", "text", nil, 0); err == nil {
		t.Error("AddField should refuse on a read-only table")
	}

	// Sorting and filtering still run over the virtual rows.
	sorted := tbl.View("", 2, true)
	if len(sorted) != 2 || sorted[0].Cells[0] != "a.txt" {
		t.Errorf("descending size order = %+v", sorted)
	}
	matched := tbl.View("第一行", -1, false)
	if len(matched) != 1 || matched[0].Cells[0] != "a.txt" {
		t.Errorf("filtered rows = %+v", matched)
	}
	pv := tbl.PrepareView(ViewMeta{})
	if pv.Len() != 2 {
		t.Errorf("prepared Len = %d", pv.Len())
	}
}
