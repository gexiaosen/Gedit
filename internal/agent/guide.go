package agent

import (
	"bytes"
	_ "embed"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/gexiaosen/gedit/internal/safety"
)

// DefaultGuideRel is where ImportGuide places the built-in start guide when
// the caller does not name another relative path.
const DefaultGuideRel = "开始指南.md"

//go:embed guide.md
var guideEmbed []byte

// ImportGuide writes the built-in start guide into the library at rel. An
// existing document is left untouched unless overwrite is true. It returns
// the relative path written (or already present), whether it was created by
// this call, and any error. The write goes through the atomic writer; no
// version snapshot is taken for a brand-new guide document. Both the GUI
// onboarding entry and the `gedit guide import` CLI command call this
// function, so they share the same embedded bytes and idempotency rule.
func ImportGuide(root, rel string, overwrite bool) (string, bool, error) {
	rel = strings.TrimSpace(rel)
	if rel == "" {
		rel = DefaultGuideRel
	}
	rel = filepath.ToSlash(strings.TrimPrefix(rel, "./"))
	if rel == "" || filepath.IsAbs(rel) || strings.Contains(rel, "..") {
		return "", false, errors.New("agent: 指南路径越出库根目录: " + rel)
	}
	if ext := filepath.Ext(rel); ext == "" {
		rel += ".md"
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	_, statErr := os.Stat(abs)
	exists := statErr == nil
	if exists && !overwrite {
		return rel, false, nil
	} else if statErr != nil && !os.IsNotExist(statErr) {
		return "", false, statErr
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", false, err
	}
	body := bytes.TrimSpace(guideEmbed)
	body = append(body, '\n')
	if err := safety.WriteFileAtomic(abs, body); err != nil {
		return "", false, err
	}
	return rel, !exists || overwrite, nil
}
