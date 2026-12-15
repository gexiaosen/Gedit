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

// Snapshot sources recorded in the budget eviction log. Doc snapshots are the
// user-facing document history; the background maintenance sources are kept
// with lower priority and evicted first when the library budget is tight.
const (
	SourceDoc           = "doc"
	SourceAgent         = "agent"
	SourceAttachClean   = "attachclean"
	SourceTableMigrate  = "datatable-migrate"
	SourceLegacyMigrate = "migrate"
)

// Version is one saved snapshot of a document.
type Version struct {
	Path string    // snapshot file, absolute on disk
	At   time.Time // when the snapshot was taken
	Size int64     // bytes the snapshot occupies on disk
	// Name is the user's label for this snapshot, kept in a sibling file
	// named after the snapshot, so the snapshot itself stays immutable.
	Name string
	// Source records which producer wrote the snapshot (see Source*
	// constants); an empty value means a regular document history snapshot.
	Source string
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

// Policy configures how SnapshotPolicy keeps history: how many snapshots one
// document retains, the least gap between two snapshots, the library-wide
// byte budget, and a clock seam tests replace. A zero Policy matches the
// legacy Snapshot behavior.
type Policy struct {
	Retain         int
	MinIntervalSec int
	BudgetBytes    int64
	// Source tags the snapshot's producer in the eviction log; an empty
	// source is treated as SourceDoc.
	Source string
	Now    func() time.Time
}

// SnapResult reports what SnapshotPolicy did: the snapshot path, whether an
// interval kept an older snapshot instead, and which snapshots the library
// budget evicted.
type SnapResult struct {
	Path     string
	Skipped  bool
	Existing string
	Evicted  []Eviction
}

// Eviction records one snapshot the library budget forced out, so the
// retention policy stays auditable instead of silently dropping history.
type Eviction struct {
	At     time.Time
	Rel    string
	Size   int64
	Snap   string
	Source string
}

func (p Policy) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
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
	res, err := s.SnapshotPolicy(rel, data, Policy{Retain: retain})
	if err != nil {
		return "", err
	}
	return res.Path, nil
}

// SnapshotPolicy is the configurable snapshot path used by the GUI and CLI:
// it honors the minimum interval (returning Skipped without writing when the
// newest snapshot is still too young), the per-document retain count, and the
// library-wide byte budget. The clock is injectable through Policy.Now so
// retention and interval tests stay deterministic.
func (s Store) SnapshotPolicy(rel string, data []byte, p Policy) (SnapResult, error) {
	now := p.now()
	dir, err := s.snapshotDir(rel)
	if err != nil {
		return SnapResult{}, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return SnapResult{}, err
	}

	if p.MinIntervalSec > 0 {
		existing, err := s.Versions(rel)
		if err != nil {
			return SnapResult{}, err
		}
		if len(existing) > 0 && now.Sub(existing[0].At) < time.Duration(p.MinIntervalSec)*time.Second {
			return SnapResult{Skipped: true, Existing: existing[0].Path}, nil
		}
	}

	// Two snapshots of the same document can land in the same
	// nanosecond; a suffix keeps the second from overwriting the first.
	base := strconv.FormatInt(now.UnixNano(), 10)
	tmp, final, err := tempSnapshot(dir, base)
	if err != nil {
		return SnapResult{}, err
	}
	tmpName := final + ".writing"
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return SnapResult{}, err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return SnapResult{}, err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return SnapResult{}, err
	}
	if err := os.Rename(tmpName, final); err != nil {
		os.Remove(tmpName)
		return SnapResult{}, err
	}
	// Sidecar records which document the snapshot belongs to; the budget
	// eviction log and Delete can then label an evicted snapshot by rel.
	_ = WriteFileAtomic(relPath(final), []byte(rel))
	if p.Source != "" {
		_ = WriteFileAtomic(srcPath(final), []byte(p.Source))
	}

	retain := p.Retain
	if retain <= 0 {
		retain = defaultRetain
	}
	if err := pruneSnapshots(dir, retain); err != nil {
		return SnapResult{Path: final}, err
	}

	res := SnapResult{Path: final}
	if p.BudgetBytes > 0 {
		evicted, err := s.EnforceBudget(p.BudgetBytes, now)
		if err != nil {
			return res, err
		}
		res.Evicted = evicted
	}
	return res, nil
}

// Delete removes one snapshot (and its label and rel sidecar). The version is
// resolved under the library's versions directory: a path that escapes it is
// rejected. An already missing snapshot counts as success.
func (s Store) Delete(rel string, v Version) error {
	versions := s.versionsDir()
	clean := filepath.Clean(v.Path)
	if rel, err := filepath.Rel(versions, clean); err != nil || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("gedit: snapshot path escapes versions directory")
	}
	if !strings.HasSuffix(clean, ".snap") {
		return errors.New("gedit: not a snapshot file")
	}
	if err := os.Remove(clean); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	_ = os.Remove(namePath(clean))
	_ = os.Remove(relPath(clean))
	_ = os.Remove(srcPath(clean))
	return nil
}

// CopyToLibrary writes snapshot v into the library as a new document at
// destRel, choosing a unique "name 2.ext" suffix when the target exists. It
// returns the final library-relative path. The snapshot bytes stay immutable.
func (s Store) CopyToLibrary(v Version, destRel string) (string, error) {
	clean := filepath.ToSlash(filepath.Clean(destRel))
	if clean == "." || clean == "" || filepath.IsAbs(destRel) || clean == ".." ||
		strings.HasPrefix(clean, "../") || strings.ContainsAny(clean, `\`) {
		return "", errors.New("gedit: invalid destination path: " + destRel)
	}
	data, err := os.ReadFile(v.Path)
	if err != nil {
		return "", err
	}
	target := filepath.Join(s.Root, filepath.FromSlash(clean))
	if _, err := os.Lstat(target); err == nil {
		dir := filepath.Dir(target)
		base := strings.TrimSuffix(filepath.Base(target), filepath.Ext(target))
		ext := filepath.Ext(target)
		target = uniqueDocPath(dir, base, ext)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	if err := WriteFileAtomic(target, data); err != nil {
		return "", err
	}
	return relToRoot(s.Root, target), nil
}

// relPath is the sidecar carrying the snapshot's source relative document.
func relPath(snap string) string {
	return strings.TrimSuffix(snap, ".snap") + ".rel"
}

// srcPath is the sidecar carrying the snapshot's producer source label.
func srcPath(snap string) string {
	return strings.TrimSuffix(snap, ".snap") + ".src"
}

// budgetItem is one thing the library budget can evict: either a version
// snapshot file or a legacy migration backup directory.
type budgetItem struct {
	ev  Eviction
	dir bool
}

// EnforceBudget drops budget items library-wide until their total size is
// back under budget, and appends each eviction to the versions log. Background
// maintenance sources (agent backups, attachment cleanups, migration backups)
// have lower priority than regular document history and are evicted first;
// within the same priority group the oldest item goes first. This is the
// single budget executor shared by every snapshot producer.
func (s Store) EnforceBudget(budget int64, now time.Time) ([]Eviction, error) {
	items, err := s.budgetItems()
	if err != nil {
		return nil, err
	}
	var total int64
	for _, x := range items {
		total += x.ev.Size
	}
	sort.Slice(items, func(i, j int) bool {
		bi, bj := isBackground(items[i].ev.Source), isBackground(items[j].ev.Source)
		if bi != bj {
			return bi // background (true) sorts ahead of doc history
		}
		return items[i].ev.At.Before(items[j].ev.At)
	})
	var evicted []Eviction
	for total > budget && len(items) > 0 {
		victim := items[0]
		items = items[1:]
		if err := s.removeBudgetItem(victim); err != nil {
			return evicted, err
		}
		total -= victim.ev.Size
		evicted = append(evicted, victim.ev)
	}
	if len(evicted) > 0 {
		if err := s.appendEvictionLog(evicted); err != nil {
			return evicted, err
		}
	}
	return evicted, nil
}

// BudgetTotal sums the bytes the budget currently counts: version snapshots
// plus migration backup directories. It powers the settings suggestion and
// the one-time over-budget status hint.
func (s Store) BudgetTotal() (int64, error) {
	items, err := s.budgetItems()
	if err != nil {
		return 0, err
	}
	var total int64
	for _, x := range items {
		total += x.ev.Size
	}
	return total, nil
}

// removeBudgetItem deletes one evicted snapshot or backup directory and its
// sidecar files; an already missing item counts as success.
func (s Store) removeBudgetItem(it budgetItem) error {
	if it.dir {
		if err := os.RemoveAll(it.ev.Snap); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.Remove(it.ev.Snap); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	_ = os.Remove(namePath(it.ev.Snap))
	_ = os.Remove(relPath(it.ev.Snap))
	_ = os.Remove(srcPath(it.ev.Snap))
	return nil
}

// budgetItems enumerates every budget-managed item: snapshots under the
// versions directory and legacy migration backup directories under .gedit.
func (s Store) budgetItems() ([]budgetItem, error) {
	var items []budgetItem
	snaps, err := s.allSnapshots()
	if err != nil {
		return nil, err
	}
	for _, v := range snaps {
		rel, _ := os.ReadFile(relPath(v.Path))
		ev := Eviction{
			At:     v.At,
			Rel:    strings.TrimSpace(string(rel)),
			Size:   v.Size,
			Snap:   v.Path,
			Source: normalizeSource(v.Source),
		}
		items = append(items, budgetItem{ev: ev})
	}
	backups, err := s.migrateBackups()
	if err != nil {
		return nil, err
	}
	items = append(items, backups...)
	return items, nil
}

// migrateBackups lists the legacy migration backup directories under
// <root>/.gedit/migrate-backup-*. Each directory is one budget item owned
// by the migration producer; its size is the recursive byte count and its
// priority is background.
func (s Store) migrateBackups() ([]budgetItem, error) {
	metaDir := filepath.Join(s.Root, ".gedit")
	entries, err := os.ReadDir(metaDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []budgetItem
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "migrate-backup-") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		dir := filepath.Join(metaDir, e.Name())
		size, err := dirSize(dir)
		if err != nil {
			continue
		}
		out = append(out, budgetItem{
			dir: true,
			ev: Eviction{
				At:     info.ModTime(),
				Rel:    e.Name(),
				Size:   size,
				Snap:   dir,
				Source: SourceLegacyMigrate,
			},
		})
	}
	return out, nil
}

func dirSize(dir string) (int64, error) {
	var total int64
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			if info, ierr := d.Info(); ierr == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total, err
}

func isBackground(source string) bool {
	return source != SourceDoc
}

func normalizeSource(source string) string {
	if strings.TrimSpace(source) == "" {
		return SourceDoc
	}
	return strings.TrimSpace(source)
}

// allSnapshots lists every snapshot under the versions directory, newest
// ordering is left to the caller; it reads size and time from the entry.
func (s Store) allSnapshots() ([]Version, error) {
	var out []Version
	root := s.versionsDir()
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sub := filepath.Join(root, e.Name())
		dirEntries, err := os.ReadDir(sub)
		if err != nil {
			continue
		}
		for _, d := range dirEntries {
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".snap") {
				continue
			}
			info, err := d.Info()
			if err != nil {
				continue
			}
			nanos, ok := parseSnapshotNanos(d.Name())
			if !ok {
				continue
			}
			v := Version{
				Path: filepath.Join(sub, d.Name()),
				At:   time.Unix(0, nanos),
				Size: info.Size(),
			}
			if b, err := os.ReadFile(srcPath(v.Path)); err == nil {
				v.Source = normalizeSource(strings.TrimSpace(string(b)))
			}
			out = append(out, v)
		}
	}
	return out, nil
}

// appendEvictionLog records budget-driven evictions in .gedit/versions/.evictions.log.
func (s Store) appendEvictionLog(evicted []Eviction) error {
	dir := s.versionsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, ".evictions.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	for _, ev := range evicted {
		rel := ev.Rel
		if rel == "" {
			rel = "?"
		}
		source := ev.Source
		if source == "" {
			source = SourceDoc
		}
		if _, err := fmt.Fprintf(f, "%s\tsource=%s\trel=%s\tsize=%d\tsnap=%s\n",
			ev.At.Format(time.RFC3339), source, rel, ev.Size, ev.Snap); err != nil {
			return err
		}
	}
	return f.Sync()
}

func uniqueDocPath(dir, base, ext string) string {
	for i := 0; ; i++ {
		name := base + ext
		if i > 0 {
			name = fmt.Sprintf("%s %d%s", base, i+1, ext)
		}
		p := filepath.Join(dir, name)
		if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
			return p
		}
	}
}

func relToRoot(root, p string) string {
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == "." {
		return filepath.Base(p)
	}
	return filepath.ToSlash(rel)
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
