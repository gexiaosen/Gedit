package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/eason/gedit/internal/docxml"
	"github.com/eason/gedit/internal/library"
	"github.com/eason/gedit/internal/search"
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

// scanLibrary scans the root and turns an I/O failure into exit code 2
// (library / document not found).
func scanLibrary(root string, stderr io.Writer) (library.Result, int) {
	res, err := library.Scan(root)
	if err != nil {
		fmt.Fprintf(stderr, "错误: 无法扫描库目录 %q: %v\n", root, err)
		return library.Result{}, 2
	}
	return res, 0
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

// loadBody returns the document's readable text: Markdown verbatim,
// DocxXML rendered through docxml.ToMarkdown.
func loadBody(f library.File) (string, error) {
	b, err := os.ReadFile(f.Path)
	if err != nil {
		return "", err
	}
	if f.Kind == library.DocxXML {
		view, err := docxml.ToMarkdown(string(b))
		if err != nil {
			return "", err
		}
		return view.Markdown, nil
	}
	return string(b), nil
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

// ---- ls ----

const lsHelp = `用法: gedit ls [--all] [路径]

列出库内文档，按相对路径升序，每行: 相对路径	类型	大小（字节）。
默认隐藏不支持的类型；--all 一并列出。
可选路径只列出该目录（含子目录）下的文档。
`

func cmdLs(root string, argv []string, stdout, stderr io.Writer) int {
	if helpWanted(argv) {
		fmt.Fprint(stdout, lsHelp)
		return 0
	}
	fs := newFlagSet("ls", stdout, stderr, func(w io.Writer) { fmt.Fprint(w, lsHelp) })
	all := fs.Bool("all", false, "显示不支持类型")
	if err := fs.Parse(reorderArgs(argv, []string{"all"}, nil)); err != nil {
		return 1
	}
	args := fs.Args()
	if len(args) > 1 {
		fmt.Fprintln(stderr, "错误: ls 最多一个路径参数")
		fmt.Fprint(stderr, lsHelp)
		return 1
	}
	prefix := ""
	if len(args) == 1 {
		prefix = cleanRel(args[0])
	}

	res, code := scanLibrary(root, stderr)
	if code != 0 {
		return code
	}
	for _, f := range res.Files {
		if !*all && f.Kind == library.Unsupported {
			continue
		}
		if prefix != "" && !inPrefix(f.Rel, prefix) {
			continue
		}
		fmt.Fprintf(stdout, "%s\t%s\t%d\n", f.Rel, f.Kind.String(), f.Size)
	}
	return 0
}

// ---- cat ----

const catHelp = `用法: gedit cat <相对路径>

输出文档内容: .md / .markdown 原样输出；.xml 输出 docxml.ToMarkdown
得到的 Markdown。文档未找到退出 2。
`

func cmdCat(root string, argv []string, stdout, stderr io.Writer) int {
	if helpWanted(argv) {
		fmt.Fprint(stdout, catHelp)
		return 0
	}
	fs := newFlagSet("cat", stdout, stderr, func(w io.Writer) { fmt.Fprint(w, catHelp) })
	if err := fs.Parse(argv); err != nil {
		return 1
	}
	args := fs.Args()
	if len(args) != 1 {
		fmt.Fprintln(stderr, "错误: cat 需要一个相对路径")
		fmt.Fprint(stderr, catHelp)
		return 1
	}

	res, code := scanLibrary(root, stderr)
	if code != 0 {
		return code
	}
	f := findFile(res, args[0])
	if f == nil {
		fmt.Fprintf(stderr, "未找到: %s\n", cleanRel(args[0]))
		return 2
	}
	if f.Kind == library.Unsupported {
		fmt.Fprintf(stderr, "不支持的类型: %s\n", f.Rel)
		return 2
	}

	b, err := os.ReadFile(f.Path)
	if err != nil {
		fmt.Fprintf(stderr, "错误: 读取 %q 失败: %v\n", f.Rel, err)
		return 1
	}
	switch f.Kind {
	case library.DocxXML:
		view, err := docxml.ToMarkdown(string(b))
		if err != nil {
			fmt.Fprintf(stderr, "错误: 解析 %q 失败: %v\n", f.Rel, err)
			return 1
		}
		fmt.Fprintln(stdout, view.Markdown)
	default:
		stdout.Write(b)
	}
	return 0
}

// ---- new ----

const newHelp = `用法: gedit new <相对路径> [--title T]

创建新 Markdown 文档。未给扩展名时补 .md；默认标题为文件名，正文:
# <标题>
文档已存在退出 2；路径包含 .. 或为绝对路径视为用法错误退出 1。
`

func cmdNew(root string, argv []string, stdout, stderr io.Writer) int {
	if helpWanted(argv) {
		fmt.Fprint(stdout, newHelp)
		return 0
	}
	fs := newFlagSet("new", stdout, stderr, func(w io.Writer) { fmt.Fprint(w, newHelp) })
	title := fs.String("title", "", "文档标题")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"title"})); err != nil {
		return 1
	}
	args := fs.Args()
	if len(args) != 1 {
		fmt.Fprintln(stderr, "错误: new 需要一个相对路径")
		fmt.Fprint(stderr, newHelp)
		return 1
	}

	rel, ok := safeRel(args[0])
	if !ok {
		fmt.Fprintf(stderr, "错误: 非法相对路径: %s\n", args[0])
		return 1
	}
	if ext := filepath.Ext(rel); ext == "" {
		rel += ".md"
	}

	target := filepath.Join(root, filepath.FromSlash(rel))
	if _, err := os.Stat(target); err == nil {
		fmt.Fprintf(stderr, "已存在: %s\n", rel)
		return 2
	} else if !os.IsNotExist(err) {
		fmt.Fprintf(stderr, "错误: 检查 %q 失败: %v\n", rel, err)
		return 1
	}

	t := *title
	if t == "" {
		t = strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
	}
	content := "# " + t + "\n"
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		fmt.Fprintf(stderr, "错误: 创建目录失败: %v\n", err)
		return 1
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		fmt.Fprintf(stderr, "错误: 写入 %q 失败: %v\n", rel, err)
		return 1
	}
	fmt.Fprintln(stdout, rel)
	return 0
}

// ---- search ----

const searchHelp = `用法: gedit search <关键词> [--regex] [--pinyin]

在标题、路径、正文中搜索，忽略大小写。默认子串匹配（空格分词、全部词
命中）；--regex 使用 Go 正则；--pinyin 让中文同时匹配全拼与首字母。
输出: 相对路径: 摘要。
`

func cmdSearch(root string, argv []string, stdout, stderr io.Writer) int {
	if helpWanted(argv) {
		fmt.Fprint(stdout, searchHelp)
		return 0
	}
	fs := newFlagSet("search", stdout, stderr, func(w io.Writer) { fmt.Fprint(w, searchHelp) })
	useRegex := fs.Bool("regex", false, "按正则表达式搜索")
	pinyin := fs.Bool("pinyin", false, "拼音搜索（暂未支持）")
	if err := fs.Parse(reorderArgs(argv, []string{"regex", "pinyin"}, nil)); err != nil {
		return 1
	}
	args := fs.Args()
	if len(args) != 1 {
		fmt.Fprintln(stderr, "错误: search 需要一个关键词")
		fmt.Fprint(stderr, searchHelp)
		return 1
	}
	res, code := scanLibrary(root, stderr)
	if code != 0 {
		return code
	}
	query := strings.TrimSpace(args[0])
	matcher, err := search.Compile(query, search.Options{Regex: *useRegex, Pinyin: *pinyin})
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return 1
	}

	for _, f := range res.Files {
		if f.Kind == library.Unsupported {
			continue
		}
		body, err := loadBody(f)
		if err != nil {
			continue
		}
		if f.Kind == library.Markdown {
			body = stripFrontMatter(body)
		}
		head := f.Title + " " + f.Rel
		titleHits := matcher.MatchIndex(search.NewIndex(head))
		bodyHits := matcher.MatchIndex(search.NewIndex(body))
		if len(titleHits) == 0 && len(bodyHits) == 0 {
			continue
		}
		// A body hit shows where it is; a title or path hit shows the
		// page's first line, as the app does.
		line := ""
		if len(bodyHits) > 0 {
			line = search.Snippet(body, bodyHits[0], 36)
		}
		if line == "" {
			line = summary(body, f.Title)
		}
		fmt.Fprintf(stdout, "%s: %s\n", f.Rel, line)
	}
	return 0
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
