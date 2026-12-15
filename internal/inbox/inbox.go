// Package inbox appends quick notes to the library's inbox file. A note is
// one bullet line with a local time prefix; the file is created with a
// heading when missing, and every write goes through a temp file and rename
// so a crash never leaves a half-written inbox.
package inbox

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/safety"
)

// FileName is the inbox file at the library root.
const FileName = "收件箱.md"

// timeLayout is the prefix every note line carries: "- YYYY-MM-DD HH:MM ".
const timeLayout = "2006-01-02 15:04"

// path resolves the inbox file under root.
func Path(root string) string {
	return filepath.Join(root, FileName)
}

// Append adds one note to <root>/收件箱.md. Blank text is ignored without
// touching the file. The note keeps one line: any newline inside the text is
// replaced by a space. Existing content is preserved, and the write is
// atomic. It returns the inbox file path.
func Append(root, text string, now time.Time) (string, error) {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\n", " "))
	if text == "" {
		return Path(root), nil
	}
	path := Path(root)

	var existing []byte
	if b, err := os.ReadFile(path); err == nil {
		existing = b
	} else if !os.IsNotExist(err) {
		return "", err
	}

	var sb strings.Builder
	if len(existing) == 0 {
		sb.WriteString("# 收件箱\n\n")
	} else {
		sb.Write(existing)
		if existing[len(existing)-1] != '\n' {
			sb.WriteByte('\n')
		}
	}
	sb.WriteString("- " + now.Format(timeLayout) + " " + text + "\n")

	if err := safety.WriteFileAtomic(path, []byte(sb.String())); err != nil {
		return "", err
	}
	return path, nil
}
