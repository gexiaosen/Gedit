package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/gexiaosen/gedit/internal/mcp"
)

const mcpHelp = `用法: gedit mcp <子命令>

子命令:
  mcp list                      列出配置的 MCP 服务器、连接状态与工具数量
  mcp call <服务器> <工具> --args '<json>'
                                调用服务器工具，参数为 JSON 对象

全局 --json 输出结构化结果；外部工具返回内容一律按不可信文本展示。
`

func (c *cli) cmdMcp(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, mcpHelp)
		return exitOK
	}
	if len(argv) == 0 {
		return c.failUsage("mcp 需要子命令 list 或 call")
	}
	switch argv[0] {
	case "list":
		return c.cmdMcpList(argv[1:])
	case "call":
		return c.cmdMcpCall(argv[1:])
	case "serve":
		return c.cmdMcpServe(argv[1:])
	default:
		return c.failUsage("未知 mcp 子命令: %s", argv[0])
	}
}

// cmdMcpServe runs Gedit as an MCP stdio server against the current library.
// It blocks until stdin closes; responses are serialized by the server.
func (c *cli) cmdMcpServe(argv []string) int {
	fs := newFlagSet("mcp serve", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, mcpHelp) })
	_ = fs.Parse(argv)
	server := mcp.NewServer(c.root)
	if err := server.Serve(context.Background(), os.Stdin, os.Stdout); err != nil {
		return c.failBusiness("MCP server 退出: %v", err)
	}
	return exitOK
}

func (c *cli) cmdMcpList(argv []string) int {
	fs := newFlagSet("mcp list", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, mcpHelp) })
	_ = fs.Parse(argv)

	ctx, cancel := context.WithTimeout(context.Background(), mcp.DefaultCallTimeout)
	defer cancel()
	statuses := mcp.NewManager(c.root).Refresh(ctx)

	c.emit(map[string]any{"servers": statuses})
	if c.json {
		return exitOK
	}
	for _, st := range statuses {
		line := fmt.Sprintf("%s\t%s", st.Name, stateLabel(st.State))
		fmt.Fprintln(c.stdout, line)
		if st.Detail != "" {
			for _, d := range strings.Split(strings.TrimSpace(st.Detail), "\n") {
				fmt.Fprintf(c.stdout, "  %s\n", d)
			}
		}
		fmt.Fprintf(c.stdout, "  工具 %d", len(st.Tools))
		if st.ResourcesUnsupported {
			fmt.Fprint(c.stdout, "；资源: 不支持")
		} else {
			fmt.Fprintf(c.stdout, "；资源 %d", len(st.Resources))
		}
		if st.PromptsUnsupported {
			fmt.Fprint(c.stdout, "；提示词: 不支持")
		} else {
			fmt.Fprintf(c.stdout, "；提示词 %d", len(st.Prompts))
		}
		fmt.Fprintln(c.stdout)
	}
	return exitOK
}

func (c *cli) cmdMcpCall(argv []string) int {
	fs := newFlagSet("mcp call", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, mcpHelp) })
	argsJSON := fs.String("args", "{}", "工具参数 JSON 对象")
	reordered := reorderArgs(argv, nil, []string{"args"})
	if err := fs.Parse(reordered); err != nil {
		return c.failUsage("解析 mcp call 参数: %v", err)
	}
	pos := fs.Args()
	if len(pos) != 2 {
		return c.failUsage("mcp call 需要 <服务器> 与 <工具>")
	}
	server, tool := pos[0], pos[1]

	var arguments map[string]any
	if strings.TrimSpace(*argsJSON) == "" {
		arguments = map[string]any{}
	} else if err := json.Unmarshal([]byte(*argsJSON), &arguments); err != nil {
		return c.failUsage("解析 --args JSON: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), mcp.DefaultCallTimeout)
	defer cancel()
	client, err := mcp.NewManager(c.root).Connect(ctx, server)
	if err != nil {
		return c.failBusiness("连接服务器 %q 失败: %v", server, err)
	}
	res, err := client.CallTool(ctx, tool, arguments)
	if err != nil {
		return c.failBusiness("调用工具 %q 失败: %v", tool, err)
	}
	if res.IsError {
		return c.failBusiness("工具返回错误: %s", res.Text())
	}

	c.emit(map[string]any{"server": server, "tool": tool, "result": res})
	if !c.json {
		fmt.Fprint(c.stdout, res.Text())
	}
	return exitOK
}

func stateLabel(state string) string {
	switch state {
	case mcp.StateConnected:
		return "已连接"
	case mcp.StateDisabled:
		return "已禁用"
	case mcp.StateError:
		return "错误"
	}
	return state
}
