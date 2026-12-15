package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/gexiaosen/gedit/internal/crash"
)

// cmdCrash exposes the local crash-report store (Z02). Reports always stay
// local unless the switch is on and an endpoint is configured; list/show/clear
// manage the on-disk reports, and `crash test` only panics when
// GEDIT_CRASH_TEST=1 so it cannot be triggered by accident.
func (c *cli) cmdCrash(argv []string) int {
	if helpWanted(argv) || len(argv) == 0 {
		fmt.Fprint(c.stdout, c.helpText("cli.help.crash"))
		if len(argv) == 0 {
			return exitUsage
		}
		return exitOK
	}
	switch argv[0] {
	case "list":
		return c.crashList()
	case "show":
		return c.crashShow(argv[1:])
	case "clear":
		return c.crashClear(argv[1:])
	case "set":
		return c.crashSet(argv[1:])
	case "test":
		return c.crashTest()
	default:
		return c.failUsage("未知 crash 子命令: %s（list / show / clear / set / test）", argv[0])
	}
}

func (c *cli) crashList() int {
	reps, err := crash.List(c.root)
	if err != nil {
		return c.failBusiness("读取崩溃报告失败: %v", err)
	}
	c.emit(map[string]any{"reports": reps})
	if c.json {
		return exitOK
	}
	if len(reps) == 0 {
		fmt.Fprintln(c.stdout, "没有崩溃报告")
		return exitOK
	}
	for _, r := range reps {
		fmt.Fprintf(c.stdout, "%s  %s  %s  %s\n", r.ID, r.At, r.Source, r.Panic)
	}
	return exitOK
}

func (c *cli) crashShow(argv []string) int {
	if len(argv) != 1 {
		return c.failUsage("crash show 需要报告 ID")
	}
	rep, err := crash.Show(c.root, argv[0])
	if err != nil {
		return c.failBusiness("读取报告失败: %v", err)
	}
	c.emit(map[string]any{"report": rep})
	if c.json {
		return exitOK
	}
	fmt.Fprintf(c.stdout, "ID: %s\n时间: %s\n版本: %s\n平台: %s/%s\n来源: %s\n崩溃: %s\n\n堆栈:\n%s\n",
		rep.ID, rep.At, rep.Version, rep.OS, rep.Arch, rep.Source, rep.Panic, rep.Stack)
	return exitOK
}

func (c *cli) crashClear(argv []string) int {
	fs := newFlagSet("crash clear", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.crash")) })
	yes := fs.Bool("yes", false, "确认清除全部崩溃报告")
	if err := fs.Parse(reorderArgs(argv, []string{"yes"}, nil)); err != nil {
		return c.failUsage("解析 crash clear 参数: %v", err)
	}
	if !*yes {
		return c.failUsage("crash clear 需要 --yes 确认")
	}
	if err := crash.Clear(c.root); err != nil {
		return c.failBusiness("清除崩溃报告失败: %v", err)
	}
	c.emit(map[string]any{"cleared": true})
	if !c.json {
		fmt.Fprintln(c.stdout, "已清除全部崩溃报告")
	}
	return exitOK
}

func (c *cli) crashSet(argv []string) int {
	if len(argv) != 2 {
		return c.failUsage("crash set 需要 <字段> <值>（字段: enabled, endpoint）")
	}
	field, raw := argv[0], strings.TrimSpace(argv[1])
	s := crash.Load(c.root)
	switch field {
	case "enabled":
		v, err := strconv.ParseBool(strings.ToLower(raw))
		if err != nil {
			return c.failUsage("enabled 需要 true/false: %v", err)
		}
		s.Enabled = v
	case "endpoint":
		s.Endpoint = raw
	default:
		return c.failUsage("未知字段: %s（enabled, endpoint）", field)
	}
	if err := s.Save(c.root); err != nil {
		return c.failBusiness("保存崩溃报告设置失败: %v", err)
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "崩溃报告上报: %s；端点: %s\n", onOff(s.Enabled), emptyLocal(s.Endpoint))
	}
	c.emit(map[string]any{"enabled": s.Enabled, "endpoint": s.Endpoint})
	return exitOK
}

func (c *cli) crashTest() int {
	if os.Getenv("GEDIT_CRASH_TEST") != "1" {
		return c.failBusiness("测试崩溃仅在 GEDIT_CRASH_TEST=1 时可用")
	}
	panic("gedit: 测试崩溃（GEDIT_CRASH_TEST=1）")
}

func onOff(b bool) string {
	if b {
		return "开"
	}
	return "关"
}

func emptyLocal(endpoint string) string {
	if endpoint == "" {
		return "未配置（仅本地保存）"
	}
	return endpoint
}
