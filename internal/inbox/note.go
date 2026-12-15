package inbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/safety"
)

// Placeholders supported by the quick-note file name template:
//
//	{date}   YYYYMMDD
//	{time}   HHMMSS
//	{seq}    zero-padded sequence number for that day, starting at 1
//	{title}  the note title (or the fallback), sanitized for a file name
//
// An empty template keeps the legacy behavior: one bullet appended to the
// shared inbox file.
const (
	PlaceholderDate  = "{date}"
	PlaceholderTime  = "{time}"
	PlaceholderSeq   = "{seq}"
	PlaceholderTitle = "{title}"
)

// ErrBadTemplate means the template produced an empty or traversing file name.
var ErrBadTemplate = errors.New("gedit: invalid quick-note name template")

var unsafeNameChars = regexp.MustCompile(`[\\/:*?"<>|\x00-\x1f]`)

// ResolveName substitutes the placeholders in template and returns a safe
// file name. The returned name never escapes the notes folder: slashes and
// traversal segments are stripped after substitution.
func ResolveName(template string, now time.Time, seq int, title string) (string, error) {
	if template == "" {
		return "", nil
	}
	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" {
		cleanTitle = "note"
	}
	cleanTitle = unsafeNameChars.ReplaceAllString(cleanTitle, "-")
	cleanTitle = strings.Trim(strings.TrimSpace(cleanTitle), ".- ")
	if cleanTitle == "" {
		cleanTitle = "note"
	}
	name := template
	name = strings.ReplaceAll(name, PlaceholderDate, now.Format("20060102"))
	name = strings.ReplaceAll(name, PlaceholderTime, now.Format("150405"))
	name = strings.ReplaceAll(name, PlaceholderSeq, fmt.Sprintf("%04d", seq))
	name = strings.ReplaceAll(name, PlaceholderTitle, cleanTitle)

	name = filepath.ToSlash(filepath.Clean(strings.TrimPrefix(name, "/")))
	if name == "." || name == "" || name == ".." || strings.HasPrefix(name, "../") ||
		strings.ContainsAny(name, `\`) {
		return "", ErrBadTemplate
	}
	if !strings.Contains(name, ".") {
		name += ".md"
	}
	return name, nil
}

// NextSeq counts files already written for the given date stamp in dir, so
// the {seq} placeholder increments within a day. A missing dir counts zero.
func NextSeq(dir, dateStamp string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 1
	}
	n := 0
	for _, e := range entries {
		if e.IsDir() || !strings.Contains(e.Name(), dateStamp) {
			continue
		}
		n++
	}
	return n + 1
}

// WriteNote creates one note file under root/folder/fileName. The folder is
// created on demand; the write goes through a temp file and rename, so a crash
// leaves either no file or a complete one. It returns the library-relative
// path. A collision gets a numeric suffix instead of overwriting a note.
func WriteNote(root, folder, fileName, text string, now time.Time) (string, error) {
	cleanFolder := filepath.ToSlash(filepath.Clean(strings.TrimSpace(folder)))
	if cleanFolder == "." || cleanFolder == "/" {
		cleanFolder = ""
	}
	if filepath.IsAbs(cleanFolder) || cleanFolder == ".." || strings.HasPrefix(cleanFolder, "../") {
		return "", ErrBadTemplate
	}
	dir := filepath.Join(root, filepath.FromSlash(cleanFolder))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	base := strings.TrimSuffix(filepath.Base(fileName), filepath.Ext(fileName))
	ext := filepath.Ext(fileName)
	if ext == "" {
		ext = ".md"
	}
	target := filepath.Join(dir, base+ext)
	for i := 2; ; i++ {
		if _, err := os.Lstat(target); errors.Is(err, os.ErrNotExist) {
			break
		}
		target = filepath.Join(dir, fmt.Sprintf("%s %d%s", base, i, ext))
	}

	body := "- " + now.Format(timeLayout) + " " + strings.TrimSpace(strings.ReplaceAll(text, "\n", " ")) + "\n"
	if err := safety.WriteFileAtomic(target, []byte(body)); err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return filepath.Base(target), nil
	}
	return filepath.ToSlash(rel), nil
}
