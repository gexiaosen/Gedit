package main

// Screenshot evidence for the auxiliary blocks and the slash insert menu.
// Like the other shot tests these run only with GEDIT_WRITE_SHOTS=1; under
// CI the unit tests cover the behavior and the shots stay out of the gate.
//
// When writing shots the library is /tmp/lib102 (copied from
// testdata/sample-library), the X server is Xvfb :102 and
// XDG_RUNTIME_DIR=/tmp/xdg102, matching the B08–B17 acceptance setup.

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const auxShotDir = "testdata/screenshots"

func auxShotRoot(t *testing.T) string {
	t.Helper()
	if dir := os.Getenv("GEDIT_SHOT_LIB"); dir != "" {
		return dir
	}
	if _, err := os.Stat("/tmp/lib102"); err == nil {
		return "/tmp/lib102"
	}
	root := t.TempDir()
	copySampleLibraryShot(t, root)
	return root
}

func auxWriteFile(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func auxOpen(a *app, rel string) {
	for _, f := range a.lib.Files {
		if f.Rel == rel {
			a.open(f)
			return
		}
	}
}

func auxSaveShot(t *testing.T, a *app, name string) {
	t.Helper()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Advance(30 * time.Millisecond)
	img := tt.Image()
	if err := os.MkdirAll(auxShotDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(auxShotDir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s", path)
}

func TestWriteAuxSubPagesShot(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render auxiliary-block shots")
	}
	root := auxShotRoot(t)
	auxWriteFile(t, root, "首页.md", "# 首页\n\n```sub-page-list\n```\n")
	auxWriteFile(t, root, "子页一.md", "# 子页一\n")
	auxWriteFile(t, root, "子页二.md", "# 子页二\n")

	a := newApp(root)
	auxOpen(a, "首页.md")
	auxSaveShot(t, a, "aux-sub-page-list.png")
}

func TestWriteAuxDataTableShot(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render auxiliary-block shots")
	}
	root := auxShotRoot(t)
	body := "# 内嵌数据表\n\n```datatable\n名称,金额,状态\n报表,100,进行中\n归档,200,已完成\n```\n"
	auxWriteFile(t, root, "数据表演示.md", body)

	a := newApp(root)
	auxOpen(a, "数据表演示.md")
	auxSaveShot(t, a, "aux-datatable.png")
}

func TestWriteAuxSpecialBlocksShot(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render auxiliary-block shots")
	}
	root := auxShotRoot(t)
	xml := `<title>辅助块</title>` +
		`<countdown timing="date" date="2099-01-01" time="09:00">发布倒计时</countdown>` +
		`<button src="https://example.com">打开示例</button>` +
		`<time expire-time="2099-01-01 09:00" is-whole-day="true" should-notify="true">站会提醒</time>` +
		`<p><span text-color="red">红字重点</span> <span background-color="light-yellow">高亮底色</span></p>` +
		`<ol numbering="seq" start="3"><li>编号三</li><li>编号四</li></ol>`
	auxWriteFile(t, root, "辅助块.xml", xml)

	a := newApp(root)
	auxOpen(a, "辅助块.xml")
	auxSaveShot(t, a, "aux-special-blocks.png")
}

func TestWriteAuxSlashMenuShot(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render auxiliary-block shots")
	}
	root := auxShotRoot(t)
	auxWriteFile(t, root, "笔记.md", "# 笔记\n\n正文\n")

	a := newApp(root)
	auxOpen(a, "笔记.md")
	a.openPalette(paletteInsert)
	auxSaveShot(t, a, "aux-slash-menu.png")
}
