package main

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/attachclean"
	"github.com/gexiaosen/gedit/internal/docinfo"
	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/links"
	"github.com/gexiaosen/gedit/internal/props"
	"github.com/gexiaosen/gedit/internal/safety"
)

// ---- blocks: indexed block listing ----

type blockRow struct {
	Index  int    `json:"index"`
	Type   string `json:"type"`
	Title  string `json:"title"`
	Line   int    `json:"line"`
	Offset int    `json:"offset"`
	Anchor string `json:"anchor"`
}

func (c *cli) cmdBlocks(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.blocks"))
		return exitOK
	}
	fs := newFlagSet("blocks", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.blocks")) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 blocks 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("blocks 需要一个相对路径")
	}
	res, code := c.scan()
	if code != 0 {
		return code
	}
	f, code := c.findDoc(res, args[0])
	if code != 0 {
		return code
	}
	src, err := os.ReadFile(f.Path)
	if err != nil {
		return c.failBusiness("读取 %q 失败: %v", f.Rel, err)
	}
	blocks := docBlocks(*f, string(src))
	rows := []blockRow{}
	for _, b := range blocks {
		rows = append(rows, blockRow{Index: b.Index, Type: b.Type, Title: b.Title, Line: b.Line, Offset: b.Offset, Anchor: anchorHash(b.Title, b.Type)})
		if !c.json {
			fmt.Fprintf(c.stdout, "#%d\t%s\t行%d\t偏移%d\t%s\t%s\n", b.Index, b.Type, b.Line, b.Offset, anchorHash(b.Title, b.Type), b.Title)
		}
	}
	c.emit(map[string]any{"rel": f.Rel, "kind": f.Kind.String(), "blocks": rows})
	return exitOK
}

// ---- links: outgoing / incoming / broken ----

type linkRow struct {
	Target   string `json:"target"`
	Resolved bool   `json:"resolved"`
	Rel      string `json:"rel,omitempty"`
	Context  string `json:"context,omitempty"`
	Incoming bool   `json:"-"`
}

func (c *cli) cmdLinks(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.links"))
		return exitOK
	}
	fs := newFlagSet("links", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.links")) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 links 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("links 需要一个相对路径")
	}
	res, code := c.scan()
	if code != 0 {
		return code
	}
	target, code := c.findDoc(res, args[0])
	if code != 0 {
		return code
	}
	srcText := docSourceText(*target)

	outgoing := []linkRow{}
	seen := map[string]bool{}
	for _, raw := range links.Find(string(readRaw(target.Path))) {
		if seen[raw] {
			continue
		}
		seen[raw] = true
		row := linkRow{Target: raw}
		for _, d := range res.Files {
			if d.Kind == library.Unsupported {
				continue
			}
			if links.Match(raw, d) {
				row.Resolved = true
				row.Rel = d.Rel
				break
			}
		}
		outgoing = append(outgoing, row)
		if !c.json {
			state := "坏链"
			if row.Resolved {
				state = "→ " + row.Rel
			}
			fmt.Fprintf(c.stdout, "出链 %s\t%s\n", raw, state)
		}
	}

	incoming := []linkRow{}
	for _, b := range links.Incoming(*target, res.Files, docSourceText) {
		incoming = append(incoming, linkRow{Rel: b.File.Rel, Context: b.Context, Incoming: true})
		if !c.json {
			fmt.Fprintf(c.stdout, "入链 %s\t%s\n", b.File.Rel, b.Context)
		}
	}

	broken := []linkRow{}
	for _, o := range outgoing {
		if !o.Resolved {
			broken = append(broken, o)
		}
	}
	c.emit(map[string]any{"rel": target.Rel, "outgoing": outgoing, "incoming": incoming, "broken": broken, "source": srcText != ""})
	return exitOK
}

func readRaw(path string) []byte {
	b, _ := os.ReadFile(path)
	return b
}

// ---- path: absolute path only ----

func (c *cli) cmdPath(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.path"))
		return exitOK
	}
	fs := newFlagSet("path", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.path")) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 path 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("path 需要一个相对路径")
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
	}
	c.emit(map[string]any{"rel": f.Rel, "path": f.Path})
	return exitOK
}

// ---- info: words / blocks / tags / versions / mtime ----

func (c *cli) cmdInfo(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.info"))
		return exitOK
	}
	fs := newFlagSet("info", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.info")) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 info 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("info 需要一个相对路径")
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

	bodyForStats := stripFrontMatter(src)
	if f.Kind == library.DocxXML {
		if view, err := docxml.ToMarkdownExport(src); err == nil {
			bodyForStats = view.Markdown
		}
	}
	stats := docinfo.Compute(bodyForStats)
	blocks := docBlocks(*f, src)
	p := props.Parse(src)
	versions, _ := (safety.Store{Root: c.root}).Versions(f.Rel)

	out := map[string]any{
		"rel":           f.Rel,
		"title":         f.Title,
		"kind":          f.Kind.String(),
		"size":          f.Size,
		"modified":      f.ModTime.Format(time.RFC3339),
		"words":         stats.Words,
		"cjk":           stats.CJK,
		"latin":         stats.Latin,
		"paragraphs":    stats.Paragraphs,
		"minutes":       stats.Minutes,
		"chars":         len([]rune(strings.TrimSpace(bodyForStats))),
		"blocks":        len(blocks),
		"tags":          orEmpty(p.Tags),
		"aliases":       orEmpty(p.Aliases),
		"version_count": len(versions),
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "路径: %s\n", f.Rel)
		fmt.Fprintf(c.stdout, "标题: %s\n", f.Title)
		fmt.Fprintf(c.stdout, "类型: %s\t大小: %d 字节\t修改: %s\n", f.Kind.String(), f.Size, f.ModTime.Format(time.RFC3339))
		fmt.Fprintf(c.stdout, "字数: %d（CJK %d，拉丁 %d）\t段落: %d\t预计 %d 分钟\n", stats.Words, stats.CJK, stats.Latin, stats.Paragraphs, stats.Minutes)
		fmt.Fprintf(c.stdout, "块数: %d\t版本: %d\n", len(blocks), len(versions))
		fmt.Fprintf(c.stdout, "标签: %s\t别名: %s\n", strings.Join(p.Tags, ", "), strings.Join(p.Aliases, ", "))
	}
	c.emit(out)
	return exitOK
}

// ---- check: library health report ----

type checkIssue struct {
	Category string `json:"category"`
	Rel      string `json:"rel"`
	Detail   string `json:"detail"`
	Fixable  bool   `json:"fixable"`
}

func (c *cli) cmdCheck(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.check"))
		return exitOK
	}
	fs := newFlagSet("check", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.check")) })
	fix := fs.Bool("fix", false, "修复可安全自动处理的问题（未引用附件移入附件回收站，可撤销）")
	if err := fs.Parse(reorderArgs(argv, []string{"fix"}, nil)); err != nil {
		return c.failUsage("解析 check 参数: %v", err)
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	issues := []checkIssue{}
	brokenByDoc := map[string][]string{}

	for _, f := range res.Files {
		if f.Kind == library.Unsupported {
			continue
		}
		data, err := os.ReadFile(f.Path)
		if err != nil {
			continue
		}
		src := string(data)

		// Broken wiki links.
		var unresolved []string
		for _, raw := range links.Find(docSourceText(f)) {
			hit := false
			for _, d := range res.Files {
				if d.Kind != library.Unsupported && links.Match(raw, d) {
					hit = true
					break
				}
			}
			if !hit {
				unresolved = append(unresolved, raw)
			}
		}
		if len(unresolved) > 0 {
			brokenByDoc[f.Rel] = unresolved
			issues = append(issues, checkIssue{Category: "broken-link", Rel: f.Rel, Detail: "未解析链接: " + strings.Join(unresolved, ", "), Fixable: false})
		}

		// Duplicate heading anchors.
		blocks := docBlocks(f, src)
		for slug, idxs := range headingSlugs(blocks) {
			if len(idxs) > 1 {
				issues = append(issues, checkIssue{Category: "duplicate-anchor", Rel: f.Rel,
					Detail: fmt.Sprintf("标题锚点 %q 重复于块 %s", slug, joinInts(idxs)), Fixable: false})
			}
		}

		// Invalid front matter: a leading --- with no closing fence.
		if strings.HasPrefix(strings.ReplaceAll(src, "\r\n", "\n"), "---\n") {
			rest := strings.ReplaceAll(src, "\r\n", "\n")[len("---\n"):]
			if !strings.Contains(rest, "\n---\n") {
				issues = append(issues, checkIssue{Category: "invalid-frontmatter", Rel: f.Rel, Detail: "front matter 未闭合（缺少结尾 ---）", Fixable: false})
			}
		}
	}

	// Unreferenced attachments, through the same planner the attachments
	// command uses.
	var plan *attachclean.Plan
	plan, _ = attachclean.BuildPlan(c.root)
	if plan != nil {
		plan.BudgetBytes = c.snapshotPolicy().BudgetBytes
	}
	unusedCount, freeBytes := 0, int64(0)
	if plan != nil {
		unusedCount, freeBytes = len(plan.Unused), plan.FreeBytes
		for _, cand := range plan.Unused {
			issues = append(issues, checkIssue{Category: "unreferenced-attachment", Rel: cand.Rel,
				Detail: fmt.Sprintf("未引用附件，%d 字节", cand.Size), Fixable: true})
		}
	}

	fixed := []string{}
	trashName := ""
	if *fix && plan != nil && len(plan.Unused) > 0 {
		run, err := attachclean.Apply(plan)
		if err != nil {
			return c.failBusiness("清理未引用附件失败: %v", err)
		}
		trashName = run.TrashName
		for _, e := range run.Entries {
			fixed = append(fixed, e.Rel)
		}
		sort.Strings(fixed)
	}

	remaining := 0
	for _, iss := range issues {
		found := false
		for _, rel := range fixed {
			if iss.Rel == rel && iss.Category == "unreferenced-attachment" {
				found = true
				break
			}
		}
		if !found {
			remaining++
		}
	}

	if !c.json {
		if len(issues) == 0 {
			fmt.Fprintln(c.stdout, "体检通过：未发现问题。")
		} else {
			for _, iss := range issues {
				fmt.Fprintf(c.stdout, "[%s] %s: %s\n", iss.Category, iss.Rel, iss.Detail)
			}
			if remaining > 0 {
				fmt.Fprintf(c.stdout, "剩余 %d 项待处理（坏链 / 重复锚点 / front matter 需人工确认）\n", remaining)
			}
			if len(fixed) > 0 {
				fmt.Fprintf(c.stdout, "已自动清理未引用附件 %d 项（可撤销: gedit attachments undo %s）\n", len(fixed), trashName)
			}
		}
	}
	c.emit(map[string]any{"clean": remaining == 0, "issues": issues, "fixed": fixed, "broken_by_doc": brokenByDoc, "unused_count": unusedCount, "free_bytes": freeBytes})
	if remaining > 0 {
		return exitBusiness
	}
	return exitOK
}

func joinInts(idxs []int) string {
	parts := make([]string, len(idxs))
	for i, n := range idxs {
		parts[i] = "#" + itoa(n)
	}
	return strings.Join(parts, ", ")
}
