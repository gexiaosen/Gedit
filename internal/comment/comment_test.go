package comment

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleXML = `<comments>
  <comment id="c1" quote="引文片段" whole="true" solved="true" solved-by="张三" solved-at="1700000000" tag="keep" rank="2">
    <reply id="r1" by="李四" at="1700000001" edited="1700000002" note="x">正文内容，含 <b>标签</b> 转义。</reply>
  </comment>
</comments>`

func TestParseRenderRoundTripKeepsUnknownAttrsAndOrder(t *testing.T) {
	first, err := ParseThreads(sampleXML)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 {
		t.Fatalf("threads = %d", len(first))
	}
	th := first[0]
	if th.ID != "c1" || th.Quote != "引文片段" || !th.Whole || !th.Solved {
		t.Errorf("thread fields = %+v", th)
	}
	if th.SolvedBy != "张三" || th.SolvedAt != 1700000000 {
		t.Errorf("solved state = %+v", th)
	}
	if len(th.Extra) != 2 || th.Extra[0].Name != "tag" || th.Extra[1].Name != "rank" {
		t.Errorf("unknown attrs order = %+v", th.Extra)
	}
	if th.Attrs["tag"] != "keep" || th.Attrs["rank"] != "2" {
		t.Errorf("attrs map = %+v", th.Attrs)
	}
	r := th.Replies[0]
	if r.ID != "r1" || r.Author != "李四" || r.At != 1700000001 || r.Edited != 1700000002 {
		t.Errorf("reply fields = %+v", r)
	}
	if len(r.Extra) != 1 || r.Extra[0].Name != "note" || r.Extra[0].Value != "x" {
		t.Errorf("reply extra = %+v", r.Extra)
	}
	if !strings.Contains(r.Text, "正文内容") {
		t.Errorf("reply text = %q", r.Text)
	}

	rendered := RenderThreads(first)
	second, err := ParseThreads(rendered)
	if err != nil {
		t.Fatal(err)
	}
	again := RenderThreads(second)
	if rendered != again {
		t.Errorf("render not stable across round trip:\nfirst:\n%s\nsecond:\n%s", rendered, again)
	}
}

func TestInjectEmptyThreadsKeepsSourceByteForByte(t *testing.T) {
	src := "<title>标题</title>\n<p>正文段落</p>\n"
	out, err := InjectXML(src, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out != src {
		t.Errorf("no-comment source changed:\nwant:\n%s\ngot:\n%s", src, out)
	}
	if strings.Contains(out, "<comments") {
		t.Errorf("no-comment source gained a comments block: %s", out)
	}
}

func TestInjectReplacesExistingCommentsAndStripsWhenEmpty(t *testing.T) {
	src := "<title>标题</title>\n<p>正文段落</p>\n" + sampleXML
	threads := []*Thread{{
		ID:      "c9",
		Quote:   "新引文",
		Solved:  false,
		Replies: []Reply{{ID: "r9", Author: "我", At: 1700000100, Text: "新评论"}},
	}}
	out, err := InjectXML(src, threads)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "c9") || strings.Contains(out, "c1") {
		t.Errorf("existing comment not replaced: %s", out)
	}
	if !strings.Contains(out, "<title>标题</title>") || !strings.Contains(out, "<p>正文段落</p>") {
		t.Errorf("body blocks lost: %s", out)
	}

	stripped, err := InjectXML(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stripped, "<comments") {
		t.Errorf("stripped source keeps a comments block: %s", stripped)
	}
	if !strings.Contains(stripped, "<title>标题</title>") {
		t.Errorf("body lost after strip: %s", stripped)
	}
}

func TestInjectInsideWrapper(t *testing.T) {
	src := "<document>\n<title>t</title>\n<p>x</p>\n" + sampleXML + "\n</document>"
	out, err := InjectXML(src, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "<comments") {
		t.Errorf("wrapper source keeps comments: %s", out)
	}
	if !strings.HasSuffix(strings.TrimSpace(out), "</document>") {
		t.Errorf("wrapper close lost: %s", out)
	}
}

func TestInjectRejectsInvalidXML(t *testing.T) {
	threads := []*Thread{{ID: "c1", Replies: []Reply{{ID: "r1", Author: "我", At: 1, Text: "x"}}}}
	if _, err := InjectXML("<doc><p>unclosed", threads); err == nil {
		t.Error("invalid XML must be rejected")
	}
}

func TestSidecarRoundTripAndBadJSONFallsBack(t *testing.T) {
	root := t.TempDir()
	rel := "子目录/笔记.md"
	threads := []*Thread{{
		ID:       "c1",
		Quote:    "引文",
		Whole:    false,
		Solved:   true,
		SolvedBy: "张三",
		SolvedAt: 1700000000,
		Replies: []Reply{{
			ID:        "r1",
			Author:    "李四",
			At:        1700000001,
			Text:      "第一条",
			Reactions: []Reaction{{Emoji: "👍", Who: "王五"}},
		}},
		Attrs: map[string]string{"tag": "keep"},
		Extra: []Attr{{Name: "tag", Value: "keep"}},
	}}
	if err := SaveSidecar(root, rel, threads); err != nil {
		t.Fatal(err)
	}
	loaded := LoadSidecar(root, rel)
	if len(loaded) != 1 {
		t.Fatalf("loaded = %d", len(loaded))
	}
	a, b := threads[0], loaded[0]
	if a.ID != b.ID || a.Quote != b.Quote || a.Solved != b.Solved || a.SolvedBy != b.SolvedBy {
		t.Errorf("thread fields differ: %+v vs %+v", a, b)
	}
	if a.Replies[0].Text != b.Replies[0].Text || b.Replies[0].Reactions[0].Emoji != "👍" {
		t.Errorf("reply differs: %+v", b.Replies[0])
	}
	if b.Attrs["tag"] != "keep" || b.Extra[0].Value != "keep" {
		t.Errorf("attrs lost: %+v", b)
	}

	path := SidecarPath(root, rel)
	if err := os.WriteFile(path, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LoadSidecar(root, rel); got != nil {
		t.Errorf("bad JSON should fall back to empty, got %+v", got)
	}
}

func TestDeleteAllThreadsRemovesSidecarFile(t *testing.T) {
	root := t.TempDir()
	rel := "note.md"
	threads := []*Thread{{ID: "c1", Replies: []Reply{{ID: "r1", Author: "我", At: 1, Text: "x"}}}}
	if err := SaveSidecar(root, rel, threads); err != nil {
		t.Fatal(err)
	}
	path := SidecarPath(root, rel)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("sidecar missing: %v", err)
	}
	if err := SaveSidecar(root, rel, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("sidecar should be gone after deleting all threads, stat = %v", err)
	}
	if loaded := LoadSidecar(root, rel); loaded != nil {
		t.Errorf("deleted sidecar should load empty, got %+v", loaded)
	}
}

func TestSidecarPathIsHashOfRelativePath(t *testing.T) {
	p1 := SidecarPath("/root", "a/b.md")
	p2 := SidecarPath("/root", "a/b.md")
	p3 := SidecarPath("/root", "a/c.md")
	if p1 != p2 || p1 == p3 {
		t.Errorf("sidecar paths = %s %s %s", p1, p2, p3)
	}
	if !strings.Contains(p1, filepath.Join(".gedit", "comments")) {
		t.Errorf("sidecar outside .gedit/comments: %s", p1)
	}
}
