// Package attachclean finds attachment files inside a Gedit library that no
// document references, and moves them to a per-cleanup trash folder instead
// of deleting them outright. Every moved file keeps a manifest entry with its
// original relative path, size and SHA-256, so the cleanup can be undone.
//
// The package is pure Go and must not import MyGo: the CLI and the GUI share
// the same scan / preview / apply / undo path.
package attachclean

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/safety"
)

// ErrEscape means a referenced or stored path leaves the library root. Such a
// path is never resolved into the library; candidates stored with an unsafe
// relative path are refused on undo as well.
var ErrEscape = errors.New("路径越出库根目录")

// AssetExts are the attachment extensions recognized beside a document. Any
// file inside a document's .assets folder counts as a candidate regardless of
// extension (source attachments may be PDF, archives or other binaries).
var AssetExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true,
	".bmp": true, ".svg": true, ".ico": true, ".avif": true,
	".pdf": true,
	".mp3": true, ".wav": true, ".ogg": true, ".m4a": true, ".flac": true, ".aac": true,
	".mp4": true, ".webm": true, ".mov": true, ".avi": true, ".mkv": true,
}

// Candidate is one attachment the cleanup considers unused.
type Candidate struct {
	Rel          string    `json:"rel"`
	Path         string    `json:"-"`
	Size         int64     `json:"size"`
	ModTime      time.Time `json:"modified"`
	ReferencedBy []string  `json:"referenced_by,omitempty"`
}

// Plan is the preview of one cleanup: the files that would move to trash, the
// number of files that stay referenced, and the bytes the unused set occupies.
type Plan struct {
	Root        string      `json:"root"`
	Unused      []Candidate `json:"unused"`
	UsedCount   int         `json:"used_count"`
	FreeBytes   int64       `json:"free_bytes"`
	ScannedAt   time.Time   `json:"scanned_at"`
	BudgetBytes int64       `json:"-"`
}

// ManifestEntry records one moved file so an undo can put it back.
type ManifestEntry struct {
	Rel      string `json:"rel"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
	ModTime  string `json:"modified"`
	Original string `json:"original"`
}

// Manifest is the trash folder's record of one cleanup run.
type Manifest struct {
	TrashName string          `json:"trash_name"`
	CreatedAt time.Time       `json:"created_at"`
	Entries   []ManifestEntry `json:"entries"`
}

// TrashRun is the outcome of an applied cleanup: the trash folder, its
// manifest and the library snapshot taken before any file moved.
type TrashRun struct {
	TrashDir  string          `json:"trash_dir"`
	TrashName string          `json:"trash_name"`
	Manifest  Manifest        `json:"manifest"`
	Snapshot  string          `json:"snapshot"`
	Entries   []ManifestEntry `json:"entries"`
}

// TrashInfo describes one previous cleanup for the list / undo UI.
type TrashInfo struct {
	Name      string    `json:"name"`
	Dir       string    `json:"dir"`
	Count     int       `json:"count"`
	Bytes     int64     `json:"bytes"`
	CreatedAt time.Time `json:"created_at"`
}

const trashDir = ".gedit/trash"

// Plan scans root and returns the unused attachment candidates. It reads
// every Markdown and DocxXML document once, strips fenced code blocks and
// HTML comments before matching, and resolves references against the
// document's own folder. References that escape root are refused rather than
// matched loosely.
func BuildPlan(root string) (*Plan, error) {
	root = filepath.Clean(root)
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("不是目录: " + root)
	}

	refs, docs, err := collectReferences(root)
	if err != nil {
		return nil, err
	}

	candidates, err := scanCandidates(root)
	if err != nil {
		return nil, err
	}

	plan := &Plan{Root: root, ScannedAt: time.Now()}
	for _, c := range candidates {
		key := strings.ToLower(c.Rel)
		fullName := strings.ToLower(filepath.Base(c.Rel))
		used := refs.rel[key]
		var by []string
		for _, d := range docs {
			hit := d.rel[key] || strings.Contains(d.text, fullName)
			if hit {
				by = append(by, d.doc)
			}
		}
		sort.Strings(by)
		c.ReferencedBy = by
		if used {
			plan.UsedCount++
			continue
		}
		plan.Unused = append(plan.Unused, c)
		plan.FreeBytes += c.Size
	}
	sort.SliceStable(plan.Unused, func(i, j int) bool {
		return plan.Unused[i].Rel < plan.Unused[j].Rel
	})
	return plan, nil
}

type referenceSet struct {
	rel map[string]bool
}

type docText struct {
	doc  string
	rel  map[string]bool
	text string
}

func collectReferences(root string) (referenceSet, []docText, error) {
	lib, err := library.Scan(root)
	if err != nil {
		return referenceSet{}, nil, err
	}
	refs := referenceSet{rel: map[string]bool{}}
	var docs []docText

	for _, f := range lib.Files {
		if f.Kind != library.Markdown && f.Kind != library.DocxXML {
			continue
		}
		data, err := os.ReadFile(f.Path)
		if err != nil {
			continue
		}
		cleaned := stripCodeAndComments(string(data))
		doc := docText{rel: map[string]bool{}, doc: f.Rel, text: strings.ToLower(decodeText(cleaned))}
		for _, raw := range extractRefs(cleaned, f.Kind == library.DocxXML) {
			rel, err := Resolve(root, f.Path, raw)
			if err != nil {
				continue
			}
			key := strings.ToLower(rel)
			refs.rel[key] = true
			doc.rel[key] = true
		}
		docs = append(docs, doc)
	}
	return refs, docs, nil
}

// scanCandidates walks the library and returns every attachment file that is
// not itself a document. Hidden directories, metadata folders and the system
// skip list are excluded.
func scanCandidates(root string) ([]Candidate, error) {
	var out []Candidate
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if path == root {
				return nil
			}
			name := d.Name()
			// .assets holds the attachments the editor stores beside a
			// document; other hidden directories stay skipped.
			if name != ".assets" && (strings.HasPrefix(name, ".") || skipDir(name)) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		if isDocName(d.Name()) {
			return nil
		}
		relDir := filepath.Dir(rel)
		inAssets := relDir == ".assets" || strings.HasSuffix(relDir, "/.assets")
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if !inAssets && !AssetExts[ext] {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		// Never follow or move symlinks: the link may point outside the root,
		// and renaming it would detach the original target's association.
		if info.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		out = append(out, Candidate{
			Rel:     rel,
			Path:    path,
			Size:    info.Size(),
			ModTime: info.ModTime(),
		})
		return nil
	})
	return out, err
}

func skipDir(name string) bool {
	switch name {
	case ".git", "node_modules", "vendor", "dist", "build", "target", ".trash":
		return true
	}
	return false
}

func isDocName(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown", ".xml", ".csv", ".excalidraw":
		return true
	}
	return false
}

// Resolve resolves a raw attachment reference against the library root,
// starting from the document that mentions it. It returns the reference's
// root-relative slash path, or ErrEscape when the reference leaves root
// (absolute path outside root, `..` traversal, or a symlink escape).
func Resolve(root, docAbsPath, raw string) (string, error) {
	root = filepath.Clean(root)
	s := strings.TrimSpace(raw)
	s = strings.Trim(s, `"'`)
	if s == "" || strings.HasPrefix(s, "#") {
		return "", ErrEscape
	}
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	switch {
	case strings.HasPrefix(s, "http://"), strings.HasPrefix(s, "https://"),
		strings.HasPrefix(s, "data:"), strings.HasPrefix(s, "mailto:"),
		strings.HasPrefix(s, "tel:"), strings.HasPrefix(s, "app:"):
		return "", ErrEscape
	}
	if strings.HasPrefix(s, "file://") {
		s = strings.TrimPrefix(s, "file://")
	}
	if u, err := unescapePath(s); err == nil {
		s = u
	}
	s = filepath.FromSlash(strings.ReplaceAll(s, "\\", "/"))
	var abs string
	if filepath.IsAbs(s) {
		abs = filepath.Clean(s)
	} else {
		abs = filepath.Clean(filepath.Join(filepath.Dir(docAbsPath), s))
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return "", err
	}
	rel = filepath.ToSlash(filepath.Clean(rel))
	if rel == "." || rel == "" || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", ErrEscape
	}
	rootReal, _ := filepath.EvalSymlinks(root)
	absReal, err := filepath.EvalSymlinks(abs)
	if err == nil && rootReal != "" && !within(rootReal, absReal) {
		return "", ErrEscape
	}
	return rel, nil
}

func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	rel = filepath.ToSlash(rel)
	return rel != "." && !strings.HasPrefix(rel, "..")
}

// Apply moves the plan's unused candidates to the library's attachment trash,
// writes the manifest and snapshots the manifest through safety before any
// file leaves its original location. It never calls os.RemoveAll: an undo
// restores every manifest entry byte-for-byte.
func Apply(plan *Plan) (*TrashRun, error) {
	now := time.Now()
	trashName := "attachments-" + now.Format("20060102-150405.000000")
	trashDir := filepath.Join(plan.Root, trashDir, trashName)
	if err := os.MkdirAll(trashDir, 0o755); err != nil {
		return nil, err
	}

	run := &TrashRun{TrashDir: trashDir, TrashName: trashName}
	manifest := Manifest{TrashName: trashName, CreatedAt: now}
	for _, c := range plan.Unused {
		rel, err := safeRel(c.Rel)
		if err != nil {
			return nil, err
		}
		data, err := os.ReadFile(filepath.Join(plan.Root, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}
		hash := sha256.Sum256(data)
		entry := ManifestEntry{
			Rel:      rel,
			Size:     int64(len(data)),
			SHA256:   hex.EncodeToString(hash[:]),
			ModTime:  c.ModTime.Format(time.RFC3339),
			Original: rel,
		}
		dest := filepath.Join(trashDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return nil, err
		}
		if err := os.Rename(filepath.Join(plan.Root, filepath.FromSlash(rel)), dest); err != nil {
			return nil, err
		}
		manifest.Entries = append(manifest.Entries, entry)
	}

	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	manifestBytes = append(manifestBytes, '\n')
	if err := safety.WriteFileAtomic(filepath.Join(trashDir, "manifest.json"), manifestBytes); err != nil {
		return nil, err
	}
	// Snapshot the manifest (and through it the cleanup itself) before the
	// library is touched again; restoring this snapshot is the record of what
	// the cleanup moved.
	policy := safety.Policy{
		Retain:      20,
		Source:      safety.SourceAttachClean,
		BudgetBytes: plan.BudgetBytes,
	}
	res, err := (safety.Store{Root: plan.Root}).SnapshotPolicy("attachments-cleanup/"+trashName, manifestBytes, policy)
	snap := ""
	if err == nil {
		snap = res.Path
	}
	run.Manifest = manifest
	run.Entries = manifest.Entries
	run.Snapshot = snap
	return run, nil
}

// UndoLatest restores the most recent cleanup whose manifest still sits in the
// attachment trash. UndoLatest returns os.ErrNotExist when there is none.
func UndoLatest(root string) (*Manifest, error) {
	infos, err := ListTrash(root)
	if err != nil {
		return nil, err
	}
	if len(infos) == 0 {
		return nil, os.ErrNotExist
	}
	return Undo(root, infos[0].Name)
}

// Undo restores one cleanup by trash name. A stored manifest entry that would
// escape root, or whose original target already holds a different file, is
// refused rather than overwritten.
func Undo(root, trashName string) (*Manifest, error) {
	root = filepath.Clean(root)
	name, err := safeRel(trashName)
	if err != nil {
		return nil, err
	}
	trashDir := filepath.Join(root, trashDir, filepath.FromSlash(name))
	data, err := os.ReadFile(filepath.Join(trashDir, "manifest.json"))
	if err != nil {
		return nil, err
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, err
	}
	restored := 0
	for _, e := range manifest.Entries {
		rel, err := safeRel(e.Rel)
		if err != nil {
			return nil, err
		}
		orig := filepath.Join(root, filepath.FromSlash(rel))
		if _, err := os.Lstat(orig); err == nil {
			return nil, fmt.Errorf("目标已存在，未覆盖: %s", rel)
		}
		src := filepath.Join(trashDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(orig), 0o755); err != nil {
			return nil, err
		}
		if err := os.Rename(src, orig); err != nil {
			return nil, err
		}
		restored++
	}
	// Remove the empty attachment directories the restore left behind, then
	// the trash folder itself. Files that did not move keep the folder in place.
	if restored > 0 {
		pruneEmptyDirs(trashDir)
		if entries, _ := os.ReadDir(trashDir); len(entries) == 1 {
			_ = os.Remove(filepath.Join(trashDir, "manifest.json"))
			_ = os.Remove(trashDir)
		}
	}
	return &manifest, nil
}

// pruneEmptyDirs removes empty directories below dir, deepest first.
func pruneEmptyDirs(dir string) {
	var dirs []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && p != dir {
			dirs = append(dirs, p)
		}
		return nil
	})
	for i := len(dirs) - 1; i >= 0; i-- {
		entries, err := os.ReadDir(dirs[i])
		if err == nil && len(entries) == 0 {
			_ = os.Remove(dirs[i])
		}
	}
}

// ListTrash lists previous cleanups newest first. A folder without a readable
// manifest is ignored rather than failing the list.
func ListTrash(root string) ([]TrashInfo, error) {
	root = filepath.Clean(root)
	base := filepath.Join(root, trashDir)
	entries, err := os.ReadDir(base)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []TrashInfo
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "attachments-") {
			continue
		}
		dir := filepath.Join(base, e.Name())
		data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
		if err != nil {
			continue
		}
		var m Manifest
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		info := TrashInfo{Name: e.Name(), Dir: dir, Count: len(m.Entries), CreatedAt: m.CreatedAt}
		for _, en := range m.Entries {
			info.Bytes += en.Size
		}
		out = append(out, info)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

// safeRel guards a stored or supplied relative path: it must stay root-local
// after cleaning, reject absolute paths and `..` segments.
func safeRel(rel string) (string, error) {
	rel = filepath.ToSlash(filepath.Clean(strings.TrimSpace(rel)))
	if rel == "." || rel == "" || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", ErrEscape
	}
	return rel, nil
}
