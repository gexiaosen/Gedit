package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/gexiaosen/gedit/internal/agent"
)

func (c *cli) cmdAgent(argv []string) int {
	if helpWanted(argv) || len(argv) == 0 {
		fmt.Fprint(c.stdout, c.helpText("cli.help.agent"))
		if len(argv) == 0 {
			return c.failUsage("agent 子命令: run <动作> | tools | history")
		}
		return exitOK
	}
	switch argv[0] {
	case "run":
		return c.cmdAgentRun(argv[1:])
	case "tools":
		return c.cmdAgentTools(argv[1:])
	case "history":
		return c.cmdAgentHistory(argv[1:])
	default:
		return c.failUsage("未知 agent 子命令: %s", argv[0])
	}
}

func (c *cli) cmdAgentRun(argv []string) int {
	fs := newFlagSet("agent run", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.agent")) })
	dryRun := fs.Bool("dry-run", false, "只预览，不写盘（默认）")
	apply := fs.Bool("apply", false, "应用计划：原子写 + 版本快照 + 写历史")
	argsJSON := fs.String("args", "{}", "动作参数 JSON 对象")
	contextJSON := fs.String("context", "{}", "位置引用 JSON：当前文档 / 块 / 选区等上下文")
	reordered := reorderArgs(argv, []string{"dry-run", "apply"}, []string{"args", "context"})
	if err := fs.Parse(reordered); err != nil {
		return c.failUsage("解析 agent run 参数: %v", err)
	}
	pos := fs.Args()
	if len(pos) != 1 {
		return c.failUsage("agent run 需要一个动作名称")
	}
	if *apply && *dryRun {
		return c.failUsage("--apply 与 --dry-run 不能同时指定")
	}
	action := pos[0]

	params, err := parseArgsJSON(*argsJSON)
	if err != nil {
		return c.failUsage("解析 --args JSON: %v", err)
	}
	context, err := parseArgsJSON(*contextJSON)
	if err != nil {
		return c.failUsage("解析 --context JSON: %v", err)
	}

	runner := agent.New(c.root)
	runner.BudgetBytes = c.snapshotPolicy().BudgetBytes
	plan, err := runner.Plan(action, params, context)
	if err != nil {
		return c.failBusiness("%v", err)
	}

	out := map[string]any{"plan": plan, "applied": false, "result": nil}
	if *apply {
		res, err := runner.Apply(plan)
		if err != nil {
			return c.failBusiness("%v", err)
		}
		out["applied"] = true
		out["result"] = res
	}
	c.emit(out)

	if !c.json {
		printAgentPlan(c.stdout, plan)
		if *apply {
			fmt.Fprintln(c.stdout, "已应用:", resMessage(out))
		} else if !*dryRun {
			fmt.Fprintln(c.stdout, "预览未写入（dry-run）")
		}
	}
	return exitOK
}

func resMessage(out map[string]any) string {
	if res, ok := out["result"].(agent.ApplyResult); ok {
		return res.Message
	}
	return ""
}

func parseArgsJSON(s string) (map[string]string, error) {
	if strings.TrimSpace(s) == "" {
		return map[string]string{}, nil
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s), &raw); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		if v == nil {
			out[k] = ""
		} else {
			out[k] = fmt.Sprint(v)
		}
	}
	return out, nil
}

func printAgentPlan(w io.Writer, p agent.Plan) {
	fmt.Fprintf(w, "动作: %s (%s)\n", p.Label, p.Action)
	if p.Message != "" {
		fmt.Fprintln(w, "预览:", p.Message)
	}
	for _, ch := range p.Changes {
		fmt.Fprintf(w, "  - %s  %d → %d 字节%s\n", ch.Rel, ch.OldSize, ch.NewSize, changeState(ch))
		for _, h := range ch.Hunks {
			if h.Old != "" {
				fmt.Fprintf(w, "      行 %d: - %s\n", h.Line, h.Old)
			}
			if h.New != "" {
				fmt.Fprintf(w, "      行 %d: + %s\n", h.Line, h.New)
			}
		}
	}
}

func changeState(ch agent.Change) string {
	if !ch.Exists {
		return "（新建）"
	}
	return ""
}
