package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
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
		"p1-table.xml": `<title>P1 Table</title>
<table caption="项目清单"><colgroup><col width="120"/><col width="160"/></colgroup><thead><tr><th><p>名称</p></th><th><p>状态</p></th></tr></thead><tbody><tr><td background-color="light-red" valign="middle"><p>预算</p></td><td valign="middle"><p>进行中</p></td></tr></tbody></table>`,
		"p1-image.xml": `<title>P1 Image</title>
<img path=".assets/demo.png" width="50%" align="center" crop="0.1,0,0.05,0" remote="false" caption="架构示意"/>`,
	}
	for rel, body := range docs {
		writeShotDoc(t, root, rel, body)
	}

	for _, rel := range []string{"p1-callout.xml", "p1-code.xml", "p1-table.xml", "p1-image.xml"} {
		a := newApp(root)
		f, ok := fileNamed(a, rel)
		if !ok {
			t.Fatalf("document not scanned: %s", rel)
		}
		a.open(f)
		a.editing = true
		tt := ui.NewTester(a.view, 1120, 760)
		tt.Advance(20 * time.Millisecond)
		base := strings.TrimSuffix(rel, ".xml")
		base = strings.TrimPrefix(base, "p1-")
		saveScreenshot(t, tt, "rich-p1-"+base+".png")
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
