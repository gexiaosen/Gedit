// Package fontstore classifies installed and curated font families by CJK
// coverage and downloads bundled-free Chinese fonts into the user font
// directory. No font bytes or third-party Go dependency is bundled: downloads
// use the standard net/http client, and every write goes through the same
// collision-aware rules as the rest of Gedit.
package fontstore

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// MaxDownload caps one font download so a hostile or broken endpoint cannot
// grow memory without bound.
const MaxDownload = 32 << 20 // 32 MiB

// Error kinds classify a download failure so the CLI can give an actionable
// message instead of a raw stack trace.
const (
	ErrKindNetwork    = "network"
	ErrKindPermission = "permission"
	ErrKindValidation = "validation"
	ErrKindUnknown    = "unknown"
)

// Error is a classified download failure.
type Error struct {
	Kind    string
	Message string
}

func (e *Error) Error() string { return e.Kind + ": " + e.Message }

func classifyErr(err error) *Error {
	if e, ok := err.(*Error); ok {
		return e
	}
	if os.IsPermission(err) {
		return &Error{Kind: ErrKindPermission, Message: err.Error()}
	}
	return &Error{Kind: ErrKindUnknown, Message: err.Error()}
}

// Family pairs a family name with its inferred CJK coverage.
type Family struct {
	Name string `json:"name"`
	CJK  bool   `json:"cjk"`
}

// cjkKeywords are lowercased substrings that mark a family as carrying
// Chinese/Japanese/Korean glyphs. Coverage is inferred from the family name;
// a positive match is conservative, a negative match only means "not proven
// by name", not that glyphs are definitely missing.
var cjkKeywords = []string{
	"noto sans cjk", "noto serif cjk", "noto sans sc", "noto serif sc",
	"noto sans tc", "noto serif tc", "noto sans k", "noto serif k",
	"source han", "sourcehan", "pingfang", "hiragino", "yahei",
	"jhenghei", "wenquanyi", "wenquanyi micro hei", "sarasa", "lxgw",
	"songti", "simsun", "simhei", "microsoft yahei", "droid sans fallback",
	"ar pl", "uming", "ukai", "fandol", "noto sans mono cjk",
}

// IsCJK reports whether family looks like a CJK-capable face by name.
func IsCJK(family string) bool {
	l := strings.ToLower(strings.TrimSpace(family))
	if l == "" {
		return false
	}
	for _, k := range cjkKeywords {
		if strings.Contains(l, k) {
			return true
		}
	}
	return false
}

// Classify annotates a family list with the CJK flag, preserving order.
func Classify(names []string) []Family {
	out := make([]Family, 0, len(names))
	for _, n := range names {
		out = append(out, Family{Name: n, CJK: IsCJK(n)})
	}
	return out
}

// Source is one downloadable Chinese font offered by the CLI and settings
// panel. URL is a public font file (OTF/TrueType/WOFF2); tests substitute a
// local httptest URL.
type Source struct {
	Key      string
	Label    string
	FileName string
	URL      string
}

// Sources lists the downloadable fonts in panel order.
var Sources = []Source{
	{
		Key:      "noto-sans-sc",
		Label:    "Noto Sans SC",
		FileName: "NotoSansSC-Regular.otf",
		URL:      "https://github.com/notofonts/noto-cjk/raw/main/Sans/OTF/SimplifiedChinese/NotoSansCJKsc-Regular.otf",
	},
	{
		Key:      "noto-serif-sc",
		Label:    "Noto Serif SC",
		FileName: "NotoSerifSC-Regular.otf",
		URL:      "https://github.com/notofonts/noto-cjk/raw/main/Serif/OTF/SimplifiedChinese/NotoSerifCJKsc-Regular.otf",
	},
}

// Find resolves a CLI key to a downloadable source.
func Find(key string) (Source, bool) {
	for _, s := range Sources {
		if strings.EqualFold(s.Key, key) || strings.EqualFold(s.Label, key) {
			return s, true
		}
	}
	return Source{}, false
}

// DefaultDir resolves the user font directory. GEDIT_FONT_DIR overrides it
// for tests and custom setups; otherwise macOS uses ~/Library/Fonts and
// Linux uses ~/.local/share/fonts/gedit.
func DefaultDir() string {
	if v := strings.TrimSpace(os.Getenv("GEDIT_FONT_DIR")); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Fonts")
	}
	return filepath.Join(home, ".local", "share", "fonts", "gedit")
}

// Result reports what Download did.
type Result struct {
	Family string `json:"family"`
	File   string `json:"file"`
	Status string `json:"status"` // saved | skipped
	Size   int64  `json:"size"`
}

// Downloaded statuses.
const (
	StatusSaved   = "saved"
	StatusSkipped = "skipped"
)

// LooksFont reports whether the leading bytes look like a sfnt font: OTF
// (OTTO), TrueType (0x00010000 or 'true'), OpenType collection ('ttcf') or
// WOFF2/WOFF1.
func LooksFont(header []byte) bool {
	if len(header) < 4 {
		return false
	}
	switch {
	case bytes.Equal(header[:4], []byte("OTTO")):
		return true
	case uint32(header[0])<<24|uint32(header[1])<<16|uint32(header[2])<<8|uint32(header[3]) == 0x00010000:
		return true
	case bytes.Equal(header[:4], []byte("true")),
		bytes.Equal(header[:4], []byte("ttcf")),
		bytes.Equal(header[:4], []byte("wOF2")),
		bytes.Equal(header[:4], []byte("wOF1")):
		return true
	}
	return false
}

// Download fetches src into dir. An already present file is skipped without
// re-downloading. The HTTP status must be 200 and the file header must look
// like a font; failures are classified as network, permission or validation.
// Pass a nil client to use a 30-second default client.
func Download(ctx context.Context, src Source, dir string, client *http.Client) (Result, error) {
	res := Result{Family: src.Label, File: src.FileName}
	if dir == "" {
		dir = DefaultDir()
	}
	dest := filepath.Join(dir, src.FileName)
	if info, err := os.Stat(dest); err == nil && !info.IsDir() {
		res.Status = StatusSkipped
		res.Size = info.Size()
		return res, nil
	}
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.URL, nil)
	if err != nil {
		return res, &Error{Kind: ErrKindNetwork, Message: err.Error()}
	}
	resp, err := client.Do(req)
	if err != nil {
		return res, &Error{Kind: ErrKindNetwork, Message: err.Error()}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return res, &Error{Kind: ErrKindValidation, Message: fmt.Sprintf("unexpected HTTP %d", resp.StatusCode)}
	}

	body := io.LimitReader(resp.Body, MaxDownload)
	data, err := io.ReadAll(body)
	if err != nil {
		return res, &Error{Kind: ErrKindNetwork, Message: err.Error()}
	}
	if !LooksFont(data) {
		return res, &Error{Kind: ErrKindValidation, Message: "file header is not an OTF/TrueType/WOFF2 font"}
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return res, classifyErr(err)
	}
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		return res, classifyErr(err)
	}
	res.Status = StatusSaved
	res.Size = int64(len(data))
	return res, nil
}
