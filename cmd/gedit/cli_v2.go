package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/appurl"
	"github.com/gexiaosen/gedit/internal/export"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/links"
	"github.com/gexiaosen/gedit/internal/outline"
	"github.com/gexiaosen/gedit/internal/prefs"
	"github.com/gexiaosen/gedit/internal/props"
	"github.com/gexiaosen/gedit/internal/safety"
	trashpkg "github.com/gexiaosen/gedit/internal/trash"
)

// ---- outline ----

type outlineRow struct {
	Index      int    `json:"index"`
	Level      int    `json:"level"`
	Line       int    `json:"line"`
	Text       string `json:"text"`
	BlockIndex int    `json:"blockIndex"`
	Anchor     string `json:"anchor"`
}

func (c *cli) cmdOutline(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.outline"))
		return exitOK
	}
	fs := newFlagSet("outline", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.outline")) })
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
	blocks := docBlocks(*f, string(b))
	blockByTitle := map[string]int{}
	for _, blk := range blocks {
		blockByTitle[blk.Title] = blk.Index
	}
	rows := []outlineRow{}
	for i, it := range items {
		blockIndex, ok := blockByTitle[it.Text]
		if !ok {
			blockIndex = -1
		}
		rows = append(rows, outlineRow{Index: i, Level: it.Level, Line: it.Line + 1, Text: it.Text,
			BlockIndex: blockIndex, Anchor: anchorHash(it.Text, headingType(it.Level))})
		if !c.json {
			fmt.Fprintf(c.stdout, "%s%d\t%s\n", strings.Repeat("  ", it.Level-1), it.Line+1, it.Text)
		}
	}
	c.emit(map[string]any{"rel": f.Rel, "items": rows})
	return exitOK
}

// ---- backlinks ----

type backlinkRow struct {
	Rel     string `json:"rel"`
	Context string `json:"context"`
}

func (c *cli) cmdBacklinks(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.backlinks"))
		return exitOK
	}
	fs := newFlagSet("backlinks", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.backlinks")) })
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

type tagCountRow struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

func (c *cli) cmdTags(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.tags"))
		return exitOK
	}
	fs := newFlagSet("tags", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.tags")) })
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

type propsOut struct {
	Tags    []string `json:"tags"`
	Aliases []string `json:"aliases"`
	Icon    string   `json:"icon"`
	Cover   string   `json:"cover"`
	Date    string   `json:"date"`
}

func (c *cli) cmdProps(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.props"))
		return exitOK
	}
	fs := newFlagSet("props", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.props")) })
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

func (c *cli) cmdMv(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.mv"))
		return exitOK
	}
	fs := newFlagSet("mv", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.mv")) })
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

func (c *cli) cmdRm(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.rm"))
		return exitOK
	}
	fs := newFlagSet("rm", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.rm")) })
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

type trashRow struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Original  string `json:"original"`
	Dir       bool   `json:"dir"`
	DeletedAt string `json:"deleted_at"`
}

func (c *cli) cmdTrash(argv []string) int {
	if helpWanted(argv) || len(argv) == 0 {
		fmt.Fprint(c.stdout, c.helpText("cli.help.trash"))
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
	case "policy":
		return c.trashPolicy(rest)
	default:
		return c.failUsage("未知 trash 子命令: %s", sub)
	}
}

func (c *cli) trashList(argv []string) int {
	fs := newFlagSet("trash list", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.trash")) })
	olderThan := fs.String("older-than", "", "只列早于该时间的项目（如 72h、7d）")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"older-than"})); err != nil {
		return c.failUsage("解析 trash list 参数: %v", err)
	}
	cutoff, code := c.parseAge(*olderThan)
	if code != 0 {
		return code
	}
	entries := trashpkg.Load(c.root)
	rows := []trashRow{}
	for _, e := range entries {
		if !cutoff.IsZero() && !e.DeletedAt.Before(cutoff) {
			continue
		}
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
	fs := newFlagSet("trash restore", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.trash")) })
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
	fs := newFlagSet("trash purge", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.trash")) })
	all := fs.Bool("all", false, "清空整个回收站")
	olderThan := fs.String("older-than", "", "彻底删除早于该时间的项目（如 72h、7d）")
	if err := fs.Parse(reorderArgs(argv, []string{"all"}, []string{"older-than"})); err != nil {
		return c.failUsage("解析 trash purge 参数: %v", err)
	}
	args := fs.Args()
	cutoff, code := c.parseAge(*olderThan)
	if code != 0 {
		return code
	}
	if !*all && len(args) != 1 && cutoff.IsZero() {
		return c.failUsage("trash purge 需要回收站 id、--all，或 --older-than")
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

	if !cutoff.IsZero() {
		purged := 0
		for _, e := range trashpkg.Load(c.root) {
			if e.DeletedAt.Before(cutoff) {
				if err := trashpkg.Purge(c.root, e.TrashName); err != nil {
					return c.failBusiness("彻底删除失败: %v", err)
				}
				purged++
			}
		}
		if !c.json {
			fmt.Fprintf(c.stdout, "已彻底删除 %d 项（早于 %s）\n", purged, *olderThan)
		}
		c.emit(map[string]any{"purged": purged, "older_than": *olderThan})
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

// parseAge turns a duration like 72h, 7d or 30m into a time; an empty string
// returns a zero time meaning "no age filter".
func (c *cli) parseAge(s string) (time.Time, int) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, exitOK
	}
	var d time.Duration
	if strings.HasSuffix(s, "d") {
		h, err := time.ParseDuration(strings.TrimSuffix(s, "d") + "h")
		if err != nil {
			return time.Time{}, c.failUsage("无法解析时间跨度 %q: %v", s, err)
		}
		d = h * 24
	} else {
		var err error
		d, err = time.ParseDuration(s)
		if err != nil {
			return time.Time{}, c.failUsage("无法解析时间跨度 %q: %v", s, err)
		}
	}
	return time.Now().Add(-d), exitOK
}

// ---- export ----

func (c *cli) cmdExport(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.export"))
		return exitOK
	}
	fs := newFlagSet("export", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.export")) })
	format := fs.String("format", "", "导出格式: html、md、pdf 或 txt")
	out := fs.String("out", "", "导出目标文件路径")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"format", "out"})); err != nil {
		return c.failUsage("解析 export 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("export 需要一个相对路径")
	}
	if *format == "" {
		return c.failUsage("export 需要 --format html|md|pdf|txt")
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
	case "pdf", "txt":
		err = c.exportDocument(*f, *format, *out)
	default:
		return c.failUsage("不支持的导出格式: %s（应为 html、md、pdf 或 txt）", *format)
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

type versionRow struct {
	Index int    `json:"index"`
	At    string `json:"at"`
	Size  int64  `json:"size"`
	Name  string `json:"name,omitempty"`
}

// snapshotPolicy loads the persisted history preferences so CLI writes keep
// the same retention, minimum interval and library budget as the GUI.
func (c *cli) snapshotPolicy() safety.Policy {
	p := prefs.Load(c.root)
	return safety.Policy{
		Retain:         p.VersionRetention,
		MinIntervalSec: p.VersionMinIntervalSec,
		BudgetBytes:    p.VersionBudgetBytes,
	}
}

func (c *cli) cmdVersion(argv []string) int {
	if helpWanted(argv) || len(argv) == 0 {
		fmt.Fprint(c.stdout, c.helpText("cli.help.version"))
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
	case "label":
		return c.versionLabel(rest)
	case "delete":
		return c.versionDelete(rest)
	case "copy":
		return c.versionCopy(rest)
	case "named":
		return c.versionNamed(rest)
	default:
		return c.failUsage("未知 version 子命令: %s", sub)
	}
}

func (c *cli) versionList(argv []string) int {
	fs := newFlagSet("version list", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.version")) })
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
		row := versionRow{Index: i, Size: v.Size, Name: strings.TrimSpace(v.Name)}
		if !v.At.IsZero() {
			row.At = v.At.Format(time.RFC3339)
		}
		rows = append(rows, row)
		if !c.json {
			extra := ""
			if row.Name != "" {
				extra = "\t" + row.Name
			}
			fmt.Fprintf(c.stdout, "#%d\t%s\t%d%s\n", i, row.At, v.Size, extra)
		}
	}
	c.emit(map[string]any{"rel": rel, "items": rows})
	return exitOK
}

func (c *cli) versionRestore(argv []string) int {
	fs := newFlagSet("version restore", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.version")) })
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
		_, _ = store.SnapshotPolicy(rel, old, c.snapshotPolicy())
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

func (c *cli) cmdOpen(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.open"))
		return exitOK
	}
	fs := newFlagSet("open", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.open")) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 open 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("open 需要一个相对路径或 gedit:// 链接")
	}
	// A gedit://doc/<rel>?library=<id> link resolves through the URL parser;
	// a parse failure is reported explicitly instead of opening an empty doc.
	target := args[0]
	rel := target
	if appurl.IsAppURL(target) {
		act, err := appurl.Parse(target)
		if err != nil {
			return c.failBusiness("无法解析 Gedit 链接: %v", err)
		}
		if act.Library != "" {
			c.root = act.Library
		}
		rel = act.Rel
	}
	res, code := c.scan()
	if code != 0 {
		return code
	}
	f, code := c.findDoc(res, rel)
	if code != 0 {
		return code
	}
	if !c.json {
		fmt.Fprintln(c.stdout, f.Path)
		fmt.Fprintln(c.stdout, "提示: 未启动图形界面；可在 Gedit GUI 中打开该文档。")
	}
	c.emit(map[string]any{"rel": f.Rel, "path": f.Path, "url": target})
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
