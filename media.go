package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/richmeta"
)

// loadRichImages gives the attachments parsed from Markdown an Image, so
// the rich editor and the large-document reader draw them. Relative URLs
// resolve against the document; remote URLs stay text for now.
func (a *app) loadRichImages(doc *richtext.Document, docPath string) {
	if doc == nil || docPath == "" {
		return
	}
	changed := false
	text := doc.Text()
	for _, r := range text.Runs(0, text.Len()) {
		at := r.Attributes.Attachment
		if at == nil || at.URL == "" {
			continue
		}
		if meta := docxml.AttachmentMeta(at); meta != nil && meta.Kind == "source" {
			label := at.Name
			if abs, ok := a.localImagePath(docPath, at.URL); ok {
				if st, err := os.Stat(abs); err == nil {
					label = fmt.Sprintf("%s · %s", at.Name, sizeText(st.Size()))
				}
			}
			sourceChip(at, label)
			changed = true
			continue
		}
		if meta := docxml.AttachmentMeta(at); meta != nil && (meta.Kind == "cite" || meta.Kind == "doc-link") {
			sourceChip(at, "📄 "+at.Name+" · "+at.URL)
			changed = true
			continue
		}
		if meta := docxml.AttachmentMeta(at); meta != nil {
			switch meta.Kind {
			case "countdown":
				sourceChip(at, "⏳ "+at.Name)
				changed = true
				continue
			case "button":
				sourceChip(at, "🔘 "+at.Name)
				changed = true
				continue
			case "time":
				sourceChip(at, "📅 "+at.Name)
				changed = true
				continue
			}
		}
		meta := docxml.AttachmentMeta(at)
		if richmeta.IsRemoteURL(at.URL) {
			if a.remoteBlocked(at, meta) {
				at.Image = nil
				at.Width, at.Height = 0, 0
				a.remotePlaceholder(at)
				changed = true
				continue
			}
			if at.Image == nil && a.loadRemoteImage(at, at.URL) {
				changed = true
			}
			continue
		}
		if at.Image != nil {
			continue
		}
		path, ok := a.localImagePath(docPath, at.URL)
		if !ok {
			continue
		}
		img, ok := a.imageCache[path]
		if !ok {
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			img, err = ui.DecodeImage(data)
			if err != nil {
				continue
			}
			if a.imageCache == nil {
				a.imageCache = map[string]ui.ImageSource{}
			}
			a.imageCache[path] = img
		}
		// Format returns the attachment pointer it was given, so an
		// attachment's own fields are changed in place.
		at.Image = img
		at.Width, at.Height = fitImage(img)
		if at.Name == "" {
			at.Name = i18n.T("app.btnImage")
		}
		changed = true
	}
	if changed {
		doc.SetText(text)
		doc.SetSelection(0, 0)
	}
}

func (a *app) hasRichImages() bool {
	if a.rt == nil {
		return false
	}
	text := a.rt.Text()
	for _, r := range text.Runs(0, text.Len()) {
		if at := r.Attributes.Attachment; at != nil && at.Image != nil {
			return true
		}
	}
	return false
}

// localImagePath resolves an attachment URL to a local file. Absolute
// paths and file:// URLs work; http(s), data: and app: URLs are left for
// a later remote-image loader.
func (a *app) localImagePath(docPath, raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	if strings.HasPrefix(s, "file://") {
		s = strings.TrimPrefix(s, "file://")
	} else if strings.Contains(s, "://") || strings.HasPrefix(s, "data:") {
		return "", false
	}
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	s = filepath.FromSlash(s)
	if filepath.IsAbs(s) {
		return filepath.Clean(s), true
	}
	return filepath.Clean(filepath.Join(filepath.Dir(docPath), s)), true
}

// pasteClipboardImage inserts an image from the clipboard. It reports
// whether it took the paste; a text-only clipboard is left to the editor.
func (a *app) pasteClipboardImage() bool {
	if a.kind != library.Markdown || !a.editing || a.rt == nil {
		return false
	}
	data := mygo.Clipboard.ReadImage()
	if len(data) == 0 {
		return false
	}
	if err := a.insertImageData(data, i18n.T("media.pastedImage")); err != nil {
		a.status = "插入图片失败：" + err.Error()
		return false
	}
	return true
}

// insertImageData copies data into the document's .assets folder and adds
// an attachment as a paragraph of its own at the end. File drops use it
// too.
func (a *app) insertImageData(data []byte, name string) error {
	if a.openPath == "" || a.rt == nil {
		return fmt.Errorf("没有打开的文档")
	}
	img, err := ui.DecodeImage(data)
	if err != nil {
		return fmt.Errorf("无法解码图片：%w", err)
	}
	dir := filepath.Join(filepath.Dir(a.openPath), ".assets")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	ext := ".png"
	if base := strings.ToLower(name); strings.Contains(base, ".") {
		if e := filepath.Ext(base); e != "" && len(e) <= 5 {
			ext = e
		}
	}
	filename := fmt.Sprintf("image-%s%s", time.Now().Format("20060102-150405.000"), ext)
	path := filepath.Join(dir, filename)
	if err := writeBytesFile(path, data); err != nil {
		return err
	}
	rel := ".assets/" + filename
	w, h := fitImage(img)
	at := &richtext.Attachment{Image: img, Width: w, Height: h, Name: name, URL: rel}
	a.appendBlock(func() { a.rt.InsertAttachment(at) })
	a.markDirty()
	a.status = i18n.T("media.imageInserted")
	return nil
}

func (a *app) dropFiles(paths []string) {
	if a.win != nil {
		a.win.Update(func() { a.dropFilesUI(paths) })
		return
	}
	a.dropFilesUI(paths)
}

func (a *app) dropFilesUI(paths []string) {
	// A document dropped from outside the library opens in its own single-file
	// window; anything else falls through to the image attachment flow.
	var docs, images []string
	for _, path := range paths {
		if supportedExternalFile(path) {
			if abs, err := filepath.Abs(path); err == nil && !withinRoot(a.root, abs) {
				docs = append(docs, path)
				continue
			}
		}
		images = append(images, path)
	}
	for _, p := range docs {
		a.openExternalWindow(p)
	}
	paths = images

	if a.kind == library.DocxXML && a.xmlEditing && a.xmlStructured {
		for _, path := range paths {
			a.insertDocxAttachment(path)
		}
		return
	}
	if a.kind != library.Markdown || !a.editing {
		a.status = "切到 Markdown 编辑后再拖入图片"
		return
	}
	for _, path := range paths {
		ext := strings.ToLower(filepath.Ext(path))
		switch ext {
		case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".svg":
		default:
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			a.status = "读取图片失败：" + err.Error()
			continue
		}
		if err := a.insertImageData(data, filepath.Base(path)); err != nil {
			a.status = "插入图片失败：" + err.Error()
		}
	}
}

// insertTable puts a small Markdown table at the caret and marks the
// document dirty. Tab in the last cell adds a row; that is the table's
// basic editing model in the rich editor.
func (a *app) insertTable() {
	if a.kind != library.Markdown || !a.editing || a.rt == nil {
		return
	}
	const table = "| 列 1 | 列 2 | 列 3 |\n| --- | --- | --- |\n|  |  |  |\n|  |  |  |\n"
	a.appendBlock(func() { a.rt.Insert(richtext.ParseMarkdown(table)) })
	a.markDirty()
	a.status = i18n.T("media.tableInserted")
}

// appendBlock puts a pasted image or a new table on a paragraph of its
// own at the end of the note. Inserting it at the caret would split a
// heading or a table the caret happened to be in.
func (a *app) appendBlock(insert func()) {
	text := a.rt.Text()
	n := text.Len()
	a.rt.SetSelection(n, n)
	if n > 0 && !strings.HasSuffix(text.String(), "\n") {
		a.rt.InsertText("\n")
	}
	insert()
	a.rt.InsertText("\n")
}

// fitImage keeps a pasted or loaded image inside the page: at most 640
// wide and 320 high, with its aspect ratio.
func fitImage(img ui.ImageSource) (float32, float32) {
	w, h := ui.ImageSize(img)
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	scale := float32(1)
	if w > 640 {
		scale = 640 / w
	}
	if h*scale > 320 {
		scale = 320 / h
	}
	return w * scale, h * scale
}

// remoteBlocked reports whether a remote attachment must stay a placeholder:
// an explicit per-block override wins, then the session once-load flag, then
// the global RemoteImages preference.
func (a *app) remoteBlocked(at *richtext.Attachment, meta *docxml.BlockMeta) bool {
	if a.remoteOnce != nil && a.remoteOnce[at.URL] {
		return false
	}
	if meta != nil {
		switch meta.Attrs["remote"] {
		case "true":
			return false
		case "false":
			return true
		}
	}
	return !a.prefs.RemoteImages
}

// remotePlaceholder turns a blocked remote attachment into a chip that says
// loading is disabled; the image popover's "load once" action releases it.
func (a *app) remotePlaceholder(at *richtext.Attachment) {
	label := i18n.T("rb.remoteClosed") + " · " + i18n.T("rb.remoteLoadOnce")
	sourceChip(at, label)
	at.Name = label
}

// loadRemoteImage fetches and decodes a remote image once, caching it by URL.
// It reports whether the attachment now carries a decoded image.
func (a *app) loadRemoteImage(at *richtext.Attachment, url string) bool {
	if img, ok := a.imageCache[url]; ok {
		at.Image = img
		at.Width, at.Height = fitImage(img)
		return true
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return false
	}
	img, err := ui.DecodeImage(data)
	if err != nil {
		return false
	}
	if a.imageCache == nil {
		a.imageCache = map[string]ui.ImageSource{}
	}
	a.imageCache[url] = img
	at.Image = img
	at.Width, at.Height = fitImage(img)
	return true
}

func (a *app) attachmentByURL(doc *richtext.Document, url string) *richtext.Attachment {
	if doc == nil {
		return nil
	}
	for _, r := range doc.Text().Runs(0, doc.Text().Len()) {
		if at := r.Attributes.Attachment; at != nil && at.URL == url {
			return at
		}
	}
	return nil
}

// remoteLinkClicked releases one blocked remote image for this session and
// fetches it; the block property popover can still pin "always load".
func (a *app) remoteLinkClicked(url string) {
	doc := a.activeRichDoc()
	at := a.attachmentByURL(doc, url)
	if at == nil {
		return
	}
	if a.remoteOnce == nil {
		a.remoteOnce = map[string]bool{}
	}
	a.remoteOnce[url] = true
	if !a.loadRemoteImage(at, url) {
		a.status = i18n.T("rb.remoteLoadFailed")
		return
	}
	if doc != nil {
		doc.SetText(doc.Text())
		doc.SetSelection(0, 0)
	}
}

// reloadRichImages re-runs attachment image resolution after a preference or
// once-load change, without rebuilding the document.
func (a *app) reloadRichImages() {
	doc := a.activeRichDoc()
	if doc == nil {
		return
	}
	a.loadRichImages(doc, a.openPath)
}

func writeBytesFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
