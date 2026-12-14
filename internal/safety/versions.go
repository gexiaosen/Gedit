// Package safety keeps Quiet's crash-recovery and integrity machinery:
// document version snapshots, a single-instance lock, leftover temp file
// recovery and an in-memory undo stack. All state lives under the library
// root's .gedit directory, which the library scanner skips as hidden.
package safety

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// defaultRetain is how many snapshots Snapshot keeps when asked to retain a
// non-positive count.
const defaultRetain = 20

// Version is one saved snapshot of a document.
type Version struct {
	Path string    // snapshot file, absolute on disk
	At   time.Time // when the snapshot was taken
	Size int64     // bytes the snapshot occupies on disk
	// Name is the user's label for this snapshot, kept in a sibling file
	// named after the snapshot, so the snapshot itself stays immutable.
	Name string
}

// Store keeps document snapshots under the .gedit/versions directory of a
// library root.
type Store struct {
	Root string
}

func (s Store) versionsDir() string {
	return filepath.Join(s.Root, ".gedit", "versions")
}

// snapshotDir groups every snapshot of one relative document path under a
// hash of that path, so the on-disk layout never depends on the document's
// name or folder layout.
func (s Store) snapshotDir(rel string) (string, error) {
	clean := filepath.ToSlash(filepath.Clean(rel))
	if clean == "." {
		clean = ""
	}
	sum := sha256.Sum256([]byte(clean))
	return filepath.Join(s.versionsDir(), hex.EncodeToString(sum[:])), nil
}

// Snapshot writes data as the newest version of rel. Snapfiles land in
// .gedit/versions/<sha256(rel)>/<unixnano>.snap, written to a sibling temp
// file and renamed into place so a crash never leaves a half-written
// snapshot. retain <= 0 keeps the default 20; older snapshots are pruned by
// time. It returns the snapshot file path.
// tempSnapshot opens a snapshot temp file named for base, adding a suffix
// when the name is taken, and returns it with the final path it renames to.
func tempSnapshot(dir, base string) (*os.File, string, error) {
	for i := 0; i < 100; i++ {
		suffix := ""
		if i > 0 {
			suffix = fmt.Sprintf("-%d", i)
		}
		final := filepath.Join(dir, base+suffix+".snap")
		tmp := final + ".writing"
		f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return nil, "", err
		}
		return f, final, nil
	}
	return nil, "", errors.New("gedit: snapshot names exhausted")
}

func (s Store) Snapshot(rel string, data []byte, retain int) (string, error) {
	now := time.Now()
	dir, err := s.snapshotDir(rel)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}

	// Two snapshots of the same document can land in the same
	// nanosecond; a suffix keeps the second from overwriting the first.
	base := strconv.FormatInt(now.UnixNano(), 10)
	tmp, final, err := tempSnapshot(dir, base)
	if err != nil {
		return "", err
	}
	tmpName := final + ".writing"
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return "", err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return "", err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return "", err
	}
	if err := os.Rename(tmpName, final); err != nil {
		os.Remove(tmpName)
		return "", err
	}

	if retain <= 0 {
		retain = defaultRetain
	}
	if err := pruneSnapshots(dir, retain); err != nil {
		return final, err
	}
	return final, nil
}

// Versions lists the snapshots of rel, newest first. A document with no
// snapshots returns a nil slice and no error.
func (s Store) Versions(rel string) ([]Version, error) {
	dir, err := s.snapshotDir(rel)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var out []Version
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".snap") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		nanos, ok := parseSnapshotNanos(e.Name())
		if !ok {
			continue
		}
		v := Version{
			Path: filepath.Join(dir, e.Name()),
			At:   time.Unix(0, nanos),
			Size: info.Size(),
		}
		if b, err := os.ReadFile(namePath(v.Path)); err == nil {
			v.Name = strings.TrimSpace(string(b))
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out, nil
}

// Read returns the bytes saved in v.
func (s Store) Read(v Version) ([]byte, error) {
	return os.ReadFile(v.Path)
}

// pruneSnapshots keeps the retain newest snapshots in dir and deletes the
// rest, newest first by the unixnano encoded in the file name.
func pruneSnapshots(dir string, retain int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var snaps []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".snap") {
			continue
		}
		if _, ok := parseSnapshotNanos(e.Name()); !ok {
			continue
		}
		snaps = append(snaps, e.Name())
	}
	sort.Slice(snaps, func(i, j int) bool {
		ni, _ := parseSnapshotNanos(snaps[i])
		nj, _ := parseSnapshotNanos(snaps[j])
		return ni > nj
	})
	for i := retain; i < len(snaps); i++ {
		p := filepath.Join(dir, snaps[i])
		_ = os.Remove(p)
		_ = os.Remove(namePath(p))
	}
	return nil
}

// namePath is the label file that sits beside a snapshot.
func namePath(snap string) string {
	return strings.TrimSuffix(snap, ".snap") + ".name"
}

// SetName labels a snapshot. An empty name removes the label. The label is
// at most 80 runes and never touches the snapshot bytes.
func (s Store) SetName(v Version, name string) error {
	name = strings.TrimSpace(name)
	if len([]rune(name)) > 80 {
		name = string([]rune(name)[:80])
	}
	if name == "" {
		err := os.Remove(namePath(v.Path))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return WriteFileAtomic(namePath(v.Path), []byte(name))
}

func parseSnapshotNanos(name string) (int64, bool) {
	nanos, err := strconv.ParseInt(strings.TrimSuffix(name, ".snap"), 10, 64)
	return nanos, err == nil
}
