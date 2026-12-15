package main

// Housekeeping: retention for the trash and for version snapshots, naming a
// snapshot, and saving one out as a new document. Quiet exposes all four in
// its settings and history panes; the defaults here keep a14's behavior
// (twenty snapshots, a trash that waits until it is emptied) until the user
// changes them.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/prefs"
	"github.com/gexiaosen/gedit/internal/safety"
	"github.com/gexiaosen/gedit/internal/trash"
)

// trashDayChoices is the retention window offered in the trash pane; 0 keeps
// items until the user empties the trash.
var trashDayChoices = []int{0, 7, 30}

// purgeExpiredTrash drops items older than the retention window. It runs at
// startup and whenever the window changes, so a library left alone for weeks
// cleans itself on the next launch.
func (a *app) purgeExpiredTrash() {
	days := a.prefs.TrashRetentionDays
	if days <= 0 || a.root == "" {
		return
	}
	cutoff := time.Now().AddDate(0, 0, -days)
	gone, err := trash.PurgeExpired(a.root, cutoff)
	if err != nil {
		a.opErr = "清理回收站失败：" + err.Error()
		return
	}
	if len(gone) > 0 {
		a.trashNote = fmt.Sprintf("已按保留 %d 天自动清理 %d 项", days, len(gone))
	}
}

// setTrashRetention stores a new window and applies it right away.
func (a *app) setTrashRetention(days int) {
	a.prefs.TrashRetentionDays = days
	a.savePrefs()
	a.purgeExpiredTrash()
	a.refreshTrash()
}

// savePrefs writes the settings file; failures surface in the status line
// because losing a preference is annoying, not dangerous.
func (a *app) savePrefs() {
	clean := a.prefs.Normalize()
	a.prefs = clean
	if err := clean.Save(a.root); err != nil {
		a.opErr = "保存偏好失败：" + err.Error()
	}
}

// snapshotPolicy turns the persisted history preferences into the snapshot
// retention, minimum interval and library byte budget.
func (a *app) snapshotPolicy() safety.Policy {
	return safety.Policy{
		Retain:         a.snapshotRetention(),
		MinIntervalSec: a.prefs.VersionMinIntervalSec,
		BudgetBytes:    a.prefs.VersionBudgetBytes,
	}
}

// budgetSuggestFloor is the smallest snapshot budget the suggestion shows,
// even for an empty library: history needs a little headroom regardless.
const budgetSuggestFloor = 32 << 20

// suggestedBudgetBytes estimates a snapshot budget for the library from the
// document volume: one quarter of the document bytes, rounded up to a whole
// MiB, at least the floor and never above the configured hard cap. It is only
// a recommendation; the persisted budget (0 = unlimited) is never changed
// automatically.
func suggestedBudgetBytes(root string) int64 {
	return suggestBudget(libraryDocBytes(root))
}

// suggestBudget turns a document byte total into the recommended snapshot
// budget: one quarter of the document volume, rounded up to a whole MiB, at
// least the floor and never above the configured hard cap.
func suggestBudget(docBytes int64) int64 {
	v := docBytes / 4
	if v < budgetSuggestFloor {
		v = budgetSuggestFloor
	}
	v = ((v + (1 << 20) - 1) / (1 << 20)) << 20
	if v > prefs.MaxVersionBudgetBytes {
		v = prefs.MaxVersionBudgetBytes
	}
	return v
}

// libraryDocBytes sums the size of regular documents under root, skipping the
// .gedit metadata directory so history and trash do not count against history.
func libraryDocBytes(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".gedit" {
				return filepath.SkipDir
			}
			return nil
		}
		if info, ierr := d.Info(); ierr == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

// maybeBudgetHint offers the one-time over-budget status hint: when the
// persisted budget is unlimited (0) and the snapshots already occupy more than
// the suggested amount, the status line says so once this session. It never
// changes the configuration.
func (a *app) maybeBudgetHint() {
	if a.budgetHintShown {
		return
	}
	a.budgetHintShown = true
	if a.root == "" || a.prefs.VersionBudgetBytes > 0 {
		return
	}
	total, err := (safety.Store{Root: a.root}).BudgetTotal()
	if err != nil || total <= suggestedBudgetBytes(a.root) {
		return
	}
	a.status = i18n.T("hk.budgetOverHint")
}

// snapshotRetention is how many snapshots a document keeps.
func (a *app) snapshotRetention() int {
	if a.prefs.VersionRetention <= 0 {
		return prefs.DefaultVersionRetention
	}
	return a.prefs.VersionRetention
}

// snapshotTooSoon reports whether the newest snapshot is younger than the
// configured minimum gap, so a burst of autosaves leaves one snapshot.
func (a *app) snapshotTooSoon(rel string) bool {
	gap := a.prefs.VersionMinIntervalSec
	if gap <= 0 {
		return false
	}
	items, err := (safety.Store{Root: a.root}).Versions(rel)
	if err != nil || len(items) == 0 {
		return false
	}
	return time.Since(items[0].At) < time.Duration(gap)*time.Second
}

// nameVersion labels one snapshot, or clears its label when name is empty.
func (a *app) nameVersion(v safety.Version, name string) {
	if err := (safety.Store{Root: a.root}).SetName(v, name); err != nil {
		a.opErr = "命名失败：" + err.Error()
		return
	}
	a.versionNameOpen = false
	a.versionName = ""
	a.openVersions()
}

// saveVersionAs writes a snapshot out as a new document in the library, so a
// good paragraph can come back without replacing the current page.
func (a *app) saveVersionAs(v safety.Version) {
	data, err := (safety.Store{Root: a.root}).Read(v)
	if err != nil {
		a.opErr = "读取快照失败：" + err.Error()
		return
	}
	base := strings.TrimSuffix(filepath.Base(a.rel), filepath.Ext(a.rel))
	if base == "" {
		base = "未命名"
	}
	stamp := v.At.Local().Format("20060102-150405")
	def := filepath.Join(filepath.Dir(a.openPath), base+"-"+stamp+filepath.Ext(a.openPath))
	out, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: "快照另存为", DefaultPath: def})
	if err != nil {
		a.opErr = "另存失败：" + err.Error()
		return
	}
	if out == "" {
		return
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		a.opErr = "另存失败：" + err.Error()
		return
	}
	a.status = "快照已另存到 " + filepath.Base(out)
	a.opErr = ""
	if info, err := os.Stat(out); err == nil {
		a.status = fmt.Sprintf("快照已另存 · %s", sizeText(info.Size()))
	}
}

// versionNameDialog asks for the label of one snapshot.
func (a *app) versionNameDialog(c *ui.Context) {
	if !a.versionNameOpen {
		return
	}
	v := a.versionNameTarget
	ui.Modal(c, &a.versionNameOpen, func() {
		ui.Column(c).Width(380).Gap(10).Children(func() {
			ui.Text(c, i18n.T("hk.renameTitle")).FontSize(15).Bold()
			ui.Text(c, v.At.Local().Format("2006-01-02 15:04:05")).FontSize(11).TextColor(c.Theme().TextMuted)
			field := ui.TextInput(c, &a.versionName).Label(i18n.T("ap.addNameLabel")).Placeholder(i18n.T("hk.namePlaceholder")).AutoFocus()
			if field.Submitted() {
				a.nameVersion(v, a.versionName)
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, i18n.T("ext.cancel")).Clicked() {
					a.versionNameOpen = false
				}
				if ui.PrimaryButton(c, i18n.T("hk.saveName")).Clicked() {
					a.nameVersion(v, a.versionName)
				}
			})
		})
	})
}

// trashRetentionMenu offers the three retention windows.
func (a *app) trashRetentionMenu(m *ui.Menu) {
	for _, days := range trashDayChoices {
		days := days
		label := i18n.T("tr.keepForever")
		if days > 0 {
			label = fmt.Sprintf("保留 %d 天", days)
		}
		if a.prefs.TrashRetentionDays == days {
			label += " ·"
		}
		if m.Item(label).Chosen() {
			a.setTrashRetention(days)
		}
	}
}
