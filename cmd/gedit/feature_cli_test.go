package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSiYuanWorkspace(t *testing.T, root string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, "conf"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "data", "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	doc := `{"title":"CLI 笔记","blocks":[{"type":"heading","level":1,"text":"小节"},{"type":"image","src":"assets/pic.png","alt":"图"}]}`
	if err := os.WriteFile(filepath.Join(root, "data", "笔记.sy"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "data", "assets", "pic.png"), []byte("\x89PNG\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCLIImportSiyuanDryRun(t *testing.T) {
	lib := t.TempDir()
	ws := t.TempDir()
	writeSiYuanWorkspace(t, ws)

	code, out, _ := runCLI(t, lib, "import", "siyuan", ws, "--dest", lib, "--dry-run")
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "dry-run") {
		t.Errorf("output = %s", out)
	}
	entries, _ := os.ReadDir(lib)
	if len(entries) != 0 {
		t.Fatalf("dry-run wrote library: %v", entries)
	}
}

func TestCLIImportSiyuanApplyReport(t *testing.T) {
	lib := t.TempDir()
	ws := t.TempDir()
	writeSiYuanWorkspace(t, ws)

	code, out, _ := runCLI(t, lib, "import", "siyuan", ws, "--dest", lib, "--apply")
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(lib, "笔记.md")); err != nil {
		t.Fatalf("doc missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(lib, ".assets", "pic.png")); err != nil {
		t.Fatalf("asset missing: %v", err)
	}
	if !strings.Contains(out, "报告:") {
		t.Errorf("report path missing: %s", out)
	}
}

func TestCLIFontListMarksCJK(t *testing.T) {
	lib := t.TempDir()
	code, out, _ := runCLI(t, lib, "font", "list")
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "PingFang SC\tCJK=yes") {
		t.Errorf("PingFang CJK mark missing: %s", out)
	}
	if !strings.Contains(out, "Roboto\tCJK=no") {
		t.Errorf("Roboto CJK mark missing: %s", out)
	}
}

func TestCLIPluginInstallClaudePrint(t *testing.T) {
	lib := t.TempDir()
	code, out, _ := runCLI(t, lib, "plugin", "install", "claude", "--print")
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	for _, want := range []string{"mcpServers", "gedit", "command", "args", `"serve"`, "重启 Claude Code"} {
		if !strings.Contains(out, want) {
			t.Errorf("claude output missing %q: %s", want, out)
		}
	}
	if _, err := os.Stat(".mcp.json"); err == nil {
		t.Fatal("--print must not write .mcp.json")
	}
}

func TestCLIPluginInstallCodexPrint(t *testing.T) {
	lib := t.TempDir()
	code, out, _ := runCLI(t, lib, "plugin", "install", "codex", "--print")
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	for _, want := range []string{"[mcp_servers.gedit]", "command =", "AGENTS.md", "重启 Codex"} {
		if !strings.Contains(out, want) {
			t.Errorf("codex output missing %q: %s", want, out)
		}
	}
}

func TestCLIBackupMirrorDryRun(t *testing.T) {
	lib := seededLibrary(t)
	target := t.TempDir()

	code, out, _ := runCLI(t, lib, "backup", "mirror", target, "--dry-run")
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	entries, _ := os.ReadDir(target)
	if len(entries) != 0 {
		t.Fatalf("dry-run mirror wrote target: %v", entries)
	}
}

func TestCLIBackupMirrorApplyGuards(t *testing.T) {
	lib := seededLibrary(t)

	// Target inside the library is rejected.
	inside := filepath.Join(lib, "nested-mirror")
	code, _, _ := runCLI(t, lib, "backup", "mirror", inside, "--apply", "--force")
	if code == 0 {
		t.Fatal("target inside source should be rejected")
	}

	// A non-empty non-mirror directory is rejected without --force.
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "random.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, _ = runCLI(t, lib, "backup", "mirror", other, "--apply")
	if code == 0 {
		t.Fatal("non-empty non-mirror target should be rejected")
	}
}
