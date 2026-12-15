package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/gexiaosen/gedit/internal/telemetry"
)

// cmdPrivacy exposes the anonymous-usage switch (X10). The switch defaults to
// off and lives in <library>/.gedit/privacy.json; an empty endpoint keeps
// counters in the local queue even when the switch is on.
func (c *cli) cmdPrivacy(argv []string) int {
	if helpWanted(argv) || len(argv) == 0 {
		fmt.Fprint(c.stdout, c.helpText("cli.help.privacy"))
		if len(argv) == 0 {
			return exitUsage
		}
		return exitOK
	}
	switch argv[0] {
	case "status":
		return c.privacyStatus()
	case "set":
		return c.privacySet(argv[1:])
	default:
		return c.failUsage("未知 privacy 子命令: %s（status / set）", argv[0])
	}
}

func (c *cli) privacyStatus() int {
	s := telemetry.Load(c.root)
	payload := map[string]any{
		"enabled":   s.Enabled,
		"endpoint":  s.Endpoint,
		"localOnly": s.Endpoint == "",
		"queued":    telemetry.QueueLen(c.root),
		"summary":   telemetry.Summary(s),
	}
	c.emit(payload)
	if c.json {
		return exitOK
	}
	state := "关"
	if s.Enabled {
		state = "开"
	}
	fmt.Fprintf(c.stdout, "匿名统计: %s\n", state)
	if s.Endpoint == "" {
		fmt.Fprintln(c.stdout, "上报端点: 未配置（计数仅保存在本机库内，不会发送）")
	} else {
		fmt.Fprintf(c.stdout, "上报端点: %s\n", s.Endpoint)
	}
	fmt.Fprintf(c.stdout, "本地队列: %d 条\n", telemetry.QueueLen(c.root))
	fmt.Fprintln(c.stdout, telemetry.Summary(s))
	return exitOK
}

func (c *cli) privacySet(argv []string) int {
	if len(argv) != 2 {
		return c.failUsage("privacy set 需要 <字段> <值>（字段: enabled, endpoint）")
	}
	field, raw := argv[0], strings.TrimSpace(argv[1])
	s := telemetry.Load(c.root)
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
		return c.failBusiness("保存隐私设置失败: %v", err)
	}
	return c.privacyStatus()
}
