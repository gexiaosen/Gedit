package main

import (
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/library"
)

func writeDocLinkSample(t *testing.T, root string) {
	t.Helper()
	files := map[string]string{
		"目标.md": "# 目标\n\n正文\n",
		"子目录/来源.xml": `<title>来源</title>` +
			`<p>正文段落，下面的子文档卡片指向目标文档。</p>` +
			`<cite type="doc" href="../目标.md" file-type="docx">目标</cite>`,
		"子目录/缺失.xml": `<title>缺失</title>` +
			`<cite type="doc" href="不存在.md" file-type="docx">缺失页</cite>`,
	}
	for rel, body := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestDocLinkBacklinksOutgoingAndOpen checks the backlink pane and outgoing
// list recognize a DocxXML cite, the reading pane carries an internal click
// destination, and clicking the link opens the target in place. The tester
// image is saved as the card-render screenshot for the acceptance run.
func TestDocLinkBacklinksOutgoingAndOpen(t *testing.T) {
	root := t.TempDir()
	writeDocLinkSample(t, root)
	a := newApp(root)

	var source, target library.File
	for _, f := range a.lib.Files {
		switch f.Name {
		case "来源.xml":
			source = f
		case "目标.md":
			target = f
		}
	}
	if source.Path == "" || target.Path == "" {
		t.Fatalf("files not scanned: %+v", a.lib.Files)
	}

	a.open(source)

	outs := a.outgoingLinks()
	if len(outs) != 1 || outs[0].File == nil {
		t.Fatalf("outgoing = %+v, want resolved link to 目标.md", outs)
	}
	if outs[0].File.Path != target.Path {
		t.Fatalf("outgoing file = %s", outs[0].File.Path)
	}
	if outs[0].Target != "目标" {
		t.Fatalf("outgoing target label = %q", outs[0].Target)
	}

	if !strings.Contains(a.shown, "gedit-doc://") {
		t.Fatalf("reading markdown has no internal destination:\n%s", a.shown)
	}

	tt := ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "subdoc-card.png")

	if err := tt.Click("目标"); err != nil {
		t.Fatal(err)
	}
	if a.openPath != target.Path {
		t.Fatalf("click opened %s, want %s", a.openPath, target.Path)
	}
	// The target's backlink pane now recognizes the source's document link.
	if len(a.backlinks) != 1 {
		t.Fatalf("backlinks of target = %+v, want one to 来源.xml", a.backlinks)
	}
	if a.backlinks[0].File.Path != source.Path {
		t.Fatalf("backlink source = %s, want %s", a.backlinks[0].File.Path, source.Path)
	}
}

// TestDocLinkMissingTarget reports a status instead of opening anything when
// the referenced document is not in the library.
func TestDocLinkMissingTarget(t *testing.T) {
	root := t.TempDir()
	writeDocLinkSample(t, root)
	a := newApp(root)

	var source library.File
	for _, f := range a.lib.Files {
		if f.Name == "缺失.xml" {
			source = f
		}
	}
	a.open(source)

	a.openDocLinkURL("gedit-doc://" + url.QueryEscape("不存在.md"))
	if !strings.Contains(a.status, "未找到子文档") {
		t.Fatalf("status = %q, want missing-target message", a.status)
	}
	if a.openPath != source.Path {
		t.Fatalf("missing link opened %s", a.openPath)
	}
}

func saveScreenshot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := os.MkdirAll("testdata/screenshots", 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join("testdata/screenshots", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
