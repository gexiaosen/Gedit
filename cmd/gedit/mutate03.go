package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/pins"
	"github.com/gexiaosen/gedit/internal/props"
	"github.com/gexiaosen/gedit/internal/safety"
)

// hunk is one line-level before/after fragment in a write plan.
type hunk struct {
	Line int    `json:"line"`
	Old  string `json:"old,omitempty"`
	New  string `json:"new,omitempty"`
}

// commit snapshots the previous bytes, writes the next content atomically when
// apply is set, and otherwise prints the dry-run plan. Every mutating CLI
// command goes through here so snapshot + atomic write stay consistent.
func (c *cli) commit(f library.File, old, next []byte, summary string, hunks []hunk, apply bool) int {
	payload := map[string]any{
		"rel":      f.Rel,
		"old_size": int64(len(old)),
		"new_size": int64(len(next)),
		"summary":  summary,
		"hunks":    hunks,
	}
	if !apply {
		payload["dry_run"] = true
		if !c.json {
			fmt.Fprintf(c.stdout, "计划: %s\n", summary)
			fmt.Fprintf(c.stdout, "  %s  %d → %d 字节（未写入；加 --apply 执行）\n", f.Rel, len(old), len(next))
			printHunks(c.stdout, hunks)
		}
		c.emit(payload)
		return exitOK
	}

	store := safety.Store{Root: c.root}
	if len(old) > 0 {
		if _, err := store.Snapshot(f.Rel, old, 20); err != nil {
			return c.failBusiness("保存快照失败: %v", err)
		}
	}
	if err := safety.WriteFileAtomic(f.Path, next); err != nil {
		return c.failBusiness("写入 %q 失败: %v", f.Rel, err)
	}
	payload["applied"] = true
	c.emit(payload)
	if !c.json {
		fmt.Fprintf(c.stdout, "已写入: %s（%d → %d 字节）\n", f.Rel, len(old), len(next))
	}
	return exitOK
}

func printHunks(w io.Writer, hunks []hunk) {
	for _, h := range hunks {
		if h.Old != "" {
			fmt.Fprintf(w, "      行 %d: - %s\n", h.Line, h.Old)
		}
		if h.New != "" {
			fmt.Fprintf(w, "      行 %d: + %s\n", h.Line, h.New)
		}
	}
}

// parseEditArgs registers the shared --apply / --dry-run flags, reorders the
// remaining flags ahead of positionals and parses argv. Default is dry-run;
// --apply and --dry-run together are a usage error.
func (c *cli) parseEditArgs(fs *flag.FlagSet, argv []string, extraBools, extraVals []string) (apply, dryRun bool, args []string, code int) {
	applyFlag := fs.Bool("apply", false, "执行写入（默认 dry-run 只打印计划）")
	dryRunFlag := fs.Bool("dry-run", false, "只打印计划，不写盘（默认行为）")
	bools := append([]string{"apply", "dry-run"}, extraBools...)
	if err := fs.Parse(reorderArgs(argv, bools, extraVals)); err != nil {
		return false, false, nil, c.failUsage("解析参数: %v", err)
	}
	if *applyFlag && *dryRunFlag {
		return false, false, nil, c.failUsage("--apply 与 --dry-run 不能同时指定")
	}
	return *applyFlag && !*dryRunFlag, *dryRunFlag, fs.Args(), exitOK
}

// ---- block edit state for Markdown documents ----

type blockDoc struct {
	front    string
	body     string
	src      string
	hasFront bool
	blocks   []cliBlock
}

func (c *cli) loadBlockDoc(f library.File) (*blockDoc, int) {
	if f.Kind != library.Markdown {
		return nil, c.failBusiness("%s 为 %s 类型；CLI 块操作（insert/delete/move）仅支持 Markdown", f.Rel, f.Kind.String())
	}
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return nil, c.failBusiness("读取 %q 失败: %v", f.Rel, err)
	}
	src := string(data)
	front, body, hasFront := splitFrontBody(src)
	return &blockDoc{front: front, body: body, src: src, hasFront: hasFront, blocks: parseBlocks(body)}, exitOK
}

func (s *blockDoc) assemble() string {
	body := reassembleBlocks(s.blocks)
	if !s.hasFront {
		return body
	}
	return "---\n" + s.front + "\n---\n" + body
}

func (s *blockDoc) insertBlock(at int, text string) cliBlock {
	block := cliBlock{Type: blockTypeOf(text), Title: truncateRunesCLI(firstLine(text), 40), Text: strings.TrimSpace(text)}
	s.blocks = append(s.blocks, cliBlock{})
	copy(s.blocks[at+1:], s.blocks[at:])
	s.blocks[at] = block
	numberBlocks(s.blocks)
	return block
}

// ---- insert ----

func (c *cli) cmdInsert(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.insert"))
		return exitOK
	}
	fs := newFlagSet("insert", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.insert")) })
	at := fs.String("at", "end", "插入位置：块序号（0 起）或 end")
	text := fs.String("text", "", "插入内容")
	file := fs.String("file", "", "从文件读取插入内容")
	apply, _, args, code := c.parseEditArgs(fs, argv, nil, []string{"at", "text", "file"})
	if code != 0 {
		return code
	}
	if len(args) != 1 {
		return c.failUsage("insert 需要一个相对路径")
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	f, code := c.findDoc(res, args[0])
	if code != 0 {
		return code
	}
	bd, code := c.loadBlockDoc(*f)
	if code != 0 {
		return code
	}

	content := strings.TrimSpace(*text)
	if *file != "" {
		b, err := os.ReadFile(*file)
		if err != nil {
			return c.failBusiness("读取插入文件失败: %v", err)
		}
		content = strings.TrimSpace(string(b))
	}
	if content == "" {
		return c.failUsage("insert 需要 --text 或 --file 提供插入内容")
	}

	pos := len(bd.blocks)
	if strings.ToLower(*at) != "end" {
		n, err := strconv.Atoi(*at)
		if err != nil || n < 0 || n > len(bd.blocks) {
			return c.failUsage("insert --at 须为块序号（0 起）或 end，收到: %s", *at)
		}
		pos = n
	}

	old := bd.src
	block := bd.insertBlock(pos, content)
	next := bd.assemble()
	hunks := []hunk{{Line: pos + 1, New: block.Text}}
	return c.commit(*f, []byte(old), []byte(next), fmt.Sprintf("在块 %d 前插入 1 个 %s 块", pos, block.Type), hunks, apply)
}

// ---- replace ----

func (c *cli) cmdReplace(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.replace"))
		return exitOK
	}
	fs := newFlagSet("replace", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.replace")) })
	oldText := fs.String("old", "", "旧文本（或正则表达式）")
	newText := fs.String("new", "", "新文本")
	all := fs.Bool("all", false, "替换全部命中（默认只替换第一处）")
	regex := fs.Bool("regex", false, "把 --old 作为 Go 正则表达式")
	apply, _, args, code := c.parseEditArgs(fs, argv, []string{"all", "regex"}, []string{"old", "new"})
	if code != 0 {
		return code
	}
	if len(args) != 1 {
		return c.failUsage("replace 需要一个相对路径")
	}
	if strings.TrimSpace(*oldText) == "" {
		return c.failUsage("replace 需要 --old")
	}

	return c.replaceCore(args[0], *oldText, *newText, *all, *regex, apply, "replace")
}

// replaceCore is shared by `replace` and `replace-text`; replace-text forces
// regex semantics and previews line-level hunks.
func (c *cli) replaceCore(relArg, oldText, newText string, all, regex, apply bool, cmdName string) int {
	res, code := c.scan()
	if code != 0 {
		return code
	}
	f, code := c.findDoc(res, relArg)
	if code != 0 {
		return code
	}
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return c.failBusiness("读取 %q 失败: %v", f.Rel, err)
	}
	src := string(data)

	var next string
	var count int
	if regex {
		re, err := regexp.Compile(oldText)
		if err != nil {
			return c.failUsage("正则表达式无效: %v", err)
		}
		if !re.MatchString(src) {
			return c.failBusiness("文档中未匹配到正则: %s", oldText)
		}
		if all {
			next = re.ReplaceAllString(src, newText)
			count = len(re.FindAllString(src, -1))
		} else {
			loc := re.FindStringIndex(src)
			next = src[:loc[0]] + newText + src[loc[1]:]
			count = 1
		}
	} else {
		if !strings.Contains(src, oldText) {
			return c.failBusiness("文档中未找到旧文本: %s", truncateRunesCLI(oldText, 40))
		}
		if all {
			next = strings.ReplaceAll(src, oldText, newText)
			count = strings.Count(src, oldText)
		} else {
			next = strings.Replace(src, oldText, newText, 1)
			count = 1
		}
	}
	if next == src {
		if !c.json {
			fmt.Fprintln(c.stdout, "无变更。")
		}
		c.emit(map[string]any{"rel": f.Rel, "changed": false, "replacements": 0})
		return exitOK
	}
	hunks := lineHunks(src, next)
	summary := fmt.Sprintf("%s: 替换 %d 处", cmdName, count)
	return c.commit(*f, data, []byte(next), summary, hunks, apply)
}

// ---- delete block ----

func (c *cli) cmdDelete(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.delete"))
		return exitOK
	}
	fs := newFlagSet("delete", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.delete")) })
	block := fs.Int("block", -1, "要删除的块序号（从 0 开始）")
	apply, _, args, code := c.parseEditArgs(fs, argv, nil, []string{"block"})
	if code != 0 {
		return code
	}
	if len(args) != 1 {
		return c.failUsage("delete 需要一个相对路径")
	}
	if *block < 0 {
		return c.failUsage("delete 需要 --block <序号>")
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	f, code := c.findDoc(res, args[0])
	if code != 0 {
		return code
	}
	bd, code := c.loadBlockDoc(*f)
	if code != 0 {
		return code
	}
	if *block >= len(bd.blocks) {
		return c.failBusiness("块序号超出范围: %d（共 %d 块）", *block, len(bd.blocks))
	}
	removed := bd.blocks[*block]
	bd.blocks = append(bd.blocks[:*block], bd.blocks[*block+1:]...)
	next := bd.assemble()
	hunks := []hunk{{Line: removed.Line, Old: removed.Text}}
	return c.commit(*f, []byte(bd.src), []byte(next), fmt.Sprintf("删除块 #%d（%s）", *block, removed.Type), hunks, apply)
}

// ---- move block ----

func (c *cli) cmdMove(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.move"))
		return exitOK
	}
	fs := newFlagSet("move", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.move")) })
	block := fs.Int("block", -1, "要移动的块序号（从 0 开始）")
	to := fs.Int("to", -1, "目标块序号（从 0 开始）")
	apply, _, args, code := c.parseEditArgs(fs, argv, nil, []string{"block", "to"})
	if code != 0 {
		return code
	}
	if len(args) != 1 {
		return c.failUsage("move 需要一个相对路径")
	}
	if *block < 0 || *to < 0 {
		return c.failUsage("move 需要 --block 和 --to")
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	f, code := c.findDoc(res, args[0])
	if code != 0 {
		return code
	}
	bd, code := c.loadBlockDoc(*f)
	if code != 0 {
		return code
	}
	if *block >= len(bd.blocks) || *to >= len(bd.blocks) {
		return c.failBusiness("块序号超出范围（共 %d 块）", len(bd.blocks))
	}
	if *block == *to {
		return c.failBusiness("源块与目标块相同: #%d", *block)
	}
	moving := bd.blocks[*block]
	bd.blocks = append(bd.blocks[:*block], bd.blocks[*block+1:]...)
	dest := *to
	if dest > *block {
		dest--
	}
	bd.blocks = append(bd.blocks, cliBlock{})
	copy(bd.blocks[dest+1:], bd.blocks[dest:])
	bd.blocks[dest] = moving
	numberBlocks(bd.blocks)
	next := bd.assemble()
	hunks := []hunk{{Line: dest + 1, Old: "块 #" + itoa(*block), New: moving.Text}}
	return c.commit(*f, []byte(bd.src), []byte(next), fmt.Sprintf("块 #%d 移动到 #%d", *block, dest), hunks, apply)
}

// ---- set front matter property ----

func (c *cli) cmdSet(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.set"))
		return exitOK
	}
	fs := newFlagSet("set", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.set")) })
	prop := fs.String("prop", "", "属性 key=value（空值删除该键）")
	apply, _, args, code := c.parseEditArgs(fs, argv, nil, []string{"prop"})
	if code != 0 {
		return code
	}
	if len(args) != 1 {
		return c.failUsage("set 需要一个相对路径")
	}
	if *prop == "" {
		return c.failUsage("set 需要 --prop key=value")
	}

	key, value, ok := strings.Cut(*prop, "=")
	key = strings.TrimSpace(key)
	if !ok || key == "" {
		return c.failUsage("--prop 须为 key=value: %s", *prop)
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
	var next string
	switch strings.ToLower(key) {
	case "tags":
		next = props.SetTags(src, splitCSV(value))
	case "aliases":
		next = props.SetAliases(src, splitCSV(value))
	default:
		next = props.SetScalar(src, key, strings.TrimSpace(value))
	}
	if next == src {
		if !c.json {
			fmt.Fprintln(c.stdout, "无变更。")
		}
		c.emit(map[string]any{"rel": f.Rel, "changed": false, "key": key})
		return exitOK
	}
	hunks := lineHunks(src, next)
	return c.commit(*f, data, []byte(next), fmt.Sprintf("设置属性 %s = %q", key, value), hunks, apply)
}

// ---- rename title (never the file name) ----

var xmlTitleRe = regexp.MustCompile(`(?s)<title>(.*?)</title>`)

func (c *cli) cmdRename(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.rename"))
		return exitOK
	}
	fs := newFlagSet("rename", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.rename")) })
	title := fs.String("title", "", "新标题（修改标题行，不修改文件名）")
	apply, _, args, code := c.parseEditArgs(fs, argv, nil, []string{"title"})
	if code != 0 {
		return code
	}
	if len(args) != 1 {
		return c.failUsage("rename 需要一个相对路径")
	}
	if strings.TrimSpace(*title) == "" {
		return c.failUsage("rename 需要 --title")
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
	next := ""
	switch f.Kind {
	case library.Markdown:
		next = renameMarkdownTitle(src, strings.TrimSpace(*title))
	case library.DocxXML:
		if xmlTitleRe.MatchString(src) {
			next = xmlTitleRe.ReplaceAllString(src, "<title>"+escapeXMLText(*title)+"</title>")
		} else {
			next = "<title>" + escapeXMLText(*title) + "</title>\n" + src
		}
	default:
		return c.failBusiness("rename 不支持类型: %s", f.Kind.String())
	}
	hunks := lineHunks(src, next)
	return c.commit(*f, data, []byte(next), "修改标题为: "+strings.TrimSpace(*title), hunks, apply)
}

func renameMarkdownTitle(src, title string) string {
	if p := props.Parse(src); p.Title != "" {
		return props.SetScalar(src, "title", title)
	}
	lines := strings.Split(src, "\n")
	for i, l := range lines {
		if m := headingRe.FindStringSubmatch(l); m != nil {
			lines[i] = "# " + title
			return strings.Join(lines, "\n")
		}
	}
	if strings.HasPrefix(src, "---\n") {
		return props.SetScalar(src, "title", title)
	}
	return "# " + title + "\n\n" + strings.TrimLeft(src, "\n")
}

func escapeXMLText(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

// ---- duplicate ----

func (c *cli) cmdDuplicate(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.duplicate"))
		return exitOK
	}
	fs := newFlagSet("duplicate", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.duplicate")) })
	to := fs.String("to", "", "目标相对路径（默认同目录 <原名>-copy<n>）")
	apply, _, args, code := c.parseEditArgs(fs, argv, nil, []string{"to"})
	if code != 0 {
		return code
	}
	if len(args) != 1 {
		return c.failUsage("duplicate 需要一个相对路径")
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

	destRel := cleanRel(*to)
	if destRel == "" {
		destRel = uniqueCopyRel(res, f.Rel)
	} else {
		destRel, code = c.safeRelArg(destRel)
		if code != 0 {
			return code
		}
		if filepath.Ext(destRel) == "" {
			destRel += filepath.Ext(f.Rel)
		}
	}
	if destRel == f.Rel {
		return c.failBusiness("目标与来源相同: %s", destRel)
	}
	destAbs := c.joinRel(destRel)
	if _, err := os.Lstat(destAbs); err == nil {
		return c.failBusiness("目标已存在，不覆盖: %s", destRel)
	}

	payload := map[string]any{"from": f.Rel, "to": destRel, "bytes": len(data)}
	if !apply {
		payload["dry_run"] = true
		if !c.json {
			fmt.Fprintf(c.stdout, "计划: 复制 %s → %s（%d 字节，未写入）\n", f.Rel, destRel, len(data))
		}
		c.emit(payload)
		return exitOK
	}
	if err := os.MkdirAll(filepath.Dir(destAbs), 0o755); err != nil {
		return c.failBusiness("创建目录失败: %v", err)
	}
	if err := safety.WriteFileAtomic(destAbs, data); err != nil {
		return c.failBusiness("写入副本失败: %v", err)
	}
	payload["applied"] = true
	c.emit(payload)
	if !c.json {
		fmt.Fprintf(c.stdout, "已复制: %s → %s\n", f.Rel, destRel)
	}
	return exitOK
}

func uniqueCopyRel(res library.Result, rel string) string {
	dir := filepath.Dir(rel)
	base := strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
	ext := filepath.Ext(rel)
	for i := 1; ; i++ {
		candidate := base + "-copy"
		if i > 1 {
			candidate += itoa(i)
		}
		candidate += ext
		if dir != "." && dir != "" {
			candidate = dir + "/" + candidate
		}
		if findFile(res, candidate) == nil {
			return candidate
		}
	}
}

// ---- pin / unpin ----

func (c *cli) cmdPin(argv []string) int   { return c.setPin(argv, true) }
func (c *cli) cmdUnpin(argv []string) int { return c.setPin(argv, false) }

func (c *cli) setPin(argv []string, pin bool) int {
	helpKey := "cli.help.unpin"
	if pin {
		helpKey = "cli.help.pin"
	}
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText(helpKey))
		return exitOK
	}
	fs := newFlagSet("pin", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText(helpKey)) })
	apply, _, args, code := c.parseEditArgs(fs, argv, nil, nil)
	if code != 0 {
		return code
	}
	if len(args) != 1 {
		return c.failUsage("pin/unpin 需要一个相对路径")
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	f, code := c.findDoc(res, args[0])
	if code != 0 {
		return code
	}
	state := pins.Load(c.root)
	changed := false
	if pin {
		if !state.Has(f.Rel) {
			state.Pins = append(state.Pins, pins.Entry{Rel: f.Rel, At: time.Now().UnixNano()})
			changed = true
		}
	} else {
		kept := state.Pins[:0]
		for _, e := range state.Pins {
			if e.Rel != f.Rel {
				kept = append(kept, e)
			} else {
				changed = true
			}
		}
		state.Pins = kept
	}

	payload := map[string]any{"rel": f.Rel, "pinned": pin, "changed": changed}
	if !apply {
		payload["dry_run"] = true
		if !c.json {
			verb := "置顶"
			if !pin {
				verb = "取消置顶"
			}
			fmt.Fprintf(c.stdout, "计划: %s %s（未写入；加 --apply 执行）\n", verb, f.Rel)
		}
		c.emit(payload)
		return exitOK
	}
	if err := pins.Save(c.root, state); err != nil {
		return c.failBusiness("保存置顶状态失败: %v", err)
	}
	payload["applied"] = true
	c.emit(payload)
	if !c.json {
		fmt.Fprintf(c.stdout, "已%s: %s\n", map[bool]string{true: "置顶", false: "取消置顶"}[pin], f.Rel)
	}
	return exitOK
}

// ---- mkdir ----

func (c *cli) cmdMkdir(argv []string) int {
	if helpWanted(argv) {
		fmt.Fprint(c.stdout, c.helpText("cli.help.mkdir"))
		return exitOK
	}
	fs := newFlagSet("mkdir", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.mkdir")) })
	apply, _, args, code := c.parseEditArgs(fs, argv, nil, nil)
	if code != 0 {
		return code
	}
	if len(args) != 1 {
		return c.failUsage("mkdir 需要一个目录相对路径")
	}
	rel, code := c.safeRelArg(args[0])
	if code != 0 {
		return code
	}
	abs := c.joinRel(rel)
	payload := map[string]any{"dir": rel}
	if !apply {
		payload["dry_run"] = true
		if !c.json {
			fmt.Fprintf(c.stdout, "计划: 创建目录 %s（未写入；加 --apply 执行）\n", rel)
		}
		c.emit(payload)
		return exitOK
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return c.failBusiness("创建目录失败: %v", err)
	}
	payload["applied"] = true
	c.emit(payload)
	if !c.json {
		fmt.Fprintf(c.stdout, "已创建目录: %s\n", rel)
	}
	return exitOK
}

func splitCSV(s string) []string {
	var out []string
	for _, item := range strings.Split(s, ",") {
		if t := strings.TrimSpace(item); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func lineHunks(old, next string) []hunk {
	o := strings.Split(old, "\n")
	nw := strings.Split(next, "\n")
	if len(o) != len(nw) {
		return []hunk{{Old: truncateRunesCLI(old, 400), New: truncateRunesCLI(next, 400)}}
	}
	var hunks []hunk
	for i := range o {
		if o[i] != nw[i] {
			hunks = append(hunks, hunk{Line: i + 1, Old: o[i], New: nw[i]})
		}
	}
	return hunks
}

func blockTypeOf(text string) string {
	first := firstLine(text)
	switch {
	case headingRe.MatchString(first):
		if m := headingRe.FindStringSubmatch(first); m != nil {
			return headingType(len(m[1]))
		}
	case listRe.MatchString(first):
		return "list"
	case quoteRe.MatchString(first):
		return "quote"
	case fenceRe.MatchString(first):
		return "code"
	}
	return "paragraph"
}

func firstLine(s string) string {
	if i := strings.Index(s, "\n"); i >= 0 {
		return s[:i]
	}
	return s
}
