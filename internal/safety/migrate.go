package safety

import (
	"os"
	"path/filepath"
)

// metaDir is the hidden directory of app state inside a library: versions,
// the session, the lock and templates.
const metaDir = ".gedit"

// legacyMetaDir is what earlier builds of this app called the same folder.
const legacyMetaDir = ".quiet"

// MigrateMetaDir renames a library's .quiet state folder to .gedit, so a
// library opened by an earlier build keeps its versions, session and
// templates. It does nothing when .gedit already exists, and reports the
// new path in any case.
func MigrateMetaDir(root string) string {
	next := filepath.Join(root, metaDir)
	if _, err := os.Stat(next); err == nil {
		return next
	}
	old := filepath.Join(root, legacyMetaDir)
	if info, err := os.Stat(old); err != nil || !info.IsDir() {
		return next
	}
	if err := os.Rename(old, next); err != nil {
		// A rename across an active lock fails on some systems: leave the
		// old folder in place rather than losing what it holds.
		return old
	}
	return next
}
