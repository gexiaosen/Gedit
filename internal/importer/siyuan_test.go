package importer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSiyuanWorkspace(t *testing.T, root string) {
	t.Helper()
	writeFile(t, filepath.Join(root, "conf", "conf.json"), `{"lang":"zh_CN"}`)
	good := `{
		"title": "我的笔记",
		"blocks": [
			{"type":"heading","level":2,"text":"小节标题"},
			{"type":"paragraph","text":"正文一段"},
			{"type":"list","items":[{"type":"listitem","text":"完成项","checked":true},{"type":"listitem","text":"待办项","checked":false}]},
			{"type":"quote","children":[{"type":"paragraph","text":"引用内容"}]},
			{"type":"code","lang":"go","code":"fmt.Println(1)"},
			{"type":"table","rows":[["名称","值"],["A","1"]]},
			{"type":"image","src":"assets/pic.png","alt":"示意"}
		]
	}`
	writeFile(t, filepath.Join(root, "data", "笔记.sy"), good)
	table := `{"blocks":[{"type":"heading","level":3,"text":"嵌套表格"},{"type":"table","cells":[["X","Y"],["2","3"]]}]}`
	writeFile(t, filepath.Join(root, "data", "子目录", "表格.sy"), table)
	writeFile(t, filepath.Join(root, "data", "assets", "pic.png"), "\x89PNG\r\n")
	writeFile(t, filepath.Join(root, "data", "损坏.sy"), `{not json`)
	writeFile(t, filepath.Join(root, "data", "随便.txt"), "忽略的文件")
}

func TestImportSiyuanDryRunWritesNothing(t *testing.T) {
	src := t.TempDir()
	writeSiyuanWorkspace(t, src)
	dst := t.TempDir()

	rep, err := ImportSiyuan(src, dst, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Docs) != 2 {
		t.Fatalf("planned docs = %v", rep.Docs)
	}
	if len(rep.Attachments) != 1 {
		t.Fatalf("planned attachments = %v", rep.Attachments)
	}
	if len(rep.Failed) != 1 || !strings.Contains(rep.Failed[0].Rel, "损坏") {
		t.Fatalf("failed = %+v", rep.Failed)
	}
	entries, _ := os.ReadDir(dst)
	if len(entries) != 0 {
		t.Fatalf("dry-run wrote %d entries: %v", len(entries), entries)
	}
	if rep.ReportPath != "" {
		t.Fatalf("dry-run must not write a report: %s", rep.ReportPath)
	}
}

func TestImportSiyuanConvertsBlocksAndPlacesAssets(t *testing.T) {
	src := t.TempDir()
	writeSiyuanWorkspace(t, src)
	dst := t.TempDir()

	rep, err := ImportSiyuan(src, dst, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Docs) != 2 {
		t.Fatalf("docs = %v", rep.Docs)
	}
	if len(rep.Failed) != 1 {
		t.Fatalf("failed = %+v", rep.Failed)
	}
	if !strings.Contains(rep.Failed[0].Error, "parsing") {
		t.Fatalf("bad JSON error lost: %+v", rep.Failed[0])
	}

	main, err := os.ReadFile(filepath.Join(dst, "笔记.md"))
	if err != nil {
		t.Fatal(err)
	}
	md := string(main)
	for _, want := range []string{
		"# 我的笔记", "## 小节标题", "正文一段",
		"- [x] 完成项", "- [ ] 待办项", "> 引用内容",
		"```go", "fmt.Println(1)", "| A | 1 |",
		"![示意](.assets/pic.png)",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}

	if _, err := os.Stat(filepath.Join(dst, ".assets", "pic.png")); err != nil {
		t.Fatalf("asset not placed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "子目录", "表格.md")); err != nil {
		t.Fatalf("nested doc not placed: %v", err)
	}

	if rep.ReportPath == "" || !strings.HasPrefix(filepath.Base(rep.ReportPath), "siyuan-import-") {
		t.Fatalf("report path = %q", rep.ReportPath)
	}
	if data, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(rep.ReportPath))); err != nil {
		t.Fatal(err)
	} else if !strings.Contains(string(data), "损坏.sy") {
		t.Errorf("report does not list the failed document:\n%s", data)
	}
}

func TestImportSiyuanRejectsPlainDirectory(t *testing.T) {
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := ImportSiyuan(src, t.TempDir(), true); err == nil {
		t.Fatal("expected a workspace detection error")
	}
	if DetectSiyuan(src) {
		t.Fatal("plain directory must not be detected as SiYuan")
	}
}

func TestImportSiyuanAssetCollisionIsRenamed(t *testing.T) {
	src := t.TempDir()
	writeSiyuanWorkspace(t, src)
	dst := t.TempDir()
	// Existing attachment at the planned destination must not be overwritten.
	if err := os.MkdirAll(filepath.Join(dst, ".assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, ".assets", "pic.png"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := ImportSiyuan(src, dst, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Attachments) != 1 || rep.Attachments[0] == ".assets/pic.png" {
		t.Fatalf("attachment should be renamed: %v", rep.Attachments)
	}
	old, _ := os.ReadFile(filepath.Join(dst, ".assets", "pic.png"))
	if string(old) != "old" {
		t.Fatal("existing attachment was overwritten")
	}
}
