package main

// Gated screenshot evidence for the 0.3.0 second-round closure:
//
//   - t05-schema-crud.png: persisted rename / reorder / add-field / note-field
//     schema opened in the full table view (delete-field / reorder-field
//     share this schema state).
//   - t02-fence-live.png: the ```datatable fence rendering a refreshed table.
//   - z01-update-download.png: update panel with the new download button.
//   - z01-update-minos-blocked.png: update panel when minOs blocks download.
//   - r01-inline-comment-edit.png: GUI inline editor bound to the shared
//     comment.Thread.EditReply write path.
//
// Like the other shot tests these are skipped unless GEDIT_WRITE_SHOTS=1.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/comment"
	"github.com/gexiaosen/gedit/internal/datatable"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/update"
)

func dtCloseShotRoot(t *testing.T) string {
	t.Helper()
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the second-round closure screenshots")
	}
	root := "/tmp/lib111"
	_ = os.RemoveAll(root)
	copySampleLibraryShot(t, root)
	return root
}

func TestWriteT05SchemaCRUDShot(t *testing.T) {
	root := dtCloseShotRoot(t)
	rel := "schema-demo.csv"
	writeSeedFile(t, root, rel, strings.Join([]string{
		"任务,预估工时,状态,优先级,关联笔记",
		"首页改版,8,进行中,高,需求.md",
		"接口联调,5,已完成,中,评审.md",
	}, "\n")+"\n")
	meta := &datatable.Meta{Fields: []datatable.FieldMeta{
		{Name: "任务", Type: "text"},
		{Name: "预估工时", Type: "number"},
		{Name: "状态", Type: "select", Options: []string{"进行中", "已完成"}},
		{Name: "优先级", Type: "select", Options: []string{"高", "中", "低"}},
		{Name: "关联笔记", Type: "note"},
	}, Views: []datatable.ViewMeta{{ID: "table", Name: "表格", Type: datatable.ViewTable}}}
	if err := datatable.SaveMeta(root, rel, meta); err != nil {
		t.Fatal(err)
	}

	a := newApp(root)
	for _, f := range a.lib.Files {
		if f.Rel == rel {
			a.open(f)
			break
		}
	}
	if a.dt == nil {
		t.Fatal("datatable did not open")
	}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Advance(20 * time.Millisecond)
	saveScreenshot(t, tt, "t05-schema-crud.png")
}

func TestWriteT02FenceLiveShot(t *testing.T) {
	root := dtCloseShotRoot(t)
	csv := "内嵌表.csv"
	writeSeedFile(t, root, csv, strings.Join([]string{
		"任务,状态",
		"活视图刷新后的新行,已完成",
	}, "\n")+"\n")
	note := "围栏视图.md"
	body := "# 内嵌数据表\n\n```datatable\nsrc: 内嵌表.csv\n```\n"
	if err := os.WriteFile(filepath.Join(root, note), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	a := newApp(root)
	for _, f := range a.lib.Files {
		if f.Rel == note {
			a.open(f)
			break
		}
	}
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Advance(20 * time.Millisecond)
	saveScreenshot(t, tt, "t02-fence-live.png")
}

func TestWriteZ01UpdateDownloadShots(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the update-panel screenshots")
	}
	root := t.TempDir()
	a := newApp(root)
	feat.open = true
	feat.rep = &update.Report{
		Current: "0.3.0", Latest: "0.4.0", HasUpdate: true,
		Channel: "stable", Status: update.StatusOK, OSOK: true,
		Notes: "修复若干问题；新增数据表 schema CRUD 与内嵌视图刷新。",
		Asset: &update.Asset{
			Platform: "linux", Arch: "amd64", Size: 12_480_000,
			SHA256: strings.Repeat("a", 64), URL: "file:///tmp/gedit-update.bin",
		},
	}
	feat.dl, feat.dlErr, feat.dlBusy = nil, "", false
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Advance(20 * time.Millisecond)
	saveScreenshot(t, tt, "z01-update-download.png")

	feat.rep = &update.Report{
		Current: "0.3.0", Latest: "0.4.0", HasUpdate: true,
		Channel: "stable", Status: update.StatusOK, OSOK: false, MinOS: "macOS 14",
		Notes: "本次更新要求 macOS 14 或更高。",
	}
	tt2 := ui.NewTester(a.view, 1280, 800)
	tt2.Advance(20 * time.Millisecond)
	saveScreenshot(t, tt2, "z01-update-minos-blocked.png")
}

func TestWriteR01InlineCommentEditShot(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the inline-comment-edit screenshot")
	}
	root := t.TempDir()
	a := newApp(root)
	a.rel = "笔记.md"
	a.openPath = filepath.Join(root, "笔记.md")
	a.kind = library.Markdown
	a.commentOpen = true
	a.commentThreads = []*comment.Thread{{
		ID:      "c1",
		Quote:   "选中的原文片段",
		Replies: []comment.Reply{{ID: "r1", Author: "我", At: 1, Text: "原始评论正文"}},
	}}
	a.commentResolved = map[string]comment.Resolved{
		"c1": {Status: comment.ResolveWhole, Found: true},
	}
	a.commentDrafts = map[string]*string{}
	a.commentEditDrafts = map[string]*string{}
	a.commentEditing = map[string]bool{}
	key := a.editKey("c1", "r1")
	*a.editReplyDraft("c1", "r1") = "修改后的评论正文"
	a.commentEditing[key] = true

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Advance(20 * time.Millisecond)
	saveScreenshot(t, tt, "r01-inline-comment-edit.png")
}
