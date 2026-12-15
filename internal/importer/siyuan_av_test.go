package importer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gexiaosen/gedit/internal/datatable"
)

const avSample = `{"spec":1,"id":"20240101000000-avavavv","name":"书单","viewID":"v1",
  "keyValues":[
    {"key":{"id":"k1","name":"书名","type":"block"},"values":[
      {"blockID":"r1","block":{"id":"20240101000000-doc0001","content":""}},
      {"blockID":"r2","block":{"content":"三体"}}]},
    {"key":{"id":"k2","name":"评分","type":"number"},"values":[{"blockID":"r2","number":{"content":9.5,"isNotEmpty":true}}]},
    {"key":{"id":"k3","name":"标签","type":"mSelect"},"values":[{"blockID":"r2","mSelect":[{"content":"科幻"},{"content":"长篇"}]}]},
    {"key":{"id":"k4","name":"读完","type":"checkbox"},"values":[{"blockID":"r1","checkbox":{"checked":true}}]},
    {"key":{"id":"k5","name":"作者","type":"relation"},"values":[]}
  ],
  "views":[{"id":"v1","name":"表格","type":"table","table":{"columns":[{"id":"k1"},{"id":"k3"},{"id":"k2"},{"id":"k4"},{"id":"k5"}],"rowIds":["r2"]}}]}`

const avDoc = `[
 {"ID":"20240101000000-doc0001","Type":"NodeDocument","Properties":{"id":"20240101000000-doc0001","title":"活着"},
  "Children":[
   {"ID":"p1","Type":"NodeParagraph","Data":"文档正文"},
   {"ID":"a1","Type":"NodeAttributeView","Properties":{"AttributeViewID":"20240101000000-avavavv"}}
  ]}
]`

func TestReadAvDatabaseMaterialize(t *testing.T) {
	raw, err := readAvFileBytes([]byte(avSample), "")
	if err != nil {
		t.Fatal(err)
	}
	av := raw.materialize(func(id string) string {
		if id == "20240101000000-doc0001" {
			return "活着"
		}
		return ""
	})

	wantCols := []string{"书名", "标签", "评分", "读完", "作者"}
	if len(av.Columns) != len(wantCols) {
		t.Fatalf("columns = %v", av.Columns)
	}
	for i, want := range wantCols {
		if av.Columns[i].Name != want {
			t.Errorf("col %d = %q, want %q", i, av.Columns[i].Name, want)
		}
	}
	wantTypes := []datatable.FieldType{datatable.TypeText, datatable.TypeSelect, datatable.TypeNumber, datatable.TypeCheckbox, datatable.TypeText}
	for i, want := range wantTypes {
		if av.Columns[i].Gedit != want {
			t.Errorf("col %d type = %v, want %v", i, av.Columns[i].Gedit, want)
		}
	}
	if opts := av.Columns[1].Options; len(opts) != 2 || opts[0] != "科幻" || opts[1] != "长篇" {
		t.Errorf("select options = %v", opts)
	}
	if !av.Columns[1].Degraded || !av.Columns[4].Degraded {
		t.Errorf("mSelect and relation should be flagged degraded: %+v", av.Columns)
	}

	// Row order follows the view's rowIds, then the primary column's missing row.
	if len(av.Rows) != 2 {
		t.Fatalf("rows = %v", av.Rows)
	}
	first := strings.Join(av.Rows[0], "|")
	second := strings.Join(av.Rows[1], "|")
	if first != "三体|科幻, 长篇|9.5|☐|" {
		t.Errorf("row 0 = %q", first)
	}
	if second != "活着|||☑|" {
		t.Errorf("row 1 = %q", second)
	}
}

func TestImportSiyuanWritesDatatable(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	nbID := "20240101000000-nb00001"
	if err := os.MkdirAll(filepath.Join(src, "conf"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, "data", nbID, "storage", "av"), 0o755); err != nil {
		t.Fatal(err)
	}
	conf := `{"notebooks":[{"id":"` + nbID + `","name":"工作笔记","closed":false}]}`
	if err := os.WriteFile(filepath.Join(src, "conf", "conf.json"), []byte(conf), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "data", nbID, "doc0001.sy"), []byte(avDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "data", nbID, "storage", "av", "20240101000000-avavavv.json"), []byte(avSample), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := ImportSiyuan(src, dst, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.DataTables) != 1 {
		t.Fatalf("dataTables = %v, degraded = %v", rep.DataTables, rep.DegradedFields)
	}
	ref := rep.DataTables[0]
	if ref.Rows != 2 || ref.Columns != 5 {
		t.Errorf("table ref = %+v", ref)
	}
	if !strings.HasSuffix(ref.Rel, ".csv") {
		t.Errorf("table rel = %q", ref.Rel)
	}
	if !containsString(rep.DegradedFields, "mSelect") || !containsString(rep.DegradedFields, "relation") {
		t.Errorf("degraded = %v", rep.DegradedFields)
	}

	tbl, err := datatable.Open(dst, ref.Rel)
	if err != nil {
		t.Fatalf("open imported table: %v", err)
	}
	if len(tbl.Fields) != 5 || len(tbl.Rows) != 2 {
		t.Fatalf("loaded table fields=%d rows=%d", len(tbl.Fields), len(tbl.Rows))
	}
	if tbl.Fields[2].Type != datatable.TypeNumber || tbl.Fields[3].Type != datatable.TypeCheckbox {
		t.Errorf("loaded types = %v", tbl.Fields)
	}

	// Dry run plans the table but writes nothing.
	dryDst := t.TempDir()
	repDry, err := ImportSiyuan(src, dryDst, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(repDry.DataTables) != 1 {
		t.Errorf("dry-run dataTables = %v", repDry.DataTables)
	}
	if _, err := os.Stat(filepath.Join(dryDst, repDry.DataTables[0].Rel)); !os.IsNotExist(err) {
		t.Error("dry-run must not write the table file")
	}
}
