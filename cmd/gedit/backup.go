package main

import (
	"fmt"
	"io"

	"github.com/gexiaosen/gedit/internal/backup"
)

func (c *cli) cmdBackup(argv []string) int {
	if helpWanted(argv) || len(argv) == 0 {
		fmt.Fprint(c.stdout, c.helpText("cli.help.backup"))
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
		fmt.Fprint(c.stdout, c.helpText("cli.help.backup"))
		return exitOK
	}
	fs := newFlagSet("backup mirror", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.backup")) })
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
		fmt.Fprint(c.stdout, c.helpText("cli.help.backup"))
		return exitOK
	}
	// Remote management and explicit push (Z04). Push never runs automatically;
	// it requires the `push` verb.
	if len(argv) > 0 {
		switch argv[0] {
		case "remote":
			return c.backupGitRemote(argv[1:])
		case "push":
			return c.backupGitPush(argv[1:])
		}
	}
	fs := newFlagSet("backup git", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.backup")) })
	init := fs.Bool("init", false, "初始化 git 仓库")
	commit := fs.Bool("commit", false, "提交一次快照")
	status := fs.Bool("status", false, "汇报未提交变更与远程领先/落后")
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
	if err != nil && mode != "status" {
		if rep.MissingGit {
			return c.failBusiness("%v", err)
		}
		return c.failBusiness("git 快照失败: %v", err)
	}
	// Status tolerates a missing snapshot repository: the remote ahead/behind
	// report (Z04) still renders from the persisted backup configuration.
	remoteRep, _ := backup.GitRemoteStatus(c.root, "", "")
	c.emit(map[string]any{"git": rep, "remote": remoteRep})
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
		c.printRemoteStatus(remoteRep)
	}
	return exitOK
}

func (c *cli) backupGitRemote(argv []string) int {
	if len(argv) != 3 || argv[0] != "add" {
		return c.failUsage("backup git remote add <名称> <URL>")
	}
	rep, err := backup.GitRemoteAdd(c.root, argv[1], argv[2])
	if err != nil {
		return c.failBusiness("添加远程失败: %v", err)
	}
	c.emit(map[string]any{"remote": rep})
	if !c.json {
		fmt.Fprintf(c.stdout, "已记录远程 %s → %s\n", rep.Remote, rep.Remotes[rep.Remote])
		if rep.MissingGit {
			fmt.Fprintln(c.stdout, "提示: 系统未安装 git，配置已保存；推送前请安装 git 或改用 backup mirror")
		}
	}
	return exitOK
}

func (c *cli) backupGitPush(argv []string) int {
	fs := newFlagSet("backup git push", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.backup")) })
	remote := fs.String("remote", "", "远程名称（默认 origin）")
	branch := fs.String("branch", "", "分支（默认 main 或备份配置中的分支）")
	dryRun := fs.Bool("dry-run", false, "只汇报领先/落后，不推送")
	if err := fs.Parse(reorderArgs(argv, []string{"dry-run"}, []string{"remote", "branch"})); err != nil {
		return c.failUsage("解析 backup git push 参数: %v", err)
	}
	rep, err := backup.GitPush(c.root, *remote, *branch, !*dryRun)
	if err != nil {
		if rep.ErrorTail != "" {
			fmt.Fprintln(c.stderr, rep.ErrorTail)
		}
		return c.failBusiness("git push 失败: %v", err)
	}
	c.emit(map[string]any{"remote": rep})
	if c.json {
		return exitOK
	}
	c.printRemoteStatus(rep)
	if rep.Pushed {
		fmt.Fprintln(c.stdout, "已推送到远程")
	} else if rep.DryRun {
		fmt.Fprintln(c.stdout, "dry-run：未推送（去掉 --dry-run 才会执行 git push）")
	}
	return exitOK
}

func (c *cli) printRemoteStatus(rep backup.PushReport) {
	if len(rep.Remotes) == 0 {
		return
	}
	fmt.Fprintf(c.stdout, "远程备份: %s（分支 %s）\n", rep.Remote, rep.Branch)
	for name, url := range rep.Remotes {
		fmt.Fprintf(c.stdout, "  %s → %s\n", name, url)
	}
	if rep.Ahead >= 0 {
		fmt.Fprintf(c.stdout, "领先 %d / 落后 %d\n", rep.Ahead, rep.Behind)
	}
}
