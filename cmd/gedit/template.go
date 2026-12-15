package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/props"
	"github.com/gexiaosen/gedit/internal/safety"
)

const templateHelp = `用法: gedit template <子命令>

子命令:
 list [--json]                    列出库内 .gedit/templates 下的模板名
 save <文档路径> [--name 名字] [--overwrite]
                                  把文档正文存为模板；Markdown 原样保留，
                                  DocxXML 先转为 Markdown；重名默认另存副本
 new <模板名> <目标路径> [--title T]
                                  用模板占位符替换后写入目标文档；已存在则报错
`

func (c *cli) cmdTemplate(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, templateHelp)
		return exitOK
	}
	if len(argv) == 0 {
		fmt.Fprint(c.stderr, templateHelp)
		return exitUsage
	}
	sub, rest := argv[0], argv[1:]
	switch sub {
	case "list":
		return c.cmdTemplateList(rest)
	case "save":
		return c.cmdTemplateSave(rest)
	case "new":
		return c.cmdTemplateNew(rest)
	default:
		return c.failUsage("未知 template 子命令: %q", sub)
	}
}

func (c *cli) cmdTemplateList(argv []string) int {
	fs := newFlagSet("template list", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, templateHelp) })
	if err := fs.Parse(reorderArgs(argv, nil, nil)); err != nil {
		return c.failUsage("解析 template list 参数: %v", err)
	}
	names, err := props.Templates(c.root)
	if err != nil {
		return c.failBusiness("读取模板目录失败: %v", err)
	}
	if names == nil {
		names = []string{}
	}
	c.emit(map[string]any{"items": names})
	if !c.json {
		for _, n := range names {
			fmt.Fprintln(c.stdout, n)
		}
	}
	return exitOK
}

func (c *cli) cmdTemplateSave(argv []string) int {
	fs := newFlagSet("template save", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, templateHelp) })
	name := fs.String("name", "", "模板名（默认取文档标题）")
	overwrite := fs.Bool("overwrite", false, "覆盖同名模板；默认另存为带序号的副本")
	if err := fs.Parse(reorderArgs(argv, []string{"overwrite"}, []string{"name"})); err != nil {
		return c.failUsage("解析 template save 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("template save 需要一个文档路径")
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	f, code := c.findDoc(res, args[0])
	if code != 0 {
		return code
	}
	b, err := os.ReadFile(f.Path)
	if err != nil {
		return c.failBusiness("读取 %q 失败: %v", f.Rel, err)
	}

	var body string
	switch f.Kind {
	case library.DocxXML:
		view, err := docxml.ToMarkdown(string(b))
		if err != nil {
			return c.failBusiness("解析 %q 失败: %v", f.Rel, err)
		}
		body = strings.TrimSpace(view.Markdown) + "\n"
	default:
		body = string(b)
		if !strings.HasSuffix(body, "\n") {
			body += "\n"
		}
	}

	templateName := strings.TrimSpace(*name)
	if templateName == "" {
		templateName = f.Title
	}
	if templateName == "" {
		templateName = strings.TrimSuffix(f.Name, filepath.Ext(f.Name))
	}
	templateName = cleanTemplateName(templateName)
	if templateName == "" {
		return c.failUsage("模板名不能为空")
	}

	path, existed, err := props.SaveTemplate(c.root, templateName, body, *overwrite)
	if err != nil {
		return c.failBusiness("保存模板失败: %v", err)
	}
	rel, _ := filepath.Rel(c.root, path)
	if c.json {
		c.emit(map[string]any{"name": templateName, "rel": rel, "overwritten": existed})
	} else {
		fmt.Fprintf(c.stdout, "%s\t%s\n", templateName, rel)
	}
	return exitOK
}

func (c *cli) cmdTemplateNew(argv []string) int {
	fs := newFlagSet("template new", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, templateHelp) })
	title := fs.String("title", "", "文档标题（替换 {{title}} 占位符）")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"title"})); err != nil {
		return c.failUsage("解析 template new 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 2 {
		return c.failUsage("template new 需要 <模板名> 和 <目标路径>")
	}

	rel, code := c.safeRelArg(args[1])
	if code != 0 {
		return code
	}
	if ext := filepath.Ext(rel); ext == "" {
		rel += ".md"
	}
	target := c.joinRel(rel)
	if _, err := os.Stat(target); err == nil {
		return c.failBusiness("已存在: %s", rel)
	} else if !os.IsNotExist(err) {
		return c.failBusiness("检查 %q 失败: %v", rel, err)
	}

	t := *title
	if t == "" {
		t = strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
	}
	content, err := props.NewFromTemplate(c.root, args[0], t, time.Now())
	if err != nil {
		return c.failBusiness("读取模板 %q 失败: %v", args[0], err)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return c.failBusiness("创建目录失败: %v", err)
	}
	if err := safety.WriteFileAtomic(target, []byte(content)); err != nil {
		return c.failBusiness("写入 %q 失败: %v", rel, err)
	}
	if c.json {
		c.emit(map[string]any{"rel": rel, "template": args[0], "title": t})
	} else {
		fmt.Fprintln(c.stdout, rel)
	}
	return exitOK
}

// cleanTemplateName strips the path separators and illegal file-name
// characters a template display name must not carry.
func cleanTemplateName(name string) string {
	for _, bad := range []string{"/", "\\", ":", "*", "?", "\"", "<", ">", "|"} {
		name = strings.ReplaceAll(name, bad, "")
	}
	return strings.TrimSpace(name)
}
