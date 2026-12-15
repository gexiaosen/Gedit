package importer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const logseqSample = `title:: 会议纪要
tags:: 产品, 开发

- TODO 写周报 [[周报模板]] 引用 ((abc123456789012 "见备注"))
- DONE 买咖啡
  - 嵌套子项
- WAITING 等回复 ((deadbeefdeadbeef))
`

func TestConvertLogseqFrontMatterTasksLinksAndRefs(t *testing.T) {
	got := string(ConvertLogseq("pages/meeting.md", []byte(logseqSample)))

	if !strings.Contains(got, "---\ntitle: 会议纪要\ntags: 产品, 开发\n---") {
		t.Errorf("front matter not emitted:\n%s", got)
	}
	if !strings.Contains(got, "- [ ] TODO 写周报 [[周报模板]] 引用 见备注") {
		t.Errorf("open task / wikilink / labelled block-ref lost:\n%s", got)
	}
	if !strings.Contains(got, "- [x] DONE 买咖啡") {
		t.Errorf("closed task lost:\n%s", got)
	}
	if !strings.Contains(got, "  - 嵌套子项") {
		t.Errorf("nested list indentation lost:\n%s", got)
	}
	if strings.Contains(got, "((") {
		t.Errorf("bare block ref should degrade to empty, got:\n%s", got)
	}
	if !strings.Contains(got, "[[周报模板]]") {
		t.Errorf("wikilink lost:\n%s", got)
	}
}

func TestConvertLogseqOnlyMovesTopProperties(t *testing.T) {
	in := "- TODO 先有列表\nprop:: 不应进 front matter\n"
	got := string(ConvertLogseq("pages/x.md", []byte(in)))
	if strings.Contains(got, "---") {
		t.Errorf("property after a list item must stay inline:\n%s", got)
	}
}

func TestImportLogseqPagesJournalsAndConfigSkip(t *testing.T) {
	src := t.TempDir()
	writeFile(t, filepath.Join(src, "logseq", "config.edn"), `{:enabled? true}`)
	writeFile(t, filepath.Join(src, "pages", "meeting.md"), logseqSample)
	writeFile(t, filepath.Join(src, "journals", "2024_01_15.md"), "- DOING 今日记录 [[另一页]]\n")

	dst := t.TempDir()
	rep, err := Import(src, dst, SourceLogseq)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Imported) != 2 {
		t.Fatalf("Imported = %v", rep.Imported)
	}
	if len(rep.Skipped) != 1 || rep.Skipped[0] != "logseq" {
		t.Fatalf("config dir should be skipped, Skipped = %v", rep.Skipped)
	}

	body, err := os.ReadFile(filepath.Join(dst, "pages", "meeting.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "- [ ] TODO") {
		t.Errorf("logseq page not converted:\n%s", body)
	}
	journal, err := os.ReadFile(filepath.Join(dst, "journals", "2024_01_15.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(journal), "- [ ] DOING") || !strings.Contains(string(journal), "[[另一页]]") {
		t.Errorf("journal entry not converted:\n%s", journal)
	}
}

func TestImportIAWriterTxtBecomesMarkdown(t *testing.T) {
	src := t.TempDir()
	writeFile(t, filepath.Join(src, "Notes", "关于.txt"), "一段纯文本，保留 #标签 与目录结构\n")
	writeFile(t, filepath.Join(src, "Notes", "已有的.md"), "# Markdown 笔记\n")

	dst := t.TempDir()
	rep, err := Import(src, dst, SourceIWriter)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Imported) != 2 {
		t.Fatalf("Imported = %v", rep.Imported)
	}
	if _, err := os.Stat(filepath.Join(dst, "Notes", "关于.md")); err != nil {
		t.Fatalf("txt note should land as .md: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "Notes", "关于.txt")); !os.IsNotExist(err) {
		t.Error("txt extension should be rewritten")
	}
	body, _ := os.ReadFile(filepath.Join(dst, "Notes", "关于.md"))
	if !strings.Contains(string(body), "#标签") {
		t.Errorf("iA tag lost:\n%s", body)
	}

	// Detection: a folder of plain prose with .txt notes is iA Writer.
	if got := Detect(src); got != SourceIWriter {
		t.Errorf("Detect(iA) = %v, want SourceIWriter", got)
	}
}
