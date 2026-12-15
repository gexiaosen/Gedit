package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTemplateCLI(t *testing.T) {
	root := seededLibrary(t)

	// Save the Markdown note as a template under an explicit name.
	code, out, stderr := runCLI(t, root, "template", "save", "notes/Weekly.md", "--name", "周报模板", "--json")
	if code != 0 {
		t.Fatalf("template save 退出码 = %d, stderr: %s", code, stderr)
	}
	m := decodeJSON(t, out)
	if m["name"] != "周报模板" {
		t.Fatalf("save 输出 = %v", m)
	}
	tplPath := filepath.Join(root, ".gedit", "templates", "周报模板.md")
	body, err := os.ReadFile(tplPath)
	if err != nil {
		t.Fatalf("模板文件未写入: %v", err)
	}
	if !strings.Contains(string(body), "这周的任务清单") {
		t.Errorf("模板正文丢失: %q", body)
	}

	// A second save without --overwrite keeps the old template and adds a copy.
	code, _, stderr = runCLI(t, root, "template", "save", "notes/Weekly.md", "--name", "周报模板")
	if code != 0 {
		t.Fatalf("重复 save 退出码 = %d, stderr: %s", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(root, ".gedit", "templates", "周报模板 2.md")); err != nil {
		t.Errorf("重名应另存副本: %v", err)
	}

	// The XML page is converted to Markdown before it becomes a template.
	code, _, stderr = runCLI(t, root, "template", "save", "notes/Today.xml", "--name", "XML 模板")
	if code != 0 {
		t.Fatalf("XML 模板保存退出码 = %d, stderr: %s", code, stderr)
	}
	xmlTpl, _ := os.ReadFile(filepath.Join(root, ".gedit", "templates", "XML 模板.md"))
	if strings.Contains(string(xmlTpl), "<title>") || strings.Contains(string(xmlTpl), "<p>") {
		t.Errorf("XML 标签泄漏进模板: %q", xmlTpl)
	}
	if !strings.Contains(string(xmlTpl), "归档目录下的 XML 文档") {
		t.Errorf("转换后的 Markdown 正文丢失: %q", xmlTpl)
	}

	// list reports the templates; a fresh place-filled document lands on disk.
	code, out, stderr = runCLI(t, root, "template", "list", "--json")
	if code != 0 {
		t.Fatalf("template list 退出码 = %d, stderr: %s", code, stderr)
	}
	list := jsonItems(t, decodeJSON(t, out))
	if len(list) != 3 {
		t.Fatalf("模板数 = %d, 期望 3: %v", len(list), list)
	}

	dir := filepath.Join(root, ".gedit", "templates")
	if err := os.WriteFile(filepath.Join(dir, "日记.md"), []byte("# {{title}} · {{date}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, stderr = runCLI(t, root, "template", "new", "日记", "notes/Day.md", "--title", "今天", "--json")
	if code != 0 {
		t.Fatalf("template new 退出码 = %d, stderr: %s", code, stderr)
	}
	m = decodeJSON(t, out)
	if m["rel"] != "notes/Day.md" {
		t.Fatalf("new 输出 = %v", m)
	}
	created, err := os.ReadFile(filepath.Join(root, "notes", "Day.md"))
	if err != nil {
		t.Fatalf("模板新文档未写入: %v", err)
	}
	if strings.Contains(string(created), "{{title}}") || strings.Contains(string(created), "{{date}}") {
		t.Errorf("占位符未替换: %q", created)
	}
	if !strings.Contains(string(created), "# 今天 ") {
		t.Errorf("标题未填入: %q", created)
	}

	// An existing target is a business failure. A missing template falls back
	// to a plain heading, mirroring the GUI "new from template" behavior.
	if code, _, _ = runCLI(t, root, "template", "new", "日记", "notes/Day.md"); code != 1 {
		t.Errorf("重复目标退出码 = %d, 期望 1", code)
	}
	code, _, stderr = runCLI(t, root, "template", "new", "不存在", "notes/Missing.md", "--title", "兜底")
	if code != 0 {
		t.Fatalf("缺失模板兜底新建退出码 = %d, stderr: %s", code, stderr)
	}
	fallback, err := os.ReadFile(filepath.Join(root, "notes", "Missing.md"))
	if err != nil {
		t.Fatalf("兜底文档未写入: %v", err)
	}
	if !strings.Contains(string(fallback), "# 兜底") {
		t.Errorf("兜底标题未填入: %q", fallback)
	}
}

func TestPrefsCLI(t *testing.T) {
	root := t.TempDir()

	// Unknown key is a usage error; a missing settings file keeps defaults.
	if code, _, stderr := runCLI(t, root, "prefs", "get", "nonsense"); code != 2 {
		t.Errorf("未知键退出码 = %d, 期望 2, stderr: %s", code, stderr)
	}
	code, out, stderr := runCLI(t, root, "prefs", "get", "autoSaveMs", "--json")
	if code != 0 {
		t.Fatalf("get 退出码 = %d, stderr: %s", code, stderr)
	}
	m := decodeJSON(t, out)
	if m["autoSaveMs"].(float64) != 700 {
		t.Errorf("默认 autoSaveMs = %v, 期望 700", m["autoSaveMs"])
	}

	// A valid set persists; an illegal value falls back to its default.
	code, _, stderr = runCLI(t, root, "prefs", "set", "bodyZoom", "1.2", "--json")
	if code != 0 {
		t.Fatalf("set bodyZoom 退出码 = %d, stderr: %s", code, stderr)
	}
	code, out, _ = runCLI(t, root, "prefs", "get", "bodyZoom")
	if !strings.Contains(out, "1.2") {
		t.Errorf("bodyZoom 未持久化: %q", out)
	}
	if code, _, _ = runCLI(t, root, "prefs", "set", "tabWidth", "3"); code != 0 {
		t.Fatalf("set tabWidth=3 退出码 = %d", code)
	}
	code, out, _ = runCLI(t, root, "prefs", "get", "tabWidth")
	if !strings.Contains(out, "2") {
		t.Errorf("非法 tabWidth 应回退 2: %q", out)
	}
	if code, _, _ = runCLI(t, root, "prefs", "set", "smartPunctuation", "true"); code != 0 {
		t.Fatalf("set bool 退出码 = %d", code)
	}
	if code, _, _ = runCLI(t, root, "prefs", "set", "remoteImages", "false"); code != 0 {
		t.Fatalf("set remoteImages 退出码 = %d", code)
	}
	code, out, _ = runCLI(t, root, "prefs", "get", "remoteImages")
	if !strings.Contains(out, "false") {
		t.Errorf("remoteImages 未持久化: %q", out)
	}

	// The full dump carries the new keys and matches the on-disk settings.
	code, out, stderr = runCLI(t, root, "prefs", "--json")
	if code != 0 {
		t.Fatalf("prefs dump 退出码 = %d, stderr: %s", code, stderr)
	}
	all := decodeJSON(t, out)
	for _, key := range []string{"autoSaveMs", "smartPunctuation", "tabWidth", "softWrap", "pastePlainText", "autoPair", "codeWrapIndent", "bodyZoom", "remoteImages"} {
		if _, ok := all[key]; !ok {
			t.Errorf("偏好转储缺少键 %s: %v", key, all)
		}
	}
	if all["smartPunctuation"] != true || all["bodyZoom"].(float64) != 1.2 {
		t.Errorf("转储值错误: %v", all)
	}
}
