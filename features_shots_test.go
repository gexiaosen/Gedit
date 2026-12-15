package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/backup"
	"github.com/gexiaosen/gedit/internal/update"
)

// TestFeatureShots renders the X10/Z01/Z02/Z03/Z04 panel states for the
// evidence screenshots. State is preset so the shots need no network or real
// git remote; the panel itself is the same one wired into the topbar menu.
func TestFeatureShots(t *testing.T) {
	root := t.TempDir()
	a := newApp(root)

	feat.open = true
	feat.msg = ""
	feat.rep = nil
	feat.guideRel = ""
	feat.guideCreated = false
	feat.backupRep = backup.PushReport{}
	feat.privacy.Enabled = false
	feat.privacy.Endpoint = ""
	feat.crashSet.Enabled = false
	feat.crashSet.Endpoint = ""

	shots := []struct {
		name string
		run  func()
	}{
		{"x10-privacy.png", func() {
			feat.privacy.Enabled = true
			feat.privacy.Endpoint = ""
		}},
		{"z01-update.png", func() {
			feat.rep = &update.Report{
				Current: "0.3.0", Latest: "0.4.0", HasUpdate: true,
				Channel: "stable", Status: update.StatusOK,
				Notes: "修复若干问题；新增备份远程推送与应用内更新检查。",
			}
		}},
		{"z02-crash.png", func() {
			feat.rep = nil
			feat.crashSet.Enabled = true
			feat.crashSet.Endpoint = ""
		}},
		{"z03-guide.png", func() {
			feat.guideRel = "开始指南.md"
			feat.guideCreated = true
		}},
		{"z04-backup.png", func() {
			feat.backupRep = backup.PushReport{
				Remote: "origin", Branch: "main", Ahead: 2, Behind: 0,
				Remotes: map[string]string{"origin": "https://example.invalid/notes.git"},
			}
		}},
	}

	if err := os.MkdirAll("testdata/screenshots", 0o755); err != nil {
		t.Fatal(err)
	}
	for _, s := range shots {
		s.run()
		tt := ui.NewTester(a.view, 1280, 800)
		saveScreenshot(t, tt, filepath.Base(s.name))
	}
}
