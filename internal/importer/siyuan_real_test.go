package importer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// realSiyuanDoc mirrors the shape a real workspace writes: a block array whose
// first element is the NodeDocument, PascalCase keys, Title in Properties.
const realSiyuanDoc = `[
 {"ID":"20260101120000-abcdefg","Spec":"","Type":"NodeDocument","Properties":{"id":"20260101120000-abcdefg","title":"真实格式文档","updated":"20260101120000"},
  "Children":[
   {"ID":"20260101120001-h000001","Type":"NodeHeading","HeadingLevel":2,"Properties":{"id":"h"},"Data":"小节标题"},
   {"ID":"20260101120002-p000001","Type":"NodeParagraph","Properties":{"id":"p"},"Data":"第一段 with **bold** and ((20251201000000-zzzzzzz \"锚文本\"))"},
   {"ID":"20260101120003-l000001","Type":"NodeList","ListData":{"Typ":"o"},"Children":[
     {"ID":"i1","Type":"NodeListItem","Children":[
       {"ID":"p1","Type":"NodeParagraph","Data":"有序第一项"},
       {"ID":"l2","Type":"NodeList","ListData":{"Typ":"u"},"Children":[
         {"ID":"i2","Type":"NodeListItem","Children":[{"ID":"p2","Type":"NodeParagraph","Data":"嵌套项"}]}
       ]}
     ]}
   ]},
   {"ID":"20260101120004-c000001","Type":"NodeCodeBlock","IsFenced":true,"Data":"fmt.Println(\"hi\")","Properties":{"language":"go"}},
   {"ID":"20260101120005-t000001","Type":"NodeTable","Children":[
     {"ID":"r1","Type":"NodeTableRow","Children":[
       {"ID":"c1","Type":"NodeTableCell","Children":[{"ID":"cp1","Type":"NodeParagraph","Data":"列一"}]},
       {"ID":"c2","Type":"NodeTableCell","Children":[{"ID":"cp2","Type":"NodeParagraph","Data":"列二"}]}
     ]},
     {"ID":"r2","Type":"NodeTableRow","Children":[
       {"ID":"c3","Type":"NodeTableCell","Children":[{"ID":"cp3","Type":"NodeParagraph","Data":"1"}]},
       {"ID":"c4","Type":"NodeTableCell","Children":[{"ID":"cp4","Type":"NodeParagraph","Data":"2"}]}
     ]}
   ]},
   {"ID":"20260101120006-q000001","Type":"NodeBlockquote","Children":[{"ID":"qp","Type":"NodeParagraph","Data":"引用一段"}]},
   {"ID":"20260101120007-i000001","Type":"NodeImage","Properties":{"title":"图","src":"assets/image-1.png"}},
   {"ID":"20260101120008-m000001","Type":"NodeMathBlock","Data":"E = mc^2"},
   {"ID":"20260101120009-a000001","Type":"NodeAttributeView","Data":"{}"}
  ]}
]`

func TestConvertRealSiyuanDocument(t *testing.T) {
	title, md, unsupported, ok, err := convertSiyuanReal([]byte(realSiyuanDoc))
	if err != nil || !ok {
		t.Fatalf("convert failed: ok=%v err=%v", ok, err)
	}
	if title != "真实格式文档" {
		t.Errorf("title = %q", title)
	}
	for _, want := range []string{
		"## 小节标题",
		"第一段 with **bold** and 锚文本",
		"1. 有序第一项",
		"嵌套项",
		"```go\nfmt.Println(\"hi\")\n```",
		"| 列一 | 列二 |",
		"| --- | --- |",
		"> 引用一段",
		"![图](assets/image-1.png)",
		"$$\nE = mc^2\n$$",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q\n---\n%s", want, md)
		}
	}
	if strings.Contains(md, "20251201000000-zzzzzzz") {
		t.Error("inline block id should be dropped")
	}
	// The attribute-view block now goes to the datatable pipeline; it no
	// longer lands in the unsupported-block report.
	for _, u := range unsupported {
		if strings.EqualFold(u, "nodeattributeview") {
			t.Errorf("attribute view should not be reported as unsupported, got %v", unsupported)
		}
	}
}

// TestImportRealSiyuanWorkspace imports a workspace shaped like a real one:
// data/<notebook id>/<doc id>.sy plus conf/conf.json naming the notebook.
func TestImportRealSiyuanWorkspace(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	nbID := "20240101000000-nb00001"
	docID := "20260101120000-abcdefg"
	if err := os.MkdirAll(filepath.Join(src, "conf"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, "data", nbID), 0o755); err != nil {
		t.Fatal(err)
	}
	conf := `{"notebooks":[{"id":"` + nbID + `","name":"工作笔记","closed":false}]}`
	if err := os.WriteFile(filepath.Join(src, "conf", "conf.json"), []byte(conf), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "data", nbID, docID+".sy"), []byte(realSiyuanDoc), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := ImportSiyuan(src, dst, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Docs) != 1 || len(rep.Failed) != 0 {
		t.Fatalf("docs=%v failed=%v", rep.Docs, rep.Failed)
	}
	// Notebook id becomes its name, document id becomes the title.
	want := filepath.Join(dst, "工作笔记", "真实格式文档.md")
	body, err := os.ReadFile(want)
	if err != nil {
		t.Fatalf("expected %s: %v", want, err)
	}
	if !strings.Contains(string(body), "小节标题") {
		t.Errorf("imported body lost content:\n%s", body)
	}
}
