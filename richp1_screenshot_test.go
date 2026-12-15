package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/i18n"
)

// TestRichP1Screenshots captures one window per P1 block capability:
// callout type/title/collapsed/color, code caption/label/wrap/line-numbers,
// table caption/header/cell background and vertical alignment, and image
// width/align/crop/remote override. It is skipped unless GEDIT_WRITE_SHOTS=1;
// the runner copies testdata/sample-library to GEDIT_P1_LIB (/tmp/lib101 on
// Xvfb :101) so the single-instance lock never collides with a running app.
func TestRichP1Screenshots(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the P1 block screenshots")
	}

	root := os.Getenv("GEDIT_P1_LIB")
	if root == "" {
		root = t.TempDir()
	} else if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}

	// Keep the demo image asset the image scene references.
	if asset := filepath.Join("testdata", "sample-library", ".assets", "demo.png"); fileExists(asset) {
		dst := filepath.Join(root, ".assets")
		_ = os.MkdirAll(dst, 0o755)
		if data, err := os.ReadFile(asset); err == nil {
			_ = os.WriteFile(filepath.Join(dst, "demo.png"), data, 0o644)
		}
	}

	docs := map[string]string{
		"p1-callout.xml": `<title>P1 Callout</title>
<callout type="warning" title="注意事项" collapsed="true" color="red" emoji="⚠️"><p>Callout 类型、标题、折叠与颜色在此结构化往返。</p></callout>`,
		"p1-code.xml": `<title>P1 Code</title>
<pre lang="go" caption="启动脚本" label="startup" wrap="true" line-numbers="true"><code>func main() {
\tfmt.Println("ready")
}</code></pre>`,
		"p1-table.md": `<!-- gedit:table {"caption":"项目清单","header":true,"cols":["120","160"],"cells":{"0,0":{"bg":"light-red","valign":"middle"}}} -->
| 名称 | 状态 |
| --- | --- |
| 预算 | 进行中 |
`,
		"p1-image.md": `<!-- gedit:image {"remote":false} -->
![架构示意](https://example.com/a.png)
`,
	}
	for rel, body := range docs {
		writeShotDoc(t, root, rel, body)
	}

	for _, rel := range []string{"p1-callout.xml", "p1-code.xml", "p1-table.md", "p1-image.md"} {
		a := newApp(root)
		if rel == "p1-image.md" {
			a.prefs.RemoteImages = false
		}
		f, ok := fileNamed(a, rel)
		if !ok {
			t.Fatalf("document not scanned: %s", rel)
		}
		a.open(f)
		a.editing = true
		tt := ui.NewTester(a.view, 1120, 760)
		tt.Advance(20 * time.Millisecond)

		if rel == "p1-table.md" {
			for start, p := range a.rt.Text().Paragraphs() {
				if p.Style.Row == richtext.HeaderRow {
					a.rt.SetSelection(start, start)
					break
				}
			}
		}
		switch rel {
		case "p1-table.md":
			if err := tt.Click(i18n.T("rb.tableProps")); err != nil {
				t.Logf("table properties popover click (non-fatal): %v", err)
			}
			tt.Advance(20 * time.Millisecond)
		case "p1-image.md":
			selectFirstAttachment(a)
			if err := tt.Click(i18n.T("rb.imageProps")); err != nil {
				t.Logf("image properties popover click (non-fatal): %v", err)
			}
			tt.Advance(20 * time.Millisecond)
		}

		base := strings.TrimSuffix(strings.TrimPrefix(rel, "p1-"), filepath.Ext(rel))
		saveScreenshot(t, tt, "rich-p1-"+base+".png")
	}
}

func selectFirstAttachment(a *app) {
	if a.rt == nil {
		return
	}
	if text := a.rt.Text(); text.Len() > 0 {
		a.rt.SetSelection(text.Len(), text.Len())
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
