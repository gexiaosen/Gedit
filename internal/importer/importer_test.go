package importer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestImportEmptyDirectory(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	rep, err := Import(src, dst, SourceGeneric)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Imported) != 0 || len(rep.Skipped) != 0 || len(rep.Attachments) != 0 {
		t.Fatalf("empty import = %+v", rep)
	}
}

func TestImportObsidianKeepsLinksFrontMatterAndLayout(t *testing.T) {
	src := t.TempDir()
	writeFile(t, filepath.Join(src, ".obsidian", "app.json"), `{"theme":"dark"}`)
	writeFile(t, filepath.Join(src, "笔记.md"), "---\ntags: [测试]\naliases: [别名]\n---\n# 笔记\n链接 [[另一篇]] 和嵌入 ![[pic.png]]\n")
	writeFile(t, filepath.Join(src, "子目录", "嵌套.md"), "# 嵌套\n[[笔记]]\n")
	writeFile(t, filepath.Join(src, "attachments", "pic.png"), "\x89PNG\r\n")

	dst := t.TempDir()
	rep, err := Import(src, dst, SourceObsidian)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Imported) != 2 {
		t.Fatalf("Imported = %v", rep.Imported)
	}
	if len(rep.Attachments) != 1 || rep.Attachments[0] != filepath.ToSlash(filepath.Join(".assets", "attachments", "pic.png")) {
		t.Fatalf("Attachments = %v", rep.Attachments)
	}
	if len(rep.Skipped) != 1 || !strings.HasPrefix(rep.Skipped[0], ".obsidian") {
		t.Fatalf("Skipped = %v", rep.Skipped)
	}

	note, err := os.ReadFile(filepath.Join(dst, "笔记.md"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(note)
	if !strings.Contains(got, "[[另一篇]]") || !strings.Contains(got, "![[pic.png]]") {
		t.Fatalf("wikilinks lost:\n%s", got)
	}
	if !strings.Contains(got, "tags: [测试]") || !strings.Contains(got, "aliases: [别名]") {
		t.Fatalf("front matter lost:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(dst, "子目录", "嵌套.md")); err != nil {
		t.Fatalf("directory layout not preserved: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, ".assets", "attachments", "pic.png")); err != nil {
		t.Fatalf("attachment not copied: %v", err)
	}
}

func TestImportCollisionNeverOverwrites(t *testing.T) {
	src := t.TempDir()
	writeFile(t, filepath.Join(src, "笔记.md"), "# 新文档\n")
	writeFile(t, filepath.Join(src, "pic.png"), "NEWIMG")

	dst := t.TempDir()
	writeFile(t, filepath.Join(dst, "笔记.md"), "OLD")
	writeFile(t, filepath.Join(dst, ".assets", "pic.png"), "OLDIMG")

	rep, err := Import(src, dst, SourceGeneric)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Imported) != 1 || rep.Imported[0] != "笔记 2.md" {
		t.Fatalf("Imported = %v", rep.Imported)
	}
	if len(rep.Attachments) != 1 || rep.Attachments[0] != filepath.ToSlash(filepath.Join(".assets", "pic 2.png")) {
		t.Fatalf("Attachments = %v", rep.Attachments)
	}

	if old, _ := os.ReadFile(filepath.Join(dst, "笔记.md")); string(old) != "OLD" {
		t.Fatalf("existing document overwritten: %q", old)
	}
	if old, _ := os.ReadFile(filepath.Join(dst, ".assets", "pic.png")); string(old) != "OLDIMG" {
		t.Fatalf("existing attachment overwritten: %q", old)
	}
}

func TestImportBadFrontMatterCopiedVerbatim(t *testing.T) {
	src := t.TempDir()
	body := "---\ntags: [未闭合\n正文 [[双链]]\n"
	writeFile(t, filepath.Join(src, "bad.md"), body)

	dst := t.TempDir()
	if _, err := Import(src, dst, SourceGeneric); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dst, "bad.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != body {
		t.Fatalf("bad front matter rewritten:\n%q", got)
	}
}

func TestDetect(t *testing.T) {
	obs := t.TempDir()
	if err := os.MkdirAll(filepath.Join(obs, ".obsidian"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := Detect(obs); got != SourceObsidian {
		t.Fatalf("Detect(obsidian) = %v", got)
	}
	log := t.TempDir()
	if err := os.MkdirAll(filepath.Join(log, "logseq"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := Detect(log); got != SourceLogseq {
		t.Fatalf("Detect(logseq) = %v", got)
	}
	plain := t.TempDir()
	if got := Detect(plain); got != SourceGeneric {
		t.Fatalf("Detect(generic) = %v", got)
	}
}

func TestImportRejectsFileSource(t *testing.T) {
	src := filepath.Join(t.TempDir(), "not-a-dir.md")
	writeFile(t, src, "# x\n")
	if _, err := Import(src, t.TempDir(), SourceGeneric); err == nil {
		t.Fatal("expected an error for a file source")
	}
}
