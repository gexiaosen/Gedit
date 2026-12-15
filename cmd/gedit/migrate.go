package main

import (
	"fmt"
	"io"

	"github.com/gexiaosen/gedit/internal/migrate"
)

// cmdMigrate reports the legacy-state migration plan, or applies it after
// backing up the affected files.
func (c *cli) cmdMigrate(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.migrate"))
		return exitOK
	}
	fs := newFlagSet("migrate", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.migrate")) })
	dryRun := fs.Bool("dry-run", false, "只打印迁移计划（默认行为）")
	apply := fs.Bool("apply", false, "备份后执行迁移")
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 migrate 参数: %v", err)
	}

	var report *migrate.Report
	var err error
	switch {
	case *apply:
		report, err = migrate.Apply(c.root)
	case *dryRun:
		report, err = migrate.Plan(c.root)
	default:
		report, err = migrate.Plan(c.root)
	}
	if err != nil {
		return c.failBusiness("迁移检查失败: %v", err)
	}

	if c.json {
		c.emit(map[string]any{
			"root":      report.Root,
			"applied":   report.Applied,
			"backupDir": report.BackupDir,
			"changed":   report.Changed,
			"items":     report.Items,
		})
		return exitOK
	}

	fmt.Fprintf(c.stdout, "库: %s\n", report.Root)
	if report.BackupDir != "" {
		fmt.Fprintf(c.stdout, "备份: %s\n", report.BackupDir)
	}
	for _, it := range report.Items {
		status := "无需迁移"
		if it.Needs {
			status = "待迁移"
		}
		fmt.Fprintf(c.stdout, "[%s] %s: %s\n", status, it.ID, it.Detail)
	}
	switch {
	case report.Applied:
		fmt.Fprintf(c.stdout, "已迁移 %d 项；备份位于库内 %s\n", report.Changed, report.BackupDir)
	case *apply:
		// --apply was given but nothing needed changing; saying "dry-run"
		// here reads as if the flag was ignored.
		fmt.Fprintln(c.stdout, "无需迁移，未写盘。")
	default:
		fmt.Fprintln(c.stdout, "（dry-run；加 --apply 执行迁移，写盘前会自动备份）")
	}
	return exitOK
}
