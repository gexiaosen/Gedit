package main

import (
	"fmt"
	"io"

	"github.com/gexiaosen/gedit/internal/importer"
)

// cmdImport dispatches a note-app import command.
func (c *cli) cmdImport(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.import"))
		return exitOK
	}
	if len(argv) == 0 {
		return c.failUsage("import 需要来源子命令（siyuan / logseq / iawriter）")
	}
	switch argv[0] {
	case "siyuan":
		return c.cmdImportSiyuan(argv[1:])
	case "logseq":
		return c.cmdImportNotes(importer.SourceLogseq, "Logseq", argv[1:])
	case "iawriter":
		return c.cmdImportNotes(importer.SourceIWriter, "iA Writer", argv[1:])
	default:
		return c.failUsage("未知导入来源: %s", argv[0])
	}
}

// cmdImportNotes imports a Logseq or iA Writer folder with the shared
// Markdown importer: documents, the preserved directory layout and any
// copied attachments are reported the same way.
func (c *cli) cmdImportNotes(kind importer.Source, label string, argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.import"))
		return exitOK
	}
	fs := newFlagSet("import "+label, c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.import")) })
	dest := fs.String("dest", "", "目标库目录（默认当前库）")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"dest"})); err != nil {
		return c.failUsage("解析 import %s 参数: %v", label, err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("import %s 需要一个目录", label)
	}

	target := *dest
	if target == "" {
		target = c.root
	}
	rep, err := importer.Import(args[0], target, kind)
	if err != nil {
		return c.failBusiness("%s 导入失败: %v", label, err)
	}

	c.emit(map[string]any{
		"imported":    rep.Imported,
		"skipped":     rep.Skipped,
		"attachments": rep.Attachments,
	})
	if c.json {
		return exitOK
	}
	fmt.Fprintf(c.stdout, "文档 %d，跳过 %d，附件 %d\n", len(rep.Imported), len(rep.Skipped), len(rep.Attachments))
	return exitOK
}

func (c *cli) cmdImportSiyuan(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.import"))
		return exitOK
	}
	fs := newFlagSet("import siyuan", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.import")) })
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
		"docs":           rep.Docs,
		"attachments":    rep.Attachments,
		"skipped":        rep.Skipped,
		"failed":         rep.Failed,
		"dryRun":         rep.DryRun,
		"reportPath":     rep.ReportPath,
		"dataTables":     rep.DataTables,
		"degradedFields": rep.DegradedFields,
		"missingAv":      rep.MissingAVs,
	})
	if c.json {
		return exitOK
	}

	fmt.Fprintf(c.stdout, "文档 %d，数据表 %d，附件 %d，跳过 %d，失败 %d",
		len(rep.Docs), len(rep.DataTables), len(rep.Attachments), len(rep.Skipped), len(rep.Failed))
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
