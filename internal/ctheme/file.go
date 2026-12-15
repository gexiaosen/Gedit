package ctheme

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Metadata is the theme identity read from the file's comment header. An
// empty DisplayName falls back to the file base name in the UI.
type Metadata struct {
	Name    string
	Author  string
	Version string
}

// FileTheme is one installed theme: the light theme, an optional dark
// variant (from a `[data-theme="dark"]` block or a separate name.dark.css
// file), and the metadata the settings panel lists.
type FileTheme struct {
	Base     string
	Meta     Metadata
	Light    *Theme
	Dark     *Theme
	DarkFile bool
}

// Theme returns the overlay for the active appearance: the dark variant when
// dark is true and one exists, otherwise the light theme.
func (f *FileTheme) Theme(dark bool) *Theme {
	if dark && f.Dark != nil {
		return f.Dark
	}
	return f.Light
}

// FileInfo is one listed theme for the settings panel.
type FileInfo struct {
	Base        string
	DisplayName string
	Author      string
	Version     string
	DarkFile    bool
}

var (
	darkBlockRe   = regexp.MustCompile(`(?is)\[data-theme\s*=\s*['"]dark['"]\]\s*\{(.*?)\}`)
	lineCommentRe = regexp.MustCompile(`(?m)^\s*//(.*)$`)
	blockRe       = regexp.MustCompile(`(?s)/\*(.*?)\*/`)
	headerKeyRe   = regexp.MustCompile(`(?i)^\s*[#*\-]?\s*(name|author|version)\s*:\s*(.*)$`)
)

// ParseFile parses one theme body together with its comment header and any
// inline dark-variable block.
func ParseFile(base, body string) *FileTheme {
	meta := parseHeader(body)
	lightBody, darkBody := splitDarkBlock(body)
	light := Parse(lightBody)
	var dark *Theme
	if strings.TrimSpace(darkBody) != "" {
		d := Parse(darkBody)
		dark = d
	}
	return &FileTheme{Base: base, Meta: meta, Light: light, Dark: dark}
}

// parseHeader reads Name / Author / Version from the theme file's comments.
// Keys are case-insensitive; leading comment markers are stripped.
func parseHeader(body string) Metadata {
	var meta Metadata
	seen := map[string]bool{}
	consume := func(text string) {
		for _, line := range strings.Split(text, "\n") {
			m := headerKeyRe.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			key := strings.ToLower(strings.TrimSpace(m[1]))
			value := strings.TrimSpace(strings.Trim(m[2], "\"' "))
			if value == "" || seen[key] {
				continue
			}
			seen[key] = true
			switch key {
			case "name":
				meta.Name = value
			case "author":
				meta.Author = value
			case "version":
				meta.Version = value
			}
		}
	}
	for _, m := range blockRe.FindAllStringSubmatch(body, -1) {
		consume(m[1])
	}
	for _, m := range lineCommentRe.FindAllStringSubmatch(body, -1) {
		consume(m[1])
	}
	return meta
}

// splitDarkBlock pulls every `[data-theme="dark"] { ... }` declaration block
// out of body, returning the light body and the concatenated dark declarations.
func splitDarkBlock(body string) (light, dark string) {
	var darkBuf strings.Builder
	light = darkBlockRe.ReplaceAllStringFunc(body, func(block string) string {
		inner := darkBlockRe.FindStringSubmatch(block)
		if len(inner) > 1 {
			darkBuf.WriteString(inner[1])
			darkBuf.WriteByte('\n')
		}
		return ""
	})
	return light, darkBuf.String()
}

// darkFileName returns the paired dark-variant file for a base name.
func darkFileName(base string) string { return base + ".dark.css" }

// LoadFile reads a theme by base name: base.css plus the optional
// name.dark.css variant. A missing base file returns ErrNotFound; a missing
// dark file is simply no dark variant.
func LoadFile(dir, name string) (*FileTheme, error) {
	clean, err := sanitizeName(name)
	if err != nil {
		return nil, err
	}
	basePath := filepath.Join(dir, clean+".css")
	data, err := os.ReadFile(basePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	ft := ParseFile(clean, string(data))

	darkPath := filepath.Join(dir, darkFileName(clean))
	if darkData, err := os.ReadFile(darkPath); err == nil {
		df := ParseFile(clean, string(darkData))
		if df.Dark != nil {
			ft.Dark = df.Dark
		} else if df.Light != nil {
			// A whole dark file carries dark variables on its own root.
			ft.Dark = df.Light
		}
		ft.DarkFile = true
	}
	return ft, nil
}

// ListFiles returns every installed theme with its metadata, sorted
// case-insensitively by display name. The separate name.dark.css files are
// listed as the variant of their base, not as themes of their own.
func ListFiles(dir string) ([]FileInfo, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var bases []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(strings.ToLower(name), ".css") {
			continue
		}
		base := strings.TrimSuffix(name, ".css")
		if strings.HasSuffix(base, ".dark") {
			continue
		}
		bases = append(bases, base)
	}
	sort.Strings(bases)
	out := make([]FileInfo, 0, len(bases))
	for _, base := range bases {
		info := FileInfo{Base: base, DisplayName: base}
		if data, err := os.ReadFile(filepath.Join(dir, base+".css")); err == nil {
			meta := parseHeader(string(data))
			if meta.Name != "" {
				info.DisplayName = meta.Name
			}
			info.Author = meta.Author
			info.Version = meta.Version
		}
		if _, err := os.Stat(filepath.Join(dir, darkFileName(base))); err == nil {
			info.DarkFile = true
		}
		out = append(out, info)
	}
	return out, nil
}

// Delete removes a theme's base file and its dark variant. A base name that
// escapes the directory is rejected; deleting a missing file is not an error.
// It reports how many files were removed.
func Delete(dir, name string) (int, error) {
	clean, err := sanitizeName(name)
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, f := range []string{clean + ".css", darkFileName(clean)} {
		path := filepath.Join(dir, f)
		if err := os.Remove(path); err == nil {
			removed++
		} else if !os.IsNotExist(err) {
			return removed, err
		}
	}
	return removed, nil
}
