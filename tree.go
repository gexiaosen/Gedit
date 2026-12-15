package main

import (
	"path"
	"sort"
	"strings"

	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/library"
)

// treeNode is one real folder or one supported file in the library. The
// sidebar draws the folders and files exactly where they sit on disk.
type treeNode struct {
	name    string
	rel     string
	path    string
	dir     bool
	open    bool
	file    library.File
	folders []*treeNode
	files   []*treeNode
}

// treeRow is one visible line of the sidebar: a folder, a document, or a
// section header row. A header row has no node; pinned marks a document row
// shown in the top pinned group.
type treeRow struct {
	node   *treeNode
	depth  int
	header string
	pinned bool
}

func (r treeRow) key() string {
	if r.header != "" {
		return "h:" + r.header
	}
	if r.node.dir {
		return "d:" + r.node.rel
	}
	return "f:" + r.node.file.Path
}

func (r treeRow) title() string {
	if r.header != "" {
		return r.header
	}
	if r.node.dir {
		return r.node.name
	}
	return r.node.file.Title
}

func parentRel(rel string) string {
	p := path.Dir(rel)
	if p == "." || p == "/" {
		return ""
	}
	return p
}

func buildTree(res library.Result) []*treeNode {
	root := &treeNode{dir: true}
	byRel := map[string]*treeNode{"": root}
	for _, f := range res.Folders {
		n := &treeNode{name: f.Name, rel: f.Rel, path: f.Path, dir: true}
		byRel[f.Rel] = n
		p := byRel[parentRel(f.Rel)]
		if p == nil {
			p = root
		}
		p.folders = append(p.folders, n)
	}
	for _, f := range res.Files {
		n := &treeNode{name: f.Title, rel: f.Rel, path: f.Path, file: f}
		p := byRel[parentRel(f.Rel)]
		if p == nil {
			p = root
		}
		p.files = append(p.files, n)
	}
	sortTree(root)
	return append(root.folders, root.files...)
}

func sortTree(n *treeNode) {
	sort.SliceStable(n.folders, func(i, j int) bool {
		return strings.ToLower(n.folders[i].name) < strings.ToLower(n.folders[j].name)
	})
	sort.SliceStable(n.files, func(i, j int) bool {
		a, b := n.files[i].file, n.files[j].file
		if strings.ToLower(a.Title) != strings.ToLower(b.Title) {
			return strings.ToLower(a.Title) < strings.ToLower(b.Title)
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	for _, c := range n.folders {
		sortTree(c)
	}
}

// folderHasMatch says whether a folder still has a document under it
// when the sidebar is filtering.
func folderHasMatch(n *treeNode, query string) bool {
	if query == "" {
		return true
	}
	for _, f := range n.files {
		if library.Match(f.file, query) {
			return true
		}
	}
	for _, c := range n.folders {
		if folderHasMatch(c, query) {
			return true
		}
	}
	return false
}

func (a *app) rebuildRows() {
	query := strings.TrimSpace(a.query)
	a.rows = nil
	a.fileCount = 0
	for _, f := range a.lib.Files {
		if library.Match(f, query) {
			a.fileCount++
		}
	}
	// Pinned notes form their own group at the top, only outside a search:
	// while filtering, the results stay a flat list. Pinned documents are
	// hidden from the normal tree to avoid showing them twice.
	grouped := query == ""
	pinned := map[string]bool{}
	if grouped {
		for _, f := range a.pinnedFiles(query) {
			pinned[f.Rel] = true
			n := &treeNode{name: f.Title, rel: f.Rel, path: f.Path, file: f}
			a.rows = append(a.rows, treeRow{node: n, depth: 0, pinned: true})
		}
		if len(pinned) > 0 {
			a.rows = append([]treeRow{{header: i18n.T("tree.pinHeader")}}, a.rows...)
		}
	}
	// While the current document's child pages are expanded, their regular
	// filesystem rows are hidden so each document appears once under the
	// parent node instead of twice in the list.
	hiddenChildren := map[string]bool{}
	if grouped && a.hasChildDoc(a.openPath) && a.docExpanded[a.openPath] {
		for _, cf := range a.childFiles() {
			hiddenChildren[cf.Path] = true
		}
	}
	var walk func(*treeNode, int)
	walk = func(n *treeNode, depth int) {
		if n.dir {
			if !folderHasMatch(n, query) {
				return
			}
		} else if query != "" && !library.Match(n.file, query) {
			return
		} else if grouped && pinned[n.file.Rel] {
			return
		} else if hiddenChildren[n.file.Path] {
			return
		}
		a.rows = append(a.rows, treeRow{node: n, depth: depth})
		if !n.dir {
			// Lazy child-page rows: only the current document can have child
			// pages, and only after the user expands its chevron. The child
			// list is the already computed backlink set, so this reads no
			// extra files from disk.
			if query == "" && a.hasChildDoc(n.file.Path) && a.docExpanded[n.file.Path] {
				for _, cf := range a.childFiles() {
					cn := &treeNode{name: cf.Title, rel: cf.Rel, path: cf.Path, file: cf}
					a.rows = append(a.rows, treeRow{node: cn, depth: depth + 1})
				}
			}
			return
		}
		// A filter opens every branch that still has a match, so the result
		// is visible without expanding folders by hand.
		if !a.expanded[n.rel] && query == "" {
			return
		}
		for _, c := range n.folders {
			walk(c, depth+1)
		}
		for _, c := range n.files {
			walk(c, depth+1)
		}
	}
	for _, n := range a.tree {
		walk(n, 0)
	}
	if a.selected >= len(a.rows) {
		a.selected = a.firstFileRow()
	}
}

func (a *app) firstFileRow() int {
	for i, r := range a.rows {
		if r.header != "" {
			continue
		}
		if !r.node.dir {
			return i
		}
	}
	return -1
}

func (a *app) rowForPath(p string) int {
	for i, r := range a.rows {
		if r.header != "" {
			continue
		}
		if !r.node.dir && r.node.file.Path == p {
			return i
		}
	}
	return -1
}

func (a *app) rowForFolder(rel string) int {
	for i, r := range a.rows {
		if r.node.dir && r.node.rel == rel {
			return i
		}
	}
	return -1
}

func (a *app) revealPath(rel string) {
	if a.expanded == nil {
		a.expanded = map[string]bool{}
	}
	for p := parentRel(rel); p != ""; p = parentRel(p) {
		a.expanded[p] = true
	}
}

func (a *app) toggleFolder(rel string) {
	if a.expanded == nil {
		a.expanded = map[string]bool{}
	}
	a.expanded[rel] = !a.expanded[rel]
	a.rebuildRows()
	a.selected = a.rowForFolder(rel)
}

func (n *treeNode) hasChildren() bool {
	return len(n.folders) > 0 || len(n.files) > 0
}
