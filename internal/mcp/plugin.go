package mcp

import (
	"fmt"
	"strings"
)

// PluginServer describes how an external client launches Gedit as its MCP
// server: the absolute executable path and the argv passed to it.
type PluginServer struct {
	Command string
	Args    []string
}

// ClaudeEntry builds the mcpServers.gedit object for a Claude Code
// .mcp.json file.
func ClaudeEntry(s PluginServer) map[string]any {
	args := append([]string{}, s.Args...)
	if args == nil {
		args = []string{}
	}
	return map[string]any{"command": s.Command, "args": args}
}

// MergeClaudeServers returns a copy of the existing mcpServers map with the
// gedit entry set; every other configured server is preserved untouched.
func MergeClaudeServers(existing map[string]any, entry map[string]any) map[string]any {
	out := make(map[string]any, len(existing)+1)
	for k, v := range existing {
		out[k] = v
	}
	out["gedit"] = entry
	return out
}

// CodexTOML renders the [mcp_servers.gedit] section for Codex's
// config.toml. It is a fragment, not a whole config file.
func CodexTOML(s PluginServer) string {
	var b strings.Builder
	b.WriteString("[mcp_servers.gedit]\n")
	fmt.Fprintf(&b, "command = %s\n", tomlString(s.Command))
	b.WriteString("args = [")
	for i, a := range s.Args {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(tomlString(a))
	}
	b.WriteString("]\n")
	return b.String()
}

// CodexAgentsBlock renders the AGENTS.md guidance block that tells Codex how
// to reach the Gedit MCP server after a restart.
func CodexAgentsBlock(s PluginServer) string {
	return "## Gedit MCP server\n\n" +
		"Gedit 已注册为 Codex 的 MCP 服务器：命令 `" + strings.Join(append([]string{s.Command}, s.Args...), " ") + "`。\n" +
		"配置见 `~/.codex/config.toml` 的 `[mcp_servers.gedit]`；重启 Codex 后生效。\n"
}

func tomlString(v string) string {
	v = strings.ReplaceAll(v, "\\", "\\\\")
	v = strings.ReplaceAll(v, "\"", "\\\"")
	return "\"" + v + "\""
}
