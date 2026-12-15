package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gexiaosen/gedit/internal/agent"
	"github.com/gexiaosen/gedit/internal/trash"
)

// jsonPayload runs a --json invocation and decodes the first JSON payload.
func jsonPayload(t *testing.T, root string, args ...string) (int, map[string]any) {
	t.Helper()
	full := append([]string{"--json"}, args...)
	code, out, err := runCLI(t, root, full...)
	if code == 0 {
		return code, decodeJSON(t, out)
	}
	if out != "" {
		var p map[string]any
		if json.Unmarshal([]byte(strings.SplitN(out, "\n", 2)[0]), &p) == nil {
			return code, p
		}
	}
	t.Logf("退出 %d, stderr: %s", code, err)
	return code, nil
}

func readDocText(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// ---- X02 read-only commands ----

func TestCmdBlocks03(t *testing.T) {
	root := v2Library(t)
	cases := []struct {
		name  string
		args  []string
		want  int
		check func(t *testing.T, p map[string]any)
	}{
		{"正常列出块", []string{"blocks", "Inbox.md"}, 0, func(t *testing.T, p map[string]any) {
			blocks := p["blocks"].([]any)
			if len(blocks) == 0 {
				t.Fatal("blocks 为空")
			}
			row := blocks[0].(map[string]any)
			for _, key := range []string{"index", "type", "title", "line", "offset", "anchor"} {
				if _, ok := row[key]; !ok {
					t.Errorf("block 缺少字段 %s", key)
				}
			}
			if row["anchor"].(string) == "" {
				t.Error("anchor 哈希为空")
			}
		}},
		{"缺少参数", []string{"blocks"}, 2, nil},
		{"文档不存在", []string{"blocks", "no-such.md"}, 1, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, p := jsonPayload(t, root, tc.args...)
			if code != tc.want {
				t.Fatalf("退出码 = %d, 期望 %d", code, tc.want)
			}
			if tc.check != nil {
				tc.check(t, p)
			}
		})
	}
}

func TestCmdLinks03(t *testing.T) {
	root := v2Library(t)
	writeDoc(t, root, "Bad.md", "# 坏链\n指向 [[不存在的文档]]。\n")
	cases := []struct {
		name string
		args []string
		want int
	}{
		{"正常出链入链", []string{"links", "Inbox.md"}, 0},
		{"坏链标注", []string{"links", "Bad.md"}, 0},
		{"缺少参数", []string{"links"}, 2},
		{"文档不存在", []string{"links", "ghost.md"}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, p := jsonPayload(t, root, tc.args...)
			if code != tc.want {
				t.Fatalf("退出码 = %d, 期望 %d", code, tc.want)
			}
			if code == 0 {
				for _, key := range []string{"outgoing", "incoming", "broken"} {
					if _, ok := p[key]; !ok {
						t.Errorf("links JSON 缺少 %s", key)
					}
				}
			}
		})
	}
	_, p := jsonPayload(t, root, "links", "Bad.md")
	broken := p["broken"].([]any)
	if len(broken) != 1 {
		t.Errorf("Bad.md 坏链数 = %d, 期望 1", len(broken))
	}
}

func TestCmdPath03(t *testing.T) {
	root := v2Library(t)
	code, p := jsonPayload(t, root, "path", "Inbox.md")
	if code != 0 {
		t.Fatalf("退出码 %d", code)
	}
	if !filepath.IsAbs(p["path"].(string)) {
		t.Errorf("path 不是绝对路径: %v", p["path"])
	}
	if rel, ok := p["rel"].(string); !ok || rel == "" {
		t.Error("path JSON 缺少 rel")
	}
	if code, _, _ = runCLI(t, root, "path", "missing.md"); code != 1 {
		t.Errorf("缺失文档退出码 = %d, 期望 1", code)
	}
	if code, _, _ = runCLI(t, root, "path"); code != 2 {
		t.Errorf("缺参数退出码 = %d, 期望 2", code)
	}
}

func TestCmdInfo03(t *testing.T) {
	root := v2Library(t)
	code, p := jsonPayload(t, root, "info", "Inbox.md")
	if code != 0 {
		t.Fatalf("退出码 %d", code)
	}
	for _, key := range []string{"words", "blocks", "version_count", "tags", "modified", "chars"} {
		if _, ok := p[key]; !ok {
			t.Errorf("info JSON 缺少 %s", key)
		}
	}
	if tags, ok := p["tags"].([]any); !ok || len(tags) == 0 {
		t.Errorf("info 标签解析异常: %v", p["tags"])
	}
	if code, _, _ = runCLI(t, root, "info", "missing.md"); code != 1 {
		t.Errorf("缺失文档退出码 = %d, 期望 1", code)
	}
}

func TestCmdCheck03(t *testing.T) {
	root := v2Library(t)
	code, p := jsonPayload(t, root, "check")
	if code != 0 {
		t.Fatalf("干净库体检退出码 = %d, 期望 0; payload=%v", code, p)
	}
	if p["clean"] != true {
		t.Error("干净库 clean 应为 true")
	}
	writeDoc(t, root, "Bad.md", "# 坏链\n指向 [[不存在的文档]]。\n")
	code, p = jsonPayload(t, root, "check")
	if code != 1 {
		t.Errorf("存在坏链退出码 = %d, 期望 1", code)
	}
	issues := p["issues"].([]any)
	if len(issues) == 0 {
		t.Error("体检未报告坏链")
	}
	// --fix 不修复坏链，仍应退出 1。
	code, _ = jsonPayload(t, root, "check", "--fix")
	if code != 1 {
		t.Errorf("check --fix 对坏链退出码 = %d, 期望 1", code)
	}
}

// ---- X03 write commands: default dry-run, --apply writes ----

func TestCmdInsert03(t *testing.T) {
	root := v2Library(t)

	// 默认 dry-run：文件不变。
	code, p := jsonPayload(t, root, "insert", "Inbox.md", "--at", "end", "--text", "dry-run 段落")
	if code != 0 {
		t.Fatalf("dry-run 退出码 %d", code)
	}
	if p["dry_run"] != true {
		t.Error("默认应为 dry-run")
	}
	if strings.Contains(readDocText(t, root, "Inbox.md"), "dry-run 段落") {
		t.Error("dry-run 不应写盘")
	}

	// --apply 写盘并留快照。
	code, p = jsonPayload(t, root, "insert", "Inbox.md", "--at", "0", "--text", "# 新标题", "--apply")
	if code != 0 {
		t.Fatalf("apply 退出码 %d, payload=%v", code, p)
	}
	if p["applied"] != true {
		t.Error("apply 后应标记 applied")
	}
	if !strings.Contains(readDocText(t, root, "Inbox.md"), "新标题") {
		t.Error("插入内容未落盘")
	}

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"缺插入内容", []string{"insert", "Inbox.md", "--at", "end"}, 2},
		{"非法位置", []string{"insert", "Inbox.md", "--at", "99", "--text", "x", "--apply"}, 2},
		{"文档不存在", []string{"insert", "ghost.md", "--at", "end", "--text", "x", "--apply"}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if code, _, _ := runCLI(t, root, tc.args...); code != tc.want {
				t.Errorf("退出码 = %d, 期望 %d", code, tc.want)
			}
		})
	}

	// 权限失败：只读目录下写盘应退出 1（非 root 环境）。
	if os.Getuid() != 0 {
		ro := filepath.Join(root, "ro")
		_ = os.MkdirAll(ro, 0o755)
		writeDoc(t, root, "ro/Note.md", "正文\n")
		_ = os.Chmod(ro, 0o500)
		defer os.Chmod(ro, 0o755)
		code, _, _ = runCLI(t, root, "insert", "ro/Note.md", "--at", "end", "--text", "x", "--apply")
		if code != 1 {
			t.Errorf("只读目录写入退出码 = %d, 期望 1", code)
		}
	}
}

func TestCmdReplace03(t *testing.T) {
	root := v2Library(t)
	code, _ := jsonPayload(t, root, "replace", "notes/Weekly.md", "--old", "本周任务清单", "--new", "本周安排", "--apply")
	if code != 0 {
		t.Fatalf("replace apply 退出码 %d", code)
	}
	if !strings.Contains(readDocText(t, root, "notes/Weekly.md"), "本周安排") {
		t.Error("替换未落盘")
	}
	code, _ = jsonPayload(t, root, "replace", "notes/Weekly.md", "--old", "周", "--new", "周", "--regex", "--all", "--apply")
	if code != 0 {
		t.Errorf("正则替换退出码 %d", code)
	}
	cases := []struct {
		name string
		args []string
		want int
	}{
		{"无匹配", []string{"replace", "notes/Weekly.md", "--old", "不存在的文本", "--new", "x", "--apply"}, 1},
		{"缺 old", []string{"replace", "notes/Weekly.md", "--new", "x"}, 2},
		{"非法正则", []string{"replace", "notes/Weekly.md", "--old", "[", "--new", "x", "--regex", "--apply"}, 2},
		{"文档不存在", []string{"replace", "ghost.md", "--old", "a", "--new", "b", "--apply"}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if code, _, _ := runCLI(t, root, tc.args...); code != tc.want {
				t.Errorf("退出码 = %d, 期望 %d", code, tc.want)
			}
		})
	}
}

func TestCmdDeleteMove03(t *testing.T) {
	root := v2Library(t)
	writeDoc(t, root, "Blocks.md", "# 标题一\n\n正文段落。\n\n## 标题二\n\n第二段。\n")

	code, _ := jsonPayload(t, root, "delete", "Blocks.md", "--block", "1", "--apply")
	if code != 0 {
		t.Fatalf("delete 退出码 %d", code)
	}
	if strings.Contains(readDocText(t, root, "Blocks.md"), "正文段落") {
		t.Error("删除块未落盘")
	}
	if !strings.Contains(readDocText(t, root, "Blocks.md"), "第二段") {
		t.Error("删除误删了其他块")
	}

	code, _ = jsonPayload(t, root, "move", "Blocks.md", "--block", "0", "--to", "1", "--apply")
	if code != 0 {
		t.Errorf("move 退出码 %d", code)
	}
	cases := []struct {
		name string
		args []string
		want int
	}{
		{"块序号越界", []string{"delete", "Blocks.md", "--block", "9", "--apply"}, 1},
		{"XML 不支持块操作", []string{"delete", "notes/Today.xml", "--block", "0", "--apply"}, 1},
		{"移动到自身", []string{"move", "Blocks.md", "--block", "0", "--to", "0", "--apply"}, 1},
		{"缺 block", []string{"move", "Blocks.md", "--to", "1", "--apply"}, 2},
		{"文档不存在", []string{"delete", "ghost.md", "--block", "0", "--apply"}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if code, _, _ := runCLI(t, root, tc.args...); code != tc.want {
				t.Errorf("退出码 = %d, 期望 %d", code, tc.want)
			}
		})
	}
}

func TestCmdSetRenameDuplicate03(t *testing.T) {
	root := v2Library(t)

	code, _ := jsonPayload(t, root, "set", "notes/Weekly.md", "--prop", "priority=high", "--apply")
	if code != 0 {
		t.Fatalf("set 退出码 %d", code)
	}
	if !strings.Contains(readDocText(t, root, "notes/Weekly.md"), "priority: high") {
		t.Error("set 属性未落盘")
	}

	code, _ = jsonPayload(t, root, "rename", "notes/Weekly.md", "--title", "周报改名", "--apply")
	if code != 0 {
		t.Errorf("rename 退出码 %d", code)
	}
	if !strings.Contains(readDocText(t, root, "notes/Weekly.md"), "周报改名") {
		t.Error("rename 未修改标题")
	}

	code, p := jsonPayload(t, root, "duplicate", "notes/Weekly.md", "--apply")
	if code != 0 {
		t.Fatalf("duplicate 退出码 %d", code)
	}
	copyRel := p["to"].(string)
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(copyRel))); err != nil {
		t.Error("副本未创建")
	}

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"set 非法 prop", []string{"set", "notes/Weekly.md", "--prop", "无等号", "--apply"}, 2},
		{"rename 缺标题", []string{"rename", "notes/Weekly.md", "--apply"}, 2},
		{"文档不存在", []string{"rename", "ghost.md", "--title", "x", "--apply"}, 1},
		{"副本目标已存在", []string{"duplicate", "notes/Weekly.md", "--to", copyRel, "--apply"}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if code, _, _ := runCLI(t, root, tc.args...); code != tc.want {
				t.Errorf("退出码 = %d, 期望 %d", code, tc.want)
			}
		})
	}
}

func TestCmdPinMkdir03(t *testing.T) {
	root := v2Library(t)
	if code, _ := jsonPayload(t, root, "pin", "notes/Weekly.md", "--apply"); code != 0 {
		t.Fatalf("pin 退出码 %d", code)
	}
	if code, _ := jsonPayload(t, root, "unpin", "notes/Weekly.md", "--apply"); code != 0 {
		t.Errorf("unpin 退出码 %d", code)
	}
	if code, _ := jsonPayload(t, root, "mkdir", "分组/子目录", "--apply"); code != 0 {
		t.Errorf("mkdir 退出码 %d", code)
	}
	if _, err := os.Stat(filepath.Join(root, "分组/子目录")); err != nil {
		t.Error("目录未创建")
	}
	if code, _, _ := runCLI(t, root, "mkdir", "../escape", "--apply"); code != 2 {
		t.Errorf("越界目录退出码 = %d, 期望 2", code)
	}
	if code, _, _ := runCLI(t, root, "pin", "missing.md"); code != 1 {
		t.Errorf("缺失文档退出码 = %d, 期望 1", code)
	}
}

// ---- X04 ----

func TestCmdPropsSetUnset04(t *testing.T) {
	root := v2Library(t)
	code, _ := jsonPayload(t, root, "props", "set", "notes/Weekly.md", "priority=high", "--apply")
	if code != 0 {
		t.Fatalf("props set 退出码 %d", code)
	}
	if !strings.Contains(readDocText(t, root, "notes/Weekly.md"), "priority: high") {
		t.Error("props set 未落盘")
	}
	code, _ = jsonPayload(t, root, "props", "unset", "notes/Weekly.md", "priority", "--apply")
	if code != 0 {
		t.Errorf("props unset 退出码 %d", code)
	}
	if strings.Contains(readDocText(t, root, "notes/Weekly.md"), "priority") {
		t.Error("props unset 未删除键")
	}
	if code, _, _ := runCLI(t, root, "props", "set", "missing.md", "a=b", "--apply"); code != 1 {
		t.Errorf("缺失文档退出码 = %d, 期望 1", code)
	}
}

func TestCmdVersionLabelNamed04(t *testing.T) {
	root := v2Library(t)
	writeDoc(t, root, "Draft.md", "v0 正文\n")
	// 第一次写入留下快照。
	if code, _ := jsonPayload(t, root, "insert", "Draft.md", "--at", "end", "--text", "v1", "--apply"); code != 0 {
		t.Fatal("写入快照失败")
	}
	code, p := jsonPayload(t, root, "version", "label", "Draft.md", "--index", "0", "--name", "wip")
	if code != 0 {
		t.Fatalf("version label 退出码 %d, payload=%v", code, p)
	}
	code, p = jsonPayload(t, root, "version", "named", "Draft.md")
	if code != 0 {
		t.Fatalf("version named 退出码 %d", code)
	}
	items := p["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("命名快照数 = %d, 期望 1", len(items))
	}
	if items[0].(map[string]any)["name"] != "wip" {
		t.Error("命名标签未保留")
	}
	if code, _, _ := runCLI(t, root, "version", "label", "missing.md", "--index", "0", "--name", "x"); code != 1 {
		t.Errorf("缺失文档退出码 = %d, 期望 1", code)
	}
	if code, _, _ := runCLI(t, root, "version", "label", "Draft.md", "--index", "9", "--name", "x"); code != 1 {
		t.Errorf("越界序号退出码 = %d, 期望 1", code)
	}
}

func TestCmdTrashAge04(t *testing.T) {
	root := v2Library(t)
	for _, name := range []string{"old-1", "fresh-1"} {
		dir := filepath.Join(root, ".trash", name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(dir, "doc.md"), []byte("旧文档\n"), 0o644)
	}
	old := trash.Entry{TrashName: "old-1", Original: "old.md", DeletedAt: time.Now().Add(-48 * time.Hour)}
	fresh := trash.Entry{TrashName: "fresh-1", Original: "fresh.md", DeletedAt: time.Now()}
	if err := trash.Save(root, []trash.Entry{old, fresh}); err != nil {
		t.Fatal(err)
	}
	_, p := jsonPayload(t, root, "trash", "list", "--older-than", "24h")
	items := p["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["id"] != "old-1" {
		t.Errorf("older-than 过滤结果 = %v", items)
	}
	code, p := jsonPayload(t, root, "trash", "purge", "--older-than", "24h")
	if code != 0 {
		t.Fatalf("purge older-than 退出码 %d, %v", code, p)
	}
	_, p = jsonPayload(t, root, "trash", "list")
	if len(p["items"].([]any)) != 1 {
		t.Error("purge 应只删除旧项")
	}
	if code, _, _ := runCLI(t, root, "trash", "list", "--older-than", "not-a-duration"); code != 2 {
		t.Errorf("非法时间跨度退出码 = %d, 期望 2", code)
	}
}

func TestCmdCommentEditExportImport04(t *testing.T) {
	root := v2Library(t)
	if code, _, _ := runCLI(t, root, "comment", "add", "notes/Weekly.md", "--body", "首条", "--author", "alice"); code != 0 {
		t.Fatal("comment add 失败")
	}
	_, p := jsonPayload(t, root, "comment", "list", "notes/Weekly.md")
	threadID := p["threads"].([]any)[0].(map[string]any)["id"].(string)

	// 本人可编辑。
	if code, _, _ := runCLI(t, root, "comment", "edit", "notes/Weekly.md", threadID, "--body", "改过的正文", "--author", "alice"); code != 0 {
		t.Fatal("本人编辑评论失败")
	}
	// 他人不可编辑（权限失败）。
	if code, _, _ := runCLI(t, root, "comment", "edit", "notes/Weekly.md", threadID, "--body", "越权", "--author", "bob"); code != 1 {
		t.Errorf("他人编辑退出码 = %d, 期望 1", code)
	}

	exported := filepath.Join(t.TempDir(), "comments.json")
	if code, _, _ := runCLI(t, root, "comment", "export", "notes/Weekly.md", "--out", exported); code != 0 {
		t.Fatal("comment export 失败")
	}
	// 清空后导入还原。
	if code, _, _ := runCLI(t, root, "comment", "delete", "notes/Weekly.md", threadID, "--yes"); code != 0 {
		t.Fatal("comment delete 失败")
	}
	if code, _, _ := runCLI(t, root, "comment", "import", "notes/Weekly.md", "--in", exported, "--apply"); code != 0 {
		t.Fatal("comment import 失败")
	}
	_, p = jsonPayload(t, root, "comment", "list", "notes/Weekly.md")
	if len(p["threads"].([]any)) != 1 {
		t.Errorf("导入后评论数 = %d, 期望 1", len(p["threads"].([]any)))
	}
	if code, _, _ := runCLI(t, root, "comment", "import", "notes/Weekly.md", "--in", "missing.json", "--apply"); code != 1 {
		t.Errorf("导入缺失文件退出码 = %d, 期望 1", code)
	}
	if code, _, _ := runCLI(t, root, "comment", "edit", "missing.md", threadID, "--body", "x"); code != 1 {
		t.Errorf("缺失文档退出码 = %d, 期望 1", code)
	}
}

func TestCmdFormat04(t *testing.T) {
	root := v2Library(t)
	code, p := jsonPayload(t, root, "format", "notes/Today.xml", "--to", "markdown")
	if code != 0 {
		t.Fatalf("xml→md 退出码 %d, %v", code, p)
	}
	if !strings.HasSuffix(p["out"].(string), ".md") {
		t.Error("转换副本应为 .md")
	}
	if code, _, _ := runCLI(t, root, "format", "notes/Weekly.md", "--to", "xml"); code != 1 {
		t.Errorf("md→xml 退出码 = %d, 期望 1（CLI 不支持该方向）", code)
	}
	if code, _, _ := runCLI(t, root, "format", "notes/Weekly.md", "--to", "pdf"); code != 2 {
		t.Errorf("非法格式退出码 = %d, 期望 2", code)
	}
	if code, _, _ := runCLI(t, root, "format", "missing.md", "--to", "markdown"); code != 1 {
		t.Errorf("缺失文档退出码 = %d, 期望 1", code)
	}
}

func TestCmdReplaceTextNormalize04(t *testing.T) {
	root := v2Library(t)
	writeDoc(t, root, "Norm.md", "标题\n\n\n段落一。\n段落二。\n")
	code, _ := jsonPayload(t, root, "normalize", "Norm.md", "--apply")
	if code != 0 {
		t.Fatalf("normalize 退出码 %d", code)
	}
	if strings.Contains(readDocText(t, root, "Norm.md"), "\n\n\n") {
		t.Error("多余空行未整理")
	}
	writeDoc(t, root, "Repl.md", "苹果 苹果 梨\n")
	code, _ = jsonPayload(t, root, "replace-text", "Repl.md", "--old", "苹果", "--new", "橘子", "--all", "--apply")
	if code != 0 {
		t.Fatalf("replace-text 退出码 %d", code)
	}
	if !strings.Contains(readDocText(t, root, "Repl.md"), "橘子 橘子") {
		t.Error("正则替换未落盘")
	}
	if code, _, _ := runCLI(t, root, "replace-text", "Repl.md", "--old", "[", "--new", "x"); code != 2 {
		t.Errorf("非法正则退出码 = %d, 期望 2", code)
	}
	if code, _, _ := runCLI(t, root, "normalize", "notes/Today.xml", "--apply"); code != 1 {
		t.Errorf("XML normalize 退出码 = %d, 期望 1", code)
	}
}

// ---- X05 ----

func TestCmdExportTxt05(t *testing.T) {
	root := v2Library(t)
	out := filepath.Join(t.TempDir(), "notes.txt")
	code, p := jsonPayload(t, root, "export", "notes/Weekly.md", "--format", "txt", "--out", out)
	if code != 0 {
		t.Fatalf("txt 导出退出码 %d, %v", code, p)
	}
	b, _ := os.ReadFile(out)
	if !strings.Contains(string(b), "周报") {
		t.Errorf("txt 内容异常: %.120q", b)
	}
	if code, _, _ := runCLI(t, root, "export", "missing.md", "--format", "txt", "--out", out); code != 1 {
		t.Errorf("缺失文档退出码 = %d, 期望 1", code)
	}
}

func TestCmdAttachUndoDryRun05(t *testing.T) {
	root := v2Library(t)
	writeDoc(t, root, ".assets/orphan.png", "fake")
	if code, _, _ := runCLI(t, root, "attachments", "clean", "--apply"); code != 0 {
		t.Fatal("attachments clean 失败")
	}
	code, p := jsonPayload(t, root, "attachments", "undo", "--dry-run")
	if code != 0 {
		t.Fatalf("undo dry-run 退出码 %d", code)
	}
	if p["dry_run"] != true || p["count"].(float64) != 1 {
		t.Errorf("undo dry-run 预览异常: %v", p)
	}
}

func TestCmdTemplateFrom05(t *testing.T) {
	root := v2Library(t)
	code, p := jsonPayload(t, root, "template", "from", "notes/Weekly.md", "--name", "周报模板")
	if code != 0 {
		t.Fatalf("template from 退出码 %d, %v", code, p)
	}
	_, p = jsonPayload(t, root, "template", "list")
	found := false
	for _, item := range p["items"].([]any) {
		if item.(string) == "周报模板" {
			found = true
		}
	}
	if !found {
		t.Error("template from 未出现在模板列表")
	}
	if code, _, _ := runCLI(t, root, "template", "from", "missing.md", "--name", "x"); code != 1 {
		t.Errorf("缺失文档退出码 = %d, 期望 1", code)
	}
}

func TestCmdGuideImport05(t *testing.T) {
	root := v2Library(t)
	code, p := jsonPayload(t, root, "guide", "import")
	if code != 0 {
		t.Fatalf("guide import 退出码 %d, %v", code, p)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p["rel"].(string)))); err != nil {
		t.Error("指南文档未创建")
	}
	// 重复导入默认不覆盖。
	code, p = jsonPayload(t, root, "guide", "import")
	if p["created"] != false {
		t.Error("已存在指南不应被覆盖")
	}
	if code, _, _ := runCLI(t, root, "guide", "bad-sub"); code != 2 {
		t.Errorf("未知子命令退出码 = %d, 期望 2", code)
	}
}

// ---- X07 script DSL ----

func TestCmdRunDSL07(t *testing.T) {
	root := v2Library(t)
	script := filepath.Join(root, "script.gedit")
	content := `# 注释行，不会执行
$doc = Inbox.md
path $doc
info ${doc}
`
	if err := os.WriteFile(script, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	code, p := jsonPayload(t, root, "run", script)
	if code != 0 {
		t.Fatalf("脚本退出码 %d, %v", code, p)
	}
	results := p["results"].([]any)
	commandResults := 0
	for _, r := range results {
		rm := r.(map[string]any)
		if strings.HasPrefix(rm["command"].(string), "set ") {
			continue
		}
		commandResults++
		if rm["exit"].(float64) != 0 {
			t.Errorf("步骤失败: %v", r)
		}
	}
	if commandResults != 2 {
		t.Fatalf("命令步骤数 = %d, 期望 2", commandResults)
	}

	// 未知内部命令：脚本整体退出 1。
	bad := filepath.Join(root, "bad.gedit")
	_ = os.WriteFile(bad, []byte("frobnicate doc\n"), 0o644)
	if code, _, _ := runCLI(t, root, "run", bad); code != 1 {
		t.Errorf("未知命令脚本退出码 = %d, 期望 1", code)
	}
	// 递归 run 禁止。
	rec := filepath.Join(root, "rec.gedit")
	_ = os.WriteFile(rec, []byte("run script.gedit\n"), 0o644)
	if code, _, _ := runCLI(t, root, "run", rec); code != 1 {
		t.Errorf("递归 run 退出码 = %d, 期望 1", code)
	}
	if code, _, _ := runCLI(t, root, "run", "missing.gedit"); code != 1 {
		t.Errorf("缺失脚本退出码 = %d, 期望 1", code)
	}
	if code, _, _ := runCLI(t, root, "run"); code != 2 {
		t.Errorf("缺脚本退出码 = %d, 期望 2", code)
	}
}

// ---- X08 agent tools / history / context ----

func TestCmdAgentToolsHistoryContext08(t *testing.T) {
	root := v2Library(t)
	code, p := jsonPayload(t, root, "agent", "tools")
	if code != 0 {
		t.Fatalf("agent tools 退出码 %d", code)
	}
	rows := p["items"].([]any)
	if len(rows) != len(agent.Registry) {
		t.Errorf("tools 数 = %d, 与 Registry %d 不一致", len(rows), len(agent.Registry))
	}
	ids := map[string]bool{}
	for _, row := range rows {
		ids[row.(map[string]any)["id"].(string)] = true
	}
	for _, act := range agent.Registry {
		if !ids[act.ID] {
			t.Errorf("tools/list 缺少动作 %s", act.ID)
		}
	}

	code, p = jsonPayload(t, root, "agent", "history")
	if code != 0 {
		t.Fatalf("agent history 退出码 %d", code)
	}
	if p["count"].(float64) != 0 {
		t.Errorf("空历史 count = %v", p["count"])
	}

	// 位置引用进入计划上下文。
	code, p = jsonPayload(t, root, "agent", "run", "read-doc", "--args", `{"path":"Inbox.md"}`, "--context", `{"selection":"#0"}`)
	if code != 0 {
		t.Fatalf("agent run 退出码 %d, %v", code, p)
	}
	ctx := p["plan"].(map[string]any)["context"].(map[string]any)
	if ctx["selection"] != "#0" {
		t.Errorf("位置引用未带入计划: %v", ctx)
	}
	if code, _, _ := runCLI(t, root, "agent", "run", "no-such-action"); code != 1 {
		t.Errorf("未知动作退出码 = %d, 期望 1", code)
	}
	if code, _, _ := runCLI(t, root, "agent", "run"); code != 2 {
		t.Errorf("缺动作退出码 = %d, 期望 2", code)
	}
}
