package main

import (
	"fmt"
	"io"
	"time"

	"github.com/gexiaosen/gedit/internal/prefs"
	trashpkg "github.com/gexiaosen/gedit/internal/trash"
)

// trashPolicy shows the trash retention window and what the next automatic
// purge would remove. Without --days it is read-only; --days 0..30 writes the
// window through the preferences (0 keeps items until the user empties the
// trash). The dry-run path never deletes an item.
func (c *cli) trashPolicy(argv []string) int {
	fs := newFlagSet("trash policy", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.trash")) })
	days := fs.Int("days", -1, "保留天数 0..30；省略则只读查看当前策略")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"days"})); err != nil {
		return c.failUsage("解析 trash policy 参数: %v", err)
	}

	p := prefs.Load(c.root)
	if *days >= 0 {
		if *days < 0 || *days > 30 {
			return c.failUsage("保留天数必须在 0..30 之间")
		}
		p.TrashRetentionDays = *days
		p = p.Normalize()
		if err := p.Save(c.root); err != nil {
			return c.failBusiness("保存回收站策略失败: %v", err)
		}
	}

	now := time.Now()
	var expired []trashpkg.Entry
	window := p.TrashRetentionDays
	if window > 0 {
		expired = trashpkg.DryRun(c.root, now.AddDate(0, 0, -window))
	}
	rows := []map[string]any{}
	for _, e := range expired {
		rows = append(rows, map[string]any{
			"id":         e.TrashName,
			"name":       e.Name,
			"original":   e.Original,
			"dir":        e.Dir,
			"deleted_at": e.DeletedAt.Format(time.RFC3339),
		})
	}

	if !c.json {
		if window > 0 {
			fmt.Fprintf(c.stdout, "保留天数: %d\n", window)
		} else {
			fmt.Fprintln(c.stdout, "保留策略: 永久（手动清空）")
		}
		fmt.Fprintf(c.stdout, "到期将彻底删除: %d 项\n", len(expired))
		for _, e := range expired {
			fmt.Fprintf(c.stdout, "  - %s（原 %s，删除于 %s）\n", e.Name, e.Original,
				e.DeletedAt.Format("2006-01-02 15:04"))
		}
		fmt.Fprintf(c.stdout, "审计日志: %s\n", trashpkg.PurgeLogPath(c.root))
	}
	c.emit(map[string]any{
		"retentionDays": window,
		"permanent":     window == 0,
		"expiredCount":  len(expired),
		"expired":       rows,
		"purgeLog":      trashpkg.PurgeLogPath(c.root),
	})
	return exitOK
}
