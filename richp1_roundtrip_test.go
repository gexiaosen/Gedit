package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/richmeta"
)

func openRichTestDoc(t *testing.T, root, rel string) *app {
	t.Helper()
	a := newApp(root)
	f, ok := fileNamed(a, rel)
	if !ok {
		t.Fatalf("document not scanned: %s", rel)
	}
	a.open(f)
	return a
}

func firstRichAttachment(doc *richtext.Document) *richtext.Attachment {
	if doc == nil {
		return nil
	}
	for _, r := range doc.Text().Runs(0, doc.Text().Len()) {
		if at := r.Attributes.Attachment; at != nil {
			return at
		}
	}
	return nil
}

// TestMarkdownTableMetaRoundtrip edits the caret table's header switch and
// column widths through the same metadata record the popover writes, saves,
// reopens, and asserts the comment metadata survived while the GFM body is
// still three valid rows.
func TestMarkdownTableMetaRoundtrip(t *testing.T) {
	root := t.TempDir()
	body := "| A | B |\n| --- | --- |\n| 1 | 2 |\n"
	writeShotDoc(t, root, "note.md", body)

	a := openRichTestDoc(t, root, "note.md")
	if a.rt == nil {
		t.Fatal("Markdown rich document is nil")
	}
	tm := a.mdTableMeta(0)
	tm.Header = richmeta.BoolPtr(false)
	tm.Cols = []string{"120", "160"}
	tm.Cells = map[string]richmeta.TableCellMeta{
		richmeta.CellKey(0, 0): {Bg: "light-red", VAlign: "middle"},
	}
	a.markDirty()
	if !a.saveNow() {
		t.Fatal("saveNow failed")
	}

	onDisk, err := os.ReadFile(filepath.Join(root, "note.md"))
	if err != nil {
		t.Fatal(err)
	}
	saved := string(onDisk)
	if !strings.Contains(saved, "gedit:table") ||
		!strings.Contains(saved, `"header":false`) ||
		!strings.Contains(saved, `"cols":["120","160"]`) {
		t.Fatalf("table metadata lost on save:\n%s", saved)
	}
	for _, row := range []string{"| A | B |", "| --- | --- |", "| 1 | 2 |"} {
		if !strings.Contains(saved, row) {
			t.Fatalf("valid GFM row %q lost:\n%s", row, saved)
		}
	}

	b := openRichTestDoc(t, root, "note.md")
	if len(b.mdTableMetas) != 1 || b.mdTableMetas[0].Header == nil || *b.mdTableMetas[0].Header {
		t.Fatalf("header metadata not restored: %+v", b.mdTableMetas)
	}
	if strings.Join(b.mdTableMetas[0].Cols, ",") != "120,160" {
		t.Fatalf("column widths not restored: %v", b.mdTableMetas[0].Cols)
	}
	if cell := b.mdTableMetas[0].Cells[richmeta.CellKey(0, 0)]; cell.Bg != "light-red" || cell.VAlign != "middle" {
		t.Fatalf("cell metadata not restored: %+v", cell)
	}
	if out := b.outputMarkdown(); !strings.Contains(out, "gedit:table") {
		t.Fatalf("reopened output dropped table metadata:\n%s", out)
	}
}

// TestRemoteImageBlockedOnceLoadAndPreference covers the three remote-image
// states: global off shows a placeholder; the once-load action decodes it for
// the session; an explicit remote=false block stays blocked even when the
// global preference is on.
func TestRemoteImageBlockedOnceLoadAndPreference(t *testing.T) {
	root := t.TempDir()
	png, err := os.ReadFile("testdata/sample-library/.assets/demo.png")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(png)
	}))
	defer srv.Close()
	url := srv.URL + "/demo.png"

	writeShotDoc(t, root, "remote.md", "![x]("+url+")\n")

	a := openRichTestDoc(t, root, "remote.md")
	a.editing = true
	a.prefs.RemoteImages = false
	a.loadRichImages(a.rt, a.openPath)
	at := firstRichAttachment(a.rt)
	if at == nil {
		t.Fatal("remote markdown attachment missing")
	}
	if at.Image != nil {
		t.Fatal("global remote off must keep the image a placeholder")
	}

	a.remoteLinkClicked(url)
	if at.Image == nil {
		t.Fatal("once-load action must decode the remote image")
	}

	b := openRichTestDoc(t, root, "remote.md")
	b.prefs.RemoteImages = true
	b.loadRichImages(b.rt, b.openPath)
	if at2 := firstRichAttachment(b.rt); at2 == nil || at2.Image == nil {
		t.Fatal("global remote on must load the remote image")
	}

	xml := `<title>R</title><img path="` + url + `" remote="false"/>`
	writeShotDoc(t, root, "remote.xml", xml)
	c := openRichTestDoc(t, root, "remote.xml")
	c.prefs.RemoteImages = true
	c.loadRichImages(c.xmlRich, c.openPath)
	at3 := firstRichAttachment(c.xmlRich)
	if at3 == nil {
		t.Fatal("remote XML attachment missing")
	}
	if at3.Image != nil {
		t.Fatal("explicit remote=false must stay blocked when global is on")
	}
	if meta := docxml.AttachmentMeta(at3); meta == nil || meta.Attrs["remote"] != "false" {
		t.Fatalf("remote override did not round trip: %+v", meta)
	}
}
