package safety

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// tempPattern matches the hidden leftover atomic-write temp files Quiet
// writes next to a document: ".<name>.tmp-<id>".
const tempPattern = ".*.tmp-*"

// recoverSkipDirs are library entries RecoverTemps never descends into.
var recoverSkipDirs = map[string]bool{".gedit": true, ".trash": true}

// RecoverTemps deletes leftover hidden temp files under root whose mtime is
// older than olderThan, and returns the absolute paths it removed, sorted.
// It leaves .gedit and .trash untouched, and keeps files younger than
// olderThan alone so a temp file from a still-running instance survives.
func RecoverTemps(root string, olderThan time.Duration, now time.Time) ([]string, error) {
	root = filepath.Clean(root)
	var removed []string

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			// .gedit keeps its lock, snapshots and other state, but the
			// leftover `.writing` atomic-write debris under it is crash
			// recovery material like any other temp file, so descend.
			if recoverSkipDirs[d.Name()] && d.Name() != ".gedit" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil
		}
		inGedit := rel == ".gedit" || strings.HasPrefix(filepath.ToSlash(rel), ".gedit/")
		matched := false
		if inGedit {
			// Only unfinished atomic writes go; the lock and finished
			// snapshots stay untouched.
			matched = strings.HasSuffix(d.Name(), ".writing")
		} else {
			matched, _ = filepath.Match(tempPattern, d.Name())
		}
		if !matched {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if now.Sub(info.ModTime()) < olderThan {
			return nil
		}
		if err := os.Remove(path); err == nil {
			removed = append(removed, path)
		}
		return nil
	})

	sort.Strings(removed)
	return removed, err
}
