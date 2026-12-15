package main

// 库外单文件窗口：打开一个不属于任何库的 Markdown / DocxXML 文件。
//
// 这个窗口与库窗口完全独立：不扫描库目录、不参与库锁、不共享标签页或
// 会话状态；保存直接写回原文件，写入前把旧内容备份到文件旁的
// .gedit-backup/（目录不可写时退回到用户缓存目录）。文件可以「另存到
// 库内」，之后再选择在库窗口中打开。

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/libraryroots"
	"github.com/gexiaosen/gedit/internal/outline"
	"github.com/gexiaosen/gedit/internal/props"
	"github.com/gexiaosen/gedit/internal/safety"
)

// externalExts are the documents a single-file window can open.
var externalExts = map[string]bool{
	".md": true, ".markdown": true, ".xml": true,
}

// supportedExternalFile reports whether path names a regular document the
// single-file window can open.
func supportedExternalFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	return externalExts[strings.ToLower(filepath.Ext(path))]
}

type extDoc struct {
	path         string
	dir          string
	name         string
	kind         library.Kind
	content      string
	savedContent string
	dirty        bool
	preview      bool
	outline      []outline.Item
	pr           props.Props
	status       string
	saveErr      string
	backupDir    string
	backupNote   string
	win          *mygo.Window
	md           markdown.Options

	// 另存到库内面板的临时状态。
	saveOpen    bool
	saveRoot    string
	saveDir     string
	saveName    string
	saveMsg     string
	savedLib    string
	recentRoots []libraryroots.Root
}

// newExtDoc loads one external document and resolves its backup directory.
func newExtDoc(path string) (*extDoc, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("不是文件: " + abs)
	}
	ext := strings.ToLower(filepath.Ext(abs))
	if !externalExts[ext] {
		return nil, errors.New("不支持的类型: " + ext)
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	e := &extDoc{
		path:         abs,
		dir:          filepath.Dir(abs),
		name:         filepath.Base(abs),
		content:      string(data),
		savedContent: string(data),
		backupDir:    resolveBackupDir(filepath.Dir(abs)),
	}
	e.kind = library.DocxXML
	if ext == ".md" || ext == ".markdown" {
		e.kind = library.Markdown
		e.pr = props.Parse(e.content)
		e.outline = outline.Markdown(e.content)
	} else {
		e.outline = outline.DocxXML(e.content)
	}
	e.md = markdown.Options{
		WrapCode:  false,
		LoadImage: markdown.FileImages(e.dir),
	}
	if e.backupDir != "" {
		e.backupNote = "备份目录: " + e.backupDir
	}
	roots := libraryroots.Load(libraryroots.DefaultPath())
	e.recentRoots = roots.Roots
	if len(e.recentRoots) > 0 {
		e.saveRoot = e.recentRoots[0].Path
	}
	e.saveName = strings.TrimSuffix(e.name, filepath.Ext(e.name))
	return e, nil
}

// resolveBackupDir picks a writable backup directory beside the document,
// falling back to the user cache when the document folder is read-only.
func resolveBackupDir(docDir string) string {
	primary := filepath.Join(docDir, ".gedit-backup")
	if err := os.MkdirAll(primary, 0o755); err == nil {
		if f, err := os.CreateTemp(primary, ".probe-*"); err == nil {
			_ = os.Remove(f.Name())
			_ = f.Close()
			return primary
		}
	}
	if cache, err := os.UserCacheDir(); err == nil {
		dir := filepath.Join(cache, "gedit", "external-backup")
		if err := os.MkdirAll(dir, 0o755); err == nil {
			return dir
		}
	}
	return ""
}

// save writes the current content back to the source file atomically, backing
// up the on-disk bytes first. It reports whether the save succeeded.
func (e *extDoc) save() bool {
	if !e.dirty {
		return true
	}
	if old, err := os.ReadFile(e.path); err == nil && string(old) != e.content {
		e.backup(old)
	}
	if err := safety.WriteFileAtomic(e.path, []byte(e.content)); err != nil {
		e.saveErr = "保存失败: " + err.Error()
		e.status = ""
		return false
	}
	e.savedContent = e.content
	e.dirty = false
	e.saveErr = ""
	e.status = "已保存 " + e.backupNote
	return true
}

// backup keeps the previous on-disk bytes in the backup directory, newest 20.
func (e *extDoc) backup(old []byte) {
	if e.backupDir == "" {
		return
	}
	base := strings.TrimSuffix(e.name, filepath.Ext(e.name))
	name := fmt.Sprintf("%s-%d.bak", base, time.Now().UnixNano())
	_ = safety.WriteFileAtomic(filepath.Join(e.backupDir, name), old)
	entries, _ := os.ReadDir(e.backupDir)
	var baks []string
	for _, ent := range entries {
		if strings.HasSuffix(ent.Name(), ".bak") {
			baks = append(baks, ent.Name())
		}
	}
	// Newest last by name (nanosecond timestamp prefix); keep the 20 newest.
	for i := 0; len(baks)-i > 20; i++ {
		_ = os.Remove(filepath.Join(e.backupDir, baks[i]))
	}
}

// reload swaps the window to another external file, after a dirty check.
func (e *extDoc) openFile(path string) {
	abs, err := filepath.Abs(path)
	if err != nil || !supportedExternalFile(abs) {
		e.status = "仅支持 .md / .markdown / .xml 文件"
		return
	}
	if e.dirty && e.win != nil {
		res, _ := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:  e.win,
			Type:    mygo.MessageQuestion,
			Title:   i18n.T("ext.unsavedTitle"),
			Message: i18n.T("ext.unsavedMessage"),
			Buttons: []string{i18n.T("ext.unsavedSave"), i18n.T("ext.unsavedDiscard"), i18n.T("ext.cancel")},
		})
		switch res.Button {
		case 0:
			if !e.save() {
				return
			}
		case 2:
			return
		}
	}
	next, err := newExtDoc(abs)
	if err != nil {
		e.status = "打开失败: " + err.Error()
		return
	}
	// Copy the plain state over; e.md (markdown.Options carries a sync.Map)
	// and e.win stay with the existing window instead of being copied.
	e.path, e.dir, e.name = next.path, next.dir, next.name
	e.kind, e.content, e.savedContent = next.kind, next.content, next.savedContent
	e.outline, e.pr = next.outline, next.pr
	e.backupDir, e.backupNote = next.backupDir, next.backupNote
	e.recentRoots, e.saveRoot, e.saveName = next.recentRoots, next.saveRoot, next.saveName
	e.dirty, e.preview = false, false
	e.status, e.saveErr = "", ""
	e.saveOpen, e.saveMsg, e.savedLib = false, "", ""
	e.saveDir = ""
	if e.win != nil {
		e.win.SetTitle("Gedit · " + e.name)
	}
}

// pickFile opens the native file chooser for one external document.
func (e *extDoc) pickFile() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: e.win, Title: "打开文件"})
	if err != nil {
		e.status = "选择文件失败: " + err.Error()
		return
	}
	if len(paths) > 0 {
		e.openFile(paths[0])
	}
}

// ---- view -----------------------------------------------------------------

func (e *extDoc) view(c *ui.Context) {
	e.dirty = e.content != e.savedContent
	t := c.Theme()
	root := ui.Column(c).Fill().Background(t.Background)
	if i18n.IsRTL(i18n.Active()) {
		root = root.Direction(ui.RightToLeft)
	}
	root.Children(func() {
		e.topbar(c)
		ui.Row(c).Fill().Children(func() {
			e.sidebar(c)
			e.body(c)
		})
	})
	if e.saveOpen {
		e.saveOverlay(c)
	}
}

func (e *extDoc) topbar(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Height(48).PaddingX(16).Gap(10).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, e.name).FontSize(14).Bold().MaxLines(1)
			ui.Text(c, e.dir).FontSize(11).TextColor(t.TextMuted).MaxLines(1)
		})
		if e.saveErr != "" {
			ui.Text(c, e.saveErr).FontSize(11.5).TextColor(t.Danger).MaxWidth(280)
		} else if e.status != "" {
			ui.Text(c, e.status).FontSize(11).TextColor(t.TextMuted).MaxWidth(280)
		}
		if ui.Button(c, i18n.T("ext.openFileTitle")+"…").Clicked() {
			e.pickFile()
		}
		toggle := i18n.T("ext.togglePreview")
		if e.preview {
			toggle = i18n.T("dt.source")
		}
		if ui.Button(c, toggle).Clicked() {
			e.preview = !e.preview
		}
		if ui.Button(c, i18n.T("ext.saveIntoLibrary")).Clicked() {
			e.saveOpen = true
			e.saveMsg = ""
			e.saveErr = ""
		}
		if e.dirty {
			if ui.Button(c, i18n.T("app.btnSave")).Clicked() {
				e.save()
			}
		}
	})
}

func (e *extDoc) sidebar(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Width(240).Background(t.Surface).Padding(14).Gap(12).Children(func() {
		ui.Text(c, i18n.T("ext.outlineTitle")).FontSize(12).Bold()
		if len(e.outline) == 0 {
			ui.Text(c, i18n.T("ext.noTitle")).FontSize(11).TextColor(t.TextMuted)
		} else {
			for _, it := range e.outline {
				ui.Text(c, strings.Repeat("  ", it.Level-1)+it.Text).FontSize(11.5).MaxLines(1)
			}
		}
		ui.Text(c, i18n.T("dp.title")).FontSize(12).Bold()
		e.propRow(c, i18n.T("ext.propTags"), strings.Join(e.pr.Tags, ", "))
		e.propRow(c, i18n.T("ext.propAliases"), strings.Join(e.pr.Aliases, ", "))
		e.propRow(c, i18n.T("ext.propIcon"), e.pr.Icon)
		e.propRow(c, i18n.T("ext.propCover"), e.pr.Cover)
		e.propRow(c, i18n.T("dt.typeDate"), e.pr.Date)
		ui.Text(c, i18n.T("ext.singleFileNote")).FontSize(10.5).TextColor(t.TextMuted)
	})
}

func (e *extDoc) propRow(c *ui.Context, label, value string) {
	t := c.Theme()
	if value == "" {
		value = i18n.T("ext.none")
	}
	ui.Row(c).Gap(6).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).Width(44)
		ui.Text(c, value).FontSize(11).MaxLines(1)
	})
}

func (e *extDoc) body(c *ui.Context) {
	t := c.Theme()
	switch {
	case e.preview && e.kind == library.Markdown:
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Row(c).WidthPercent(100).Justify(ui.Center).Children(func() {
				ui.Column(c).WidthPercent(100).MaxWidth(800).Padding(28, 40).Children(func() {
					markdown.View(c, e.content, &e.md)
				})
			})
		})
	case e.preview && e.kind == library.DocxXML:
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).WidthPercent(100).MaxWidth(900).Padding(28, 40).Children(func() {
				ui.Text(c, e.content).Font("monospace").FontSize(12).LineHeight(1.5).Selectable()
			})
		})
	default:
		ui.TextArea(c, &e.content).FillWidth().Grow(1)
	}
	_ = t
}

// ---- 另存到库内 -------------------------------------------------------------

func (e *extDoc) saveToLibrary() {
	root := strings.TrimSpace(e.saveRoot)
	if root == "" {
		e.saveErr = "请选择或填写库目录"
		return
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		e.saveErr = "库目录无效"
		return
	}
	info, err := os.Stat(absRoot)
	if err != nil || !info.IsDir() {
		e.saveErr = "库目录不存在: " + absRoot
		return
	}
	dir := cleanExternalRel(strings.TrimSpace(e.saveDir))
	name := strings.TrimSpace(e.saveName)
	if name == "" {
		name = strings.TrimSuffix(e.name, filepath.Ext(e.name))
	}
	ext := strings.ToLower(filepath.Ext(name))
	if ext == "" {
		name += strings.ToLower(filepath.Ext(e.name))
	}
	rel := filepath.ToSlash(filepath.Join(dir, name))
	if dir == "" {
		rel = name
	}
	if rel == "" || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		e.saveErr = "目标路径非法"
		return
	}
	target := filepath.Join(absRoot, filepath.FromSlash(rel))
	if _, err := os.Lstat(target); err == nil {
		res, _ := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:  e.win,
			Type:    mygo.MessageQuestion,
			Title:   i18n.T("ext.overwriteTitle"),
			Message: i18n.T("ext.overwriteMessage", map[string]any{"Rel": rel}),
			Buttons: []string{i18n.T("ext.overwrite"), i18n.T("ext.cancel")},
		})
		if res.Button != 0 {
			return
		}
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		e.saveErr = "创建目录失败: " + err.Error()
		return
	}
	if err := safety.WriteFileAtomic(target, []byte(e.content)); err != nil {
		e.saveErr = "写入失败: " + err.Error()
		return
	}
	e.saveMsg = "已保存到 " + rel
	e.saveErr = ""
	e.savedLib = absRoot
	e.saveOpen = false
}

func cleanExternalRel(rel string) string {
	rel = filepath.ToSlash(filepath.Clean(strings.TrimSpace(rel)))
	if rel == "." || rel == ".." {
		return ""
	}
	return strings.TrimPrefix(rel, "./")
}

// launchLibrary starts a fresh Gedit process on the chosen library and closes
// this single-file window. It is a best-effort handoff: a failure leaves the
// current window open with its saved target path in the message.
func (e *extDoc) launchLibrary() {
	if e.savedLib == "" {
		return
	}
	exe, err := os.Executable()
	if err != nil || exe == "" {
		e.saveMsg = "无法重新启动: " + e.savedLib
		return
	}
	cmd := exec.Command(exe, e.savedLib)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		e.saveMsg = "启动库窗口失败: " + err.Error()
		return
	}
	mygo.App.Quit()
}

func (e *extDoc) saveOverlay(c *ui.Context) {
	t := c.Theme()
	ui.Overlay(c, func() {
		backdrop := ui.Row(c).Absolute().Left(0).Top(0).WidthPercent(100).HeightPercent(100).
			Background(ui.RGBA(0, 0, 0, 0.4))
		if backdrop.Clicked() {
			e.saveOpen = false
		}
		ui.Row(c).Absolute().Left(0).Top(0).WidthPercent(100).HeightPercent(100).
			Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Column(c).WidthPercent(90).MaxWidth(520).Gap(10).Padding(20).Radius(12).
				Background(t.Surface).Children(func() {
				ui.Row(c).WidthPercent(100).Justify(ui.SpaceBetween).Children(func() {
					ui.Text(c, i18n.T("ext.savePanelTitle")).FontSize(15).Bold()
					ui.Text(c, i18n.T("ext.savePanelHint")).FontSize(11).TextColor(t.TextMuted)
				})
				ui.Text(c, i18n.T("ext.libDir")).FontSize(11).TextColor(t.TextMuted)
				ui.Row(c).Gap(8).Children(func() {
					ui.TextArea(c, &e.saveRoot).FillWidth().Height(36)
					if ui.Button(c, i18n.T("ext.chooseLib")).Clicked() {
						if paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: e.win, Directory: true, Title: "选择库目录"}); err == nil && len(paths) > 0 {
							e.saveRoot = paths[0]
						}
					}
				})
				ui.Text(c, i18n.T("ext.targetSubdir")).FontSize(11).TextColor(t.TextMuted)
				ui.TextArea(c, &e.saveDir).FillWidth().Height(32)
				ui.Text(c, i18n.T("ext.fileName")).FontSize(11).TextColor(t.TextMuted)
				ui.TextArea(c, &e.saveName).FillWidth().Height(32)
				if e.saveErr != "" {
					ui.Text(c, e.saveErr).FontSize(11.5).TextColor(t.Danger)
				}
				if e.saveMsg != "" {
					ui.Text(c, e.saveMsg).FontSize(11).TextColor(t.TextMuted)
				}
				ui.Row(c).WidthPercent(100).Justify(ui.End).Gap(8).Children(func() {
					if ui.Button(c, i18n.T("ext.cancel")).Clicked() {
						e.saveOpen = false
					}
					if e.savedLib == "" {
						if ui.Button(c, i18n.T("ext.saveInto")).Clicked() {
							e.saveToLibrary()
						}
					} else {
						if ui.Button(c, i18n.T("ext.openInLib")).Clicked() {
							e.launchLibrary()
						}
					}
				})
			})
		})
	})
}
