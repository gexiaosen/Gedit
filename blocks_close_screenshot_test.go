package main

// Screenshot evidence for the 0.3.0 second-round block closures (B03, B10,
// B11, B13, B14, B17). Like the other shot tests these run only with
// GEDIT_WRITE_SHOTS=1; under CI the unit tests cover the behavior and the
// shots stay out of the gate. The library is /tmp/lib110 (copied from
// testdata/sample-library on demand), Xvfb :110 and XDG_RUNTIME_DIR=/tmp/xdg110
// match the B10–B17 acceptance setup.

import (
	"os"
	"testing"

	"github.com/gexiaosen/gedit/internal/docxml"
)

func closeShotRoot(t *testing.T) string {
	t.Helper()
	if dir := os.Getenv("GEDIT_SHOT_LIB"); dir != "" {
		return dir
	}
	if _, err := os.Stat("/tmp/lib110"); err == nil {
		return "/tmp/lib110"
	}
	if err := os.MkdirAll("/tmp/lib110", 0o755); err != nil {
		t.Fatal(err)
	}
	copySampleLibraryShot(t, "/tmp/lib110")
	return "/tmp/lib110"
}

// closeOpenEditor puts the just-opened DocxXML page in structured editing
// mode: the block-property bar and its popovers only live in docxRichEditor.
func closeOpenEditor(t *testing.T, a *app) {
	t.Helper()
	if !a.xmlStructured || a.xmlRich == nil {
		t.Fatal("document did not enter structured mode; open a DocxXML page that round-trips")
	}
	a.xmlEditing = true
	// Property popovers are package globals; close the ones the previous shot
	// left open so each frame shows only its own panel.
	codeProps.open = false
	specialProps.open = false
	listProps.open = false
	colorProps.open = false
}

func TestWriteB03CodePropsShot(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the B03 code-block shot")
	}
	root := closeShotRoot(t)
	auxWriteFile(t, root, "B03 代码块.xml",
		`<title>代码块</title><pre lang="go" caption="启动脚本" label="startup" wrap="true" line-numbers="true" show-code="true"><code>func main() {}</code></pre>`)
	a := newApp(root)
	auxOpen(a, "B03 代码块.xml")
	closeOpenEditor(t, a)
	codeProps.blockIdx = 0
	if len(a.xmlPreMetas) > 0 {
		m := a.xmlPreMetas[0]
		codeProps.caption = m.Caption
		codeProps.label = m.Label
		codeProps.wrap = triStateFromPtr(m.Wrap)
		codeProps.lines = triStateFromPtr(m.LineNumbers)
		codeProps.showCode = triStateFromPtr(m.ShowCode)
		codeProps.raw = triStateFromPtr(m.Raw)
	}
	codeProps.open = true
	auxSaveShot(t, a, "b03-code-props.png")
}

func TestWriteB10ReminderPropsShot(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the B10 reminder shot")
	}
	root := closeShotRoot(t)
	auxWriteFile(t, root, "B10 提醒.xml",
		`<title>提醒</title><time expire-time="2026-12-16 09:00" is-whole-day="true" should-notify="true">站会提醒</time>`)
	a := newApp(root)
	auxOpen(a, "B10 提醒.xml")
	closeOpenEditor(t, a)
	if at := firstRichAttachment(a.xmlRich); at != nil {
		if meta := docxml.AttachmentMeta(at); meta != nil {
			specialProps.meta = meta
			specialProps.at = at
			specialProps.label = meta.Text
			specialProps.src = meta.Attrs["src"]
			specialProps.expire = meta.Attrs["expire-time"]
			specialProps.wholeDay = docxml.ReminderWholeDay(meta.Attrs)
			specialProps.notify = docxml.ReminderShouldNotify(meta.Attrs)
			specialProps.open = true
		}
	}
	auxSaveShot(t, a, "b10-reminder-props.png")
}

func TestWriteB11ButtonActionShot(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the B11 button shot")
	}
	root := closeShotRoot(t)
	auxWriteFile(t, root, "B11 按钮.xml",
		`<title>按钮</title><button action="open-doc:项目清单.csv" background-color="light-blue">打开清单</button>`)
	a := newApp(root)
	auxOpen(a, "B11 按钮.xml")
	closeOpenEditor(t, a)
	if at := firstRichAttachment(a.xmlRich); at != nil {
		if meta := docxml.AttachmentMeta(at); meta != nil {
			specialProps.meta = meta
			specialProps.at = at
			specialProps.label = meta.Text
			specialProps.action = meta.Attrs["action"]
			specialProps.color = meta.Attrs["background-color"]
			specialProps.open = true
		}
	}
	auxSaveShot(t, a, "b11-button-action.png")
}

func TestWriteB13CustomColorShot(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the B13 custom-color shot")
	}
	root := closeShotRoot(t)
	auxWriteFile(t, root, "B13 颜色.xml", `<title>颜色</title><p>正文里的重点文字</p>`)
	a := newApp(root)
	auxOpen(a, "B13 颜色.xml")
	closeOpenEditor(t, a)
	colorProps.hex = "#2563eb"
	colorProps.open = true
	auxSaveShot(t, a, "b13-custom-color.png")
}

func TestWriteB14FootnoteShot(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the B14 footnote shot")
	}
	root := closeShotRoot(t)
	auxWriteFile(t, root, "B14 脚注.xml",
		`<title>脚注</title><p>正文见说明[^1]，另见缺定义[^2]。</p><p>[^1]: 第一处定义</p>`)
	a := newApp(root)
	auxOpen(a, "B14 脚注.xml")
	closeOpenEditor(t, a)
	auxSaveShot(t, a, "b14-footnote-jump.png")
}

func TestWriteB17ListNumberingShot(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the B17 list-numbering shot")
	}
	root := closeShotRoot(t)
	// The numbering expression rides the source / gedit:ol comment; the
	// structured editor keeps a plain list marker, so the page entering
	// structured mode has to carry plain <ol> attributes. The popover's
	// Continue / Reset / Start buttons are what the shot evidence shows.
	auxWriteFile(t, root, "B17 编号.xml",
		`<title>编号</title><ol><li>编号三</li><li>编号四</li></ol>`)
	a := newApp(root)
	auxOpen(a, "B17 编号.xml")
	closeOpenEditor(t, a)
	a.xmlRich.SetSelection(3, 3)
	listProps.open = true
	listProps.start = "3"
	auxSaveShot(t, a, "b17-list-numbering.png")
}
