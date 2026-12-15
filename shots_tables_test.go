package main

// Screenshot evidence for the table spans/widths and the countdown, button
// and reminder blocks. The test renders the real app view through the headless
// UI tester (the same paint path TestOpenDocxXML and friends assert against)
// and writes a PNG per scene. It is skipped unless GEDIT_WRITE_SHOTS=1 so the
// normal test run and CI never depend on the screenshot directory.

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

var tableBlockScenes = []struct {
	name   string
	src    string
	source bool
}{
	{
		name: "tables-merged",
		src: `<title>合并表格渲染</title>
<table>
<tbody>
<tr><th rowspan="2">月份</th><td colspan="2">上半年指标</td></tr>
<tr><td>4月</td><td>5月</td></tr>
<tr><td>下半年</td><td>10月</td><td>11月</td></tr>
</tbody>
</table>`,
	},
	{
		name:   "tables-colwidth",
		source: true,
		src: `<title>列宽与 Colgroup</title>
<table>
<colgroup><col width="160"/><col width="120"/><col width="120"/></colgroup>
<tbody><tr><th>月份</th><th>指标</th><th>备注</th></tr>
<tr><td>Q1</td><td>120</td><td>按季度统计</td></tr></tbody>
</table>`,
	},
	{
		name: "block-countdown",
		src: `<title>倒计时</title>
<countdown timing="date" date="2099-01-01" time="09:00" notify="true" color="#FF8800"/>`,
	},
	{
		name: "block-button",
		src: `<title>按钮</title>
<button action="OpenLink" src="https://example.com/roadmap" background-color="light-blue">查看路线图</button>`,
	},
	{
		name: "block-reminder",
		src: `<title>提醒块</title>
<time expire-time="1799999999000" should-notify="true">2027年1月1日，09:00 提醒</time>`,
	},
}

func TestWriteTablesBlockShots(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the table/special-block screenshots")
	}
	for _, scene := range tableBlockScenes {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "Page.xml"), []byte(scene.src), 0o644); err != nil {
			t.Fatal(err)
		}
		a := newApp(root)
		if scene.source {
			a.xmlEditing = true
			a.xmlStructured = false
			a.xmlEditor.Buffer.Set(scene.src)
		}
		tt := ui.NewTester(a.view, 1120, 760)
		tt.Advance(20 * time.Millisecond)
		img := tt.Image()
		path := filepath.Join("screenshots", scene.name+".png")
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
		t.Logf("wrote %s", path)
	}
}
