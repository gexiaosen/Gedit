// Package importer brings a folder of Markdown notes from another app
// (Obsidian, Typora, Logseq, or a generic Markdown directory) into a Gedit
// library. Document text, [[wikilinks]] and front matter are copied byte for
// byte; attachments land under .assets; collisions are renamed instead of
// overwriting anything already in the library.
package importer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Source identifies the note app a folder came from. It drives which config
// directories are skipped; document and attachment copying is the same for
// all of them.
type Source int

const (
	SourceGeneric Source = iota
	SourceObsidian
	SourceTypora
	SourceLogseq
	SourceIWriter
)

// Report counts and lists what an Import copied and what it left behind.
// Paths are destination-relative for Imported and Attachments, source-relative
// for Skipped.
type Report struct {
	Imported    []string
	Skipped     []string
	Attachments []string
}

// Detect recognizes a vault from the marker directories other apps keep.
// A folder without a marker is a generic Markdown directory.
func Detect(root string) Source {
	switch {
	case dirExists(filepath.Join(root, ".obsidian")):
		return SourceObsidian
	case dirExists(filepath.Join(root, "logseq")):
		return SourceLogseq
	case hasPlainTxtNotes(root):
		return SourceIWriter
	default:
		return SourceGeneric
	}
}

// hasPlainTxtNotes reports whether the folder keeps plain-prose notes as .txt
// files (iA Writer libraries do), skipping app-config and hidden directories.
func hasPlainTxtNotes(root string) bool {
	found := false
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		parts := strings.Split(filepath.ToSlash(rel), "/")
		if len(parts) > 1 && isConfigDir(parts[0]) {
			return filepath.SkipDir
		}
		if d.IsDir() || isJunkFile(d.Name()) {
			return nil
		}
		if strings.EqualFold(filepath.Ext(d.Name()), ".txt") {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// Import copies the Markdown documents and attachments under srcRoot into
// dstRoot, preserving the relative directory layout. Hidden and app-config
// directories are recorded in Skipped and not copied. Existing destination
// files are never overwritten: a collision is renamed "name 2.ext", "name
// 3.ext", and so on.
func Import(srcRoot, dstRoot string, kind Source) (Report, error) {
	var rep Report
	srcRoot = filepath.Clean(srcRoot)
	dstRoot = filepath.Clean(dstRoot)

	info, err := os.Stat(srcRoot)
	if err != nil {
		return rep, err
	}
	if !info.IsDir() {
		return rep, fmt.Errorf("import: %s is not a directory", srcRoot)
	}
	if err := os.MkdirAll(dstRoot, 0o755); err != nil {
		return rep, err
	}

	err = filepath.WalkDir(srcRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcRoot, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		parts := strings.Split(rel, "/")
		if isConfigDir(parts[0]) {
			if d.IsDir() {
				rep.Skipped = append(rep.Skipped, rel)
				return filepath.SkipDir
			}
			rep.Skipped = append(rep.Skipped, rel)
			return nil
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if isJunkFile(name) {
			rep.Skipped = append(rep.Skipped, rel)
			return nil
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		ext := strings.ToLower(filepath.Ext(name))
		doc := false
		switch ext {
		case ".md", ".markdown":
			doc = true
		case ".txt":
			doc = kind == SourceIWriter
		}
		switch {
		case doc:
			destRel := rel
			if ext == ".markdown" || ext == ".txt" {
				destRel = strings.TrimSuffix(destRel, ext) + ".md"
			}
			body := data
			if kind == SourceLogseq {
				body = ConvertLogseq(rel, data)
			}
			dest := filepath.Join(dstRoot, destRel)
			final, err := uniquePath(dest)
			if err != nil {
				return err
			}
			if err := writeCopied(final, body); err != nil {
				return err
			}
			relFinal, _ := filepath.Rel(dstRoot, final)
			rep.Imported = append(rep.Imported, filepath.ToSlash(relFinal))
		default:
			// Attachments are collected under .assets, keeping their source
			// relative path so two folders can ship the same file name.
			attRel := filepath.Join(".assets", rel)
			dest := filepath.Join(dstRoot, attRel)
			final, err := uniquePath(dest)
			if err != nil {
				return err
			}
			if err := writeCopied(final, data); err != nil {
				return err
			}
			relFinal, _ := filepath.Rel(dstRoot, final)
			rep.Attachments = append(rep.Attachments, filepath.ToSlash(relFinal))
		}
		return nil
	})
	if err != nil {
		return rep, err
	}
	sort.Strings(rep.Imported)
	sort.Strings(rep.Skipped)
	sort.Strings(rep.Attachments)
	return rep, nil
}

// isConfigDir names directories that hold app state rather than notes:
// Obsidian's .obsidian, Logseq's logseq, VCS metadata and the trash.
func isConfigDir(first string) bool {
	switch first {
	case ".obsidian", "logseq", ".git", ".trash", ".stversions", ".github":
		return true
	}
	return false
}

// isJunkFile skips desktop metadata and hidden files that are not notes or
// attachments: macOS AppleDouble files, .DS_Store, dotfiles such as .gitignore.
func isJunkFile(name string) bool {
	if strings.HasPrefix(name, "._") {
		return true
	}
	if name == ".DS_Store" {
		return true
	}
	if strings.HasPrefix(name, ".") {
		return true
	}
	return false
}

func writeCopied(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// uniquePath returns dest if it does not exist, otherwise the first free
// sibling "stem 2.ext", "stem 3.ext", ... It never returns an existing path.
func uniquePath(dest string) (string, error) {
	if _, err := os.Stat(dest); errors.Is(err, os.ErrNotExist) {
		return dest, nil
	} else if err != nil {
		return "", err
	}
	dir, base := filepath.Split(dest)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for n := 2; n < 10000; n++ {
		cand := filepath.Join(dir, stem+" "+strconv.Itoa(n)+ext)
		if _, err := os.Stat(cand); errors.Is(err, os.ErrNotExist) {
			return cand, nil
		} else if err != nil {
			return "", err
		}
	}
	return "", errors.New("import: too many file collisions")
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
