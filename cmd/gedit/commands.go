package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/library"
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

const lsHelp = `用法: gedit ls [--all] [路径]

列出库内文档，按相对路径升序，每行: 相对路径	类型	大小（字节）。
默认隐藏不支持的类型；--all 一并列出。
可选路径只列出该目录（含子目录）下的文档。
`

type lsRow struct {
	Rel  string `json:"rel"`
	Kind string `json:"kind"`
	Size int64  `json:"size"`
}

func (c *cli) cmdLs(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, lsHelp)
		return exitOK
	}
	fs := newFlagSet("ls", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, lsHelp) })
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

const catHelp = `用法: gedit cat <相对路径>

输出文档内容: .md / .markdown 原样输出；.xml 输出 docxml.ToMarkdown
得到的 Markdown。文档未找到退出 1。
`

func (c *cli) cmdCat(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, catHelp)
		return exitOK
	}
	fs := newFlagSet("cat", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, catHelp) })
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
	if c.json {
		c.emit(map[string]any{"rel": f.Rel, "content": content})
	} else if f.Kind == library.DocxXML {
		fmt.Fprintln(c.stdout, content)
	} else {
		c.stdout.Write(b)
	}
	return exitOK
}

// ---- new ----

const newHelp = `用法: gedit new <相对路径> [--title T]

创建新 Markdown 文档。未给扩展名时补 .md；默认标题为文件名，正文:
# <标题>
文档已存在退出 1；路径包含 .. 或为绝对路径视为用法错误退出 2。
`

func (c *cli) cmdNew(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, newHelp)
		return exitOK
	}
	fs := newFlagSet("new", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, newHelp) })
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

const searchHelp = `用法: gedit search <关键词> [--regex] [--pinyin]

在标题、路径、正文中搜索，忽略大小写。默认子串匹配（空格分词、全部词
命中）；--regex 使用 Go 正则；--pinyin 让中文同时匹配全拼与首字母。
输出: 相对路径: 摘要。
`

type searchRow struct {
	Rel     string `json:"rel"`
	Snippet string `json:"snippet"`
}

func (c *cli) cmdSearch(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, searchHelp)
		return exitOK
	}
	fs := newFlagSet("search", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, searchHelp) })
	useRegex := fs.Bool("regex", false, "按正则表达式搜索")
	pinyin := fs.Bool("pinyin", false, "拼音搜索（暂未支持）")
	if err := fs.Parse(reorderArgs(argv, []string{"regex", "pinyin"}, nil)); err != nil {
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

	rows := []searchRow{}
	for _, f := range res.Files {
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
		rows = append(rows, searchRow{Rel: f.Rel, Snippet: line})
		if !c.json {
			fmt.Fprintf(c.stdout, "%s: %s\n", f.Rel, line)
		}
	}
	c.emit(map[string]any{"items": rows})
	return exitOK
}
