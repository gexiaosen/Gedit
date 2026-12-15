package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// runCLI invokes the CLI against a temporary library and returns the exit
// code plus captured stdout / stderr.
func runCLI(t *testing.T, root string, args ...string) (int, string, string) {
	t.Helper()
	argv := append([]string{"--library", root}, args...)
	var out, err bytes.Buffer
	code := run(argv, &out, &err)
	return code, out.String(), err.String()
}

func writeDoc(t *testing.T, root, rel, text string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func seededLibrary(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeDoc(t, root, "Inbox.md", "# 收件箱\n里面提到 紫云英 计划。\n")
	writeDoc(t, root, "notes/Weekly.md", "# 周报\n这周的任务清单，GoLang 示例。\n")
	writeDoc(t, root, "notes/Today.xml",
		"<title>今日</title><p>归档目录下的 XML 文档，含 Quiet 字样。</p><h2>小节</h2>\n")
	writeDoc(t, root, "archive/Old.xml", "<title>旧闻</title><p>历史记录。</p>\n")
	writeDoc(t, root, "sketch.excalidraw", "{}\n")
	writeDoc(t, root, "ignore.txt", "纯文本不入库\n")
	return root
}

func relsFromLs(t *testing.T, out string) []string {
	t.Helper()
	var rels []string
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 3 {
			t.Fatalf("ls 行字段数 = %d, 期望 3: %q", len(fields), line)
		}
		rels = append(rels, fields[0])
	}
	return rels
}

func TestLs(t *testing.T) {
	root := seededLibrary(t)

	code, out, err := runCLI(t, root, "ls")
	if code != 0 {
		t.Fatalf("ls 退出码 = %d, stderr: %s", code, err)
	}
	rels := relsFromLs(t, out)
	want := []string{"archive/Old.xml", "Inbox.md", "notes/Today.xml", "notes/Weekly.md"}
	if !reflect.DeepEqual(rels, want) {
		t.Fatalf("ls = %v, 期望 %v", rels, want)
	}
	if strings.Contains(out, "sketch.excalidraw") {
		t.Errorf("默认 ls 不应列出不支持类型:\n%s", out)
	}

	// --all 显示不支持类型，且仍按路径升序。
	code, out, err = runCLI(t, root, "ls", "--all")
	if code != 0 {
		t.Fatalf("ls --all 退出码 = %d, stderr: %s", code, err)
	}
	all := relsFromLs(t, out)
	wantAll := []string{"archive/Old.xml", "Inbox.md", "notes/Today.xml", "notes/Weekly.md", "sketch.excalidraw"}
	if !reflect.DeepEqual(all, wantAll) {
		t.Fatalf("ls --all = %v, 期望 %v", all, wantAll)
	}

	// 路径前缀过滤。
	code, out, err = runCLI(t, root, "ls", "notes")
	if code != 0 {
		t.Fatalf("ls notes 退出码 = %d, stderr: %s", code, err)
	}
	if got := relsFromLs(t, out); !reflect.DeepEqual(got, []string{"notes/Today.xml", "notes/Weekly.md"}) {
		t.Fatalf("ls notes = %v", got)
	}
}

func TestCatMarkdown(t *testing.T) {
	root := t.TempDir()
	want := "第一行\n第二行\n第三行\n"
	writeDoc(t, root, "plain.md", want)

	code, out, err := runCLI(t, root, "cat", "plain.md")
	if code != 0 {
		t.Fatalf("cat 退出码 = %d, stderr: %s", code, err)
	}
	if out != want {
		t.Fatalf("cat md = %q, 期望原样输出 %q", out, want)
	}
}

func TestCatXML(t *testing.T) {
	root := seededLibrary(t)

	code, out, err := runCLI(t, root, "cat", "notes/Today.xml")
	if code != 0 {
		t.Fatalf("cat xml 退出码 = %d, stderr: %s", code, err)
	}
	for _, want := range []string{"归档目录下的 XML 文档", "## 小节"} {
		if !strings.Contains(out, want) {
			t.Errorf("cat xml 输出缺少 %q:\n%s", want, out)
		}
	}
}

func TestCatPlainStripsMetadata(t *testing.T) {
	root := t.TempDir()
	src := "<!-- gedit:table {\"caption\":\"清单\"} -->\n<!-- 保留注释 -->\n| A |\n| --- |\n"
	writeDoc(t, root, "meta.md", src)

	code, out, err := runCLI(t, root, "cat", "meta.md")
	if code != 0 {
		t.Fatalf("cat 退出码 = %d, stderr: %s", code, err)
	}
	if !strings.Contains(out, "gedit:table") || !strings.Contains(out, "保留注释") {
		t.Errorf("默认应保留 Gedit 元数据与其它 HTML 注释: %q", out)
	}

	code, out, err = runCLI(t, root, "cat", "--plain", "meta.md")
	if code != 0 {
		t.Fatalf("cat --plain 退出码 = %d, stderr: %s", code, err)
	}
	if strings.Contains(out, "gedit:table") {
		t.Errorf("--plain 应剥掉 Gedit 元数据注释: %q", out)
	}
	if !strings.Contains(out, "保留注释") {
		t.Errorf("--plain 必须保留其它 HTML 注释: %q", out)
	}
}

func TestCatTableMetadataKeepsGFM(t *testing.T) {
	root := t.TempDir()
	src := "<!-- gedit:table {\"caption\":\"清单\",\"header\":false,\"cols\":[\"120\",\"160\"]} -->\n" +
		"| A | B |\n| --- | --- |\n| 1 | 2 |\n"
	writeDoc(t, root, "table.md", src)

	code, out, err := runCLI(t, root, "cat", "table.md")
	if code != 0 {
		t.Fatalf("cat 退出码 = %d, stderr: %s", code, err)
	}
	for _, want := range []string{
		"gedit:table", `"header":false`, `"cols":["120","160"]`,
		"| A | B |", "| --- | --- |", "| 1 | 2 |",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("默认 cat 缺少 %q:\n%s", want, out)
		}
	}

	code, out, err = runCLI(t, root, "cat", "--plain", "table.md")
	if code != 0 {
		t.Fatalf("cat --plain 退出码 = %d, stderr: %s", code, err)
	}
	if strings.Contains(out, "gedit:table") {
		t.Errorf("--plain 不应保留表格元数据: %q", out)
	}
	for _, row := range []string{"| A | B |", "| --- | --- |", "| 1 | 2 |"} {
		if !strings.Contains(out, row) {
			t.Errorf("--plain 必须保留合法 GFM 表格行 %q:\n%s", row, out)
		}
	}
}

func TestCatUnknownAndUnsupported(t *testing.T) {
	root := seededLibrary(t)

	code, out, err := runCLI(t, root, "cat", "missing.md")
	if code != 1 {
		t.Fatalf("cat 未知路径退出码 = %d, 期望 1", code)
	}
	if out != "" {
		t.Errorf("未知路径结果不应到 stdout: %q", out)
	}
	if err == "" {
		t.Error("错误应输出到 stderr")
	}

	code, _, err = runCLI(t, root, "cat", "sketch.excalidraw")
	if code != 1 {
		t.Fatalf("cat 不支持类型退出码 = %d, 期望 1, stderr: %s", code, err)
	}
}

func TestNew(t *testing.T) {
	root := t.TempDir()

	code, out, err := runCLI(t, root, "new", "notes/demo")
	if code != 0 {
		t.Fatalf("new 退出码 = %d, stderr: %s", code, err)
	}
	if strings.TrimSpace(out) != "notes/demo.md" {
		t.Errorf("new 输出 = %q", out)
	}
	b, readErr := os.ReadFile(filepath.Join(root, "notes", "demo.md"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(b) != "# demo\n" {
		t.Errorf("新文档内容 = %q, 期望 %q", string(b), "# demo\n")
	}

	// 已存在 → 退出 1。
	code, _, err = runCLI(t, root, "new", "notes/demo.md")
	if code != 1 {
		t.Fatalf("重复 new 退出码 = %d, 期望 1, stderr: %s", code, err)
	}

	// --title 覆盖默认标题。
	code, _, err = runCLI(t, root, "new", "命名", "--title", "自定义标题")
	if code != 0 {
		t.Fatalf("new --title 退出码 = %d, stderr: %s", code, err)
	}
	b, _ = os.ReadFile(filepath.Join(root, "命名.md"))
	if string(b) != "# 自定义标题\n" {
		t.Errorf("--title 内容 = %q", string(b))
	}

	// 路径穿越 → 用法错误退出 2。
	code, _, err = runCLI(t, root, "new", "../escape.md")
	if code != 2 {
		t.Fatalf("穿越路径退出码 = %d, 期望 2, stderr: %s", code, err)
	}
}

func TestSearchSubstring(t *testing.T) {
	root := seededLibrary(t)

	// 正文子串，忽略大小写。
	code, out, err := runCLI(t, root, "search", "golang")
	if code != 0 {
		t.Fatalf("search 退出码 = %d, stderr: %s", code, err)
	}
	if !strings.Contains(out, "notes/Weekly.md:") {
		t.Errorf("大小写不敏感正文搜索未命中:\n%s", out)
	}

	// 标题命中。
	code, out, _ = runCLI(t, root, "search", "周报")
	if !strings.Contains(out, "notes/Weekly.md:") {
		t.Errorf("标题搜索未命中:\n%s", out)
	}

	// 拼音：首字母与全拼都命中中文。
	writeDoc(t, root, "notes/Beijing.md", "# 北京\n天安门与故宫。\n")
	for _, q := range []string{"bj", "beijing"} {
		code, out, _ = runCLI(t, root, "search", q, "--pinyin")
		if code != 0 || !strings.Contains(out, "notes/Beijing.md:") {
			t.Errorf("拼音 %q 未命中: %q", q, out)
		}
	}

	// 路径命中，摘要来自正文首行。
	code, out, _ = runCLI(t, root, "search", "archive")
	if !strings.Contains(out, "archive/Old.xml: 历史记录。") {
		t.Errorf("路径搜索输出 = %q", out)
	}
}

func TestSearchRegex(t *testing.T) {
	root := seededLibrary(t)
	writeDoc(t, root, "notes/Versions.md", "# 版本\n当前 v12，旧版 v3。\n")

	code, out, err := runCLI(t, root, "search", `v\d+`, "--regex")
	if code != 0 {
		t.Fatalf("regex 退出码 = %d, stderr: %s", code, err)
	}
	if !strings.Contains(out, "notes/Versions.md:") {
		t.Errorf("正则未命中版本号:\n%s", out)
	}

	// 正则同样忽略大小写。
	code, out, _ = runCLI(t, root, "search", `QUIET`, "--regex")
	if !strings.Contains(out, "notes/Today.xml:") {
		t.Errorf("大小写不敏感正则未命中:\n%s", out)
	}

	// 非法正则 → 退出 1。
	code, _, err = runCLI(t, root, "search", "[", "--regex")
	if code != 1 {
		t.Fatalf("非法正则退出码 = %d, 期望 1, stderr: %s", code, err)
	}
}

func TestHelpAndUsage(t *testing.T) {
	// 根命令无参数 → 帮助并退出 2。
	code, out, err := runCLI(t, t.TempDir())
	if code != 2 {
		t.Fatalf("无参数退出码 = %d, 期望 2", code)
	}
	if !strings.Contains(err, "用法") {
		t.Errorf("帮助应输出到 stderr:\n%s", err)
	}

	code, out, _ = runCLI(t, t.TempDir(), "-h")
	if code != 0 || !strings.Contains(out, "用法") {
		t.Fatalf("-h 退出码 = %d, 输出 = %q", code, out)
	}

	// 未知命令 / 未知选项 → 退出 2。
	if code, _, _ = runCLI(t, t.TempDir(), "bogus"); code != 2 {
		t.Errorf("未知命令退出码 = %d, 期望 2", code)
	}
	if code, _, _ = runCLI(t, t.TempDir(), "ls", "--bogus"); code != 2 {
		t.Errorf("未知选项退出码 = %d, 期望 2", code)
	}
	if code, _, _ = runCLI(t, t.TempDir(), "search", "x", "--pinyin"); code != 0 {
		t.Errorf("--pinyin 退出码 = %d, 期望 0", code)
	}

	// 子命令帮助。
	for _, cmd := range []string{"ls", "cat", "new", "search"} {
		code, out, _ = runCLI(t, t.TempDir(), cmd, "-h")
		if code != 0 || !strings.Contains(out, "用法") {
			t.Errorf("%s -h 退出码 = %d, 输出 = %q", cmd, code, out)
		}
	}
}
