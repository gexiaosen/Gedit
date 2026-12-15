// Package trash keeps the library's .trash index and item lifecycle shared
// by the GUI and the command line: moving an item to the trash, recording its
// original location, restoring it without overwriting, and purging it.
//
// The index lives at .trash/index.json beside the items, so it cannot be
// mistaken for a document. The on-disk format matches the one the GUI has
// always written.
package trash

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/safety"
)

// Entry is the side information for one item in .trash: what it was called,
// where it came from, and whether it was a folder.
type Entry struct {
	TrashName string    `json:"trash_name"`
	Name      string    `json:"name"`
	Original  string    `json:"original"`
	Dir       bool      `json:"dir"`
	DeletedAt time.Time `json:"deleted_at"`
}

// IndexPath returns the location of the trash index under root.
func IndexPath(root string) string {
	return filepath.Join(root, ".trash", "index.json")
}

// Load reads the index and returns its entries, newest deleted first, matching
// the order the GUI trash pane draws them. Items present on disk but missing
// from the index (legacy pre-index trash files) are synthesized the same way
// the GUI does, so the CLI sees the same trash as the pane. A missing or
// corrupt index yields an empty slice.
func Load(root string) []Entry {
	metas := map[string]Entry{}
	for _, m := range readIndex(root) {
		metas[m.TrashName] = m
	}
	dir := filepath.Join(root, ".trash")
	entries, err := os.ReadDir(dir)
	if err != nil {
		out := make([]Entry, 0, len(metas))
		for _, m := range metas {
			out = append(out, m)
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].DeletedAt.After(out[j].DeletedAt) })
		return out
	}
	var out []Entry
	for _, d := range entries {
		if d.Name() == "index.json" || d.Name() == "purge.log" || strings.HasPrefix(d.Name(), ".") {
			continue
		}
		m, ok := metas[d.Name()]
		if !ok {
			info, err := d.Info()
			if err != nil {
				continue
			}
			m = Entry{TrashName: d.Name(), Name: LegacyName(d.Name()), DeletedAt: info.ModTime()}
		}
		out = append(out, m)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].DeletedAt.After(out[j].DeletedAt) })
	return out
}

// readIndex parses index.json. A missing or corrupt file yields no entries.
func readIndex(root string) []Entry {
	data, err := os.ReadFile(IndexPath(root))
	if err != nil {
		return nil
	}
	var metas []Entry
	if json.Unmarshal(data, &metas) != nil {
		return nil
	}
	out := metas[:0]
	for _, m := range metas {
		if m.TrashName != "" {
			out = append(out, m)
		}
	}
	return out
}

// LegacyName strips the timestamp prefix an older build wrote before the
// index: 20261214-141817-Meeting.md becomes Meeting.md.
func LegacyName(base string) string {
	if len(base) > 16 && base[8] == '-' && base[15] == '-' {
		return base[16:]
	}
	return base
}

// Save writes entries as the index. An empty index removes the file, exactly
// like the GUI does when the last item leaves the trash.
func Save(root string, entries []Entry) error {
	if len(entries) == 0 {
		_ = os.Remove(IndexPath(root))
		return nil
	}
	sorted := make([]Entry, len(entries))
	copy(sorted, entries)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].TrashName < sorted[j].TrashName })
	data, err := json.MarshalIndent(sorted, "", "  ")
	if err != nil {
		return err
	}
	return safety.WriteFileAtomic(IndexPath(root), append(data, '\n'))
}

// Add upserts one entry by trash name and saves the index.
func Add(root string, e Entry) error {
	entries := Load(root)
	idx := -1
	for i := range entries {
		if entries[i].TrashName == e.TrashName {
			idx = i
			break
		}
	}
	if idx >= 0 {
		entries[idx] = e
	} else {
		entries = append(entries, e)
	}
	return Save(root, entries)
}

// Remove drops the entry named by trashName from the index and saves.
func Remove(root, trashName string) error {
	entries := Load(root)
	out := entries[:0]
	for _, e := range entries {
		if e.TrashName != trashName {
			out = append(out, e)
		}
	}
	return Save(root, out)
}

// MoveToTrash moves absPath into root/.trash under a timestamp-prefixed name,
// records its original location, and returns the recorded entry. A name
// collision gets a numeric suffix; the original item is never overwritten.
func MoveToTrash(root, absPath string, dir bool) (Entry, error) {
	trash := filepath.Join(root, ".trash")
	if err := os.MkdirAll(trash, 0o755); err != nil {
		return Entry{}, err
	}
	base := filepath.Base(absPath)
	name := time.Now().Format("20060102-150405-") + base
	dest := filepath.Join(trash, name)
	for i := 2; ; i++ {
		if _, err := os.Lstat(dest); errors.Is(err, os.ErrNotExist) {
			break
		}
		dest = filepath.Join(trash, fmt.Sprintf("%s-%d", name, i))
	}
	if err := os.Rename(absPath, dest); err != nil {
		return Entry{}, err
	}
	e := Entry{
		TrashName: filepath.Base(dest),
		Name:      base,
		Original:  relToRoot(root, absPath),
		Dir:       dir,
		DeletedAt: time.Now(),
	}
	if err := Add(root, e); err != nil {
		return e, err
	}
	return e, nil
}

// Restore moves entry back into the library and returns its final
// root-relative path. A collision at the original location gets a unique
// "name 2.ext" suffix, mirroring the GUI; the index entry is dropped on
// success.
func Restore(root string, e Entry) (string, error) {
	orig := filepath.Clean(filepath.FromSlash(e.Original))
	if e.Original == "" || orig == "." || filepath.IsAbs(orig) || orig == ".." ||
		strings.HasPrefix(orig, ".."+string(filepath.Separator)) {
		orig = filepath.FromSlash(e.Name)
	}
	target := filepath.Join(root, orig)
	if e.Dir {
		if _, err := os.Lstat(target); err == nil {
			target = uniqueDir(filepath.Dir(target), filepath.Base(target))
		}
	} else {
		if _, err := os.Lstat(target); err == nil {
			base := strings.TrimSuffix(filepath.Base(target), filepath.Ext(target))
			target = uniqueFile(filepath.Dir(target), base, filepath.Ext(target))
		}
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	src := filepath.Join(root, ".trash", e.TrashName)
	if err := os.Rename(src, target); err != nil {
		return "", err
	}
	_ = Remove(root, e.TrashName)
	return relToRoot(root, target), nil
}

// Purge permanently deletes one trash item and drops its index record.
// trashName must name an item directly inside .trash; traversal segments are
// rejected.
func Purge(root, trashName string) error {
	if trashName == "" || strings.ContainsAny(trashName, "/\\") || trashName == "." || trashName == ".." {
		return errors.New("invalid trash item: " + trashName)
	}
	p := filepath.Join(root, ".trash", trashName)
	if err := os.RemoveAll(p); err != nil {
		return err
	}
	return Remove(root, trashName)
}

// PurgeAll permanently deletes every item in the trash but leaves the
// .trash directory itself intact.
func PurgeAll(root string) error {
	dir := filepath.Join(root, ".trash")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, d := range entries {
		if d.Name() == "index.json" {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, d.Name())); err != nil {
			return err
		}
	}
	_ = os.Remove(IndexPath(root))
	return nil
}

func relToRoot(root, p string) string {
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == "." {
		return filepath.Base(p)
	}
	return filepath.ToSlash(rel)
}

func uniqueFile(dir, base, ext string) string {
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

func uniqueDir(dir, base string) string {
	for i := 0; ; i++ {
		name := base
		if i > 0 {
			name = fmt.Sprintf("%s %d", base, i+1)
		}
		p := filepath.Join(dir, name)
		if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
			return p
		}
	}
}

// Expired lists the items deleted before cutoff without touching disk. It
// backs both the dry-run preview and the real purge, so the CLI and GUI can
// show exactly what would be deleted before committing.
func Expired(root string, cutoff time.Time) []Entry {
	var out []Entry
	for _, e := range Load(root) {
		if !e.DeletedAt.Before(cutoff) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// DryRun reports the items a PurgeExpired call would remove, leaving every
// file and the index untouched.
func DryRun(root string, cutoff time.Time) []Entry {
	return Expired(root, cutoff)
}

// PurgeLogPath returns the audit log recording automatic and manual purges.
func PurgeLogPath(root string) string {
	return filepath.Join(root, ".trash", "purge.log")
}

// PurgeExpired removes every trashed item deleted before cutoff and drops its
// index entry. It returns the items it removed. A missing item on disk is
// dropped from the index too, so the pane never lists a ghost. Each purged
// item is appended to the purge audit log before the index is rewritten.
func PurgeExpired(root string, cutoff time.Time) ([]Entry, error) {
	entries := Load(root)
	if len(entries) == 0 {
		return nil, nil
	}
	var gone []Entry
	keep := make([]Entry, 0, len(entries))
	for _, e := range entries {
		if !e.DeletedAt.Before(cutoff) {
			keep = append(keep, e)
			continue
		}
		p := filepath.Join(root, ".trash", e.TrashName)
		if err := os.RemoveAll(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			keep = append(keep, e)
			continue
		}
		gone = append(gone, e)
	}
	if len(gone) == 0 {
		return nil, nil
	}
	if err := appendPurgeLog(root, gone, cutoff); err != nil {
		return gone, err
	}
	return gone, Save(root, keep)
}

// appendPurgeLog records purged items with their original location and when
// they were deleted, so an automatic cleanup stays reviewable after the fact.
func appendPurgeLog(root string, gone []Entry, at time.Time) error {
	dir := filepath.Join(root, ".trash")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(PurgeLogPath(root), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	for _, e := range gone {
		del := ""
		if !e.DeletedAt.IsZero() {
			del = e.DeletedAt.Format(time.RFC3339)
		}
		if _, err := fmt.Fprintf(f, "%s\tpurged_at=%s\tname=%q\toriginal=%q\tdeleted_at=%s\tdir=%t\n",
			at.Format(time.RFC3339), at.Format(time.RFC3339), e.Name, e.Original, del, e.Dir); err != nil {
			return err
		}
	}
	return f.Sync()
}
