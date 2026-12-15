// Package docmove resolves the destination of a sidebar drag-and-drop move:
// the target folder, the same-folder rejection, and the conflict-rename rule.
// The resolution is a pure function of the candidate paths and an exists
// callback, so the rules can be tested without touching the disk; Move then
// performs the checked rename.
package docmove

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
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

// ErrConflict reports that the destination already occupies the target name.
// Folder moves reject the clash instead of renaming the folder.
var ErrConflict = errors.New("a file or folder with the same name already exists")

// ErrDescendant reports a folder is being dropped into its own subtree.
var ErrDescendant = errors.New("a folder cannot be moved into its own subtree")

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

// ResolveAcross computes the destination for a document that may live in a
// different library root than the target folder. The source is checked
// against srcRoot and the destination against dstRoot independently, so a
// drop from root A onto a folder in root B resolves without treating the
// source as foreign. A name clash is resolved the same auto-rename rule as
// Resolve; it never overwrites an existing file.
func ResolveAcross(srcRoot, dstRoot, src, dstDir string, exists func(string) bool) (Result, error) {
	srcRoot = filepath.Clean(srcRoot)
	dstRoot = filepath.Clean(dstRoot)
	src = filepath.Clean(src)
	dstDir = filepath.Clean(dstDir)
	if !within(srcRoot, src) || !within(dstRoot, dstDir) {
		return Result{}, ErrOutsideRoot
	}
	if samePath(srcRoot, dstRoot) && dstDir == filepath.Dir(src) {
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

// ResolveFolder checks a folder-to-folder drop before touching the disk. A
// clash with an existing name is rejected outright (folders do not take the
// "note 2" suffix), and dropping a folder into its own subtree is rejected.
// The returned destination is free on disk.
func ResolveFolder(srcRoot, dstRoot, src, dstDir string) (string, error) {
	srcRoot = filepath.Clean(srcRoot)
	dstRoot = filepath.Clean(dstRoot)
	src = filepath.Clean(src)
	dstDir = filepath.Clean(dstDir)
	if !within(srcRoot, src) || !within(dstRoot, dstDir) {
		return "", ErrOutsideRoot
	}
	if dstDir == src {
		return "", ErrSameFolder
	}
	rel, err := filepath.Rel(src, dstDir)
	if err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrDescendant
	}
	dest := filepath.Join(dstDir, filepath.Base(src))
	if _, err := os.Lstat(dest); err == nil {
		return "", ErrConflict
	}
	return dest, nil
}

// MoveCross moves a file to dest, falling back to a verified copy when the
// two paths sit on different filesystems (os.Rename returns EXDEV). The copy
// is written and its size and SHA-256 checked against the source before the
// source is removed, so a half-moved file cannot survive a failure.
func MoveCross(src, dest string) error {
	if _, err := os.Lstat(dest); err == nil {
		return os.ErrExist
	}
	if err := os.Rename(src, dest); err == nil {
		return nil
	}
	if err := copyFileVerified(src, dest); err != nil {
		_ = os.Remove(dest)
		return err
	}
	if err := os.Remove(src); err != nil {
		return err
	}
	return nil
}

// MoveFolderCross moves a directory tree to dest. Like MoveCross it prefers
// an atomic rename and falls back to a verified recursive copy; every copied
// file is size- and hash-checked before the source tree is removed.
func MoveFolderCross(src, dest string) error {
	if _, err := os.Lstat(dest); err == nil {
		return os.ErrExist
	}
	if err := os.Rename(src, dest); err == nil {
		return nil
	}
	if err := copyTreeVerified(src, dest); err != nil {
		_ = os.RemoveAll(dest)
		return err
	}
	if err := os.RemoveAll(src); err != nil {
		return err
	}
	return nil
}

func copyFileVerified(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	out, err := os.CreateTemp(filepath.Dir(dest), ".gedit-move-*")
	if err != nil {
		return err
	}
	tmpName := out.Name()
	defer os.Remove(tmpName)
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(out, hash), in)
	if err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if size != info.Size() {
		return fmt.Errorf("copied size %d != source %d", size, info.Size())
	}
	sum := hex.EncodeToString(hash.Sum(nil))
	back, err := os.Open(tmpName)
	if err != nil {
		return err
	}
	backHash := sha256.New()
	if _, err := io.Copy(backHash, back); err != nil {
		back.Close()
		return err
	}
	back.Close()
	if hex.EncodeToString(backHash.Sum(nil)) != sum {
		return errors.New("copied checksum does not match source")
	}
	return os.Rename(tmpName, dest)
}

func copyTreeVerified(src, dest string) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dest, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFileVerified(p, target)
	})
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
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
