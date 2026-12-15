package main

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/fontstore"
	"github.com/gexiaosen/gedit/internal/prefs"
)

const fontHelp = `用法: gedit font <子命令>

子命令:
  font list                      列出 curated 字体并标注是否含中日韩字形（CJK）
  font download <noto-sans-sc|noto-serif-sc>
                                 下载中文字体到用户字体目录；已存在则跳过；
                                 可用 GEDIT_FONT_DIR 覆盖目标目录。
`

func (c *cli) cmdFont(argv []string) int {
	if helpWanted(argv) || len(argv) == 0 {
		fmt.Fprint(c.stdout, fontHelp)
		if len(argv) == 0 {
			return exitUsage
		}
		return exitOK
	}
	switch argv[0] {
	case "list":
		return c.cmdFontList(argv[1:])
	case "download":
		return c.cmdFontDownload(argv[1:])
	default:
		return c.failUsage("未知 font 子命令: %s", argv[0])
	}
}

func (c *cli) cmdFontList(argv []string) int {
	fs := newFlagSet("font list", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, fontHelp) })
	_ = fs.Parse(argv)

	seen := map[string]bool{}
	var names []string
	for _, n := range append(append([]string{}, prefs.CommonFontsProportional...), prefs.CommonFontsMono...) {
		if !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	families := fontstore.Classify(names)

	c.emit(map[string]any{"fonts": families})
	if !c.json {
		for _, f := range families {
			cjk := "no"
			if f.CJK {
				cjk = "yes"
			}
			fmt.Fprintf(c.stdout, "%s\tCJK=%s\n", f.Name, cjk)
		}
	}
	return exitOK
}

func (c *cli) cmdFontDownload(argv []string) int {
	fs := newFlagSet("font download", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, fontHelp) })
	_ = fs.Parse(argv)
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("font download 需要一个字体键（noto-sans-sc 或 noto-serif-sc）")
	}
	src, ok := fontstore.Find(args[0])
	if !ok {
		return c.failUsage("未知字体: %s（可选: %s）", args[0], strings.Join(fontKeys(), ", "))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := fontstore.Download(ctx, src, fontstore.DefaultDir(), nil)
	if err != nil {
		kind := fontstore.ErrKindUnknown
		if fe, ok := err.(*fontstore.Error); ok {
			kind = fe.Kind
		}
		c.emit(map[string]any{"family": src.Label, "error": err.Error(), "kind": kind})
		return c.failBusiness("下载 %s 失败（%s）: %v", src.Label, kind, err)
	}

	c.emit(map[string]any{"result": res})
	if !c.json {
		switch res.Status {
		case fontstore.StatusSkipped:
			fmt.Fprintf(c.stdout, "已存在，跳过: %s (%s)\n", res.File, fontstore.DefaultDir())
		default:
			fmt.Fprintf(c.stdout, "已安装: %s (%d 字节) → %s\n", res.File, res.Size, fontstore.DefaultDir())
		}
	}
	return exitOK
}

func fontKeys() []string {
	var out []string
	for _, s := range fontstore.Sources {
		out = append(out, s.Key)
	}
	return out
}
