package main

import (
	"fmt"
	"io"

	"github.com/gexiaosen/gedit/internal/agent"
)

// agentToolRow mirrors one built-in action for the CLI and matches the shape
// the MCP server advertises through tools/list: the registry is the single
// source, so the two never drift apart.
type agentToolRow struct {
	ID          string        `json:"id"`
	Label       string        `json:"label"`
	Description string        `json:"description"`
	ReadOnly    bool          `json:"readOnly"`
	Params      []agent.Param `json:"params"`
}

func (c *cli) cmdAgentTools(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.agent"))
		return exitOK
	}
	fs := newFlagSet("agent tools", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.agent")) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 agent tools 参数: %v", err)
	}
	rows := []agentToolRow{}
	for _, act := range agent.Registry {
		rows = append(rows, agentToolRow{ID: act.ID, Label: act.Label, Description: act.Description, ReadOnly: act.ReadOnly, Params: act.Params})
		if !c.json {
			readOnly := "写"
			if act.ReadOnly {
				readOnly = "只读"
			}
			fmt.Fprintf(c.stdout, "%s\t%s\t%s\n", act.ID, readOnly, act.Label)
			if act.Description != "" {
				fmt.Fprintf(c.stdout, "  %s\n", act.Description)
			}
		}
	}
	c.emit(map[string]any{"items": rows, "count": len(rows)})
	return exitOK
}

func (c *cli) cmdAgentHistory(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.agent"))
		return exitOK
	}
	fs := newFlagSet("agent history", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.agent")) })
	limit := fs.Int("limit", 0, "最多输出最近 N 条历史")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"limit"})); err != nil {
		return c.failUsage("解析 agent history 参数: %v", err)
	}
	runner := agent.New(c.root)
	entries, err := runner.LoadLog()
	if err != nil {
		return c.failBusiness("读取 Agent 历史失败: %v", err)
	}
	if *limit > 0 && len(entries) > *limit {
		entries = entries[:*limit]
	}
	rows := make([]agent.LogEntry, 0, len(entries))
	rows = append(rows, entries...)
	if !c.json {
		if len(entries) == 0 {
			fmt.Fprintln(c.stdout, "（还没有 Agent 执行历史）")
		}
		for _, e := range entries {
			state := "只读"
			if e.Applied {
				state = "已应用"
			}
			if e.Status == "failed" {
				state = "失败"
			}
			fmt.Fprintf(c.stdout, "%s\t%s\t%s\t%s\n", e.At, e.Label, state, e.Result)
		}
	}
	c.emit(map[string]any{"items": rows, "count": len(rows)})
	return exitOK
}
