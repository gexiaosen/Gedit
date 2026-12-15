package main

import (
	"path/filepath"

	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/libraryroots"
)

// F02: multiple mounted top-level folders. The active root keeps its scan in
// a.lib/a.tree; every other mounted root is scanned lazily and cached here for
// the sidebar. There is no network or cloud sync behind this: each root is an
// ordinary local directory mounted beside the others.

type rootScan struct {
	res  library.Result
	tree []*treeNode
	err  string
}

// rootOrder is the drag payload used to reorder mounted top-level roots.
type rootOrder struct {
	index int
}

// scanMountedRoot returns the cached scan of a non-active mounted root,
// scanning and caching it on first use. It returns nil for the active root,
// which owns a.lib/a.tree.
func (a *app) scanMountedRoot(path string) *rootScan {
	path = filepath.Clean(path)
	if sameRootPath(path, a.root) {
		return nil
	}
	if a.rootScans == nil {
		a.rootScans = map[string]*rootScan{}
	}
	if s, ok := a.rootScans[path]; ok {
		return s
	}
	s := &rootScan{}
	res, err := library.Scan(path)
	if err != nil {
		s.err = err.Error()
	} else {
		s.res = res
		s.tree = buildTree(res, path)
	}
	a.rootScans[path] = s
	return s
}

// persistRoots writes the mounted-root list atomically to the editor-wide
// config file.
func (a *app) persistRoots() {
	_ = libraryroots.Save(libraryroots.DefaultPath(), a.rootsList)
}

// mountRoot adds an external folder as a top-level root, preserving the order
// of the entries already mounted.
func (a *app) mountRoot(path, name string) {
	a.rootsList = libraryroots.Mount(a.rootsList, path, name)
	a.persistRoots()
	a.rebuildRows()
}

// unmountRoot detaches a folder from the sidebar. The files on disk are not
// touched; only the editor's mount record changes.
func (a *app) unmountRoot(path string) {
	a.rootsList = libraryroots.Unmount(a.rootsList, path)
	delete(a.rootScans, filepath.Clean(path))
	a.persistRoots()
	a.rebuildRows()
}

// renameRoot changes the display label of a mounted root; the path and every
// document under it stay unchanged.
func (a *app) renameRoot(path, name string) {
	a.rootsList = libraryroots.Rename(a.rootsList, path, name)
	a.persistRoots()
	a.rebuildRows()
}

// moveRoot reorders a mounted root in the sidebar and persists the order.
func (a *app) moveRoot(from, to int) {
	a.rootsList = libraryroots.Move(a.rootsList, from, to)
	a.persistRoots()
	a.rebuildRows()
}

// openRow opens the document of a sidebar row. A row from another mounted
// root switches to that root first; the pending relative path is opened once
// the new root finishes booting.
func (a *app) openRow(r treeRow) {
	if r.node == nil || r.node.dir {
		return
	}
	if !sameRootPath(r.rootPath, a.root) {
		a.pendingOpenRel = r.node.file.Rel
		a.switchLibrary(r.rootPath)
		return
	}
	a.open(r.node.file)
}
