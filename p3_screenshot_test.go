package main

// P3 screenshot evidence: SiYuan av-database imported as a Gedit datatable,
// a Logseq page after import, and the structured-editor paste of clipboard
// HTML. Like the other shot tests each is skipped unless GEDIT_WRITE_SHOTS=1.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/gexiaosen/gedit/internal/htmlpaste"
	"github.com/gexiaosen/gedit/internal/importer"
)

const p3AvSample = `{"spec":1,"id":"20240101000000-avavavv","name":"书单","viewID":"v1",
  "keyValues":[
    {"key":{"id":"k1","name":"书名","type":"block"},"values":[
      {"blockID":"r1","block":{"id":"20240101000000-doc0001","content":""}},
      {"blockID":"r2","block":{"content":"三体"}}]},
    {"key":{"id":"k2","name":"评分","type":"number"},"values":[{"blockID":"r2","number":{"content":9.5,"isNotEmpty":true}}]},
    {"key":{"id":"k3","name":"标签","type":"mSelect"},"values":[{"blockID":"r2","mSelect":[{"content":"科幻"},{"content":"长篇"}]}]},
    {"key":{"id":"k4","name":"读完","type":"checkbox"},"values":[{"blockID":"r1","checkbox":{"checked":true}}]}
  ],
  "views":[{"id":"v1","name":"表格","type":"table","table":{"columns":[{"id":"k1"},{"id":"k3"},{"id":"k2"},{"id":"k4"}],"rowIds":["r2"]}}]}`

const p3AvDoc = `[
 {"ID":"20240101000000-doc0001","Type":"NodeDocument","Properties":{"id":"20240101000000-doc0001","title":"活着"},
  "Children":[
   {"ID":"p1","Type":"NodeParagraph","Data":"文档正文"},
   {"ID":"a1","Type":"NodeAttributeView","Properties":{"AttributeViewID":"20240101000000-avavavv"}}
  ]}
]`

func TestWriteP3SiyuanDatatableShot(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the P3 import screenshots")
	}
	src := t.TempDir()
	root := t.TempDir()
	nb := "20240101000000-nb00001"
	mustMkdir(t, filepath.Join(src, "conf"))
	mustMkdir(t, filepath.Join(src, "data", nb, "storage", "av"))
	mustWrite(t, filepath.Join(src, "conf", "conf.json"),
		`{"notebooks":[{"id":"`+nb+`","name":"工作笔记","closed":false}]}`)
	mustWrite(t, filepath.Join(src, "data", nb, "doc0001.sy"), p3AvDoc)
	mustWrite(t, filepath.Join(src, "data", nb, "storage", "av", "20240101000000-avavavv.json"), p3AvSample)

	if _, err := importer.ImportSiyuan(src, root, true); err != nil {
		t.Fatal(err)
	}

	a := newApp(root)
	var tableRel string
	for i := range a.lib.Files {
		if strings.HasSuffix(a.lib.Files[i].Rel, ".csv") {
			tableRel = a.lib.Files[i].Rel
			a.open(a.lib.Files[i])
			break
		}
	}
	if tableRel == "" {
		t.Fatal("imported datatable not listed in library")
	}
	if a.dt == nil {
		t.Fatalf("datatable %s did not open", tableRel)
	}

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Advance(20 * time.Millisecond)
	saveScreenshot(t, tt, "p3-import-siyuan-datatable.png")
}

func TestWriteP3LogseqShot(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the P3 import screenshots")
	}
	src := t.TempDir()
	root := t.TempDir()
	mustWrite(t, filepath.Join(src, "logseq", "config.edn"), `{:enabled? true}`)
	mustWrite(t, filepath.Join(src, "pages", "meeting.md"),
		"title:: 会议纪要\ntags:: 产品\n\n- TODO 写周报 [[周报模板]] 引用 ((abc123456789012 \"见备注\"))\n- DONE 买咖啡\n")
	mustWrite(t, filepath.Join(src, "journals", "2024_01_15.md"), "- DOING 今日记录 [[另一页]]\n")

	if _, err := importer.Import(src, root, importer.SourceLogseq); err != nil {
		t.Fatal(err)
	}

	a := newApp(root)
	for i := range a.lib.Files {
		if strings.HasPrefix(a.lib.Files[i].Rel, "pages/") {
			a.open(a.lib.Files[i])
			break
		}
	}

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Advance(20 * time.Millisecond)
	saveScreenshot(t, tt, "p3-import-logseq.png")
}

func TestWriteP3PasteRichHTMLShot(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the P3 import screenshots")
	}
	root := t.TempDir()
	htmlBytes, err := os.ReadFile(filepath.Join("internal", "htmlpaste", "testdata", "sample.html"))
	if err != nil {
		t.Fatal(err)
	}
	mdFragment, _ := htmlpaste.Markdown(string(htmlBytes))
	seed := filepath.Join(root, "粘贴预览.md")
	if err := os.WriteFile(seed, []byte("# 粘贴预览\n\n"+mdFragment+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := newApp(root)
	for i := range a.lib.Files {
		if strings.HasSuffix(a.lib.Files[i].Rel, "粘贴预览.md") {
			a.open(a.lib.Files[i])
			break
		}
	}

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Advance(20 * time.Millisecond)
	saveScreenshot(t, tt, "p3-paste-rich-html.png")
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, path, body string) {
	t.Helper()
	mustMkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
