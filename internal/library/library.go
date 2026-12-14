// Package library scans a Quiet folder and lists the documents Gedit
// can open.
package library

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/eason/gedit/internal/props"
)

// Kind is what a file in the library is.
type Kind int

const (
	Markdown Kind = iota
	DocxXML
	DataTable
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
		f := File{
			Path:    path,
			Rel:     rel,
			Name:    d.Name(),
			Title:   strings.TrimSuffix(d.Name(), filepath.Ext(d.Name())),
			Ext:     ext,
			Kind:    kind,
			Size:    fi.Size(),
			ModTime: fi.ModTime(),
		}
		if kind == Markdown {
			if data, err := os.ReadFile(path); err == nil {
				f.Aliases = props.Parse(string(data)).Aliases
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
	default:
		return "暂不支持"
	}
}
