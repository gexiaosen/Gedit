package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMcpListEmptyJSON(t *testing.T) {
	root := t.TempDir()
	code, out, err := runCLI(t, root, "--json", "mcp", "list")
	if code != 0 {
		t.Fatalf("mcp list 退出码 = %d stderr: %s", code, err)
	}
	var v struct {
		Servers []any `json:"servers"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("输出非法 JSON %q: %v", out, err)
	}
	if len(v.Servers) != 0 {
		t.Fatalf("servers = %v", v.Servers)
	}
}

func TestMcpCallUnknownServer(t *testing.T) {
	root := t.TempDir()
	code, out, err := runCLI(t, root, "--json", "mcp", "call", "nope", "echo", "--args", "{}")
	if code != 1 {
		t.Fatalf("退出码 = %d, 期望 1, stderr: %s", code, err)
	}
	if out != "" {
		t.Fatalf("错误结果不应到 stdout: %q", out)
	}
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal([]byte(err), &e) != nil || e.Error == "" {
		t.Fatalf("stderr 错误 JSON = %q", err)
	}
}

func TestAgentRunDryRunJSON(t *testing.T) {
	root := t.TempDir()
	writeDoc(t, root, "Inbox.md", "# 收件箱\n旧文本\n")
	before, _ := os.ReadFile(filepath.Join(root, "Inbox.md"))

	code, out, err := runCLI(t, root, "--json", "agent", "run", "replace-text",
		"--args", `{"path":"Inbox.md","old":"旧文本","new":"新文本"}`, "--dry-run")
	if code != 0 {
		t.Fatalf("agent dry-run 退出码 = %d stderr: %s", code, err)
	}
	var v struct {
		Plan struct {
			Action  string `json:"action"`
			Changes []struct {
				Rel string `json:"rel"`
			} `json:"changes"`
		} `json:"plan"`
		Applied bool `json:"applied"`
		Result  any  `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("非法 JSON %q: %v", out, err)
	}
	if v.Applied || v.Result != nil || v.Plan.Action != "replace-text" || len(v.Plan.Changes) != 1 {
		t.Fatalf("输出 = %+v", v)
	}
	after, _ := os.ReadFile(filepath.Join(root, "Inbox.md"))
	if string(after) != string(before) {
		t.Fatal("dry-run 改动了文档")
	}
	if _, err := os.Stat(filepath.Join(root, ".gedit", "agent-log.jsonl")); !os.IsNotExist(err) {
		t.Fatal("dry-run 不应写历史日志")
	}
}

func TestAgentRunApplyJSON(t *testing.T) {
	root := t.TempDir()
	writeDoc(t, root, "Inbox.md", "# 收件箱\n旧文本\n")

	code, out, err := runCLI(t, root, "--json", "agent", "run", "replace-text",
		"--args", `{"path":"Inbox.md","old":"旧文本","new":"新文本"}`, "--apply")
	if code != 0 {
		t.Fatalf("agent apply 退出码 = %d stderr: %s", code, err)
	}
	var v struct {
		Applied bool `json:"applied"`
		Result  struct {
			Applied bool     `json:"applied"`
			Message string   `json:"message"`
			Files   []string `json:"files"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("非法 JSON %q: %v", out, err)
	}
	if !v.Applied || !v.Result.Applied || len(v.Result.Files) != 1 || !strings.Contains(v.Result.Message, "Inbox.md") {
		t.Fatalf("输出 = %+v", v)
	}
	data, _ := os.ReadFile(filepath.Join(root, "Inbox.md"))
	if !strings.Contains(string(data), "新文本") {
		t.Fatalf("内容 = %q", string(data))
	}
	if _, err := os.Stat(filepath.Join(root, ".gedit", "agent-log.jsonl")); err != nil {
		t.Fatalf("apply 应写历史日志: %v", err)
	}
}

func TestAgentUnknownAction(t *testing.T) {
	root := t.TempDir()
	code, _, err := runCLI(t, root, "agent", "run", "nope", "--args", "{}")
	if code != 1 {
		t.Fatalf("退出码 = %d, 期望 1, stderr: %s", code, err)
	}
}
