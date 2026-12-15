package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/recent"
	"github.com/gexiaosen/gedit/internal/richmeta"
	"github.com/gexiaosen/gedit/internal/safety"
	"github.com/gexiaosen/gedit/internal/search"
)

// ---- shared helpers ----

func helpWanted(argv []string) bool {
	for _, a := range argv {
		if a == "-h" || a == "--help" {
			return true
		}
	}
	return false
}

func newFlagSet(name string, stdout, stderr io.Writer, help func(io.Writer)) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { help(stderr) }
	return fs
}

// reorderArgs accepts flags on either side of positional arguments (common
// CLI style): known flags move first, unknown flags stay before positionals
// so the flag package rejects them, positionals go last.
func reorderArgs(argv []string, boolFlags, valueFlags []string) []string {
	boolSet, valSet := map[string]bool{}, map[string]bool{}
	for _, n := range boolFlags {
		boolSet[n] = true
	}
	for _, n := range valueFlags {
		valSet[n] = true
	}
	var known, unknown, positional []string
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		if a == "-h" || a == "--help" {
			continue
		}
		if strings.HasPrefix(a, "--") {
			base := strings.TrimPrefix(a, "--")
			if eq := strings.Index(base, "="); eq >= 0 {
				base = base[:eq]
			}
			switch {
			case valSet[base]:
				if !strings.Contains(a, "=") && i+1 < len(argv) {
					known = append(known, a, argv[i+1])
					i++
				} else {
					known = append(known, a)
				}
			case boolSet[base]:
				known = append(known, a)
			default:
				unknown = append(unknown, a)
			}
		} else {
			positional = append(positional, a)
		}
	}
	return append(append(known, unknown...), positional...)
}

func findFile(res library.Result, rel string) *library.File {
	rel = cleanRel(rel)
	for i := range res.Files {
		if res.Files[i].Rel == rel {
			return &res.Files[i]
		}
	}
	return nil
}

func cleanRel(rel string) string {
	rel = filepath.ToSlash(strings.TrimSpace(rel))
	return strings.TrimPrefix(rel, "./")
}

// inPrefix reports whether rel sits under the directory prefix: either it
// equals it, or it starts with prefix + "/".
func inPrefix(rel, prefix string) bool {
	return rel == prefix || strings.HasPrefix(rel, prefix+"/")
}

// safeRel rejects absolute paths and ".." traversal segments.
func safeRel(rel string) (string, bool) {
	rel = cleanRel(rel)
	if rel == "" || rel == "." || filepath.IsAbs(rel) {
		return "", false
	}
	for _, p := range strings.Split(rel, "/") {
		if p == "" || p == ".." {
			return "", false
		}
	}
	return rel, true
}

func summary(body, title string) string {
	line := ""
	for _, l := range strings.Split(body, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			line = l
			break
		}
	}
	if line == "" {
		line = title
	}
	line = strings.Join(strings.Fields(line), " ")
	if r := []rune(line); len(r) > 60 {
		line = string(r[:60]) + "…"
	}
	if line == "" {
		line = "(空)"
	}
	return line
}

// searchBody returns the text searched for matches: Markdown without its
// front matter, DocxXML rendered back to Markdown, matching the original
// CLI search behavior.
func searchBody(f library.File) string {
	b, err := os.ReadFile(f.Path)
	if err != nil {
		return ""
	}
	switch f.Kind {
	case library.Markdown:
		return stripFrontMatter(string(b))
	case library.DocxXML:
		view, err := docxml.ToMarkdown(string(b))
		if err != nil {
			return ""
		}
		return view.Markdown
	}
	return ""
}

// stripFrontMatter drops a leading --- block so a summary starts in the
// page's body, not on its separator line.
func stripFrontMatter(src string) string {
	if !strings.HasPrefix(src, "---\n") {
		return src
	}
	rest := src[len("---\n"):]
	if i := strings.Index(rest, "\n---\n"); i >= 0 {
		return rest[i+len("\n---\n"):]
	}
	return src
}

// ---- ls ----

type lsRow struct {
	Rel  string `json:"rel"`
	Kind string `json:"kind"`
	Size int64  `json:"size"`
}

func (c *cli) cmdLs(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.ls"))
		return exitOK
	}
	fs := newFlagSet("ls", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.ls")) })
	all := fs.Bool("all", false, "显示不支持类型")
	if err := fs.Parse(reorderArgs(argv, []string{"all"}, nil)); err != nil {
		return c.failUsage("解析 ls 参数: %v", err)
	}
	args := fs.Args()
	if len(args) > 1 {
		return c.failUsage("ls 最多一个路径参数")
	}
	prefix := ""
	if len(args) == 1 {
		prefix = cleanRel(args[0])
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	rows := []lsRow{}
	for _, f := range res.Files {
		if !*all && f.Kind == library.Unsupported {
			continue
		}
		if prefix != "" && !inPrefix(f.Rel, prefix) {
			continue
		}
		rows = append(rows, lsRow{Rel: f.Rel, Kind: f.Kind.String(), Size: f.Size})
		if !c.json {
			fmt.Fprintf(c.stdout, "%s\t%s\t%d\n", f.Rel, f.Kind.String(), f.Size)
		}
	}
	c.emit(map[string]any{"items": rows})
	return exitOK
}

// ---- cat ----

func (c *cli) cmdCat(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.cat"))
		return exitOK
	}
	fs := newFlagSet("cat", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.cat")) })
	plain := fs.Bool("plain", false, "剥掉 Gedit 块元数据注释，只输出纯 GFM")
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 cat 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("cat 需要一个相对路径")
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
	var content string
	switch f.Kind {
	case library.DocxXML:
		view, err := docxml.ToMarkdown(string(b))
		if err != nil {
			return c.failBusiness("解析 %q 失败: %v", f.Rel, err)
		}
		content = view.Markdown
	default:
		content = string(b)
	}
	if *plain {
		content = richmeta.StripMetadata(content)
	}
	if c.json {
		c.emit(map[string]any{"rel": f.Rel, "content": content})
	} else if f.Kind == library.DocxXML {
		fmt.Fprintln(c.stdout, content)
	} else {
		c.stdout.Write([]byte(content))
	}
	return exitOK
}

// ---- new ----

func (c *cli) cmdNew(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.new"))
		return exitOK
	}
	fs := newFlagSet("new", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.new")) })
	title := fs.String("title", "", "文档标题")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"title"})); err != nil {
		return c.failUsage("解析 new 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("new 需要一个相对路径")
	}

	rel, code := c.safeRelArg(args[0])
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
	content := "# " + t + "\n"
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return c.failBusiness("创建目录失败: %v", err)
	}
	if err := safety.WriteFileAtomic(target, []byte(content)); err != nil {
		return c.failBusiness("写入 %q 失败: %v", rel, err)
	}
	if c.json {
		c.emit(map[string]any{"rel": rel})
	} else {
		fmt.Fprintln(c.stdout, rel)
	}
	return exitOK
}

// ---- search ----

type searchLineRow struct {
	Line   int    `json:"line"`
	Start  int    `json:"start"`
	End    int    `json:"end"`
	Text   string `json:"text"`
	Marked string `json:"marked,omitempty"`
}

type searchRow struct {
	Rel        string          `json:"rel"`
	Snippet    string          `json:"snippet"`
	Title      string          `json:"title,omitempty"`
	Name       string          `json:"name,omitempty"`
	Tags       []string        `json:"tags,omitempty"`
	Folder     string          `json:"folder"`
	ModifiedAt string          `json:"modifiedAt"`
	Total      int             `json:"total,omitempty"`
	Lines      []searchLineRow `json:"lines,omitempty"`
	More       int             `json:"more,omitempty"`
}

func (c *cli) cmdSearch(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.search"))
		return exitOK
	}
	fs := newFlagSet("search", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.search")) })
	useRegex := fs.Bool("regex", false, "按正则表达式搜索")
	pinyin := fs.Bool("pinyin", false, "拼音搜索（暂未支持）")
	lines := fs.Bool("lines", false, "输出逐行命中元信息（行号、片段、偏移、总数）")
	tags := fs.String("tag", "", "按标签筛选，多个标签用逗号分隔（需同时命中）")
	folder := fs.String("folder", "", "按所在文件夹筛选（相对库根）")
	since := fs.String("since", "", "按改动时间筛选: today / 7 / 30 / any")
	if err := fs.Parse(reorderArgs(argv, []string{"regex", "pinyin", "lines"}, []string{"tag", "folder", "since"})); err != nil {
		return c.failUsage("解析 search 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("search 需要一个关键词")
	}
	res, code := c.scan()
	if code != 0 {
		return code
	}
	query := strings.TrimSpace(args[0])
	matcher, err := search.Compile(query, search.Options{Regex: *useRegex, Pinyin: *pinyin})
	if err != nil {
		return c.failBusiness("%v", err)
	}
	docFilter := library.NewDocFilter(strings.Split(*tags, ","), *folder, *since, time.Now())

	rows := []searchRow{}
	for _, f := range library.ApplyDocFilter(res.Files, docFilter) {
		if f.Kind == library.Unsupported {
			continue
		}
		body := searchBody(f)
		head := f.Title + " " + f.Rel
		titleHits := matcher.MatchIndex(search.NewIndex(head))
		bodyHits := matcher.MatchIndex(search.NewIndex(body))
		if len(titleHits) == 0 && len(bodyHits) == 0 {
			continue
		}
		line := ""
		if len(bodyHits) > 0 {
			line = search.Snippet(body, bodyHits[0], 36)
		}
		if line == "" {
			line = summary(body, f.Title)
		}
		row := searchRow{
			Rel:        f.Rel,
			Snippet:    line,
			Title:      f.Title,
			Name:       f.Name,
			Tags:       f.Tags,
			Folder:     searchFolderOf(f.Rel),
			ModifiedAt: f.ModTime.Format(time.RFC3339),
			Total:      len(titleHits) + len(bodyHits),
		}
		if *lines {
			lineHits := search.GroupByLine(body, bodyHits)
			row.More = 0
			if len(lineHits) > 3 {
				row.More = len(lineHits) - 3
				lineHits = lineHits[:3]
			}
			for _, lh := range lineHits {
				start, end := 0, 0
				if len(lh.Offsets) > 0 {
					start, end = lh.Offsets[0].Start, lh.Offsets[0].End
				}
				row.Lines = append(row.Lines, searchLineRow{
					Line:   lh.Line + 1,
					Start:  start,
					End:    end,
					Text:   lh.LineText,
					Marked: search.Marked(lh, body),
				})
			}
		}
		rows = append(rows, row)
		if !c.json {
			fmt.Fprintf(c.stdout, "%s: %s\n", f.Rel, line)
			if *lines {
				for _, l := range row.Lines {
					fmt.Fprintf(c.stdout, "  行%d: %s\n", l.Line, l.Text)
				}
				if row.More > 0 {
					fmt.Fprintf(c.stdout, "  还有 %d 处\n", row.More)
				}
			}
		}
	}
	c.emit(map[string]any{"items": rows})
	return exitOK
}

// searchFolderOf returns the parent folder of rel relative to the library
// root; a top-level document maps to the empty string.
func searchFolderOf(rel string) string {
	dir := filepath.Dir(rel)
	if dir == "." {
		return ""
	}
	return dir
}

// ---- recent ----

func (c *cli) cmdRecent(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.recent"))
		return exitOK
	}
	fs := newFlagSet("recent", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.recent")) })
	if err := fs.Parse(reorderArgs(argv, nil, nil)); err != nil {
		return c.failUsage("解析 recent 参数: %v", err)
	}
	store := recent.Load(recent.DefaultPath())
	if store.Entries == nil {
		store.Entries = []recent.Entry{}
	}
	if c.json {
		if err := json.NewEncoder(c.stdout).Encode(store.Entries); err != nil {
			return c.failBusiness("输出 recent 失败: %v", err)
		}
		return exitOK
	}
	if len(store.Entries) == 0 {
		fmt.Fprintln(c.stdout, "（还没有最近打开的文档）")
		return exitOK
	}
	now := time.Now()
	for _, e := range store.Entries {
		fmt.Fprintf(c.stdout, "%s\t%s · %s · %s\n",
			e.Title, filepath.Base(e.Library), e.Path, recent.RelativeTime(e.OpenedAt, now))
	}
	return exitOK
}
