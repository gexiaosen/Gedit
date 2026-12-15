package main

// 未使用附件清理的 GUI 面板：预览候选、确认后移入附件回收站、撤销本次或
// 上一次清理。扫描与移动逻辑全部在 internal/attachclean，本文件只负责
// 展示和接线。

import (
	"fmt"
	"os"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/attachclean"
)

func (a *app) openAttachClean() {
	a.attachOpen = true
	a.refreshAttachPlan()
}

func (a *app) refreshAttachPlan() {
	plan, err := attachclean.BuildPlan(a.root)
	if err != nil {
		a.attachErr = err.Error()
		a.attachPlan = nil
		return
	}
	a.attachPlan = plan
	a.attachErr = ""
}

func (a *app) applyAttachClean() {
	if a.attachPlan == nil || len(a.attachPlan.Unused) == 0 {
		return
	}
	run, err := attachclean.Apply(a.attachPlan)
	if err != nil {
		a.attachErr = "清理失败: " + err.Error()
		return
	}
	a.attachRun = run
	a.attachMsg = fmt.Sprintf("已清理 %d 项，释放 %s", len(run.Entries), sizeText(a.attachPlan.FreeBytes))
	a.refreshAttachPlan()
}

func (a *app) undoLatestAttachClean() {
	if _, err := attachclean.UndoLatest(a.root); err != nil {
		if os.IsNotExist(err) {
			a.attachMsg = "没有可撤销的清理记录"
		} else {
			a.attachErr = "撤销失败: " + err.Error()
		}
		return
	}
	a.attachRun = nil
	a.attachMsg = "已恢复上一次清理的附件"
	a.refreshAttachPlan()
}

func (a *app) undoCurrentAttachClean() {
	if a.attachRun == nil {
		return
	}
	if _, err := attachclean.Undo(a.root, a.attachRun.TrashName); err != nil {
		a.attachErr = "撤销失败: " + err.Error()
		return
	}
	a.attachRun = nil
	a.attachMsg = "已恢复本次清理的附件"
	a.refreshAttachPlan()
}

func (a *app) attachOverlay(c *ui.Context) {
	t := c.Theme()
	ui.Overlay(c, func() {
		backdrop := ui.Row(c).Absolute().Left(0).Top(0).WidthPercent(100).HeightPercent(100).
			Background(ui.RGBA(0, 0, 0, 0.4))
		if backdrop.Clicked() {
			a.attachOpen = false
		}
		ui.Row(c).Absolute().Left(0).Top(0).WidthPercent(100).HeightPercent(100).
			Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Column(c).WidthPercent(90).MaxWidth(560).Gap(10).Padding(20).Radius(12).
				Background(t.Surface).Children(func() {
				ui.Row(c).WidthPercent(100).Justify(ui.SpaceBetween).Children(func() {
					ui.Text(c, "清理未使用附件").FontSize(15).Bold()
					ui.Text(c, "仅移入回收站，可撤销").FontSize(11).TextColor(t.TextMuted)
				})
				if a.attachErr != "" {
					ui.Text(c, a.attachErr).FontSize(11.5).TextColor(t.Danger)
				} else if a.attachMsg != "" {
					ui.Text(c, a.attachMsg).FontSize(11).TextColor(t.TextMuted)
				}
				if a.attachPlan == nil {
					ui.Text(c, "没有可扫描的库").FontSize(12).TextColor(t.TextMuted)
				} else {
					ui.Text(c, fmt.Sprintf("未引用 %d 项 · 可释放 %s · 已引用 %d 项",
						len(a.attachPlan.Unused), sizeText(a.attachPlan.FreeBytes), a.attachPlan.UsedCount)).
						FontSize(11.5).TextColor(t.TextMuted)
					list := ui.Column(c).FillWidth().MaxHeight(260).Gap(2).Children(func() {
						if len(a.attachPlan.Unused) == 0 {
							ui.Text(c, "没有未使用的附件").FontSize(12).TextColor(t.TextMuted)
						}
						for _, cand := range a.attachPlan.Unused {
							ui.Row(c).Gap(8).Padding(4, 0).Children(func() {
								ui.Text(c, cand.Rel).FontSize(11.5).Grow(1).MaxLines(1)
								ui.Text(c, sizeText(cand.Size)).FontSize(11).TextColor(t.TextMuted)
								ui.Text(c, cand.ModTime.Format("2006-01-02 15:04")).FontSize(10.5).TextColor(t.TextMuted)
							})
						}
					})
					_ = list
				}
				ui.Row(c).WidthPercent(100).Justify(ui.End).Gap(8).Children(func() {
					if ui.Button(c, "刷新").Clicked() {
						a.refreshAttachPlan()
					}
					if infos, _ := attachclean.ListTrash(a.root); len(infos) > 0 {
						if ui.Button(c, "撤销上次清理").Clicked() {
							a.undoLatestAttachClean()
						}
					}
					if a.attachRun != nil {
						if ui.Button(c, "撤销本次清理").Clicked() {
							a.undoCurrentAttachClean()
						}
					}
					if ui.Button(c, "关闭").Clicked() {
						a.attachOpen = false
					}
					if a.attachPlan != nil && len(a.attachPlan.Unused) > 0 {
						if ui.Button(c, "确认清理").Clicked() {
							a.applyAttachClean()
						}
					}
				})
			})
		})
	})
}
