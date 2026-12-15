package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gexiaosen/gedit/internal/safety"
)

// v2Library seeds a temporary library with front matter, wiki links, a
// DocxXML page and headings for the CLI v2 command tests.
func v2Library(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeDoc(t, root, "Inbox.md", "---\ntags: [工作, 计划]\naliases: [收件箱]\nicon: 📥\ncover: cover.png\ndate: 2026-12-01\n---\n# 收件箱\n参见 [[周报]] 与 [[notes/Weekly.md]]。\n")
	writeDoc(t, root, "notes/Weekly.md", "---\ntags: [工作]\n---\n# 周报\n本周任务清单。\n")
	writeDoc(t, root, "notes/Today.xml", "<title>今日</title><h2>小节</h2><p>归档目录下的 XML 文档。</p>\n")
	writeDoc(t, root, "outline.md", "# 一级\n```\n## 代码块标题\n```\n## 二级\n### 三级\n正文。\n")
	return root
}

func decodeJSON(t *testing.T, s string) map[string]any {
	t.Helper()
	if strings.TrimSpace(s) == "" {
		t.Fatal("输出为空，期望 JSON")
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("非法 JSON %q: %v", s, err)
	}
	return v
}

func jsonItems(t *testing.T, m map[string]any) []any {
	t.Helper()
	arr, ok := m["items"].([]any)
	if !ok {
		t.Fatalf("items 不是数组: %v", m)
	}
	return arr
}

func TestOutlineCommand(t *testing.T) {
	root := v2Library(t)

	code, out, err := runCLI(t, root, "outline", "outline.md")
	if code != 0 {
		t.Fatalf("outline 退出码 = %d, stderr: %s", code, err)
	}
	if strings.Contains(out, "代码块标题") {
		t.Errorf("代码块内标题不应出现在大纲:\n%s", out)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 {
		t.Fatalf("大纲行数 = %d, 期望 3:\n%s", len(lines), out)
	}
	checkLine := func(line, indent, text string) {
		t.Helper()
		rest := strings.TrimPrefix(line, indent)
		fields := strings.SplitN(rest, "\t", 2)
		if len(fields) != 2 || fields[1] != text {
			t.Errorf("大纲行 = %q, 期望缩进 %q + 文本 %q", line, indent, text)
		}
		if _, err := strconv.Atoi(fields[0]); err != nil {
			t.Errorf("行号不是数字: %q", fields[0])
		}
	}
	checkLine(lines[0], "", "一级")
	checkLine(lines[1], "  ", "二级")
	checkLine(lines[2], "    ", "三级")

	// JSON 输出：层级、行号、标题齐备且是合法 JSON。
	code, out, err = runCLI(t, root, "outline", "--json", "outline.md")
	if code != 0 {
		t.Fatalf("outline --json 退出码 = %d, stderr: %s", code, err)
	}
	payload := decodeJSON(t, out)
	items := jsonItems(t, payload)
	if len(items) != 3 {
		t.Fatalf("JSON 大纲数 = %d", len(items))
	}
	first := items[0].(map[string]any)
	if first["level"].(float64) != 1 || first["line"].(float64) < 1 || first["text"] != "一级" {
		t.Errorf("首个大纲项 = %v", first)
	}

	// DocxXML 识别 h1–h6。
	code, out, err = runCLI(t, root, "outline", "notes/Today.xml")
	if code != 0 {
		t.Fatalf("xml outline 退出码 = %d, stderr: %s", code, err)
	}
	if !strings.Contains(out, "小节") {
		t.Errorf("xml 大纲缺少小节:\n%s", out)
	}

	// 找不到文档是业务失败。
	if code, _, _ = runCLI(t, root, "outline", "missing.md"); code != 1 {
		t.Errorf("outline 缺失文档退出码 = %d, 期望 1", code)
	}
}

func TestBacklinksCommand(t *testing.T) {
	root := v2Library(t)

	code, out, err := runCLI(t, root, "backlinks", "notes/Weekly.md")
	if code != 0 {
		t.Fatalf("backlinks 退出码 = %d, stderr: %s", code, err)
	}
	if !strings.HasPrefix(out, "Inbox.md:") {
		t.Errorf("反向链接输出 = %q", out)
	}

	code, out, _ = runCLI(t, root, "backlinks", "--json", "notes/Weekly.md")
	if code != 0 {
		t.Fatalf("backlinks --json 失败: %s", err)
	}
	payload := decodeJSON(t, out)
	items := jsonItems(t, payload)
	if len(items) != 1 || items[0].(map[string]any)["rel"] != "Inbox.md" {
		t.Fatalf("JSON 反向链接 = %v", items)
	}
	if items[0].(map[string]any)["context"] == "" {
		t.Error("反向链接应带上下文")
	}

	if code, _, _ = runCLI(t, root, "backlinks", "missing.md"); code != 1 {
		t.Errorf("backlinks 缺失文档退出码 = %d, 期望 1", code)
	}
}

func TestBacklinksResolvesRelativeDocLinkAndTitle(t *testing.T) {
	root := t.TempDir()
	writeDoc(t, root, "子目录/相关文档.xml",
		`<title>相关文档</title><p>指向 <cite type="doc" href="../文档.xml">DocxXML 示例文档</cite>。</p>`)
	writeDoc(t, root, "文档.xml", `<title>DocxXML 示例文档</title><p>目标。</p>`)
	writeDoc(t, root, "写作功能.md", "---\naliases: [功能清单]\n---\n# 写作功能样例\n")
	writeDoc(t, root, "索引.md", "参见 [[写作功能样例]]、[[功能清单]]、[[写作功能.md]]。")

	// 相对路径 doc-link：子目录文档指向库根的 文档.xml。
	code, out, err := runCLI(t, root, "backlinks", "文档.xml")
	if code != 0 {
		t.Fatalf("backlinks 文档.xml 退出码 = %d, stderr: %s", code, err)
	}
	if !strings.Contains(out, "子目录/相关文档.xml") {
		t.Errorf("backlinks 文档.xml 未列出相对路径来源:\n%s", out)
	}

	// H1 标题、别名、纯文件名/路径三种写法指向同一篇，来源只列一次。
	code, out, err = runCLI(t, root, "backlinks", "写作功能.md")
	if code != 0 {
		t.Fatalf("backlinks 写作功能.md 退出码 = %d, stderr: %s", code, err)
	}
	if !strings.Contains(out, "索引.md") {
		t.Errorf("backlinks 写作功能.md 未列出标题型来源:\n%s", out)
	}
	if strings.Count(out, "索引.md") != 1 {
		t.Errorf("同一来源多种写法被重复列出:\n%s", out)
	}
}

func TestTagsCommand(t *testing.T) {
	root := v2Library(t)

	code, out, err := runCLI(t, root, "tags", "Inbox.md")
	if code != 0 {
		t.Fatalf("tags 退出码 = %d, stderr: %s", code, err)
	}
	for _, want := range []string{"工作", "计划"} {
		if !strings.Contains(out, want) {
			t.Errorf("tags 输出缺少 %q:\n%s", want, out)
		}
	}

	code, out, terr := runCLI(t, root, "tags", "--list")
	if code != 0 {
		t.Fatalf("tags --list 退出码 = %d, stderr: %s", code, terr)
	}
	counts := map[string]int{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		fields := strings.Split(line, "\t")
		n, perr := strconv.Atoi(fields[1])
		if perr != nil {
			t.Fatalf("坏计数行 %q", line)
		}
		counts[fields[0]] = n
	}
	if counts["工作"] != 2 || counts["计划"] != 1 {
		t.Errorf("标签计数 = %v", counts)
	}

	code, out, _ = runCLI(t, root, "tags", "--list", "--json")
	payload := decodeJSON(t, out)
	for _, it := range jsonItems(t, payload) {
		row := it.(map[string]any)
		if row["tag"] == "工作" && row["count"].(float64) != 2 {
			t.Errorf("工作计数 = %v", row["count"])
		}
	}

	// 既无路径也无 --list 是用法错误。
	if code, _, _ = runCLI(t, root, "tags"); code != 2 {
		t.Errorf("tags 缺参数退出码 = %d, 期望 2", code)
	}
}

func TestPropsCommand(t *testing.T) {
	root := v2Library(t)

	code, out, err := runCLI(t, root, "props", "Inbox.md")
	if code != 0 {
		t.Fatalf("props 退出码 = %d, stderr: %s", code, err)
	}
	for _, want := range []string{
		"tags: 工作, 计划", "aliases: 收件箱", "icon: 📥", "cover: cover.png", "date: 2026-12-01",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("props 输出缺少 %q:\n%s", want, out)
		}
	}

	code, out, _ = runCLI(t, root, "props", "--json", "Inbox.md")
	payload := decodeJSON(t, out)
	p := payload["props"].(map[string]any)
	if p["date"] != "2026-12-01" || p["cover"] != "cover.png" || p["icon"] != "📥" {
		t.Errorf("JSON props = %v", p)
	}
	aliases := p["aliases"].([]any)
	if len(aliases) != 1 || aliases[0] != "收件箱" {
		t.Errorf("aliases = %v", aliases)
	}
}

func TestMvCommand(t *testing.T) {
	root := v2Library(t)

	// 目标不带扩展名时保留来源扩展名。
	code, out, err := runCLI(t, root, "mv", "Inbox.md", "archive/Inbox")
	if code != 0 {
		t.Fatalf("mv 退出码 = %d, stderr: %s", code, err)
	}
	if _, err := os.Stat(filepath.Join(root, "archive", "Inbox.md")); err != nil {
		t.Errorf("mv 后目标应存在: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "Inbox.md")); !os.IsNotExist(err) {
		t.Error("mv 后源文件应不存在")
	}

	code, out, _ = runCLI(t, root, "mv", "--json", "notes/Weekly.md", "notes/Weekly2.md")
	payload := decodeJSON(t, out)
	if payload["from"] != "notes/Weekly.md" || payload["to"] != "notes/Weekly2.md" {
		t.Errorf("JSON mv = %v", payload)
	}

	// 目标已存在：业务失败，不覆盖。
	if code, _, _ = runCLI(t, root, "mv", "notes/Today.xml", "outline.md"); code != 1 {
		t.Errorf("mv 目标存在退出码 = %d, 期望 1", code)
	}
	// 路径穿越：用法错误。
	if code, _, _ = runCLI(t, root, "mv", "../escape.md", "x.md"); code != 2 {
		t.Errorf("mv 穿越路径退出码 = %d, 期望 2", code)
	}
	// 来源不存在：业务失败。
	if code, _, _ = runCLI(t, root, "mv", "missing.md", "x.md"); code != 1 {
		t.Errorf("mv 缺失来源退出码 = %d, 期望 1", code)
	}
}

func TestRmAndTrashCommand(t *testing.T) {
	root := v2Library(t)

	code, _, err := runCLI(t, root, "rm", "notes/Today.xml")
	if code != 0 {
		t.Fatalf("rm 退出码 = %d, stderr: %s", code, err)
	}
	if _, err := os.Stat(filepath.Join(root, "notes", "Today.xml")); !os.IsNotExist(err) {
		t.Error("rm 后原文件应不在库内")
	}

	// 回收站列表与 GUI 同一份 index.json。
	code, out, terr := runCLI(t, root, "trash", "list", "--json")
	if code != 0 {
		t.Fatalf("trash list 退出码 = %d, stderr: %s", code, terr)
	}
	items := jsonItems(t, decodeJSON(t, out))
	if len(items) != 1 {
		t.Fatalf("回收站项数 = %d", len(items))
	}
	row := items[0].(map[string]any)
	if row["original"] != "notes/Today.xml" {
		t.Errorf("回收站原始路径 = %v", row)
	}

	// 按原始路径恢复。
	code, out, terr = runCLI(t, root, "trash", "restore", "notes/Today.xml")
	if code != 0 {
		t.Fatalf("restore 退出码 = %d, stderr: %s", code, terr)
	}
	if !strings.Contains(out, "notes/Today.xml") {
		t.Errorf("restore 输出 = %q", out)
	}
	if _, err := os.Stat(filepath.Join(root, "notes", "Today.xml")); err != nil {
		t.Errorf("恢复后应存在: %v", err)
	}

	// 按 id 清理单个项目。
	runCLI(t, root, "rm", "notes/Weekly.md")
	code, out, terr = runCLI(t, root, "trash", "list", "--json")
	if code != 0 {
		t.Fatalf("trash list 退出码 = %d, stderr: %s", code, terr)
	}
	weeklyItems := jsonItems(t, decodeJSON(t, out))
	if len(weeklyItems) != 1 {
		t.Fatalf("回收站项数 = %d", len(weeklyItems))
	}
	weeklyID := weeklyItems[0].(map[string]any)["id"].(string)
	code, out, terr = runCLI(t, root, "trash", "purge", weeklyID)
	if code != 0 {
		t.Fatalf("purge 退出码 = %d, stderr: %s", code, terr)
	}
	code, out, _ = runCLI(t, root, "trash", "list")
	if strings.TrimSpace(out) != "" {
		t.Errorf("purge 后回收站应为空:\n%s", out)
	}

	// --all 清空。
	runCLI(t, root, "rm", "Inbox.md")
	runCLI(t, root, "rm", "outline.md")
	code, out, _ = runCLI(t, root, "trash", "purge", "--all", "--json")
	payload := decodeJSON(t, out)
	if payload["purged"].(float64) != 2 || payload["all"] != true {
		t.Errorf("purge --all 输出 = %v", payload)
	}

	// 未找到的回收站项是业务失败；缺 id 且未 --all 是用法错误。
	if code, _, _ = runCLI(t, root, "trash", "restore", "no-such-id"); code != 1 {
		t.Errorf("restore 缺失项退出码 = %d, 期望 1", code)
	}
	if code, _, _ = runCLI(t, root, "trash", "purge"); code != 2 {
		t.Errorf("purge 缺参数退出码 = %d, 期望 2", code)
	}
}

func TestExportCommand(t *testing.T) {
	root := v2Library(t)
	outDir := t.TempDir()

	// Markdown 规范化副本。
	mdOut := filepath.Join(outDir, "Weekly.md")
	code, out, err := runCLI(t, root, "export", "notes/Weekly.md", "--format", "md", "--out", mdOut)
	if code != 0 {
		t.Fatalf("export md 退出码 = %d, stderr: %s", code, err)
	}
	b, _ := os.ReadFile(mdOut)
	if !strings.Contains(string(b), "# 周报") {
		t.Errorf("md 导出内容 = %q", string(b))
	}

	// XML 导出 Markdown：标题转为 Markdown 标题。
	mdXmlOut := filepath.Join(outDir, "Today.md")
	if code, _, _ = runCLI(t, root, "export", "notes/Today.xml", "--format", "md", "--out", mdXmlOut); code != 0 {
		t.Fatalf("xml → md 导出失败")
	}
	b, _ = os.ReadFile(mdXmlOut)
	if !strings.Contains(string(b), "## 小节") {
		t.Errorf("xml md 导出 = %q", string(b))
	}

	// 独立 HTML。
	htmlOut := filepath.Join(outDir, "today.html")
	code, out, terr := runCLI(t, root, "export", "--json", "notes/Today.xml", "--format", "html", "--out", htmlOut)
	if code != 0 {
		t.Fatalf("export html 退出码 = %d, stderr: %s", code, terr)
	}
	b, _ = os.ReadFile(htmlOut)
	if !strings.HasPrefix(strings.TrimSpace(string(b)), "<!doctype html>") || !strings.Contains(string(b), "小节") {
		t.Errorf("html 导出内容异常: %.120q", string(b))
	}
	payload := decodeJSON(t, out)
	if payload["format"] != "html" || payload["out"] == "" {
		t.Errorf("JSON export = %v", payload)
	}

	// 参数与目标校验。
	if code, _, _ = runCLI(t, root, "export", "notes/Weekly.md", "--out", mdOut); code != 2 {
		t.Errorf("缺 --format 退出码 = %d, 期望 2", code)
	}
	if code, _, _ = runCLI(t, root, "export", "notes/Weekly.md", "--format", "md"); code != 2 {
		t.Errorf("缺 --out 退出码 = %d, 期望 2", code)
	}
	if code, _, _ = runCLI(t, root, "export", "notes/Weekly.md", "--format", "docx", "--out", mdOut); code != 2 {
		t.Errorf("坏格式退出码 = %d, 期望 2", code)
	}
	if code, _, _ = runCLI(t, root, "export", "missing.md", "--format", "md", "--out", mdOut); code != 1 {
		t.Errorf("缺失文档退出码 = %d, 期望 1", code)
	}
}

func TestVersionCommand(t *testing.T) {
	root := v2Library(t)
	writeDoc(t, root, "Draft.md", "v0 正文\n")
	store := safety.Store{Root: root}
	if _, err := store.Snapshot("Draft.md", []byte("v1 正文"), 20); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Snapshot("Draft.md", []byte("v2 正文"), 20); err != nil {
		t.Fatal(err)
	}

	code, out, err := runCLI(t, root, "version", "list", "Draft.md")
	if code != 0 {
		t.Fatalf("version list 退出码 = %d, stderr: %s", code, err)
	}
	if !strings.HasPrefix(out, "#0\t") || !strings.Contains(out, "#1\t") {
		t.Errorf("版本列表输出 = %q", out)
	}

	code, out, _ = runCLI(t, root, "version", "list", "--json", "Draft.md")
	payload := decodeJSON(t, out)
	items := jsonItems(t, payload)
	if len(items) != 2 || items[0].(map[string]any)["index"].(float64) != 0 {
		t.Fatalf("JSON 版本列表 = %v", items)
	}

	// 序号 1 为较早的 v1。
	code, out, err = runCLI(t, root, "version", "restore", "Draft.md", "--index", "1")
	if code != 0 {
		t.Fatalf("version restore 退出码 = %d, stderr: %s", code, err)
	}
	b, _ := os.ReadFile(filepath.Join(root, "Draft.md"))
	if string(b) != "v1 正文" {
		t.Errorf("恢复后内容 = %q", string(b))
	}

	// 越界序号是业务失败；缺 --index 是用法错误。
	if code, _, _ = runCLI(t, root, "version", "restore", "Draft.md", "--index", "9"); code != 1 {
		t.Errorf("越界序号退出码 = %d, 期望 1", code)
	}
	if code, _, _ = runCLI(t, root, "version", "restore", "Draft.md"); code != 2 {
		t.Errorf("缺 --index 退出码 = %d, 期望 2", code)
	}
	if code, _, _ = runCLI(t, root, "version", "list", "missing.md"); code != 1 {
		t.Errorf("缺失文档退出码 = %d, 期望 1", code)
	}
}

func TestOpenCommand(t *testing.T) {
	root := v2Library(t)

	code, out, err := runCLI(t, root, "open", "Inbox.md")
	if code != 0 {
		t.Fatalf("open 退出码 = %d, stderr: %s", code, err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	abs := filepath.Join(root, "Inbox.md")
	if lines[0] != abs {
		t.Errorf("open 首行 = %q, 期望 %q", lines[0], abs)
	}
	if !strings.Contains(out, "GUI") {
		t.Errorf("open 应提示用 GUI 打开:\n%s", out)
	}

	code, out, _ = runCLI(t, root, "open", "--json", "Inbox.md")
	payload := decodeJSON(t, out)
	if payload["path"] != abs || payload["rel"] != "Inbox.md" {
		t.Errorf("JSON open = %v", payload)
	}

	if code, _, _ = runCLI(t, root, "open", "missing.md"); code != 1 {
		t.Errorf("open 缺失文档退出码 = %d, 期望 1", code)
	}
}

func TestGlobalJSONLibraryAndExitCodes(t *testing.T) {
	root := v2Library(t)

	// --json 可放在子命令之前；成功结果是合法 JSON。
	var out, err bytes.Buffer
	code := run([]string{"--json", "--library", root, "ls"}, &out, &err)
	if code != 0 {
		t.Fatalf("ls --json 退出码 = %d, stderr: %s", code, err.String())
	}
	decodeJSON(t, out.String())

	// 业务失败在 JSON 模式下向 stderr 写 {"error": ...}，stdout 保持干净。
	out.Reset()
	code = run([]string{"--json", "--library", root, "cat", "missing.md"}, &out, &err)
	if code != 1 {
		t.Fatalf("JSON 失败退出码 = %d, 期望 1", code)
	}
	if out.String() != "" {
		t.Errorf("失败时 stdout 应为空: %q", out.String())
	}
	decoded := decodeJSON(t, err.String())
	if decoded["error"] == "" {
		t.Error("JSON 错误应包含 error 字段")
	}

	// GEDIT_LIBRARY 环境变量与 -L 短选项都能指定库。
	os.Setenv("GEDIT_LIBRARY", root)
	defer os.Unsetenv("GEDIT_LIBRARY")
	out.Reset()
	if code = run([]string{"ls"}, &out, &bytes.Buffer{}); code != 0 {
		t.Fatalf("GEDIT_LIBRARY 退出码 = %d", code)
	}
	if !strings.Contains(out.String(), "Inbox.md") {
		t.Errorf("环境变量选库未生效:\n%s", out.String())
	}
	out.Reset()
	if code = run([]string{"-L", root, "ls"}, &out, &bytes.Buffer{}); code != 0 {
		t.Fatalf("-L 退出码 = %d", code)
	}

	// 用法错误退出 2。
	for _, argv := range [][]string{
		{},
		{"bogus"},
		{"ls", "--bogus"},
		{"cat"},
	} {
		if code, _, _ = runCLI(t, root, argv...); code != 2 {
			t.Errorf("argv %v 退出码 = %d, 期望 2", argv, code)
		}
	}
}
