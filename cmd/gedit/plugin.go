package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gexiaosen/gedit/internal/mcp"
)

const pluginHelp = `用法: gedit plugin install <claude|codex> [--print|--write]

把 Gedit 注册为外部客户端的 MCP 服务器：
  plugin install claude [--config .mcp.json] [--print]
                                合并写入 .mcp.json（保留其它服务器）；
                                --print 只打印片段，不写文件。
  plugin install codex [--write]
                                打印 ~/.codex/config.toml 片段与 AGENTS.md
                                建议块；--write 才落盘，默认只打印。

注册后重启对应客户端即可看到 Gedit 工具。
`

func (c *cli) cmdPlugin(argv []string) int {
	if helpWanted(argv) || len(argv) == 0 {
		fmt.Fprint(c.stdout, pluginHelp)
		if len(argv) == 0 {
			return exitUsage
		}
		return exitOK
	}
	switch argv[0] {
	case "install":
		return c.cmdPluginInstall(argv[1:])
	default:
		return c.failUsage("未知 plugin 子命令: %s", argv[0])
	}
}

func (c *cli) cmdPluginInstall(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, pluginHelp)
		return exitOK
	}
	fs := newFlagSet("plugin install", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, pluginHelp) })
	print := fs.Bool("print", false, "只打印配置片段，不写文件")
	write := fs.Bool("write", false, "写入配置（Codex 默认只打印）")
	config := fs.String("config", "", "Claude .mcp.json 路径（默认 ./.mcp.json）")
	if err := fs.Parse(reorderArgs(argv, []string{"print", "write"}, []string{"config"})); err != nil {
		return c.failUsage("解析 plugin install 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("plugin install 需要 claude 或 codex")
	}
	target := args[0]
	if target != "claude" && target != "codex" {
		return c.failUsage("未知客户端: %s（claude 或 codex）", target)
	}

	command, err := os.Executable()
	if err != nil || command == "" {
		command = "gedit"
	}
	serverArgs := []string{"mcp", "serve"}
	if c.root != "" && c.root != "." {
		serverArgs = append(serverArgs, "--library", c.root)
	}
	ps := mcp.PluginServer{Command: command, Args: serverArgs}

	if target == "claude" {
		return c.installClaude(ps, *print, *config)
	}
	return c.installCodex(ps, *print, *write)
}

func (c *cli) installClaude(ps mcp.PluginServer, print bool, configPath string) int {
	if configPath == "" {
		configPath = ".mcp.json"
	}

	var existing map[string]any
	if data, err := os.ReadFile(configPath); err == nil {
		var doc map[string]any
		if json.Unmarshal(data, &doc) == nil {
			if servers, ok := doc["mcpServers"].(map[string]any); ok {
				existing = servers
			}
		}
	}
	doc := map[string]any{"mcpServers": mcp.MergeClaudeServers(existing, mcp.ClaudeEntry(ps))}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return c.failBusiness("生成 .mcp.json 失败: %v", err)
	}
	data = append(data, '\n')

	nextStep := "重启 Claude Code 后，Gedit 会作为 MCP 服务器出现在工具列表中。"
	c.emit(map[string]any{"target": "claude", "written": !print, "path": configPath, "config": string(data), "nextStep": nextStep})
	if print {
		fmt.Fprint(c.stdout, string(data))
		fmt.Fprintln(c.stdout, nextStep)
		return exitOK
	}
	if err := os.WriteFile(configPath, data, 0o644); err != nil {
		return c.failBusiness("写入 %s 失败: %v", configPath, err)
	}
	fmt.Fprintf(c.stdout, "已写入 %s；%s\n", configPath, nextStep)
	return exitOK
}

func (c *cli) installCodex(ps mcp.PluginServer, print, write bool) int {
	toml := mcp.CodexTOML(ps)
	agents := mcp.CodexAgentsBlock(ps)
	nextStep := "重启 Codex 后，Gedit 会作为 MCP 服务器出现在工具列表中。"

	var paths []string
	if write {
		home, err := os.UserHomeDir()
		if err != nil {
			return c.failBusiness("获取用户目录失败: %v", err)
		}
		codexDir := filepath.Join(home, ".codex")
		if err := os.MkdirAll(codexDir, 0o755); err != nil {
			return c.failBusiness("创建 %s 失败: %v", codexDir, err)
		}
		cfgPath := filepath.Join(codexDir, "config.toml")
		if err := upsertSection(cfgPath, "[mcp_servers.gedit]", toml); err != nil {
			return c.failBusiness("写入 %s 失败: %v", cfgPath, err)
		}
		agentsPath := "AGENTS.md"
		if err := upsertBlock(agentsPath, "## Gedit MCP server", agents); err != nil {
			return c.failBusiness("写入 %s 失败: %v", agentsPath, err)
		}
		paths = []string{cfgPath, agentsPath}
	}

	c.emit(map[string]any{"target": "codex", "written": write, "paths": paths, "configTOML": toml, "agentsBlock": agents, "nextStep": nextStep})
	if print || !write {
		fmt.Fprintln(c.stdout, "# ~/.codex/config.toml 片段")
		fmt.Fprint(c.stdout, toml)
		fmt.Fprintln(c.stdout, "\n# AGENTS.md 建议块")
		fmt.Fprint(c.stdout, agents)
		fmt.Fprintln(c.stdout, nextStep)
		return exitOK
	}
	fmt.Fprintf(c.stdout, "已写入 %s；%s\n", strings.Join(paths, " 与 "), nextStep)
	return exitOK
}

// upsertSection replaces an existing TOML section headed by header, or
// appends the block when the section is absent.
func upsertSection(path, header, block string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return os.WriteFile(path, []byte(block), 0o644)
		}
		return err
	}
	content := string(data)
	idx := strings.Index(content, header)
	if idx < 0 {
		return os.WriteFile(path, []byte(strings.TrimRight(content, "\n")+"\n\n"+block), 0o644)
	}
	end := strings.Index(content[idx+len(header):], "\n[")
	var next int
	if end >= 0 {
		next = idx + len(header) + end
	} else {
		next = len(content)
	}
	updated := content[:idx] + strings.TrimRight(block, "\n") + "\n" + content[next:]
	return os.WriteFile(path, []byte(updated), 0o644)
}

// upsertBlock replaces a Markdown block headed by heading, or appends it.
func upsertBlock(path, heading, block string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return os.WriteFile(path, []byte(block), 0o644)
		}
		return err
	}
	if strings.Contains(string(data), heading) {
		return nil
	}
	return os.WriteFile(path, []byte(strings.TrimRight(string(data), "\n")+"\n\n"+block), 0o644)
}
