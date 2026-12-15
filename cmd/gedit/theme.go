package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/gexiaosen/gedit/internal/ctheme"
	"github.com/gexiaosen/gedit/internal/prefs"
)

// themeRow is one entry of `gedit theme list`.
type themeRow struct {
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

func (c *cli) cmdTheme(args []string) int {
	if helpWanted(args) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.theme"))
		return exitOK
	}
	if len(args) == 0 {
		fmt.Fprint(c.stderr, c.helpText("cli.help.theme"))
		return exitUsage
	}
	switch args[0] {
	case "list":
		return c.themeList()
	case "apply":
		return c.themeApply(args[1:])
	case "path":
		fmt.Fprintln(c.stdout, ctheme.ThemesDir(c.root))
		return exitOK
	}
	return c.failUsage("未知 theme 子命令: %s", args[0])
}

func (c *cli) themeList() int {
	names, err := ctheme.List(ctheme.ThemesDir(c.root))
	if err != nil {
		return c.failBusiness("读取主题目录失败: %v", err)
	}
	active := prefs.Load(c.root).CustomTheme
	rows := make([]themeRow, 0, len(names))
	for _, n := range names {
		rows = append(rows, themeRow{Name: n, Active: n == active})
		if !c.json {
			mark := "  "
			if n == active {
				mark = "* "
			}
			fmt.Fprintf(c.stdout, "%s%s\n", mark, n)
		}
	}
	c.emit(map[string]any{"items": rows})
	return exitOK
}

func (c *cli) themeApply(args []string) int {
	if len(args) == 0 {
		return c.failUsage("theme apply 需要主题名字（或 none 清除）")
	}
	name := strings.TrimSpace(args[0])
	dir := ctheme.ThemesDir(c.root)
	if name != "" && name != "none" {
		p, err := ctheme.Path(dir, name)
		if err != nil {
			return c.failUsage("%v", err)
		}
		if _, err := os.Stat(p); err != nil {
			return c.failBusiness("主题文件不存在: %s", name)
		}
	} else {
		name = ""
	}
	ps := prefs.Load(c.root)
	ps.CustomTheme = name
	if err := ps.Save(c.root); err != nil {
		return c.failBusiness("保存设置失败: %v", err)
	}
	c.emit(map[string]any{"applied": name})
	if !c.json {
		if name == "" {
			fmt.Fprintln(c.stdout, "已清除自定义主题")
		} else {
			fmt.Fprintf(c.stdout, "已应用主题: %s\n", name)
		}
	}
	return exitOK
}
