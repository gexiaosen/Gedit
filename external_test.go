package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/library"
)

func seedExternal(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestExternalWindowRendersOutlineAndProps(t *testing.T) {
	dir := t.TempDir()
	p := seedExternal(t, dir, "笔记.md", "---\ntags: [工作, 计划]\naliases: 周报\n---\n# 标题\n\n正文。\n")
	e, err := newExtDoc(p)
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(e.view, 960, 700)
	if !tt.HasText("笔记.md") {
		t.Fatalf("窗口未显示文件名: %q", tt.Texts())
	}
	if !tt.HasText("标题") {
		t.Fatalf("大纲未显示标题: %q", tt.Texts())
	}
	if !tt.HasText("工作") {
		t.Fatalf("属性未显示标签: %q", tt.Texts())
	}
	if e.kind != library.Markdown {
		t.Fatalf("kind = %v", e.kind)
	}
}

func TestExternalSaveWritesBackWithBackup(t *testing.T) {
	dir := t.TempDir()
	p := seedExternal(t, dir, "note.md", "# 旧标题\n\n旧正文。\n")
	e, err := newExtDoc(p)
	if err != nil {
		t.Fatal(err)
	}
	e.content = "# 新标题\n\n新正文。\n"
	e.dirty = true
	if !e.save() {
		t.Fatal(e.saveErr)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "新标题") {
		t.Fatalf("写回内容: %q", data)
	}
	if e.dirty {
		t.Fatal("保存后仍标记未保存")
	}
	entries, err := os.ReadDir(e.backupDir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("备份目录 %s 为空: %v", e.backupDir, err)
	}
}

func TestExternalSaveToLibraryRejectsEscape(t *testing.T) {
	dir := t.TempDir()
	p := seedExternal(t, dir, "note.md", "# 外部\n")
	e, err := newExtDoc(p)
	if err != nil {
		t.Fatal(err)
	}
	lib := t.TempDir()
	e.saveRoot = lib
	e.saveDir = "notes"
	e.saveName = "../../evil.md"
	e.saveToLibrary()
	if e.saveErr == "" {
		t.Fatal("逃逸路径应被拒绝")
	}
	if _, err := os.Lstat(filepath.Join(dir, "evil.md")); !os.IsNotExist(err) {
		t.Fatal("逃逸写到了库外")
	}
}

func TestExternalSaveToLibraryCopiesIntoRoot(t *testing.T) {
	dir := t.TempDir()
	p := seedExternal(t, dir, "note.md", "# 外部正文\n")
	e, err := newExtDoc(p)
	if err != nil {
		t.Fatal(err)
	}
	lib := t.TempDir()
	e.saveRoot = lib
	e.saveDir = "notes"
	e.saveName = "副本"
	e.saveToLibrary()
	if e.saveErr != "" {
		t.Fatal(e.saveErr)
	}
	target := filepath.Join(lib, "notes", "副本.md")
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("入库失败: %v", err)
	}
	if !strings.Contains(string(data), "外部正文") {
		t.Fatalf("入库内容: %q", data)
	}
	if e.savedLib == "" {
		t.Fatal("应记录目标库根")
	}
}

func TestExternalTargetFromArgs(t *testing.T) {
	dir := t.TempDir()
	md := seedExternal(t, dir, "note.md", "# M\n")
	xml := seedExternal(t, dir, "doc.xml", "<doc/>")
	txt := seedExternal(t, dir, "note.txt", "plain")

	if got := externalTargetFromArgs([]string{"gedit", md}, ""); got != md {
		t.Fatalf("bare path = %q, want %q", got, md)
	}
	if got := externalTargetFromArgs([]string{"gedit", "--open", xml}, ""); got != xml {
		t.Fatalf("--open = %q, want %q", got, xml)
	}
	if got := externalTargetFromArgs([]string{"gedit", "--open=" + md}, ""); got != md {
		t.Fatalf("--open= = %q, want %q", got, md)
	}
	if got := externalTargetFromArgs([]string{"gedit", dir}, ""); got != "" {
		t.Fatalf("directory should stay library mode: %q", got)
	}
	if got := externalTargetFromArgs([]string{"gedit", txt}, ""); got != "" {
		t.Fatalf("unsupported ext should not open: %q", got)
	}
	if got := externalTargetFromArgs(nil, md); got != md {
		t.Fatalf("env hook = %q, want %q", got, md)
	}
}

func TestExternalXMLOpens(t *testing.T) {
	dir := t.TempDir()
	p := seedExternal(t, dir, "doc.xml", "<doc><h1>XML 标题</h1><p>正文</p></doc>\n")
	e, err := newExtDoc(p)
	if err != nil {
		t.Fatal(err)
	}
	if e.kind != library.DocxXML {
		t.Fatalf("kind = %v", e.kind)
	}
	tt := ui.NewTester(e.view, 960, 700)
	_ = tt
	if !strings.Contains(e.content, "XML 标题") {
		t.Fatal("XML 内容未加载")
	}
}
