package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/export"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/links"
	"github.com/gexiaosen/gedit/internal/outline"
	"github.com/gexiaosen/gedit/internal/props"
	"github.com/gexiaosen/gedit/internal/safety"
	trashpkg "github.com/gexiaosen/gedit/internal/trash"
)

// ---- outline ----

const outlineHelp = `用法: gedit outline <相对路径>

按标题层级输出大纲：缩进反映层级，行号为源文件中的 1-based 行号。
Markdown 跳过 front matter 与代码块；DocxXML 识别 h1–h6。
`

type outlineRow struct {
	Index int    `json:"index"`
	Level int    `json:"level"`
	Line  int    `json:"line"`
	Text  string `json:"text"`
}

func (c *cli) cmdOutline(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, outlineHelp)
		return exitOK
	}
	fs := newFlagSet("outline", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, outlineHelp) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 outline 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("outline 需要一个相对路径")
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

	var items []outline.Item
	switch f.Kind {
	case library.Markdown:
		items = outline.Markdown(string(b))
	case library.DocxXML:
		items = outline.DocxXML(string(b))
	}
	rows := []outlineRow{}
	for i, it := range items {
		rows = append(rows, outlineRow{Index: i, Level: it.Level, Line: it.Line + 1, Text: it.Text})
		if !c.json {
			fmt.Fprintf(c.stdout, "%s%d\t%s\n", strings.Repeat("  ", it.Level-1), it.Line+1, it.Text)
		}
	}
	c.emit(map[string]any{"rel": f.Rel, "items": rows})
	return exitOK
}

// ---- backlinks ----

const backlinksHelp = `用法: gedit backlinks <相对路径>

列出库内引用该文档的来源文档，复用 [[标题]]、[[路径]]、[[标题|别名]]
链接规则。每行: 来源相对路径: 上下文摘要。
`

type backlinkRow struct {
	Rel     string `json:"rel"`
	Context string `json:"context"`
}

func (c *cli) cmdBacklinks(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, backlinksHelp)
		return exitOK
	}
	fs := newFlagSet("backlinks", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, backlinksHelp) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 backlinks 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("backlinks 需要一个相对路径")
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	target, code := c.findDoc(res, args[0])
	if code != 0 {
		return code
	}
	got := links.Incoming(*target, res.Files, docSourceText)
	rows := []backlinkRow{}
	for _, b := range got {
		rows = append(rows, backlinkRow{Rel: b.File.Rel, Context: b.Context})
		if !c.json {
			fmt.Fprintf(c.stdout, "%s: %s\n", b.File.Rel, b.Context)
		}
	}
	c.emit(map[string]any{"rel": target.Rel, "items": rows})
	return exitOK
}

// ---- tags ----

const tagsHelp = `用法: gedit tags [--list] [相对路径]

不带 --list 时输出该文档的标签；--list 汇总全库标签及计数，按计数
降序、标签升序排列。
`

type tagCountRow struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

func (c *cli) cmdTags(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, tagsHelp)
		return exitOK
	}
	fs := newFlagSet("tags", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, tagsHelp) })
	list := fs.Bool("list", false, "汇总全库标签及计数")
	if err := fs.Parse(reorderArgs(argv, []string{"list"}, nil)); err != nil {
		return c.failUsage("解析 tags 参数: %v", err)
	}
	args := fs.Args()

	res, code := c.scan()
	if code != 0 {
		return code
	}

	if *list {
		counts := map[string]int{}
		for _, f := range res.Files {
			if f.Kind == library.Unsupported {
				continue
			}
			for _, t := range propsOf(&f).Tags {
				counts[t]++
			}
		}
		rows := []tagCountRow{}
		for tag, n := range counts {
			rows = append(rows, tagCountRow{Tag: tag, Count: n})
		}
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].Count != rows[j].Count {
				return rows[i].Count > rows[j].Count
			}
			return rows[i].Tag < rows[j].Tag
		})
		for _, r := range rows {
			if !c.json {
				fmt.Fprintf(c.stdout, "%s\t%d\n", r.Tag, r.Count)
			}
		}
		c.emit(map[string]any{"items": rows})
		return exitOK
	}

	if len(args) != 1 {
		return c.failUsage("tags 需要一个相对路径，或使用 --list 汇总全库标签")
	}
	f, code := c.findDoc(res, args[0])
	if code != 0 {
		return code
	}
	tags := propsOf(f).Tags
	if tags == nil {
		tags = []string{}
	}
	if !c.json {
		if len(tags) == 0 {
			fmt.Fprintln(c.stdout, "(无标签)")
		} else {
			for _, t := range tags {
				fmt.Fprintln(c.stdout, t)
			}
		}
	}
	c.emit(map[string]any{"rel": f.Rel, "tags": tags})
	return exitOK
}

// ---- props ----

const propsHelp = `用法: gedit props <相对路径>

读取文档 front matter 的 tags、aliases、icon、cover、date 等属性。
`

type propsOut struct {
	Tags    []string `json:"tags"`
	Aliases []string `json:"aliases"`
	Icon    string   `json:"icon"`
	Cover   string   `json:"cover"`
	Date    string   `json:"date"`
}

func (c *cli) cmdProps(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, propsHelp)
		return exitOK
	}
	fs := newFlagSet("props", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, propsHelp) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 props 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("props 需要一个相对路径")
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	f, code := c.findDoc(res, args[0])
	if code != 0 {
		return code
	}
	p := propsOf(f)
	out := propsOut{Tags: orEmpty(p.Tags), Aliases: orEmpty(p.Aliases), Icon: p.Icon, Cover: p.Cover, Date: p.Date}
	if !c.json {
		fmt.Fprintf(c.stdout, "tags: %s\n", strings.Join(out.Tags, ", "))
		fmt.Fprintf(c.stdout, "aliases: %s\n", strings.Join(out.Aliases, ", "))
		fmt.Fprintf(c.stdout, "icon: %s\n", out.Icon)
		fmt.Fprintf(c.stdout, "cover: %s\n", out.Cover)
		fmt.Fprintf(c.stdout, "date: %s\n", out.Date)
	}
	c.emit(map[string]any{"rel": f.Rel, "props": out})
	return exitOK
}

// ---- mv ----

const mvHelp = `用法: gedit mv <来源> <目标>

重命名或移动库内文档。目标未给扩展名时保留来源扩展名；目标已存在
报错且不覆盖；路径包含 .. 或为绝对路径视为用法错误退出 2。
`

func (c *cli) cmdMv(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, mvHelp)
		return exitOK
	}
	fs := newFlagSet("mv", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, mvHelp) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 mv 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 2 {
		return c.failUsage("mv 需要来源和目标两个路径")
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	from, code := c.safeRelArg(args[0])
	if code != 0 {
		return code
	}
	to, code := c.safeRelArg(args[1])
	if code != 0 {
		return code
	}
	fromFile := findFile(res, from)
	if fromFile == nil {
		return c.failBusiness("未找到: %s", from)
	}
	if from == to {
		return c.failBusiness("来源与目标相同: %s", from)
	}
	if filepath.Ext(to) == "" && filepath.Ext(fromFile.Rel) != "" {
		to += filepath.Ext(fromFile.Rel)
	}

	dest := c.joinRel(to)
	if _, err := os.Lstat(dest); err == nil {
		return c.failBusiness("目标已存在，不覆盖: %s", to)
	} else if !os.IsNotExist(err) {
		return c.failBusiness("检查目标 %q 失败: %v", to, err)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return c.failBusiness("创建目录失败: %v", err)
	}
	if err := os.Rename(fromFile.Path, dest); err != nil {
		return c.failBusiness("移动失败: %v", err)
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "%s → %s\n", from, to)
	}
	c.emit(map[string]any{"from": from, "to": to})
	return exitOK
}

// ---- rm ----

const rmHelp = `用法: gedit rm <相对路径> [--permanent]

默认把文档移到库内 .trash（与 GUI 回收站同一份 index.json）；
--permanent 彻底删除，不进回收站。
`

func (c *cli) cmdRm(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, rmHelp)
		return exitOK
	}
	fs := newFlagSet("rm", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, rmHelp) })
	permanent := fs.Bool("permanent", false, "彻底删除，不进回收站")
	if err := fs.Parse(reorderArgs(argv, []string{"permanent"}, nil)); err != nil {
		return c.failUsage("解析 rm 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("rm 需要一个相对路径")
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	f, code := c.findDoc(res, args[0])
	if code != 0 {
		return code
	}

	payload := map[string]any{"rel": f.Rel}
	if *permanent {
		if err := os.RemoveAll(f.Path); err != nil {
			return c.failBusiness("彻底删除失败: %v", err)
		}
		payload["permanent"] = true
	} else {
		e, err := trashpkg.MoveToTrash(c.root, f.Path, false)
		if err != nil {
			return c.failBusiness("移入回收站失败: %v", err)
		}
		payload["permanent"] = false
		payload["trash"] = e.TrashName
	}
	if !c.json {
		fmt.Fprintln(c.stdout, f.Rel)
	}
	c.emit(payload)
	return exitOK
}

// ---- trash ----

const trashHelp = `用法:
  gedit trash list                  列出回收站项目
  gedit trash restore <id|路径>     按回收站 id 或原始路径恢复
  gedit trash purge [--all] [id]    彻底删除一个项目，或 --all 清空回收站

回收站与 GUI 使用同一份 .trash/index.json 数据。
`

type trashRow struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Original  string `json:"original"`
	Dir       bool   `json:"dir"`
	DeletedAt string `json:"deleted_at"`
}

func (c *cli) cmdTrash(argv []string) int {
	if helpWanted(argv) || len(argv) == 0 {
		fmt.Fprint(c.stdout, trashHelp)
		if len(argv) == 0 {
			return c.failUsage("trash 需要子命令: list / restore / purge")
		}
		return exitOK
	}
	sub, rest := argv[0], argv[1:]
	switch sub {
	case "list":
		return c.trashList(rest)
	case "restore":
		return c.trashRestore(rest)
	case "purge":
		return c.trashPurge(rest)
	default:
		return c.failUsage("未知 trash 子命令: %s", sub)
	}
}

func (c *cli) trashList(argv []string) int {
	fs := newFlagSet("trash list", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, trashHelp) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 trash list 参数: %v", err)
	}
	entries := trashpkg.Load(c.root)
	rows := []trashRow{}
	for _, e := range entries {
		row := trashRow{ID: e.TrashName, Name: e.Name, Original: e.Original, Dir: e.Dir}
		if !e.DeletedAt.IsZero() {
			row.DeletedAt = e.DeletedAt.Format(time.RFC3339)
		}
		rows = append(rows, row)
		if !c.json {
			origin := e.Original
			if origin == "" {
				origin = "库根目录"
			}
			fmt.Fprintf(c.stdout, "%s\t%s\t%s\t%s\n", e.TrashName, e.Name, origin, row.DeletedAt)
		}
	}
	c.emit(map[string]any{"items": rows})
	return exitOK
}

func (c *cli) trashRestore(argv []string) int {
	fs := newFlagSet("trash restore", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, trashHelp) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 trash restore 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("trash restore 需要一个回收站 id 或原始路径")
	}
	arg := cleanRel(args[0])
	entries := trashpkg.Load(c.root)
	var target *trashpkg.Entry
	for i := range entries {
		e := &entries[i]
		if e.TrashName == arg || cleanRel(e.Original) == arg || e.Name == arg {
			target = e
			break
		}
	}
	if target == nil {
		return c.failBusiness("回收站未找到: %s", args[0])
	}
	rel, err := trashpkg.Restore(c.root, *target)
	if err != nil {
		return c.failBusiness("恢复失败: %v", err)
	}
	if !c.json {
		fmt.Fprintln(c.stdout, rel)
	}
	c.emit(map[string]any{"restored": rel, "id": target.TrashName})
	return exitOK
}

func (c *cli) trashPurge(argv []string) int {
	fs := newFlagSet("trash purge", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, trashHelp) })
	all := fs.Bool("all", false, "清空整个回收站")
	if err := fs.Parse(reorderArgs(argv, []string{"all"}, nil)); err != nil {
		return c.failUsage("解析 trash purge 参数: %v", err)
	}
	args := fs.Args()
	if !*all && len(args) != 1 {
		return c.failUsage("trash purge 需要回收站 id，或使用 --all 清空回收站")
	}

	if *all {
		before := len(trashpkg.Load(c.root))
		if err := trashpkg.PurgeAll(c.root); err != nil {
			return c.failBusiness("清空回收站失败: %v", err)
		}
		if !c.json {
			fmt.Fprintf(c.stdout, "已清空回收站: %d 项\n", before)
		}
		c.emit(map[string]any{"purged": before, "all": true})
		return exitOK
	}

	id := cleanRel(args[0])
	found := false
	for _, e := range trashpkg.Load(c.root) {
		if e.TrashName == id {
			found = true
			break
		}
	}
	if !found {
		return c.failBusiness("回收站未找到: %s", id)
	}
	if err := trashpkg.Purge(c.root, id); err != nil {
		return c.failBusiness("彻底删除失败: %v", err)
	}
	if !c.json {
		fmt.Fprintln(c.stdout, id)
	}
	c.emit(map[string]any{"purged": 1, "all": false, "id": id})
	return exitOK
}

// ---- export ----

const exportHelp = `用法: gedit export <相对路径> --format html|md --out <文件>

html 导出独立 HTML 文档（复用 internal/export）；md 导出规范化 Markdown
副本：.xml 先转为 Markdown，.md 统一换行符。--out 必填。
`

func (c *cli) cmdExport(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, exportHelp)
		return exitOK
	}
	fs := newFlagSet("export", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, exportHelp) })
	format := fs.String("format", "", "导出格式: html 或 md")
	out := fs.String("out", "", "导出目标文件路径")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"format", "out"})); err != nil {
		return c.failUsage("解析 export 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("export 需要一个相对路径")
	}
	if *format == "" {
		return c.failUsage("export 需要 --format html|md")
	}
	if *out == "" {
		return c.failUsage("export 需要 --out <文件>")
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	f, code := c.findDoc(res, args[0])
	if code != 0 {
		return code
	}

	var err error
	switch *format {
	case "html":
		err = export.ExportHTML(c.root, f.Rel, *out)
	case "md":
		err = export.ExportMarkdown(c.root, f.Rel, *out)
	default:
		return c.failUsage("不支持的导出格式: %s（应为 html 或 md）", *format)
	}
	if err != nil {
		return c.failBusiness("导出失败: %v", err)
	}
	abs, _ := filepath.Abs(*out)
	if !c.json {
		fmt.Fprintln(c.stdout, abs)
	}
	c.emit(map[string]any{"rel": f.Rel, "format": *format, "out": abs})
	return exitOK
}

// ---- version ----

const versionHelp = `用法:
  gedit version list <相对路径>        列出版本快照，序号 0 为最新
  gedit version restore <相对路径> --index N
                                      用第 N 份快照恢复文档内容

快照规则与 GUI 一致：写入前先快照，最多保留 20 份。
`

type versionRow struct {
	Index int    `json:"index"`
	At    string `json:"at"`
	Size  int64  `json:"size"`
}

func (c *cli) cmdVersion(argv []string) int {
	if helpWanted(argv) || len(argv) == 0 {
		fmt.Fprint(c.stdout, versionHelp)
		if len(argv) == 0 {
			return c.failUsage("version 需要子命令: list / restore")
		}
		return exitOK
	}
	sub, rest := argv[0], argv[1:]
	switch sub {
	case "list":
		return c.versionList(rest)
	case "restore":
		return c.versionRestore(rest)
	default:
		return c.failUsage("未知 version 子命令: %s", sub)
	}
}

func (c *cli) versionList(argv []string) int {
	fs := newFlagSet("version list", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, versionHelp) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 version list 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("version list 需要一个相对路径")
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
		row := versionRow{Index: i, Size: v.Size}
		if !v.At.IsZero() {
			row.At = v.At.Format(time.RFC3339)
		}
		rows = append(rows, row)
		if !c.json {
			fmt.Fprintf(c.stdout, "#%d\t%s\t%d\n", i, row.At, v.Size)
		}
	}
	c.emit(map[string]any{"rel": rel, "items": rows})
	return exitOK
}

func (c *cli) versionRestore(argv []string) int {
	fs := newFlagSet("version restore", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, versionHelp) })
	index := fs.Int("index", -1, "快照序号（0 为最新）")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"index"})); err != nil {
		return c.failUsage("解析 version restore 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("version restore 需要一个相对路径")
	}
	if *index < 0 {
		return c.failUsage("version restore 需要 --index N")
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
	v := versions[*index]
	data, err := store.Read(v)
	if err != nil {
		return c.failBusiness("读取快照失败: %v", err)
	}

	// Mirror the GUI save flow: snapshot the on-disk content before it is
	// replaced, so restoring a version itself stays undoable through history.
	abs := c.joinRel(rel)
	if old, err := os.ReadFile(abs); err == nil && string(old) != string(data) {
		_, _ = store.Snapshot(rel, old, 20)
	}
	if err := safety.WriteFileAtomic(abs, data); err != nil {
		return c.failBusiness("恢复失败: %v", err)
	}
	if !c.json {
		fmt.Fprintln(c.stdout, rel)
	}
	c.emit(map[string]any{"rel": rel, "index": *index})
	return exitOK
}

// docRel resolves a user path to the scanned document's canonical relative
// path, rejecting illegal traversal as a usage error and a missing document
// as a business failure.
func (c *cli) docRel(arg string) (string, int) {
	rel, code := c.safeRelArg(arg)
	if code != 0 {
		return "", code
	}
	res, code := c.scan()
	if code != 0 {
		return "", code
	}
	f := findFile(res, rel)
	if f == nil {
		return "", c.failBusiness("未找到: %s", rel)
	}
	return f.Rel, exitOK
}

// ---- open ----

const openHelp = `用法: gedit open <相对路径>

打印文档绝对路径，并提示用 GUI 打开；命令本身不启动图形界面。
`

func (c *cli) cmdOpen(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, openHelp)
		return exitOK
	}
	fs := newFlagSet("open", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, openHelp) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 open 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("open 需要一个相对路径")
	}
	res, code := c.scan()
	if code != 0 {
		return code
	}
	f, code := c.findDoc(res, args[0])
	if code != 0 {
		return code
	}
	if !c.json {
		fmt.Fprintln(c.stdout, f.Path)
		fmt.Fprintln(c.stdout, "提示: 未启动图形界面；可在 Gedit GUI 中打开该文档。")
	}
	c.emit(map[string]any{"rel": f.Rel, "path": f.Path})
	return exitOK
}

// ---- shared property helper ----

func propsOf(f *library.File) props.Props {
	if f.Kind != library.Markdown {
		return props.Props{}
	}
	b, err := os.ReadFile(f.Path)
	if err != nil {
		return props.Props{}
	}
	return props.Parse(string(b))
}

func orEmpty(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
}
