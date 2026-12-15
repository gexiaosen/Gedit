package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/vim"
)

// TestVimConsumesUnmappedKeyOutsideInsert reproduces A16 巡检 G1: in Normal
// mode a key the machine does not map (here the pending first 'd') must not
// reach the editor, or it is typed into the line and the second 'd' deletes
// the wrong one.
func TestVimConsumesUnmappedKeyOutsideInsert(t *testing.T) {
	a := &app{kind: library.Markdown, editing: true, rt: richtext.NewDocument(richtext.NewText("第一行"))}
	a.prefs.VimKeys = true
	a.vimMachine = vim.Machine{Mode: vim.Normal}
	if !a.vimTakeKey(ui.KeyZ, 0) {
		t.Error("Normal 模式下未映射键必须被吞掉，不能落进编辑器")
	}
	a.vimMachine = vim.Machine{Mode: vim.Insert}
	if a.vimTakeKey(ui.KeyZ, 0) {
		t.Error("Insert 模式下未映射键应放行给编辑器")
	}
}

// TestVimDdDeletesCurrentLine checks the machine's own dd on a rich surface:
// the caret line goes away and the neighbours stay.
func TestVimDdDeletesCurrentLine(t *testing.T) {
	doc := richtext.NewDocument(richtext.NewText("a\nb\nc"))
	a := &app{kind: library.Markdown, editing: true, rt: doc}
	a.prefs.VimKeys = true
	a.vimMachine = vim.Machine{Mode: vim.Normal}
	doc.SetSelection(2, 2)

	if !a.vimTakeKey(ui.KeyD, 0) {
		t.Fatal("第一个 d 应被吞掉并进入待定")
	}
	if got := doc.Text().String(); got != "a\nb\nc" {
		t.Fatalf("待定的 d 不应改动缓冲区：%q", got)
	}
	a.vimTakeKey(ui.KeyD, 0)
	if got := doc.Text().String(); got != "a\nc" {
		t.Fatalf("dd 应删除当前行：%q", got)
	}
}
