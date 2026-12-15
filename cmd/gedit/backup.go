package main

import (
	"fmt"
	"io"

	"github.com/gexiaosen/gedit/internal/backup"
)

const backupHelp = `用法: gedit backup <子命令>

  backup mirror <目标目录> [--apply|--dry-run] [--include-meta] [--prune] [--force]
                                增量复制库为镜像；清单 .gedit-mirror.json 记录
                                sha256 + 大小 + mtime。默认 dry-run，--apply 才写盘；
                                --prune 删除目标中已不存在的文件；--force 允许覆盖
                                非空非镜像目录。
  backup git --init             在库根初始化 git 仓库并写入 .gitignore
  backup git --commit           提交一次快照（message: snapshot <时间>）
  backup git --status            汇报未提交变更；系统无 git 时提示改用 mirror
`

func (c *cli) cmdBackup(argv []string) int {
	if helpWanted(argv) || len(argv) == 0 {
		fmt.Fprint(c.stdout, backupHelp)
		if len(argv) == 0 {
			return exitUsage
		}
		return exitOK
	}
	switch argv[0] {
	case "mirror":
		return c.cmdBackupMirror(argv[1:])
	case "git":
		return c.cmdBackupGit(argv[1:])
	default:
		return c.failUsage("未知 backup 子命令: %s", argv[0])
	}
}

func (c *cli) cmdBackupMirror(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, backupHelp)
		return exitOK
	}
	fs := newFlagSet("backup mirror", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, backupHelp) })
	apply := fs.Bool("apply", false, "执行复制并写清单（默认 dry-run）")
	dryRun := fs.Bool("dry-run", false, "只预览，不写盘")
	includeMeta := fs.Bool("include-meta", false, "默认跳过的元数据目录也一并复制")
	prune := fs.Bool("prune", false, "删除目标中源库已不存在的文件")
	force := fs.Bool("force", false, "允许覆盖非空非镜像目录")
	if err := fs.Parse(reorderArgs(argv, []string{"apply", "dry-run", "include-meta", "prune", "force"}, nil)); err != nil {
		return c.failUsage("解析 backup mirror 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("backup mirror 需要一个目标目录")
	}

	opts := backup.Options{
		Apply:       *apply && !*dryRun,
		IncludeMeta: *includeMeta,
		Prune:       *prune,
		Force:       *force,
	}
	rep, err := backup.Mirror(c.root, args[0], opts)
	if err != nil {
		return c.failBusiness("镜像备份失败: %v", err)
	}

	c.emit(map[string]any{"mirror": rep})
	if c.json {
		return exitOK
	}
	fmt.Fprintf(c.stdout, "复制 %d，未变化 %d，删除 %d，保留孤儿 %d，跳过 %d，失败 %d\n",
		len(rep.Copied), len(rep.Unchanged), len(rep.Removed), len(rep.Orphans), len(rep.Skipped), len(rep.Failed))
	if rep.DryRun {
		fmt.Fprintln(c.stdout, "（dry-run；加 --apply 执行镜像）")
	}
	for _, f := range rep.Failed {
		fmt.Fprintf(c.stdout, "失败: %s: %s\n", f.Rel, f.Error)
	}
	if len(rep.Failed) > 0 {
		return exitBusiness
	}
	return exitOK
}

func (c *cli) cmdBackupGit(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, backupHelp)
		return exitOK
	}
	fs := newFlagSet("backup git", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, backupHelp) })
	init := fs.Bool("init", false, "初始化 git 仓库")
	commit := fs.Bool("commit", false, "提交一次快照")
	status := fs.Bool("status", false, "汇报未提交变更")
	if err := fs.Parse(reorderArgs(argv, []string{"init", "commit", "status"}, nil)); err != nil {
		return c.failUsage("解析 backup git 参数: %v", err)
	}

	mode := "status"
	switch {
	case *init:
		mode = "init"
	case *commit:
		mode = "commit"
	case *status:
		mode = "status"
	}
	rep, err := backup.Git(c.root, mode, backup.Options{Apply: true})
	if err != nil {
		if rep.MissingGit {
			return c.failBusiness("%v", err)
		}
		return c.failBusiness("git 快照失败: %v", err)
	}

	c.emit(map[string]any{"git": rep})
	if c.json {
		return exitOK
	}
	switch mode {
	case "init":
		fmt.Fprintln(c.stdout, "已初始化 git 仓库并写入 .gitignore")
	case "commit":
		if rep.Committed {
			fmt.Fprintf(c.stdout, "已提交: %s\n", rep.CommitMessage)
		} else {
			fmt.Fprintln(c.stdout, "没有未提交变更，无需快照")
		}
	case "status":
		if rep.Clean {
			fmt.Fprintln(c.stdout, "工作区干净")
		} else {
			fmt.Fprintf(c.stdout, "未提交变更 %d 项\n", len(rep.Changed))
			for _, line := range rep.Changed {
				fmt.Fprintln(c.stdout, "  "+line)
			}
		}
	}
	return exitOK
}
