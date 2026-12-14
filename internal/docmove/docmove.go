// Package docmove resolves the destination of a sidebar drag-and-drop move:
// the target folder, the same-folder rejection, and the conflict-rename rule.
// The resolution is a pure function of the candidate paths and an exists
// callback, so the rules can be tested without touching the disk; Move then
// performs the checked rename.
package docmove

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrSameFolder reports that the document is already inside the destination
// folder: dropping it there is a no-op, not a move.
var ErrSameFolder = errors.New("document is already in the destination folder")

// ErrOutsideRoot reports that either the source or the destination escapes
// the library root; the sidebar never moves a note outside its library.
var ErrOutsideRoot = errors.New("path is outside the library root")

// Result describes where Resolve decided to put the document.
type Result struct {
	// Dest is the absolute destination path after conflict renaming.
	Dest string
	// Renamed reports whether the document kept its name (false) or took a
	// conflict-renamed name like "note 2.md" (true).
	Renamed bool
}

// Resolve computes the destination for moving src into dstDir inside root.
// exists reports whether a candidate destination already occupies the
// directory. A name clash is resolved by renaming the moved document; it
// never overwrites an existing file. The caller passes real paths; the
// relative-path checks against root keep a dropped note inside the library.
func Resolve(root, src, dstDir string, exists func(string) bool) (Result, error) {
	root = filepath.Clean(root)
	src = filepath.Clean(src)
	dstDir = filepath.Clean(dstDir)
	if !within(root, src) || !within(root, dstDir) {
		return Result{}, ErrOutsideRoot
	}
	if dstDir == filepath.Dir(src) {
		return Result{}, ErrSameFolder
	}
	name := filepath.Base(src)
	base := strings.TrimSuffix(name, filepath.Ext(name))
	ext := filepath.Ext(name)
	dest := filepath.Join(dstDir, name)
	if !exists(dest) {
		return Result{Dest: dest, Renamed: false}, nil
	}
	for i := 2; ; i++ {
		candidate := filepath.Join(dstDir, fmt.Sprintf("%s %d%s", base, i, ext))
		if !exists(candidate) {
			return Result{Dest: candidate, Renamed: true}, nil
		}
	}
}

// Move renames src to dest on disk. Resolve has already picked a free
// destination, so Move refuses if that destination somehow now exists, and
// never overwrites.
func Move(src, dest string) error {
	if _, err := os.Lstat(dest); err == nil {
		return os.ErrExist
	}
	return os.Rename(src, dest)
}

// within reports whether p sits inside root (or equals root). A relative
// path that escapes with ".." is rejected.
func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	rel = filepath.ToSlash(rel)
	return rel != ".." && !strings.HasPrefix(rel, "../")
}
