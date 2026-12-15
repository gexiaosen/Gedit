package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/agent"
	"github.com/gexiaosen/gedit/internal/docxml"
	exporter "github.com/gexiaosen/gedit/internal/export"
	"github.com/gexiaosen/gedit/internal/htmltext"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/pdfexport"
	"github.com/gexiaosen/gedit/internal/props"
	"github.com/gexiaosen/gedit/internal/safety"
)

// ---- props set / unset (front matter writes, dry-run + --apply) ----

func (c *cli) cmdPropsSub(argv []string) int {
	if len(argv) > 0 && (argv[0] == "set" || argv[0] == "unset") {
		return c.propsWrite(argv)
	}
	return c.cmdProps(argv)
}

func (c *cli) propsWrite(argv []string) int {
	sub := argv[0]
	rest := argv[1:]
	fs := newFlagSet("props "+sub, c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.props")) })
	apply, _, args, code := c.parseEditArgs(fs, rest, nil, nil)
	if code != 0 {
		return code
	}
	if len(args) != 2 {
		return c.failUsage("props %s 需要文档路径和 key（set 为 key=value）", sub)
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	f, code := c.findDoc(res, args[0])
	if code != 0 {
		return code
	}
	if f.Kind != library.Markdown {
		return c.failBusiness("front matter 属性仅支持 Markdown 文档: %s", f.Rel)
	}
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return c.failBusiness("读取 %q 失败: %v", f.Rel, err)
	}
	src := string(data)

	var key, value string
	if sub == "set" {
		var ok bool
		key, value, ok = strings.Cut(args[1], "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return c.failUsage("props set 需要 key=value: %s", args[1])
		}
	} else {
		key = strings.TrimSpace(args[1])
		if key == "" {
			return c.failUsage("props unset 需要属性名")
		}
	}

	var next string
	switch strings.ToLower(key) {
	case "tags":
		next = props.SetTags(src, splitCSV(value))
	case "aliases":
		next = props.SetAliases(src, splitCSV(value))
	default:
		if sub == "unset" {
			next = props.UnsetKey(src, key)
		} else {
			next = props.SetScalar(src, key, strings.TrimSpace(value))
		}
	}
	if next == src {
		if !c.json {
			fmt.Fprintln(c.stdout, "无变更。")
		}
		c.emit(map[string]any{"rel": f.Rel, "changed": false, "key": key})
		return exitOK
	}
	hunks := lineHunks(src, next)
	summary := fmt.Sprintf("属性 %s 已更新", key)
	if sub == "unset" {
		summary = "删除属性 " + key
	}
	return c.commit(*f, data, []byte(next), summary, hunks, apply)
}

// ---- version label / named ----

func (c *cli) versionLabel(argv []string) int {
	fs := newFlagSet("version label", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.version")) })
	index := fs.Int("index", -1, "快照序号（0 为最新）")
	name := fs.String("name", "", "快照命名标签")
	label := fs.String("label", "", "快照命名标签（--name 的别名）")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"index", "name", "label"})); err != nil {
		return c.failUsage("解析 version label 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("version label 需要一个相对路径")
	}
	if *index < 0 {
		return c.failUsage("version label 需要 --index N")
	}
	labelText := strings.TrimSpace(*name)
	if labelText == "" {
		labelText = strings.TrimSpace(*label)
	}
	if labelText == "" {
		return c.failUsage("version label 需要 --name 或 --label")
	}
	rel, code := c.docRel(args[0])
	if code != 0 {
		return code
	}
	store := safety.Store{Root: c.root}
	versions, err := store.Versions(rel)
	if err != nil {
		return c.failBusiness("读取版本快照失败: %v", err)
	}
	if *index >= len(versions) {
		return c.failBusiness("版本序号超出范围: %d（共 %d 份）", *index, len(versions))
	}
	if err := store.SetName(versions[*index], labelText); err != nil {
		return c.failBusiness("写入快照标签失败: %v", err)
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "#%d → %s\n", *index, labelText)
	}
	c.emit(map[string]any{"rel": rel, "index": *index, "name": labelText})
	return exitOK
}

func (c *cli) versionNamed(argv []string) int {
	fs := newFlagSet("version named", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.version")) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 version named 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("version named 需要一个相对路径")
	}
	rel, code := c.docRel(args[0])
	if code != 0 {
		return code
	}
	versions, err := (safety.Store{Root: c.root}).Versions(rel)
	if err != nil {
		return c.failBusiness("读取版本快照失败: %v", err)
	}
	rows := []versionRow{}
	for i, v := range versions {
		if strings.TrimSpace(v.Name) == "" {
			continue
		}
		row := versionRow{Index: i, Name: v.Name, Size: v.Size}
		if !v.At.IsZero() {
			row.At = v.At.Format(time.RFC3339)
		}
		rows = append(rows, row)
		if !c.json {
			fmt.Fprintf(c.stdout, "#%d\t%s\t%s\t%d\n", i, row.At, v.Name, v.Size)
		}
	}
	c.emit(map[string]any{"rel": rel, "items": rows})
	return exitOK
}

// ---- format: cross-format conversion, always another copy ----

func (c *cli) cmdFormat(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.format"))
		return exitOK
	}
	fs := newFlagSet("format", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.format")) })
	to := fs.String("to", "", "目标格式: markdown 或 xml")
	out := fs.String("out", "", "目标文件（默认同目录 <原名>.<格式后缀>，已存在则加序号副本）")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"to", "out"})); err != nil {
		return c.failUsage("解析 format 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("format 需要一个相对路径")
	}
	if *to != "markdown" && *to != "xml" {
		return c.failUsage("format --to 须为 markdown 或 xml")
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	f, code := c.findDoc(res, args[0])
	if code != 0 {
		return code
	}
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return c.failBusiness("读取 %q 失败: %v", f.Rel, err)
	}
	src := string(data)

	var body, ext string
	switch *to {
	case "markdown":
		ext = ".md"
		switch f.Kind {
		case library.DocxXML:
			view, err := docxml.ToMarkdownExport(src)
			if err != nil {
				return c.failBusiness("转换 %q 为 Markdown 失败: %v", f.Rel, err)
			}
			body = view.Markdown
		case library.Markdown:
			body = exporter.NormalizeMarkdown(src)
		default:
			return c.failBusiness("format 不支持从 %s 转换为 Markdown", f.Kind.String())
		}
	case "xml":
		return c.failBusiness("CLI 暂不支持 Markdown → DocxXML 转换：富文本块没有 CLI 序列化路径（GUI 另存可走该方向）")
	}

	targetRel := cleanRel(*out)
	if targetRel == "" {
		targetRel = strings.TrimSuffix(f.Rel, filepath.Ext(f.Rel)) + ext
	} else {
		targetRel, code = c.safeRelArg(targetRel)
		if code != 0 {
			return code
		}
		if filepath.Ext(targetRel) == "" {
			targetRel += ext
		}
	}
	if targetRel == f.Rel {
		return c.failBusiness("format 另存副本，不能覆盖源文档: %s", f.Rel)
	}
	targetAbs := c.joinRel(targetRel)
	if _, err := os.Lstat(targetAbs); err == nil {
		// Conflict strategy: another copy, never overwrite.
		targetRel = uniqueCopyRel(res, targetRel)
		targetAbs = c.joinRel(targetRel)
	}
	if err := os.MkdirAll(filepath.Dir(targetAbs), 0o755); err != nil {
		return c.failBusiness("创建目录失败: %v", err)
	}
	if err := safety.WriteFileAtomic(targetAbs, []byte(body)); err != nil {
		return c.failBusiness("写入转换副本失败: %v", err)
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "%s → %s（%d 字节）\n", f.Rel, targetRel, len(body))
	}
	c.emit(map[string]any{"rel": f.Rel, "to": *to, "out": targetRel, "bytes": len(body)})
	return exitOK
}

// ---- replace-text: regex replacement with preview ----

func (c *cli) cmdReplaceText(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.replace-text"))
		return exitOK
	}
	fs := newFlagSet("replace-text", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.replace-text")) })
	old := fs.String("old", "", "正则表达式")
	newText := fs.String("new", "", "替换文本")
	all := fs.Bool("all", false, "替换全部命中（默认第一处）")
	apply, _, args, code := c.parseEditArgs(fs, argv, []string{"all"}, []string{"old", "new"})
	if code != 0 {
		return code
	}
	if len(args) != 1 {
		return c.failUsage("replace-text 需要一个相对路径")
	}
	if strings.TrimSpace(*old) == "" {
		return c.failUsage("replace-text 需要 --old 正则")
	}
	return c.replaceCore(args[0], *old, *newText, *all, true, apply, "replace-text")
}

// ---- normalize: spacing / blank-line / list-indent tidy ----

func (c *cli) cmdNormalize(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.normalize"))
		return exitOK
	}
	fs := newFlagSet("normalize", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.normalize")) })
	apply, _, args, code := c.parseEditArgs(fs, argv, nil, nil)
	if code != 0 {
		return code
	}
	if len(args) != 1 {
		return c.failUsage("normalize 需要一个相对路径")
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	f, code := c.findDoc(res, args[0])
	if code != 0 {
		return code
	}
	if f.Kind != library.Markdown {
		return c.failBusiness("normalize 仅支持 Markdown 文档: %s", f.Rel)
	}
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return c.failBusiness("读取 %q 失败: %v", f.Rel, err)
	}
	next := exporter.NormalizeMarkdown(string(data))
	if next == string(data) {
		if !c.json {
			fmt.Fprintln(c.stdout, "格式已规范，无变更。")
		}
		c.emit(map[string]any{"rel": f.Rel, "changed": false})
		return exitOK
	}
	hunks := lineHunks(string(data), next)
	return c.commit(*f, data, []byte(next), "整理段落间距、空行与缩进", hunks, apply)
}

// ---- export helpers: pdf and plain text ----

func (c *cli) exportDocument(f library.File, format, out string) error {
	switch format {
	case "pdf":
		html, err := exporter.RenderHTML(c.root, f.Rel)
		if err != nil {
			return err
		}
		_, err = pdfexport.Export(html, out)
		return err
	case "txt":
		body, err := c.plainText(f)
		if err != nil {
			return err
		}
		return safety.WriteFileAtomic(out, []byte(body))
	}
	return nil
}

func (c *cli) plainText(f library.File) (string, error) {
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return "", err
	}
	src := string(data)
	switch f.Kind {
	case library.DocxXML:
		return docxml.PlainText(src) + "\n", nil
	case library.HTML:
		return htmltext.Extract(src) + "\n", nil
	}
	return plainTextMarkdown(src), nil
}

var wikiPlainRe = regexp.MustCompile(`\[\[([^\[\]|]+)(?:\|([^\]]+))?\]\]`)

func plainTextMarkdown(src string) string {
	body := stripFrontMatter(src)
	var out []string
	inFence := false
	for _, l := range strings.Split(body, "\n") {
		if fenceRe.MatchString(l) {
			inFence = !inFence
			continue
		}
		if inFence {
			out = append(out, l)
			continue
		}
		if m := headingRe.FindStringSubmatch(l); m != nil {
			l = strings.TrimSpace(m[2])
		} else {
			l = listRe.ReplaceAllString(l, "")
			l = strings.TrimSpace(quoteRe.ReplaceAllString(l, ""))
		}
		l = wikiPlainRe.ReplaceAllStringFunc(l, func(m string) string {
			parts := wikiPlainRe.FindStringSubmatch(m)
			if len(parts) >= 3 && strings.TrimSpace(parts[2]) != "" {
				return strings.TrimSpace(parts[2])
			}
			return strings.TrimSpace(parts[1])
		})
		if strings.TrimSpace(l) != "" {
			out = append(out, strings.TrimSpace(l))
		}
	}
	return strings.Join(out, "\n") + "\n"
}

// ---- template from: snapshot an existing library document as a template ----

func (c *cli) cmdTemplateFrom(argv []string) int {
	fs := newFlagSet("template from", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.template")) })
	name := fs.String("name", "", "模板名（必填）")
	overwrite := fs.Bool("overwrite", false, "覆盖同名模板")
	if err := fs.Parse(reorderArgs(argv, []string{"overwrite"}, []string{"name"})); err != nil {
		return c.failUsage("解析 template from 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("template from 需要一个文档路径")
	}
	templateName := cleanTemplateName(strings.TrimSpace(*name))
	if templateName == "" {
		return c.failUsage("template from 需要 --name <模板名>")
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
		view, err := docxml.ToMarkdownExport(string(b))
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
	path, existed, err := props.SaveTemplate(c.root, templateName, body, *overwrite)
	if err != nil {
		return c.failBusiness("保存模板失败: %v", err)
	}
	rel, _ := filepath.Rel(c.root, path)
	if !c.json {
		fmt.Fprintf(c.stdout, "%s\t%s\n", templateName, rel)
	}
	c.emit(map[string]any{"name": templateName, "rel": rel, "overwritten": existed})
	return exitOK
}

// ---- guide import: built-in start guide as a library document ----

func (c *cli) cmdGuide(argv []string) int {
	if helpWanted(argv) || len(argv) == 0 {
		fmt.Fprint(c.stdout, c.helpText("cli.help.guide"))
		if len(argv) == 0 {
			return c.failUsage("guide 需要子命令: import")
		}
		return exitOK
	}
	if argv[0] != "import" {
		return c.failUsage("未知 guide 子命令: %s", argv[0])
	}
	return c.cmdGuideImport(argv[1:])
}

func (c *cli) cmdGuideImport(argv []string) int {
	fs := newFlagSet("guide import", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.guide")) })
	rel := fs.String("rel", "", "目标相对路径（默认 开始指南.md）")
	overwrite := fs.Bool("overwrite", false, "覆盖已存在的指南文档")
	if err := fs.Parse(reorderArgs(argv, []string{"overwrite"}, []string{"rel"})); err != nil {
		return c.failUsage("解析 guide import 参数: %v", err)
	}
	target, created, err := agent.ImportGuide(c.root, *rel, *overwrite)
	if err != nil {
		return c.failBusiness("导入开始指南失败: %v", err)
	}
	if !c.json {
		if created {
			fmt.Fprintln(c.stdout, "已导入指南: "+target)
		} else {
			fmt.Fprintln(c.stdout, "指南已存在，未覆盖: "+target)
		}
	}
	c.emit(map[string]any{"rel": target, "created": created, "overwritten": created && *overwrite})
	return exitOK
}
