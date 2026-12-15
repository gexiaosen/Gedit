package main

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/gexiaosen/gedit/internal/attachclean"
)

// ---- attachments: unused-attachment cleanup ----
//
// gedit attachments unused [--json]            预览未被任何文档引用的附件
// gedit attachments clean [--apply] [--dry-run] 预览（默认）或移入附件回收站；可撤销
// gedit attachments undo [回收站名称]           撤销最近一次（或指定）清理
// gedit attachments list                        列出历史清理记录

const attachmentsHelp = `用法:
  gedit attachments unused [--json]
      列出未被任何文档引用的附件：相对路径、大小、修改时间、引用它的文档。
  gedit attachments clean [--apply] [--dry-run]
      默认仅预览（dry-run）；--apply 把未引用附件移入 .gedit/trash/attachments-<时间戳>/，
      写 manifest.json（原路径、大小、SHA-256），删除前先写一份安全快照；可撤销。
  gedit attachments undo [回收站名称]
      撤销最近一次（或指定名称）清理，把附件按 manifest 移回原处；目标已存在则拒绝覆盖。
  gedit attachments list
      列出历史清理记录：名称、文件数、字节数、时间。
`

type attachRow struct {
	Rel          string   `json:"rel"`
	Size         int64    `json:"size"`
	Modified     string   `json:"modified"`
	ReferencedBy []string `json:"referenced_by,omitempty"`
}

func (c *cli) cmdAttachments(argv []string) int {
	if helpWanted(argv) || len(argv) == 0 {
		fmt.Fprint(c.stdout, attachmentsHelp)
		if len(argv) == 0 {
			return c.failUsage("attachments 需要子命令: unused / clean / undo / list")
		}
		return exitOK
	}
	sub, rest := argv[0], argv[1:]
	switch sub {
	case "unused":
		return c.attachUnused(rest)
	case "clean":
		return c.attachClean(rest)
	case "undo":
		return c.attachUndo(rest)
	case "list":
		return c.attachList(rest)
	default:
		return c.failUsage("未知 attachments 子命令: %s", sub)
	}
}

func (c *cli) attachPlan() (*attachclean.Plan, int) {
	plan, err := attachclean.BuildPlan(c.root)
	if err != nil {
		return nil, c.failBusiness("扫描附件失败: %v", err)
	}
	return plan, exitOK
}

func (c *cli) attachUnused(argv []string) int {
	fs := newFlagSet("attachments unused", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, attachmentsHelp) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 attachments unused 参数: %v", err)
	}
	plan, code := c.attachPlan()
	if code != 0 {
		return code
	}
	rows := []attachRow{}
	for _, cand := range plan.Unused {
		rows = append(rows, attachRow{
			Rel:          cand.Rel,
			Size:         cand.Size,
			Modified:     cand.ModTime.Format(time.RFC3339),
			ReferencedBy: cand.ReferencedBy,
		})
		if !c.json {
			fmt.Fprintf(c.stdout, "%s\t%d 字节\t%s\n", cand.Rel, cand.Size, cand.ModTime.Format(time.RFC3339))
		}
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "未引用 %d 项，可释放 %d 字节；已引用 %d 项\n", len(plan.Unused), plan.FreeBytes, plan.UsedCount)
	}
	c.emit(map[string]any{
		"unused":     rows,
		"used_count": plan.UsedCount,
		"free_bytes": plan.FreeBytes,
	})
	return exitOK
}

func (c *cli) attachClean(argv []string) int {
	fs := newFlagSet("attachments clean", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, attachmentsHelp) })
	apply := fs.Bool("apply", false, "把未引用附件移入附件回收站（默认为预览）")
	dryRun := fs.Bool("dry-run", false, "仅预览，不移动文件（默认行为）")
	if err := fs.Parse(reorderArgs(argv, []string{"apply", "dry-run"}, nil)); err != nil {
		return c.failUsage("解析 attachments clean 参数: %v", err)
	}
	plan, code := c.attachPlan()
	if code != 0 {
		return code
	}
	if !*apply || *dryRun {
		if !c.json {
			fmt.Fprintf(c.stdout, "预览：未引用 %d 项，可释放 %d 字节（未移动任何文件；加 --apply 执行）\n", len(plan.Unused), plan.FreeBytes)
		}
		c.emit(map[string]any{"dry_run": true, "unused": plan.Unused, "free_bytes": plan.FreeBytes})
		return exitOK
	}
	run, err := attachclean.Apply(plan)
	if err != nil {
		return c.failBusiness("清理失败: %v", err)
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "已清理 %d 项（%d 字节）→ %s\n", len(run.Entries), plan.FreeBytes, run.TrashName)
		fmt.Fprintf(c.stdout, "撤销: gedit attachments undo %s\n", run.TrashName)
	}
	c.emit(map[string]any{
		"applied":    true,
		"trash_name": run.TrashName,
		"trash_dir":  run.TrashDir,
		"entries":    len(run.Entries),
		"free_bytes": plan.FreeBytes,
		"snapshot":   run.Snapshot,
	})
	return exitOK
}

func (c *cli) attachUndo(argv []string) int {
	fs := newFlagSet("attachments undo", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, attachmentsHelp) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 attachments undo 参数: %v", err)
	}
	args := fs.Args()
	var manifest *attachclean.Manifest
	var err error
	if len(args) == 0 {
		manifest, err = attachclean.UndoLatest(c.root)
	} else {
		manifest, err = attachclean.Undo(c.root, args[0])
	}
	if err != nil {
		if os.IsNotExist(err) {
			return c.failBusiness("没有可撤销的附件清理记录")
		}
		return c.failBusiness("撤销失败: %v", err)
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "已恢复 %d 项\n", len(manifest.Entries))
	}
	c.emit(map[string]any{"restored": len(manifest.Entries), "trash": manifest.TrashName})
	return exitOK
}

func (c *cli) attachList(argv []string) int {
	fs := newFlagSet("attachments list", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, attachmentsHelp) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 attachments list 参数: %v", err)
	}
	infos, err := attachclean.ListTrash(c.root)
	if err != nil {
		return c.failBusiness("读取附件回收站失败: %v", err)
	}
	type row struct {
		Name      string `json:"name"`
		Count     int    `json:"count"`
		Bytes     int64  `json:"bytes"`
		CreatedAt string `json:"created_at"`
	}
	rows := []row{}
	for _, info := range infos {
		rows = append(rows, row{Name: info.Name, Count: info.Count, Bytes: info.Bytes, CreatedAt: info.CreatedAt.Format(time.RFC3339)})
		if !c.json {
			fmt.Fprintf(c.stdout, "%s\t%d 项\t%d 字节\t%s\n", info.Name, info.Count, info.Bytes, info.CreatedAt.Format(time.RFC3339))
		}
	}
	c.emit(map[string]any{"items": rows})
	return exitOK
}
