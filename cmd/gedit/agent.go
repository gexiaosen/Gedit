package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/gexiaosen/gedit/internal/agent"
)

const agentHelp = `用法: gedit agent run <动作> [--dry-run|--apply] [--args '<json>']

内置动作（不依赖外部模型 API）:
  read-doc        读文档      参数: path
  search-library  搜索库      参数: query
  replace-text    替换文本    参数: path, old, new
  new-doc         新建文档    参数: path, title, body
  insert-block    插入块      参数: path, text
  organize-tags   整理标签    参数: path

默认 dry-run 只预览受影响文件与变更片段，不写盘；--apply 经原子写与
版本快照落盘，并追加到 .gedit/agent-log.jsonl 历史。
`

func (c *cli) cmdAgent(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, agentHelp)
		return exitOK
	}
	if len(argv) == 0 || argv[0] != "run" {
		return c.failUsage("agent 子命令: run <动作>")
	}
	return c.cmdAgentRun(argv[1:])
}

func (c *cli) cmdAgentRun(argv []string) int {
	fs := newFlagSet("agent run", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, agentHelp) })
	dryRun := fs.Bool("dry-run", false, "只预览，不写盘（默认）")
	apply := fs.Bool("apply", false, "应用计划：原子写 + 版本快照 + 写历史")
	argsJSON := fs.String("args", "{}", "动作参数 JSON 对象")
	reordered := reorderArgs(argv, []string{"dry-run", "apply"}, []string{"args"})
	if err := fs.Parse(reordered); err != nil {
		return c.failUsage("解析 agent run 参数: %v", err)
	}
	pos := fs.Args()
	if len(pos) != 1 {
		return c.failUsage("agent run 需要一个动作名称")
	}
	action := pos[0]

	params, err := parseArgsJSON(*argsJSON)
	if err != nil {
		return c.failUsage("解析 --args JSON: %v", err)
	}

	runner := agent.New(c.root)
	plan, err := runner.Plan(action, params)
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
