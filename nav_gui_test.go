package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/library"
)

const navParentMD = `---
title: 父页面
---
# 父页面

[TOC]

## 小节一

正文一。

## 小节二

正文二。
`

const navChildMD = `# 子页面

参见 [[父页面]]。
`

const navTOCXML = `<title>目录页</title>
<h1>XML 标题</h1>
<toc/>
<h2>XML 小节</h2>
<p>目录块来自 DocxXML 的 toc 元素。</p>
`

func navSeedApp(t *testing.T) (*app, library.File, library.File) {
	t.Helper()
	t.Setenv("GEDIT_RECENT_FILE", filepath.Join(t.TempDir(), "recent.json"))
	root := t.TempDir()
	write := func(rel, text string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("父页面.md", navParentMD)
	write("notes/子页面.md", navChildMD)
	write("目录页.xml", navTOCXML)

	a := newApp(root)
	var parent, child library.File
	for _, f := range a.lib.Files {
		switch f.Name {
		case "父页面.md":
			parent = f
		case "子页面.md":
			child = f
		}
	}
	if parent.Path == "" || child.Path == "" {
		t.Fatalf("seed files not scanned: %+v", a.lib.Files)
	}
	return a, parent, child
}

func TestNavChildPagesAndTOC(t *testing.T) {
	a, parent, child := navSeedApp(t)
	a.open(parent)

	if len(a.backlinks) != 1 {
		t.Fatalf("backlinks = %d, want 1", len(a.backlinks))
	}
	if len(a.childFiles()) != 1 {
		t.Fatalf("child files = %d, want 1", len(a.childFiles()))
	}
	if _, _, found := splitTOC(a.shown); !found {
		t.Error("Markdown TOC 标记未被识别")
	}
	if items := a.outlineItems(); len(items) != 3 {
		t.Fatalf("outline items = %d, want 3", len(items))
	}
	if len(a.recentStore.Entries) == 0 {
		t.Fatal("recent entries 为空")
	}
	if newest := a.recentStore.Entries[0]; newest.Path != parent.Rel {
		t.Fatalf("newest recent = %+v, want %s", newest, parent.Rel)
	}
	items := a.recentPaletteItems()
	if len(items) == 0 || items[0].Disabled {
		t.Fatalf("recent palette items = %+v", items)
	}

	// Sidebar lazy expansion puts the child page under the parent row.
	a.toggleDocChildren(parent.Path)
	foundChild := false
	for _, r := range a.rows {
		if r.header == "" && !r.node.dir && r.node.file.Path == child.Path {
			foundChild = true
		}
	}
	if !foundChild {
		t.Error("展开后侧栏缺少子页面行")
	}

	// A vanished recent entry is disabled and labelled missing.
	a.recentStore.Add("幽灵文档", "/tmp/nope", "ghost.md", time.Now())
	ghostDisabled := false
	for _, it := range a.recentPaletteItems() {
		if it.Title == "幽灵文档" {
			ghostDisabled = it.Disabled && strings.Contains(it.Detail, "已不存在")
		}
	}
	if !ghostDisabled {
		t.Error("不存在的最近文档应置灰并提示")
	}

	// The DocxXML <toc/> element converts to the recognized TOC marker.
	var xml library.File
	for _, f := range a.lib.Files {
		if f.Name == "目录页.xml" {
			xml = f
		}
	}
	a.open(xml)
	if !a.tocMarkerPresent() {
		t.Error("DocxXML toc 元素未被识别为目录位置")
	}

	// Rendering the assembled view must not panic.
	tt := ui.NewTester(a.view, 1120, 760)
	_ = tt.Image()
}

func TestNavSearchScreenshots(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the navigation screenshots")
	}
	a, parent, _ := navSeedApp(t)
	a.open(parent)

	tt := ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "toc-childpages.png")

	a.openPalette(paletteRecent)
	tt = ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "recent-palette.png")

	a.palette.mode = paletteClosed
	a.toggleDocChildren(parent.Path)
	tt = ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt, "sidebar-children.png")
}
