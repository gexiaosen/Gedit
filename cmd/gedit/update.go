package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/gexiaosen/gedit/internal/appver"
	"github.com/gexiaosen/gedit/internal/telemetry"
	"github.com/gexiaosen/gedit/internal/update"
)

// cmdUpdate implements the in-app update surface (Z01): check a manifest,
// read its notes, and download + verify a matching asset. All network access
// goes through the injected/default HTTP client; tests pass an httptest
// server through the internal package.
func (c *cli) cmdUpdate(argv []string) int {
	if helpWanted(argv) || len(argv) == 0 {
		fmt.Fprint(c.stdout, c.helpText("cli.help.update"))
		if len(argv) == 0 {
			return exitUsage
		}
		return exitOK
	}
	switch argv[0] {
	case "check":
		return c.updateCheck(argv[1:])
	case "notes":
		return c.updateNotes(argv[1:])
	case "download":
		return c.updateDownload(argv[1:])
	default:
		return c.failUsage("未知 update 子命令: %s（check / notes / download）", argv[0])
	}
}

func (c *cli) updateManifestFlag(argv []string) (string, bool, string, int) {
	fs := newFlagSet("update", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.update")) })
	manifest := fs.String("manifest", "", "更新清单 URL 或本地文件")
	apply := fs.Bool("apply", false, "校验通过后复制到更新目录（默认只下载到临时目录）")
	dir := fs.String("dir", "", "--apply 落盘目录（默认系统缓存目录）")
	if err := fs.Parse(reorderArgs(argv, []string{"apply"}, []string{"manifest", "dir"})); err != nil {
		return "", false, "", c.failUsage("解析 update 参数: %v", err)
	}
	source := *manifest
	if source == "" {
		source = os.Getenv("GEDIT_UPDATE_MANIFEST")
	}
	return source, *apply, *dir, exitOK
}

func (c *cli) updateCheck(argv []string) int {
	source, _, _, code := c.updateManifestFlag(argv)
	if code != exitOK {
		return code
	}
	_ = telemetry.Record(c.root, "update.check", appver.Version)
	rep, err := update.Check(context.Background(), nil, source, appver.Version, "", "")
	if err != nil {
		return c.failBusiness("更新检查失败: %v", err)
	}
	c.emit(map[string]any{"update": rep})
	if c.json {
		return exitOK
	}
	switch rep.Status {
	case update.StatusNoSource:
		fmt.Fprintln(c.stdout, "未配置更新源：用 --manifest 指定清单 URL 或本地文件（也可设置 GEDIT_UPDATE_MANIFEST）")
	case update.StatusUnreachable:
		fmt.Fprintf(c.stdout, "无法连接更新源: %s\n", rep.Message)
	default:
		if rep.HasUpdate {
			fmt.Fprintf(c.stdout, "发现新版本 %s（当前 %s，渠道 %s）\n", rep.Latest, rep.Current, rep.Channel)
			if rep.Notes != "" {
				fmt.Fprintln(c.stdout, rep.Notes)
			}
		} else {
			fmt.Fprintf(c.stdout, "已是最新版本 %s\n", rep.Current)
		}
	}
	return exitOK
}

func (c *cli) updateNotes(argv []string) int {
	source, _, _, code := c.updateManifestFlag(argv)
	if code != exitOK {
		return code
	}
	rep, err := update.Check(context.Background(), nil, source, appver.Version, "", "")
	if err != nil {
		return c.failBusiness("读取更新日志失败: %v", err)
	}
	c.emit(map[string]any{"update": rep})
	if c.json {
		return exitOK
	}
	if rep.Status != update.StatusOK {
		fmt.Fprintf(c.stdout, "更新日志不可用: %s\n", rep.Message)
		return exitBusiness
	}
	fmt.Fprintf(c.stdout, "版本 %s（渠道 %s）\n", rep.Latest, rep.Channel)
	if rep.Notes != "" {
		fmt.Fprintln(c.stdout, rep.Notes)
	}
	return exitOK
}

func (c *cli) updateDownload(argv []string) int {
	source, apply, dir, code := c.updateManifestFlag(argv)
	if code != exitOK {
		return code
	}
	rep, err := update.Check(context.Background(), nil, source, appver.Version, "", "")
	if err != nil {
		return c.failBusiness("更新检查失败: %v", err)
	}
	if rep.Asset == nil {
		return c.failBusiness("清单中没有匹配当前平台/架构的资产")
	}
	if !rep.OSOK {
		return c.failBusiness("当前系统不满足更新最低版本要求（清单: %s；%s）", rep.MinOS, rep.OSMessage)
	}
	pubkey := os.Getenv("GEDIT_UPDATE_PUBKEY")
	dl, err := update.Download(context.Background(), nil, *rep.Asset, "", dir, apply, pubkey)
	if err != nil {
		return c.failBusiness("下载或校验失败: %v", err)
	}
	c.emit(map[string]any{"check": rep, "download": dl})
	if c.json {
		return exitOK
	}
	fmt.Fprintf(c.stdout, "资产: %s/%s  大小 %d 字节\n", dl.Asset.Platform, dl.Asset.Arch, dl.Size)
	fmt.Fprintf(c.stdout, "SHA-256: %s  校验 %v\n", dl.SHA256, dl.ChecksumOK)
	if dl.SignatureOK != nil {
		fmt.Fprintf(c.stdout, "签名校验: %v\n", *dl.SignatureOK)
	} else {
		fmt.Fprintln(c.stdout, "签名校验: 清单未提供签名，已跳过")
	}
	if dl.Applied {
		fmt.Fprintf(c.stdout, "已落盘: %s\n", dl.Path)
	} else {
		fmt.Fprintf(c.stdout, "已下载到临时目录: %s（加 --apply 复制到更新目录；不会替换运行中的二进制）\n", dl.Path)
	}
	return exitOK
}
