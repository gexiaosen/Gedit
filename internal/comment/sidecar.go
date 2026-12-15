package comment

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/gexiaosen/gedit/internal/safety"
)

// SidecarPath returns the comments sidecar file for rel under root. The file
// name is the first 16 hex characters of sha256(rel), mirroring the version
// snapshot layout so the on-disk name never depends on the note's folder.
func SidecarPath(root, rel string) string {
	clean := filepath.ToSlash(filepath.Clean(rel))
	sum := sha256.Sum256([]byte(clean))
	hash := hex.EncodeToString(sum[:])[:16]
	return filepath.Join(root, ".gedit", "comments", hash+".json")
}

// LoadSidecar reads the threads stored beside a Markdown note. A missing or
// corrupt file falls back to an empty thread list instead of failing, so a
// half-written sidecar cannot keep the note from opening.
func LoadSidecar(root, rel string) []*Thread {
	data, err := os.ReadFile(SidecarPath(root, rel))
	if err != nil {
		return nil
	}
	var file struct {
		Threads []*Thread `json:"threads"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil
	}
	for _, t := range file.Threads {
		if t == nil {
			continue
		}
		t.Attrs = map[string]string{}
		for _, a := range t.Extra {
			t.Attrs[a.Name] = a.Value
		}
		if t.Replies == nil {
			t.Replies = []Reply{}
		}
	}
	return file.Threads
}

// SaveSidecar writes the threads atomically beside a Markdown note. An empty
// list removes any stale sidecar file, so deleting every thread leaves no
// orphan reference behind.
func SaveSidecar(root, rel string, threads []*Thread) error {
	path := SidecarPath(root, rel)
	active := NonEmpty(threads)
	if len(active) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	data, err := json.MarshalIndent(struct {
		Threads []*Thread `json:"threads"`
	}{active}, "", "  ")
	if err != nil {
		return err
	}
	return safety.WriteFileAtomic(path, data)
}

// Relocate moves the sidecar recorded for (srcRoot, srcRel) to
// (dstRoot, dstRel): the threads are saved under the destination hash and the
// old sidecar file is removed. A missing sidecar is a no-op and reports false.
// The bool reports whether a sidecar actually existed, so undo can reverse
// the relocation without touching a record that was never there.
func Relocate(srcRoot, srcRel, dstRoot, dstRel string) (bool, error) {
	oldPath := SidecarPath(srcRoot, srcRel)
	if _, err := os.Lstat(oldPath); errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	threads := LoadSidecar(srcRoot, srcRel)
	if err := SaveSidecar(dstRoot, dstRel, threads); err != nil {
		return true, err
	}
	if err := os.Remove(oldPath); err != nil && !os.IsNotExist(err) {
		return true, err
	}
	return true, nil
}

// NonEmpty returns the threads that carry at least one reply, in order.
func NonEmpty(threads []*Thread) []*Thread {
	var out []*Thread
	for _, t := range threads {
		if t != nil && len(t.Replies) > 0 {
			out = append(out, t)
		}
	}
	return out
}
