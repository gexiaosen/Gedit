package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/safety"
)

// TestRichEditorUndoRevertsLastInput reproduces D-2: typing into the rich
// editor must be undone by ⌘Z through the document's own undo history. The
// Markdown and the DocxXML structured editor share the same route.
func TestRichEditorUndoRevertsLastInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "note.md")
	cases := []struct {
		name string
		app  *app
	}{
		{"markdown", &app{kind: library.Markdown, editing: true, openPath: path, rt: richtext.NewDocument(richtext.NewText("正文"))}},
		{"docx", &app{kind: library.DocxXML, xmlEditing: true, xmlStructured: true, openPath: path, xmlRich: richtext.NewDocument(richtext.NewText("正文"))}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := tc.app.activeRichDoc()
			if doc == nil {
				t.Fatal("activeRichDoc 应返回当前编辑器文档")
			}
			doc.SetSelection(doc.Text().Len(), doc.Text().Len())
			doc.Insert(richtext.NewText("xyz"))
			if got := doc.Text().String(); !strings.HasSuffix(got, "xyz") {
				t.Fatalf("输入未落位: %q", got)
			}
			if !doc.CanUndo() {
				t.Fatal("编辑器应有撤销历史")
			}
			consumed := tc.app.requestUndo()
			if !consumed {
				t.Error("富文本编辑器的 ⌘Z 应走文档撤销，而不是文件操作撤销")
			}
			if got := doc.Text().String(); strings.Contains(got, "xyz") {
				t.Errorf("⌘Z 未撤销刚输入: %q", got)
			}
			if doc.CanUndo() {
				t.Error("撤销一步后不应再有撤销历史")
			}
			// A16 巡检 S1：撤销只改内存里的 buffer，必须置脏并排队保存，
			// 否则关窗重开会把被撤销的内容又读回来。
			if !tc.app.dirty {
				t.Error("撤销后页面应为脏，等待自动保存")
			}
		})
	}
}

// TestRequestUndoRichEditorKeepsFileOpStack verifies that undoing inside a
// rich editor never pops the file-operation undo stack: those undo steps
// belong to create/rename/delete/restore, not to typing.
func TestRequestUndoRichEditorKeepsFileOpStack(t *testing.T) {
	doc := richtext.NewDocument(richtext.NewText("正文"))
	a := &app{kind: library.Markdown, editing: true, rt: doc}
	a.undo = &safety.Undo{}
	a.undo.Push(safety.UndoEntry{Kind: safety.KindCreate, From: "/x", To: "/y"})

	doc.SetSelection(doc.Text().Len(), doc.Text().Len())
	doc.Insert(richtext.NewText("xyz"))
	a.requestUndo()

	if _, ok := a.undo.Peek(); !ok {
		t.Error("富文本撤销不应弹出文件操作撤销栈")
	}
}

// TestRequestUndoFallsBackToFileOp verifies that with no rich editor focused
// the shortcut still routes to the file-operation undo stack.
func TestRequestUndoFallsBackToFileOp(t *testing.T) {
	a := &app{}
	a.undo = &safety.Undo{}
	a.undo.Push(safety.UndoEntry{Kind: safety.KindCreate, From: "/x", To: "/y"})

	if consumed := a.requestUndo(); consumed {
		t.Error("没有富文本编辑器时 ⌘Z 不应被编辑器路由消费")
	}
	// The empty file-op reversal leaves the entry on the stack (the fake
	// paths do not exist); the routing itself is what this case guards.
	if _, ok := a.undo.Peek(); !ok {
		t.Error("空栈以外的文件操作撤销入口不应被富文本路径触碰")
	}
}
