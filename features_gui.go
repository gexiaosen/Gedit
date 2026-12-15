package main

import (
	"context"
	"os"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/agent"
	"github.com/gexiaosen/gedit/internal/appver"
	"github.com/gexiaosen/gedit/internal/backup"
	"github.com/gexiaosen/gedit/internal/crash"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/telemetry"
	"github.com/gexiaosen/gedit/internal/update"
)

// featState holds the transient UI state for the privacy / update / backup
// popover. Persisted switches live in their own internal packages beside the
// library; this struct only mirrors what the panel shows between frames.
type featState struct {
	open         bool
	msg          string
	privacy      telemetry.Settings
	crashSet     crash.Settings
	rep          *update.Report
	dl           *update.DownloadReport
	dlErr        string
	dlBusy       bool
	guideRel     string
	guideCreated bool
	backupRep    backup.PushReport
}

var feat = &featState{}

// featuresMenu is the topbar popover entry for the start guide, anonymous
// counters, crash reports, update check and explicit backup push (X10/Z01/Z02/Z03/Z04).
func (a *app) featuresMenu(c *ui.Context) {
	btn := ui.Button(c, i18n.T("feat.menu"))
	if btn.Clicked() {
		feat.open = !feat.open
		if feat.open {
			feat.privacy = telemetry.Load(a.root)
			feat.crashSet = crash.Load(a.root)
			feat.backupRep, _ = backup.GitRemoteStatus(a.root, "", "")
		}
	}
	ui.Popover(c, btn, &feat.open, func() { a.featuresPanel(c) })
}

func (a *app) featuresPanel(c *ui.Context) {
	ui.Column(c).Width(300).Padding(14).Gap(10).Children(func() {
		// Z03: start guide import, shared with `gedit guide import`.
		ui.Text(c, i18n.T("feat.guide.title")).FontSize(12).Bold()
		if feat.guideRel == "" {
			if ui.Button(c, i18n.T("feat.guide.import")).Clicked() {
				rel, created, err := agent.ImportGuide(a.root, "", false)
				if err == nil {
					feat.guideRel = rel
					feat.guideCreated = created
					feat.msg = ""
				} else {
					feat.msg = err.Error()
				}
			}
		} else {
			ui.Text(c, i18n.T("feat.guide.imported")).FontSize(11).TextColor(c.Theme().TextMuted)
			if f, ok := a.fileByRel(feat.guideRel); ok {
				if ui.Button(c, i18n.T("feat.guide.open")).Clicked() {
					a.open(f)
				}
			}
		}

		// X10: anonymous function-use counters, off by default.
		ui.Text(c, i18n.T("feat.privacy.title")).FontSize(12).Bold()
		if sw := ui.Switch(c, &feat.privacy.Enabled).Label(i18n.T("feat.privacy.label")); sw.Changed() {
			feat.privacy.Endpoint = strings.TrimSpace(feat.privacy.Endpoint)
			_ = feat.privacy.Save(a.root)
		}
		ui.Text(c, telemetry.Summary(feat.privacy)).FontSize(10.5).TextColor(c.Theme().TextMuted).MaxWidth(280)

		// Z02: crash report switch, off by default; local-only unless endpoint set.
		ui.Text(c, i18n.T("feat.crash.title")).FontSize(12).Bold()
		if sw := ui.Switch(c, &feat.crashSet.Enabled).Label(i18n.T("feat.crash.label")); sw.Changed() {
			feat.crashSet.Endpoint = strings.TrimSpace(feat.crashSet.Endpoint)
			_ = feat.crashSet.Save(a.root)
		}
		ui.Text(c, crashSummaryText(feat.crashSet)).FontSize(10.5).TextColor(c.Theme().TextMuted).MaxWidth(280)

		// Z01: explicit update check; no source or unreachable is a plain hint.
		ui.Text(c, i18n.T("feat.update.title")).FontSize(12).Bold()
		if ui.Button(c, i18n.T("feat.update.check")).Clicked() {
			rep, err := update.Check(context.Background(), nil, "", appver.Version, "", "")
			feat.rep = rep
			feat.dl, feat.dlErr, feat.dlBusy = nil, "", false
			if err != nil {
				feat.msg = err.Error()
			}
		}
		if feat.rep != nil {
			switch feat.rep.Status {
			case update.StatusNoSource:
				ui.Text(c, i18n.T("feat.update.noSource")).FontSize(10.5).TextColor(c.Theme().TextMuted).MaxWidth(280)
			case update.StatusUnreachable:
				ui.Text(c, i18n.T("feat.update.unreachable", map[string]any{"Message": feat.rep.Message})).FontSize(10.5).TextColor(c.Theme().TextMuted).MaxWidth(280)
			default:
				if feat.rep.HasUpdate {
					ui.Text(c, i18n.T("feat.update.available", map[string]any{"Version": feat.rep.Latest})).FontSize(11).Bold()
					if feat.rep.Notes != "" {
						ui.Text(c, feat.rep.Notes).FontSize(10.5).TextColor(c.Theme().TextMuted).MaxWidth(280)
					}
					switch {
					case !feat.rep.OSOK:
						ui.Text(c, i18n.T("feat.update.osBlocked", map[string]any{"MinOS": feat.rep.MinOS})).
							FontSize(10.5).TextColor(c.Theme().Danger).MaxWidth(280)
					case feat.rep.Asset != nil:
						dlBtn := ui.Button(c, i18n.T("feat.update.download")).Disabled(feat.dlBusy)
						if dlBtn.Clicked() {
							feat.dlBusy = true
							feat.dl, feat.dlErr = nil, ""
							dl, err := update.Download(context.Background(), nil, *feat.rep.Asset, "", "", false, os.Getenv("GEDIT_UPDATE_PUBKEY"))
							feat.dlBusy = false
							if err != nil {
								feat.dlErr = err.Error()
							} else {
								feat.dl = dl
							}
						}
						if feat.dlBusy {
							ui.Text(c, i18n.T("feat.update.downloading")).FontSize(10.5).TextColor(c.Theme().TextMuted)
						}
						if feat.dl != nil {
							ui.Text(c, i18n.T("feat.update.downloaded", map[string]any{
								"Path": feat.dl.Path, "Size": feat.dl.Size, "Sha": feat.dl.SHA256,
							})).FontSize(10.5).TextColor(c.Theme().TextMuted).MaxWidth(280)
						}
						if feat.dlErr != "" {
							ui.Text(c, i18n.T("feat.update.downloadFailed", map[string]any{"Error": feat.dlErr})).
								FontSize(10.5).TextColor(c.Theme().Danger).MaxWidth(280)
						}
					}
				} else {
					ui.Text(c, i18n.T("feat.update.latest")).FontSize(10.5).TextColor(c.Theme().TextMuted)
				}
			}
		}

		// Z04: explicit backup push; nothing pushes without this click.
		ui.Text(c, i18n.T("feat.backup.title")).FontSize(12).Bold()
		if feat.backupRep.Remote != "" {
			ui.Text(c, i18n.T("feat.backup.remote", map[string]any{"Remote": feat.backupRep.Remote, "Branch": feat.backupRep.Branch})).FontSize(11).TextColor(c.Theme().TextMuted)
			if feat.backupRep.Ahead >= 0 {
				ui.Text(c, i18n.T("feat.backup.ahead", map[string]any{"Ahead": feat.backupRep.Ahead, "Behind": feat.backupRep.Behind})).FontSize(11).TextColor(c.Theme().TextMuted)
			}
		}
		if ui.Button(c, i18n.T("feat.backup.push")).Clicked() {
			rep, err := backup.GitPush(a.root, "", "", true)
			feat.backupRep = rep
			if err != nil {
				feat.msg = err.Error()
				if rep.ErrorTail != "" {
					feat.msg += "\n" + rep.ErrorTail
				}
			} else {
				feat.msg = i18n.T("feat.backup.pushed")
			}
		}

		if feat.msg != "" {
			ui.Text(c, feat.msg).FontSize(10.5).TextColor(c.Theme().Danger).MaxWidth(280)
		}
	})
}

func crashSummaryText(s crash.Settings) string {
	where := "未配置上报端点：崩溃报告仅保存在本机库内，不会发送"
	if s.Endpoint != "" {
		where = "上报到 " + s.Endpoint
	}
	return "崩溃时记录版本、平台与堆栈到本地；" + where + "；可随时关闭。"
}
