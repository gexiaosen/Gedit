package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestExternalAndAttachCleanScreenshots renders the single-file window and the
// attachment-cleanup preview overlay to testdata/screenshots. It is skipped
// unless GEDIT_WRITE_SHOTS=1, so the normal test run stays headless and fast.
func TestExternalAndAttachCleanScreenshots(t *testing.T) {
	if os.Getenv("GEDIT_WRITE_SHOTS") == "" {
		t.Skip("set GEDIT_WRITE_SHOTS=1 to render the external-window and cleanup screenshots")
	}

	// 库外单文件窗口（预览形态）。
	dir := t.TempDir()
	p := seedExternal(t, dir, "外部笔记.md", "---\ntags: [工作]\naliases: 外稿\n---\n# 大纲标题\n\n正文段落，**Gedit** 单文件窗口。\n")
	e, err := newExtDoc(p)
	if err != nil {
		t.Fatal(err)
	}
	e.preview = true
	tt := ui.NewTester(e.view, 1120, 760)
	saveScreenshot(t, tt, "external-file-window.png")

	// 未使用附件清理预览面板。
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeShotFile(t, root, "note.md", "# 笔记\n正文段落，不含图片引用。\n")
	writeShotFile(t, root, ".assets/used.png", "used-bytes")
	writeShotFile(t, root, ".assets/orphan.png", "orphan-bytes")
	a := newApp(root)
	a.openAttachClean()
	tt2 := ui.NewTester(a.view, 1120, 760)
	saveScreenshot(t, tt2, "attach-clean-preview.png")
}

func writeShotFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
