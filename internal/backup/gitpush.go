package backup

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// GitRunner abstracts the git subprocess so push argument assembly and the
// ahead/behind accounting can be tested with a fake runner instead of a real
// repository.
type GitRunner interface {
	Run(dir string, args ...string) (string, error)
}

type execGitRunner struct{}

func (execGitRunner) Run(dir string, args ...string) (string, error) {
	cmd := execCommand("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// gitRunner is overridable in tests; production uses the real git binary.
var gitRunner GitRunner = execGitRunner{}

// gitBackupConfig persists remote names/URLs and the default branch beside
// the library snapshot repository. It is separate from the mirror manifest.
type gitBackupConfig struct {
	Remotes map[string]string `json:"remotes"`
	Branch  string            `json:"branch"`
}

// GitConfigFile is the remote backup configuration relative to the library.
const GitConfigFile = ".gedit/git-backup.json"

// PushReport describes a remote-add, push or status result.
type PushReport struct {
	Root       string            `json:"root"`
	Mode       string            `json:"mode"`
	Remote     string            `json:"remote"`
	Branch     string            `json:"branch"`
	Remotes    map[string]string `json:"remotes"`
	Ahead      int               `json:"ahead"`
	Behind     int               `json:"behind"`
	Pushed     bool              `json:"pushed"`
	MissingGit bool              `json:"missingGit"`
	DryRun     bool              `json:"dryRun"`
	Output     string            `json:"output,omitempty"`
	// ErrorTail keeps the last git stderr/stdout lines on failure so the CLI
	// can show the original git error instead of swallowing it.
	ErrorTail string `json:"errorTail,omitempty"`
}

func loadGitConfig(root string) gitBackupConfig {
	cfg := gitBackupConfig{Remotes: map[string]string{}}
	data, err := os.ReadFile(filepath.Join(root, GitConfigFile))
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(data, &cfg)
	if cfg.Remotes == nil {
		cfg.Remotes = map[string]string{}
	}
	return cfg
}

func saveGitConfig(root string, cfg gitBackupConfig) error {
	if err := os.MkdirAll(filepath.Dir(filepath.Join(root, GitConfigFile)), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(filepath.Join(root, GitConfigFile), data, 0o644)
}

// GitRemoteAdd records a remote and synchronizes it with the git snapshot
// repository when git is available. Re-adding a name updates its URL.
func GitRemoteAdd(root, name, url string) (PushReport, error) {
	rep := PushReport{Root: filepath.Clean(root), Mode: "remote-add", Remote: name}
	name = strings.TrimSpace(name)
	url = strings.TrimSpace(url)
	if name == "" || url == "" {
		return rep, errors.New("backup: remote add 需要 <名称> 和 <URL>")
	}
	if strings.ContainsAny(name, " \t\n") {
		return rep, errors.New("backup: remote 名称不能含空白")
	}
	cfg := loadGitConfig(root)
	cfg.Remotes[name] = url
	if err := saveGitConfig(root, cfg); err != nil {
		return rep, err
	}
	rep.Remotes = cfg.Remotes

	if _, err := lookPath("git"); err != nil {
		rep.MissingGit = true
		return rep, nil
	}
	// The saved configuration is the source of truth; syncing the git remote
	// is best-effort here. A missing snapshot repository (or any remote
	// sync failure) must not discard the persisted remote record.
	existing, _ := gitRunner.Run(root, "remote")
	remotes := map[string]bool{}
	for _, r := range strings.Fields(existing) {
		remotes[r] = true
	}
	var out string
	var err error
	if remotes[name] {
		out, err = gitRunner.Run(root, "remote", "set-url", name, url)
	} else {
		out, err = gitRunner.Run(root, "remote", "add", name, url)
	}
	rep.Output = out
	if err != nil {
		rep.ErrorTail = tailLines(out, 10)
	}
	return rep, nil
}

// GitPush pushes the local snapshot branch to a configured remote. Push is
// explicit: nothing here runs on snapshot commit. Dry-run reports ahead and
// behind without pushing. A missing git binary returns ErrNoGit so the CLI
// can suggest the mirror fallback.
func GitPush(root, remote, branch string, apply bool) (PushReport, error) {
	rep := PushReport{Root: filepath.Clean(root), Mode: "push", DryRun: !apply}
	if _, err := lookPath("git"); err != nil {
		rep.MissingGit = true
		return rep, ErrNoGit
	}
	cfg := loadGitConfig(root)
	if remote = strings.TrimSpace(remote); remote == "" {
		remote = "origin"
	}
	if branch = strings.TrimSpace(branch); branch == "" {
		branch = cfg.Branch
	}
	if branch == "" {
		branch = "main"
	}
	if _, ok := cfg.Remotes[remote]; !ok {
		return rep, fmt.Errorf("backup: 未配置远程 %q（先用 backup git remote add %s <url>）", remote, remote)
	}
	rep.Remote = remote
	rep.Branch = branch
	rep.Remotes = cfg.Remotes

	ahead, behind, err := aheadBehind(root, remote, branch)
	rep.Ahead, rep.Behind = ahead, behind
	if err != nil {
		rep.Output = err.Error()
	}
	if !apply {
		return rep, nil
	}
	out, err := gitRunner.Run(root, "push", "-u", remote, branch)
	rep.Output = out
	if err != nil {
		rep.ErrorTail = tailLines(out, 10)
		return rep, fmt.Errorf("backup: git push 失败: %s: %w", rep.ErrorTail, err)
	}
	rep.Pushed = true
	return rep, nil
}

// GitRemoteStatus reports configured remotes plus ahead/behind for the
// resolved remote/branch, without pushing.
func GitRemoteStatus(root, remote, branch string) (PushReport, error) {
	rep := PushReport{Root: filepath.Clean(root), Mode: "status"}
	cfg := loadGitConfig(root)
	if remote = strings.TrimSpace(remote); remote == "" {
		remote = "origin"
	}
	if branch = strings.TrimSpace(branch); branch == "" {
		branch = cfg.Branch
	}
	if branch == "" {
		branch = "main"
	}
	rep.Remote = remote
	rep.Branch = branch
	rep.Remotes = cfg.Remotes
	if _, ok := cfg.Remotes[remote]; !ok {
		return rep, nil
	}
	if _, err := lookPath("git"); err != nil {
		rep.MissingGit = true
		return rep, nil
	}
	ahead, behind, err := aheadBehind(root, remote, branch)
	rep.Ahead, rep.Behind = ahead, behind
	if err != nil {
		rep.Output = err.Error()
	}
	return rep, nil
}

// aheadBehind parses `git rev-list --left-right --count <remote>/<branch>...HEAD`
// as "behind ahead". Missing upstream ref leaves both at -1.
func aheadBehind(root, remote, branch string) (int, int, error) {
	ref := fmt.Sprintf("%s/%s...HEAD", remote, branch)
	out, err := gitRunner.Run(root, "rev-list", "--left-right", "--count", ref)
	if err != nil {
		return -1, -1, err
	}
	fields := strings.Fields(out)
	if len(fields) != 2 {
		return -1, -1, fmt.Errorf("unexpected rev-list output: %q", out)
	}
	behind, err1 := parseCount(fields[0])
	ahead, err2 := parseCount(fields[1])
	if err1 != nil || err2 != nil {
		return -1, -1, fmt.Errorf("unexpected rev-list output: %q", out)
	}
	return ahead, behind, nil
}

func parseCount(s string) (int, error) {
	var n int
	_, err := fmt.Sscanf(s, "%d", &n)
	return n, err
}

func tailLines(out string, n int) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
