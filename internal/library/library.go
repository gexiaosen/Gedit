// Package library scans a Quiet folder and lists the documents Gedit
// can open.
package library

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/htmltext"
	"github.com/gexiaosen/gedit/internal/props"
)

// Kind is what a file in the library is.
type Kind int

const (
	Markdown Kind = iota
	DocxXML
	DataTable
	HTML
	Unsupported
)

// File is one document found in the library.
type File struct {
	Path    string
	Rel     string
	Name    string
	Title   string
	Ext     string
	Kind    Kind
	Size    int64
	ModTime time.Time
	// Aliases are the front matter aliases of the document, used when
	// matching [[wiki links]] against the page alongside its title.
	Aliases []string
	// Tags are the front matter tags of the document, shown in search rows
	// and matched by the tag filter.
	Tags []string
}

// Folder is one real directory under the library root, in the order the
// sidebar draws it.
type Folder struct {
	Path  string
	Rel   string
	Name  string
	Depth int
}

// Result is a scan of one root.
type Result struct {
	Root    string
	Files   []File
	Folders []Folder
}

// Scan lists the documents under root, recursively. It skips hidden
// directories, .assets, and build or dependency directories, as Quiet's
// own scanner does. The files are sorted by their path relative to root.
func Scan(root string) (Result, error) {
	root = filepath.Clean(root)
	info, err := os.Stat(root)
	if err != nil {
		return Result{}, err
	}
	if !info.IsDir() {
		return Result{}, errors.New("not a directory: " + root)
	}

	res := Result{Root: root}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if path == root {
				return nil
			}
			name := d.Name()
			if strings.HasPrefix(name, ".") || skipDir(name) {
				return filepath.SkipDir
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return nil
			}
			rel = filepath.ToSlash(rel)
			res.Folders = append(res.Folders, Folder{
				Path:  path,
				Rel:   rel,
				Name:  name,
				Depth: strings.Count(rel, "/") + 1,
			})
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		kind, ok := kindOf(ext)
		if !ok {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		stem := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
		f := File{
			Path:    path,
			Rel:     rel,
			Name:    d.Name(),
			Title:   stem,
			Ext:     ext,
			Kind:    kind,
			Size:    fi.Size(),
			ModTime: fi.ModTime(),
		}
		// Titles and aliases are read from the file head only: a backlink
		// match never needs the whole body, and a 4 KB cap keeps scanning a
		// large library fast.
		if head, err := readHead(path, headTitleLimit); err == nil {
			src := string(head)
			switch kind {
			case Markdown:
				pr := props.Parse(src)
				f.Aliases = pr.Aliases
				f.Tags = pr.Tags
				f.Title = firstNonEmptyTitle(pr.Title, markdownH1(src), stem)
			case DocxXML:
				f.Title = firstNonEmptyTitle(xmlDocTitle(src), stem)
			case HTML:
				f.Title = firstNonEmptyTitle(htmltext.Title(src), stem)
			}
		}
		res.Files = append(res.Files, f)
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	sort.SliceStable(res.Files, func(i, j int) bool {
		return strings.ToLower(res.Files[i].Rel) < strings.ToLower(res.Files[j].Rel)
	})
	sort.SliceStable(res.Folders, func(i, j int) bool {
		return strings.ToLower(res.Folders[i].Rel) < strings.ToLower(res.Folders[j].Rel)
	})
	return res, nil
}

func kindOf(ext string) (Kind, bool) {
	switch ext {
	case ".md", ".markdown":
		return Markdown, true
	case ".xml":
		return DocxXML, true
	case ".csv":
		return DataTable, true
	case ".html", ".htm":
		return HTML, true
	case ".excalidraw":
		return Unsupported, true
	default:
		return 0, false
	}
}

func skipDir(name string) bool {
	switch name {
	case ".assets", ".git", "node_modules", "vendor", "dist", "build", "target":
		return true
	default:
		return false
	}
}

// headTitleLimit caps the bytes scanned for a document title and aliases.
// Front matter and the first heading live at the head of the file; reading
// more would only slow a library scan for no matching benefit.
const headTitleLimit = 4 << 10

// readHead reads up to limit bytes from path. A short file is not an error.
func readHead(path string, limit int) ([]byte, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	buf := make([]byte, limit)
	n, err := io.ReadFull(fh, buf)
	if err == io.ErrUnexpectedEOF || err == io.EOF {
		err = nil
	}
	return buf[:n], err
}

func firstNonEmptyTitle(candidates ...string) string {
	for _, c := range candidates {
		if s := strings.TrimSpace(c); s != "" {
			return s
		}
	}
	return ""
}

var h1Re = regexp.MustCompile(`^#\s+(.+?)\s*#*\s*$`)

// markdownH1 returns the first level-one heading in src, skipping the front
// matter block and fenced code blocks. An empty string means no H1 was found.
func markdownH1(src string) string {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	start := 0
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		for i := 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "---" {
				start = i + 1
				break
			}
		}
	}
	inFence := false
	for i := start; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if m := h1Re.FindStringSubmatch(t); m != nil {
			return strings.TrimSpace(m[1])
		}
	}
	return ""
}

var xmlTitleRe = regexp.MustCompile(`(?s)<title[^>]*>(.*?)</title>`)

// xmlDocTitle returns the text of the first DocxXML <title> element, or an
// empty string when the head carries none.
func xmlDocTitle(src string) string {
	m := xmlTitleRe.FindStringSubmatch(src)
	if m == nil {
		return ""
	}
	return strings.TrimSpace(unescapeXML(m[1]))
}

func unescapeXML(s string) string {
	return strings.NewReplacer(
		"&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'", "&apos;", "'", "&amp;", "&",
	).Replace(s)
}

// Match reports whether a file's relative path or title contains query,
// ignoring case.
func Match(f File, query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	return strings.Contains(strings.ToLower(f.Rel), q) || strings.Contains(strings.ToLower(f.Title), q)
}

// Filter returns the files whose relative path or title contains query,
// ignoring case. An empty query returns all files.
func Filter(files []File, query string) []File {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return files
	}
	out := make([]File, 0, len(files))
	for _, f := range files {
		if Match(f, q) {
			out = append(out, f)
		}
	}
	return out
}

// KindName is the label shown in the sidebar.
func (k Kind) String() string {
	switch k {
	case Markdown:
		return "Markdown"
	case DocxXML:
		return "DocxXML"
	case DataTable:
		return "数据表"
	case HTML:
		return "HTML 只读"
	default:
		return "暂不支持"
	}
}
