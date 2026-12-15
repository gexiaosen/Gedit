package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/agent"
	"github.com/gexiaosen/gedit/internal/mcp"
)

// seedAgentLibrary writes the documents shown in the Agent/MCP panel shots.
func seedAgentLibrary(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeSeedPanelDoc(t, root, "Note.md", "---\ntags: [工作, 生活]\n---\n# Note\n\n旧文本\n第二段\n")
	writeSeedPanelDoc(t, root, "Inbox.md", "# 收件箱\n\n待办事项清单。\n")
	return root
}

func writeSeedPanelDoc(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func panelStatuses() []mcp.Status {
	schema := json.RawMessage(`{"type":"object","properties":{"text":{"type":"string","description":"回显文本"}},"required":["text"]}`)
	return []mcp.Status{{
		Name:      "local-fake",
		Enabled:   true,
		Connected: true,
		State:     mcp.StateConnected,
		Tools: []mcp.Tool{
			{Name: "echo", Description: "把输入文本原样返回", InputSchema: schema},
			{Name: "search", Description: "在服务器索引中检索关键词"},
		},
		Resources: []mcp.Resource{{URI: "file:///demo.md", Name: "demo.md", Description: "示例资源"}},
		Prompts:   []mcp.Prompt{{Name: "summarize", Description: "总结一段内容"}},
	}}
}

// TestAgentPanelScreenshots renders the MCP server list, the tool call box, the
// built-in action dry-run preview and the execution history. State is preset
// so the shots do not depend on a real external MCP server.
func TestAgentPanelScreenshots(t *testing.T) {
	root := seedAgentLibrary(t)

	// 1. MCP server panel: connected server, tools, resources and prompts.
	a := newApp(root)
	a.agent.open = true
	a.agent.loaded = true
	a.agent.tab = 0
	a.agent.statuses = panelStatuses()
	a.agent.selServer = 0
	a.agent.selTool = 0
	tt := ui.NewTester(a.view, 1280, 800)
	if !tt.HasText("local-fake") {
		t.Logf("texts: %q", tt.Texts())
	}
	saveScreenshot(t, tt, "mcp-servers.png")

	// 2. Tool call box: filled arguments and the returned result text.
	a.agent.toolArgs = `{"text": "你好，世界"}`
	a.agent.toolResult = "echo: 你好，世界"
	tt = ui.NewTester(a.view, 1280, 800)
	saveScreenshot(t, tt, "mcp-tool-call.png")

	// 3. Built-in action dry-run preview: selected action, parameters and the
	// before/after change fragments.
	a.agent.tab = 1
	a.agent.actionIdx = 2 // replace-text
	a.agent.paramVals = []string{"Note.md", "旧文本", "新文本"}
	a.agent.previewMsg = "预览：以下片段将被替换"
	a.agent.previewChanges = []agent.Change{{
		Rel: "Note.md", Exists: true, OldSize: 46, NewSize: 46,
		Summary: "替换 1 处文本",
		Hunks:   []agent.Hunk{{Line: 3, Old: "旧文本", New: "新文本"}},
	}}
	a.agent.agentMsg = ""
	tt = ui.NewTester(a.view, 1280, 800)
	saveScreenshot(t, tt, "agent-dryrun.png")

	// 4. Execution history after an applied action, plus a read-only record.
	a.agent.tab = 2
	a.agent.history = []agent.LogEntry{
		{
			At: "2026-12-15T10:20:00+08:00", Action: "replace-text", Label: "替换文本",
			Params:  map[string]string{"path": "Note.md"},
			Applied: true, Status: "applied", Result: "已替换 1 处文本: Note.md",
			Files: []string{"Note.md"},
		},
		{
			At: "2026-12-15T10:18:00+08:00", Action: "read-doc", Label: "读文档",
			Applied: false, Status: "readonly", Result: "# Note\n旧文本\n第二段",
		},
	}
	tt = ui.NewTester(a.view, 1280, 800)
	saveScreenshot(t, tt, "agent-history.png")
}
