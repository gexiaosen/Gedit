// Package backup mirrors a Gedit library into a plain incremental copy or a
// git snapshot. Mirrors use a `.gedit-mirror.json` manifest (sha256 + size +
// mtime) so unchanged files are not copied again; git snapshots shell out to
// the system git and degrade to an explicit error suggesting the mirror
// command when git is unavailable.
package backup

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Options controls whether a mirror or git snapshot writes anything. A
// zero Options value is a dry-run: plans are reported, files are untouched.
type Options struct {
	Apply       bool // write changes; false = dry-run
	IncludeMeta bool // keep the metadata directories the mirror normally skips
	Prune       bool // delete target files whose source copy is gone
	Force       bool // allow replacing a non-empty directory that is not a mirror
}

// Entry is one tracked file in the mirror manifest.
type Entry struct {
	Rel    string `json:"rel"`
	Size   int64  `json:"size"`
	Mtime  int64  `json:"mtime"`
	SHA256 string `json:"sha256"`
	Mode   string `json:"mode,omitempty"`
}

// Manifest is the `.gedit-mirror.json` file kept at the mirror root.
type Manifest struct {
	Version int              `json:"version"`
	Source  string           `json:"source"`
	Files   map[string]Entry `json:"files"`
}

// ManifestName is the manifest file name at the mirror root.
const ManifestName = ".gedit-mirror.json"

// DefaultSkippedPrefixes are the library-relative directories a mirror skips
// unless IncludeMeta is set.
var DefaultSkippedPrefixes = []string{
	".gedit/versions",
	".gedit/trash",
	".trash",
	".writing",
}

// Failure records one file the mirror could not process.
type Failure struct {
	Rel   string `json:"rel"`
	Error string `json:"error"`
}

// MirrorReport counts and lists what a mirror planned or did.
type MirrorReport struct {
	Source    string    `json:"source"`
	Target    string    `json:"target"`
	Copied    []string  `json:"copied"`
	Unchanged []string  `json:"unchanged"`
	Removed   []string  `json:"removed"`
	Orphans   []string  `json:"orphans"`
	Skipped   []string  `json:"skipped"`
	Failed    []Failure `json:"failed"`
	DryRun    bool      `json:"dryRun"`
	Pruned    bool      `json:"pruned"`
}

// ErrNotMirror means the target directory is non-empty and has no manifest.
var ErrNotMirror = errors.New("backup: target is not a mirror directory (no .gedit-mirror.json); pass --force to replace")

// ErrTargetInsideSource means the mirror target sits inside the source root.
var ErrTargetInsideSource = errors.New("backup: mirror target must not be inside the source library")

// Mirror copies src into dst incrementally. Source metadata directories are
// skipped unless opts.IncludeMeta; target orphans are retained unless
// opts.Prune. When opts.Apply is false nothing is written, including the
// manifest.
func Mirror(src, dst string, opts Options) (MirrorReport, error) {
	rep := MirrorReport{Source: filepath.Clean(src), Target: filepath.Clean(dst), DryRun: !opts.Apply, Pruned: opts.Prune}

	info, err := os.Stat(rep.Source)
	if err != nil {
		return rep, err
	}
	if !info.IsDir() {
		return rep, fmt.Errorf("backup: %s is not a directory", rep.Source)
	}
	absSrc, _ := filepath.Abs(rep.Source)
	absDst, _ := filepath.Abs(rep.Target)
	if absDst == absSrc || within(absSrc, absDst) {
		return rep, ErrTargetInsideSource
	}

	if existing, err := os.Stat(rep.Target); err == nil && existing.IsDir() {
		manifestPath := filepath.Join(rep.Target, ManifestName)
		if _, err := os.Stat(manifestPath); errors.Is(err, os.ErrNotExist) {
			entries, _ := os.ReadDir(rep.Target)
			if len(entries) > 0 && !opts.Force {
				return rep, ErrNotMirror
			}
		}
	}

	old, err := readManifest(rep.Target)
	if err != nil {
		return rep, err
	}

	current := map[string]Entry{}
	_ = filepath.WalkDir(rep.Source, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			rep.Failed = append(rep.Failed, Failure{Rel: relOf(rep.Source, path), Error: err.Error()})
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel := relOf(rep.Source, path)
		if rel == ManifestName || rel == ".git" || strings.HasPrefix(rel, ".git/") {
			return nil
		}
		if skippedRel(rel, opts.IncludeMeta) {
			rep.Skipped = append(rep.Skipped, rel)
			return nil
		}
		entry, err := hashEntry(path, rel)
		if err != nil {
			rep.Failed = append(rep.Failed, Failure{Rel: rel, Error: err.Error()})
			return nil
		}
		current[rel] = entry

		prev, tracked := old.Files[rel]
		sourceMatches := tracked && prev.SHA256 == entry.SHA256 && prev.Size == entry.Size
		needsCopy := !sourceMatches
		if sourceMatches && opts.Apply {
			target := filepath.Join(rep.Target, filepath.FromSlash(rel))
			if tgt, err := hashEntry(target, rel); err != nil || tgt.SHA256 != prev.SHA256 {
				// Manifest validation: a missing or tampered target is restored.
				needsCopy = true
			}
		}
		if !needsCopy {
			rep.Unchanged = append(rep.Unchanged, rel)
			return nil
		}
		rep.Copied = append(rep.Copied, rel)
		if opts.Apply {
			if err := copyFile(filepath.Join(rep.Target, filepath.FromSlash(rel)), path); err != nil {
				rep.Failed = append(rep.Failed, Failure{Rel: rel, Error: err.Error()})
				return nil
			}
		}
		return nil
	})

	orphans := []string{}
	for rel := range old.Files {
		if _, ok := current[rel]; !ok {
			orphans = append(orphans, rel)
		}
	}
	sort.Strings(orphans)
	for _, rel := range orphans {
		target := filepath.Join(rep.Target, filepath.FromSlash(rel))
		if opts.Prune && opts.Apply {
			if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
				rep.Failed = append(rep.Failed, Failure{Rel: rel, Error: err.Error()})
				continue
			}
			rep.Removed = append(rep.Removed, rel)
		} else {
			rep.Orphans = append(rep.Orphans, rel)
		}
	}

	if opts.Apply {
		// Retained orphans stay tracked in the manifest so a later --prune
		// pass can still remove them; pruned orphans are dropped instead.
		files := make(map[string]Entry, len(current)+len(old.Files))
		for k, v := range current {
			files[k] = v
		}
		for rel, entry := range old.Files {
			if _, ok := current[rel]; !ok && !(opts.Prune && opts.Apply) {
				files[rel] = entry
			}
		}
		manifest := Manifest{Version: 1, Source: rep.Source, Files: files}
		if err := writeManifest(rep.Target, manifest); err != nil {
			return rep, err
		}
	}

	sort.Strings(rep.Copied)
	sort.Strings(rep.Unchanged)
	sort.Strings(rep.Removed)
	sort.Strings(rep.Skipped)
	return rep, nil
}

func relOf(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(rel)
}

func within(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return rel != "." && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel)
}

func skippedRel(rel string, includeMeta bool) bool {
	if includeMeta {
		return false
	}
	for _, p := range DefaultSkippedPrefixes {
		if rel == p || strings.HasPrefix(rel, p+"/") {
			return true
		}
	}
	return false
}

func hashEntry(path, rel string) (Entry, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Entry{}, err
	}
	f, err := os.Open(path)
	if err != nil {
		return Entry{}, err
	}
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return Entry{}, err
	}
	return Entry{
		Rel:    rel,
		Size:   info.Size(),
		Mtime:  info.ModTime().UnixNano(),
		SHA256: hex.EncodeToString(sum.Sum(nil)),
	}, nil
}

func copyFile(dest, src string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dest, data, 0o644)
}

func readManifest(target string) (Manifest, error) {
	manifest := Manifest{Files: map[string]Entry{}}
	data, err := os.ReadFile(filepath.Join(target, ManifestName))
	if errors.Is(err, os.ErrNotExist) {
		return manifest, nil
	}
	if err != nil {
		return manifest, err
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return manifest, fmt.Errorf("backup: cannot parse %s: %w", ManifestName, err)
	}
	if manifest.Files == nil {
		manifest.Files = map[string]Entry{}
	}
	return manifest, nil
}

func writeManifest(target string, manifest Manifest) error {
	if err := os.MkdirAll(target, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(filepath.Join(target, ManifestName), data, 0o644)
}

// ---- git snapshot ----

// GitReport describes the result of a git snapshot command.
type GitReport struct {
	Root          string   `json:"root"`
	Mode          string   `json:"mode"`
	Clean         bool     `json:"clean"`
	Changed       []string `json:"changed"`
	Committed     bool     `json:"committed"`
	CommitMessage string   `json:"commitMessage"`
	MissingGit    bool     `json:"missingGit"`
	DryRun        bool     `json:"dryRun"`
	Output        string   `json:"output,omitempty"`
}

// ErrNoGit means the system has no git binary; the mirror command is the
// supported fallback.
var ErrNoGit = errors.New("backup: system git not found; use `gedit backup mirror` for a plain copy snapshot")

// Overridable for tests.
var lookPath = exec.LookPath
var execCommand = exec.Command

// Git maintains a git snapshot repository at root. Mode is "init", "commit"
// or "status". Commit and init are writes skipped in dry-run; status is
// read-only. A missing git binary returns ErrNoGit so the CLI can suggest
// mirroring instead.
func Git(root, mode string, opts Options) (GitReport, error) {
	rep := GitReport{Root: filepath.Clean(root), Mode: mode, DryRun: !opts.Apply}
	if _, err := lookPath("git"); err != nil {
		rep.MissingGit = true
		return rep, ErrNoGit
	}
	switch mode {
	case "init":
		return gitInit(rep, opts)
	case "commit":
		return gitCommit(rep, opts)
	case "status":
		return gitStatus(rep)
	default:
		return rep, fmt.Errorf("backup: unknown git mode %q (init, commit, status)", mode)
	}
}

func gitInit(rep GitReport, opts Options) (GitReport, error) {
	if !opts.Apply {
		return rep, nil
	}
	if out, err := runGit(rep.Root, "init"); err != nil {
		return rep, err
	} else {
		rep.Output = out
	}
	if err := writeGitignore(rep.Root); err != nil {
		return rep, err
	}
	return rep, nil
}

func gitCommit(rep GitReport, opts Options) (GitReport, error) {
	status, err := gitStatus(rep)
	if err != nil {
		return rep, err
	}
	rep.Changed = status.Changed
	rep.Clean = len(status.Changed) == 0
	if rep.Clean {
		return rep, nil
	}
	if !opts.Apply {
		return rep, nil
	}
	if _, err := runGit(rep.Root, "add", "-A"); err != nil {
		return rep, err
	}
	msg := "snapshot " + time.Now().Format(time.RFC3339)
	if out, err := runGit(rep.Root, "-c", "user.name=Gedit", "-c", "user.email=gedit@local", "commit", "-m", msg); err != nil {
		return rep, err
	} else {
		rep.Output = out
	}
	rep.Committed = true
	rep.CommitMessage = msg
	return rep, nil
}

func gitStatus(rep GitReport) (GitReport, error) {
	out, err := runGit(rep.Root, "status", "--porcelain")
	if err != nil {
		return rep, fmt.Errorf("backup: not a git repository? run `gedit backup git --init`: %w", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			rep.Changed = append(rep.Changed, line)
		}
	}
	rep.Clean = len(rep.Changed) == 0
	rep.Output = out
	return rep, nil
}

func runGit(dir string, args ...string) (string, error) {
	cmd := execCommand("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

const gitignoreBody = `# Gedit metadata excluded from snapshot commits
.gedit/versions/
.gedit/trash/
.trash/
.writing/
`

func writeGitignore(root string) error {
	path := filepath.Join(root, ".gitignore")
	existing, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	has := map[string]bool{}
	for _, line := range strings.Split(string(existing), "\n") {
		has[strings.TrimSpace(line)] = true
	}
	var additions []string
	for _, line := range strings.Split(strings.TrimSpace(gitignoreBody), "\n") {
		if !has[line] && line != "" && !strings.HasPrefix(line, "#") {
			additions = append(additions, line)
		}
	}
	if len(additions) == 0 && len(existing) > 0 {
		return nil
	}
	var sb strings.Builder
	sb.WriteString(strings.TrimRight(string(existing), "\n"))
	if len(existing) > 0 {
		sb.WriteString("\n")
	}
	for _, a := range additions {
		sb.WriteString(a + "\n")
	}
	return os.WriteFile(path, []byte(sb.String()), 0o644)
}
