package backup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type scriptedRunner struct {
	calls   [][]string
	outputs map[string]string
	errs    map[string]error
}

func (f *scriptedRunner) Run(dir string, args ...string) (string, error) {
	f.calls = append(f.calls, args)
	key := strings.Join(args, " ")
	return f.outputs[key], f.errs[key]
}

func installFakeGit(t *testing.T, f *scriptedRunner) {
	t.Helper()
	oldLook := lookPath
	oldRunner := gitRunner
	lookPath = func(file string) (string, error) { return "/usr/bin/git", nil }
	gitRunner = f
	t.Cleanup(func() {
		lookPath = oldLook
		gitRunner = oldRunner
	})
}

func TestGitRemoteAddPersistsConfigAndSyncsRunner(t *testing.T) {
	f := &scriptedRunner{outputs: map[string]string{"remote": ""}}
	installFakeGit(t, f)
	root := t.TempDir()

	rep, err := GitRemoteAdd(root, "origin", "https://example.invalid/notes.git")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Remotes["origin"] != "https://example.invalid/notes.git" {
		t.Fatalf("remotes = %+v", rep.Remotes)
	}
	var foundAdd, foundSetURL bool
	for _, c := range f.calls {
		switch strings.Join(c, " ") {
		case "remote add origin https://example.invalid/notes.git":
			foundAdd = true
		case "remote set-url origin https://example.invalid/notes.git":
			foundSetURL = true
		}
	}
	if !foundAdd {
		t.Fatalf("remote add call missing: %v", f.calls)
	}

	// Second add updates URL through set-url.
	f.outputs["remote"] = "origin"
	if _, err := GitRemoteAdd(root, "origin", "https://example.invalid/notes2.git"); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.calls {
		if strings.Join(c, " ") == "remote set-url origin https://example.invalid/notes2.git" {
			foundSetURL = true
		}
	}
	if !foundSetURL {
		t.Fatalf("set-url call missing: %v", f.calls)
	}
	if data, _ := os.ReadFile(GitConfigFileAbs(root)); !strings.Contains(string(data), "notes2.git") {
		t.Fatalf("config not persisted: %s", data)
	}
}

func TestGitPushParsesAheadBehindAndPushes(t *testing.T) {
	f := &scriptedRunner{outputs: map[string]string{
		"rev-list --left-right --count origin/main...HEAD": "0\t2",
		"push -u origin main":                              "To example.invalid:notes.git main -> main",
	}}
	installFakeGit(t, f)
	root := t.TempDir()
	if _, err := GitRemoteAdd(root, "origin", "https://example.invalid/notes.git"); err != nil {
		t.Fatal(err)
	}
	f.calls = nil

	rep, err := GitPush(root, "origin", "main", true)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Pushed || rep.Ahead != 2 || rep.Behind != 0 {
		t.Fatalf("rep = %+v", rep)
	}
	var pushed bool
	for _, c := range f.calls {
		if strings.Join(c, " ") == "push -u origin main" {
			pushed = true
		}
	}
	if !pushed {
		t.Fatalf("push call missing: %v", f.calls)
	}
}

func TestGitPushDryRunDoesNotPush(t *testing.T) {
	f := &scriptedRunner{outputs: map[string]string{
		"rev-list --left-right --count origin/main...HEAD": "1\t3",
	}}
	installFakeGit(t, f)
	root := t.TempDir()
	_, _ = GitRemoteAdd(root, "origin", "https://example.invalid/notes.git")

	rep, err := GitPush(root, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Pushed || !rep.DryRun || rep.Ahead != 3 || rep.Behind != 1 {
		t.Fatalf("rep = %+v", rep)
	}
	for _, c := range f.calls {
		if c[0] == "push" {
			t.Fatalf("dry-run must not push: %v", c)
		}
	}
}

func TestGitPushFailureKeepsOriginalErrorTail(t *testing.T) {
	f := &scriptedRunner{
		outputs: map[string]string{
			"rev-list --left-right --count origin/main...HEAD": "0\t1",
			"push -u origin main":                              "Enumerating objects: 5, done.\nerror: failed to push some refs to 'https://example.invalid/notes.git'\n! [rejected] main -> main (fetch first)",
		},
		errs: map[string]error{"push -u origin main": errors.New("exit status 1")},
	}
	installFakeGit(t, f)
	root := t.TempDir()
	_, _ = GitRemoteAdd(root, "origin", "https://example.invalid/notes.git")

	rep, err := GitPush(root, "origin", "main", true)
	if err == nil {
		t.Fatal("push error must propagate")
	}
	if rep.Pushed {
		t.Fatal("pushed on failure")
	}
	if !strings.Contains(rep.ErrorTail, "[rejected]") {
		t.Fatalf("error tail lost: %q", rep.ErrorTail)
	}
	if !strings.Contains(err.Error(), "rejected") {
		t.Fatalf("error should carry tail: %v", err)
	}
}

func TestGitPushMissingGitSuggestsMirror(t *testing.T) {
	oldLook := lookPath
	defer func() { lookPath = oldLook }()
	lookPath = func(file string) (string, error) { return "", errors.New("no git") }

	rep, err := GitPush(t.TempDir(), "origin", "main", true)
	if !errors.Is(err, ErrNoGit) || !rep.MissingGit {
		t.Fatalf("rep=%+v err=%v", rep, err)
	}
}

func TestGitPushUnknownRemoteErrors(t *testing.T) {
	f := &scriptedRunner{}
	installFakeGit(t, f)
	if _, err := GitPush(t.TempDir(), "nope", "main", true); err == nil {
		t.Fatal("unknown remote must error")
	}
}

func GitConfigFileAbs(root string) string { return filepath.Join(root, GitConfigFile) }
