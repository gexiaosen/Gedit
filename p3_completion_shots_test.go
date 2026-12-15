package main

import (
	"os"
	"testing"
)

// B09 live countdown chip with the block color attribute.
func TestWriteB09CountdownShot(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render completion shots")
	}
	root := auxShotRoot(t)
	xml := `<title>倒计时</title>` +
		`<countdown timing="date" date="2099-01-01" time="09:00" color="#FF8800">发布倒计时</countdown>` +
		`<p>实时刷新的倒计时块，颜色可在属性面板选择。</p>`
	auxWriteFile(t, root, "倒计时.xml", xml)

	a := newApp(root)
	auxOpen(a, "倒计时.xml")
	auxSaveShot(t, a, "b09-countdown-live.png")
}

// B12 inline datatable fence with per-cell edit and row add/remove controls.
func TestWriteB12DataTableEditShot(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render completion shots")
	}
	root := auxShotRoot(t)
	body := "# 内嵌数据表（可编辑）\n\n```datatable\n名称,金额,状态\n报表,100,进行中\n归档,200,已完成\n```\n"
	auxWriteFile(t, root, "数据表演示.md", body)

	a := newApp(root)
	auxOpen(a, "数据表演示.md")
	auxSaveShot(t, a, "b12-datatable-editable.png")
}

// B16 fence language picker opened right after the fence skeleton is created.
func TestWriteB16FenceLanguageShot(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render completion shots")
	}
	root := auxShotRoot(t)
	body := "# 代码块\n\n```\n\n```\n"
	auxWriteFile(t, root, "代码.md", body)

	a := newApp(root)
	auxOpen(a, "代码.md")
	a.fenceLangOpen = true
	a.fenceLangDraft = ""
	auxSaveShot(t, a, "b16-fence-language.png")
}

// Z07 Visual-Block selection; the status bar shows -- VISUAL BLOCK --.
func TestWriteZ07VimBlockShot(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render completion shots")
	}
	root := auxShotRoot(t)
	body := "# Vim 可视块\n\naaaa bbbb\ncccc dddd\neeee ffff\n"
	auxWriteFile(t, root, "vim.md", body)

	a := newApp(root)
	auxOpen(a, "vim.md")
	a.prefs.VimKeys = true
	a.toggleEdit()
	if s := a.activeSurface(); s != nil {
		a.vimMachine.Reset()
		a.vimMachine.EnterBlockVisual(vimBuffer{s: s})
	}
	auxSaveShot(t, a, "z07-vim-block.png")
}

// A05 text emoji style renders known glyphs as :shortcode: at render time.
func TestWriteA05EmojiTextShot(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render completion shots")
	}
	root := auxShotRoot(t)
	body := "# 心情记录\n\n今天状态不错 😀，晚上再跑一趟 🚀。\n"
	auxWriteFile(t, root, "emoji.md", body)

	a := newApp(root)
	a.prefs.EmojiStyle = "text"
	auxOpen(a, "emoji.md")
	auxSaveShot(t, a, "a05-emoji-text-style.png")
}
