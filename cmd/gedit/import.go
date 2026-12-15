package main

import (
	"fmt"
	"io"

	"github.com/gexiaosen/gedit/internal/importer"
)

const importHelp = `用法: gedit import <来源> [参数]

子命令:
  import siyuan <思源工作空间> --dest <库> [--dry-run|--apply] [--json]
                                把 .sy 块树转换为 Markdown 导入目标库；
                                默认 dry-run 只统计预览，--apply 才写盘并生成报告。
`

// cmdImport dispatches a note-app import command.
func (c *cli) cmdImport(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, importHelp)
		return exitOK
	}
	if len(argv) == 0 {
		return c.failUsage("import 需要来源子命令（siyuan）")
	}
	switch argv[0] {
	case "siyuan":
		return c.cmdImportSiyuan(argv[1:])
	default:
		return c.failUsage("未知导入来源: %s", argv[0])
	}
}

func (c *cli) cmdImportSiyuan(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, importHelp)
		return exitOK
	}
	fs := newFlagSet("import siyuan", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, importHelp) })
	dest := fs.String("dest", "", "目标库目录（默认当前库）")
	dryRun := fs.Bool("dry-run", false, "只统计预览，不写盘（默认）")
	apply := fs.Bool("apply", false, "执行导入并写盘")
	if err := fs.Parse(reorderArgs(argv, []string{"dry-run", "apply"}, []string{"dest"})); err != nil {
		return c.failUsage("解析 import siyuan 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("import siyuan 需要一个思源工作空间目录")
	}

	target := *dest
	if target == "" {
		target = c.root
	}
	useApply := *apply && !*dryRun
	rep, err := importer.ImportSiyuan(args[0], target, useApply)
	if err != nil {
		return c.failBusiness("思源导入失败: %v", err)
	}

	c.emit(map[string]any{
		"docs":        rep.Docs,
		"attachments": rep.Attachments,
		"skipped":     rep.Skipped,
		"failed":      rep.Failed,
		"dryRun":      rep.DryRun,
		"reportPath":  rep.ReportPath,
	})
	if c.json {
		return exitOK
	}

	fmt.Fprintf(c.stdout, "文档 %d，附件 %d，跳过 %d，失败 %d",
		len(rep.Docs), len(rep.Attachments), len(rep.Skipped), len(rep.Failed))
	if rep.DryRun {
		fmt.Fprintln(c.stdout, "（dry-run；加 --apply 执行导入）")
	} else {
		fmt.Fprintln(c.stdout)
	}
	if rep.ReportPath != "" {
		fmt.Fprintf(c.stdout, "报告: %s\n", rep.ReportPath)
	}
	for _, f := range rep.Failed {
		fmt.Fprintf(c.stdout, "失败: %s: %s\n", f.Rel, f.Error)
	}
	if len(rep.Failed) > 0 {
		return exitBusiness
	}
	return exitOK
}
