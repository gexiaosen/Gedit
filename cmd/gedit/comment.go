package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/comment"
	"github.com/gexiaosen/gedit/internal/docxml"
	"github.com/gexiaosen/gedit/internal/library"
	"github.com/gexiaosen/gedit/internal/prefs"
	"github.com/gexiaosen/gedit/internal/safety"
)

// ---- comment: review threads from the command line ----
//
// The CLI reads and writes the exact same threads as the GUI: DocxXML keeps
// threads in the page's <comments> block, Markdown keeps them in the
// .gedit/comments sidecar JSON. No separate storage is introduced here.
//
//	gedit comment list <文档> [--state open|resolved|all] [--json]
//	gedit comment add <文档> --body "文本" [--author 名字] [--quote "原文"] [--block N]
//	gedit comment reply <文档> <评论id> --body "文本" [--author 名字]
//	gedit comment resolve <文档> <评论id>
//	gedit comment reopen <文档> <评论id>
//	gedit comment delete <文档> <评论id> [--yes]
//	gedit comment react <文档> <评论id> <emoji>

// cliReply is one thread message in the JSON output.
type cliReply struct {
	ID        string             `json:"id"`
	Author    string             `json:"author"`
	At        int64              `json:"at"`
	Text      string             `json:"text"`
	Reactions []comment.Reaction `json:"reactions,omitempty"`
}

// cliThread is one thread in the JSON output. Replies counts the discussion
// replies after the root message; RepliesList carries them for --json.
type cliThread struct {
	ID          string             `json:"id"`
	State       string             `json:"state"`
	Whole       bool               `json:"whole"`
	Orphaned    bool               `json:"orphaned"`
	Quote       string             `json:"quote,omitempty"`
	Anchor      *comment.Anchor    `json:"anchor,omitempty"`
	SolvedBy    string             `json:"solved_by,omitempty"`
	SolvedAt    int64              `json:"solved_at,omitempty"`
	CreatedAt   int64              `json:"created_at"`
	Author      string             `json:"author,omitempty"`
	ReplyCount  int                `json:"reply_count"`
	Reactions   []comment.Reaction `json:"reactions,omitempty"`
	RepliesList []cliReply         `json:"replies,omitempty"`
}

// commentDoc binds the scanned document to the threads loaded from its
// storage backend, plus the plain-text blocks the anchor resolver matches.
type commentDoc struct {
	f       library.File
	threads []*comment.Thread
	blocks  []comment.Block
}

func (c *cli) cmdComment(argv []string) int {
	if helpWanted(argv) || len(argv) == 0 {
		fmt.Fprint(c.stdout, c.helpText("cli.help.comment"))
		if len(argv) == 0 {
			return c.failUsage("comment 需要子命令: list / add / reply / resolve / reopen / delete / react")
		}
		return exitOK
	}
	sub, rest := argv[0], argv[1:]
	switch sub {
	case "list":
		return c.commentList(rest)
	case "add":
		return c.commentAdd(rest)
	case "reply":
		return c.commentReply(rest)
	case "resolve":
		return c.commentSetSolved(rest, true)
	case "reopen":
		return c.commentSetSolved(rest, false)
	case "delete":
		return c.commentDelete(rest)
	case "react":
		return c.commentReact(rest)
	case "edit":
		return c.commentEdit(rest)
	case "export":
		return c.commentExport(rest)
	case "import":
		return c.commentImport(rest)
	default:
		return c.failUsage("未知 comment 子命令: %s", sub)
	}
}

// openCommentDoc scans the library, resolves the document and loads its
// threads through the same backend helpers the GUI uses.
func (c *cli) openCommentDoc(res library.Result, relArg string) (*commentDoc, int) {
	f, code := c.findDoc(res, relArg)
	if code != 0 {
		return nil, code
	}
	var threads []*comment.Thread
	switch f.Kind {
	case library.Markdown:
		threads = comment.LoadSidecar(c.root, f.Rel)
	case library.DocxXML:
		b, err := os.ReadFile(f.Path)
		if err != nil {
			return nil, c.failBusiness("读取 %q 失败: %v", f.Rel, err)
		}
		threads, err = comment.ParseThreads(string(b))
		if err != nil {
			return nil, c.failBusiness("%s", c.t("cli.comment.parseFailed", map[string]any{"Err": err.Error()}))
		}
	default:
		return nil, c.failBusiness("%s", c.t("cli.comment.unsupported", map[string]any{"Rel": f.Rel}))
	}
	return &commentDoc{f: *f, threads: threads, blocks: c.commentBlocks(*f)}, exitOK
}

// commentBlocks lists the plain-text blocks the anchor resolver matches:
// Markdown source lines without front matter, DocxXML plain-text lines. The
// tag mirrors the GUI lineBlocks helper; the resolver only matches text.
func (c *cli) commentBlocks(f library.File) []comment.Block {
	b, err := os.ReadFile(f.Path)
	if err != nil {
		return nil
	}
	var src string
	switch f.Kind {
	case library.Markdown:
		src = stripFrontMatter(string(b))
	case library.DocxXML:
		src = docxml.PlainText(string(b))
	default:
		return nil
	}
	lines := strings.Split(src, "\n")
	out := make([]comment.Block, len(lines))
	for i, l := range lines {
		out[i] = comment.Block{Tag: "line", Text: l}
	}
	return out
}

// save persists threads through the GUI write path: sidecar JSON for
// Markdown, <comments> injection plus snapshot and atomic write for XML.
func (d *commentDoc) save(c *cli) int {
	switch d.f.Kind {
	case library.Markdown:
		if err := comment.SaveSidecar(c.root, d.f.Rel, d.threads); err != nil {
			return c.failBusiness("保存评论失败: %v", err)
		}
	case library.DocxXML:
		old, err := os.ReadFile(d.f.Path)
		if err != nil {
			return c.failBusiness("读取 %q 失败: %v", d.f.Rel, err)
		}
		next, err := comment.InjectXML(string(old), d.threads)
		if err != nil {
			return c.failBusiness("写回评论失败: %v", err)
		}
		store := safety.Store{Root: c.root}
		if _, err := store.SnapshotPolicy(d.f.Rel, old, c.snapshotPolicy()); err != nil {
			return c.failBusiness("保存快照失败: %v", err)
		}
		if err := safety.WriteFileAtomic(d.f.Path, []byte(next)); err != nil {
			return c.failBusiness("写入文档失败: %v", err)
		}
	}
	return exitOK
}

func (d *commentDoc) find(id string) (*comment.Thread, int) {
	for i, t := range d.threads {
		if t != nil && t.ID == id {
			return t, i
		}
	}
	return nil, -1
}

// resolveThread refreshes the anchor (Hit / Relocated / Orphan) against the
// current blocks, exactly like the GUI's refreshResolved, before persisting.
func (d *commentDoc) resolveThread(th *comment.Thread) {
	if th.Whole {
		return
	}
	res := th.Resolve(d.blocks)
	th.ApplyResolved(d.blocks, res)
}

func (c *cli) commentAuthor(flag string) string {
	if a := strings.TrimSpace(flag); a != "" {
		return a
	}
	return prefs.Load(c.root).AuthorName()
}

func threadState(t *comment.Thread) string {
	if t.Solved {
		return "resolved"
	}
	return "open"
}

func threadRow(t *comment.Thread) cliThread {
	row := cliThread{
		ID:        t.ID,
		State:     threadState(t),
		Whole:     t.Whole,
		Orphaned:  t.Orphaned,
		Quote:     t.Quote,
		Anchor:    t.Anchor,
		SolvedBy:  t.SolvedBy,
		SolvedAt:  t.SolvedAt,
		Reactions: t.Reactions,
	}
	if first := t.FirstReply(); first != nil {
		row.CreatedAt = first.At
		row.Author = first.Author
	}
	if n := len(t.Replies); n > 1 {
		row.ReplyCount = n - 1
	}
	for _, r := range t.Replies {
		row.RepliesList = append(row.RepliesList, cliReply{
			ID: r.ID, Author: r.Author, At: r.At, Text: r.Text, Reactions: r.Reactions,
		})
	}
	return row
}

func sliceRunesCLI(s string, lo, hi int) string {
	r := []rune(s)
	if lo < 0 {
		lo = 0
	}
	if hi > len(r) {
		hi = len(r)
	}
	if lo >= hi {
		return ""
	}
	return string(r[lo:hi])
}

func truncateRunesCLI(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}

func (c *cli) commentList(argv []string) int {
	fs := newFlagSet("comment list", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.comment")) })
	state := fs.String("state", "open", "筛选: open / resolved / all")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"state"})); err != nil {
		return c.failUsage("解析 comment list 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("comment list 需要一个文档路径")
	}
	if *state != "open" && *state != "resolved" && *state != "all" {
		return c.failUsage("%s", c.t("cli.comment.badState", nil))
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	doc, code := c.openCommentDoc(res, args[0])
	if code != 0 {
		return code
	}

	rows := []cliThread{}
	for _, t := range doc.threads {
		if t == nil || len(t.Replies) == 0 {
			continue
		}
		if *state == "open" && t.Solved {
			continue
		}
		if *state == "resolved" && !t.Solved {
			continue
		}
		rows = append(rows, threadRow(t))
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if (rows[i].State != "open") != (rows[j].State != "open") {
			return rows[i].State == "open"
		}
		return rows[i].CreatedAt < rows[j].CreatedAt
	})

	for _, r := range rows {
		if !c.json {
			root := ""
			if n := len(r.RepliesList); n > 0 {
				root = r.RepliesList[0].Text
			}
			line := fmt.Sprintf("[%s] #%s %s: %s", r.State, r.ID, r.Author, truncateRunesCLI(root, 40))
			if r.ReplyCount > 0 {
				line += fmt.Sprintf("（%d 条回复）", r.ReplyCount)
			}
			if r.Orphaned {
				line += " · " + c.t("cm.originalModified", nil)
			}
			fmt.Fprintln(c.stdout, line)
		}
	}
	payload := map[string]any{"rel": doc.f.Rel, "kind": doc.f.Kind.String(), "state": *state, "threads": rows}
	c.emit(payload)
	return exitOK
}

func (c *cli) commentAdd(argv []string) int {
	fs := newFlagSet("comment add", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.comment")) })
	body := fs.String("body", "", "评论正文")
	author := fs.String("author", "", "评论作者（默认取偏好或 USER）")
	quote := fs.String("quote", "", "引用的原文")
	block := fs.Int("block", -1, "直接给定块索引（从 0 开始）")
	startBlock := fs.Int("start-block", -1, "范围评论：起始块索引（从 0 开始）")
	startOffset := fs.Int("start-offset", -1, "范围评论：起始块内 rune 偏移")
	endBlock := fs.Int("end-block", -1, "范围评论：结束块索引（从 0 开始）")
	endOffset := fs.Int("end-offset", -1, "范围评论：结束块内 rune 偏移")
	if err := fs.Parse(reorderArgs(argv, nil, []string{
		"body", "author", "quote", "block",
		"start-block", "start-offset", "end-block", "end-offset",
	})); err != nil {
		return c.failUsage("解析 comment add 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("comment add 需要一个文档路径")
	}
	text := strings.TrimSpace(*body)
	if text == "" {
		return c.failBusiness("%s", c.t("cli.comment.bodyRequired", nil))
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	doc, code := c.openCommentDoc(res, args[0])
	if code != 0 {
		return code
	}

	quoteText := strings.TrimSpace(*quote)
	th := &comment.Thread{Quote: quoteText}
	ids := comment.ReplyIDs(doc.threads)

	rangeGiven := *startBlock >= 0 || *startOffset >= 0 || *endBlock >= 0 || *endOffset >= 0
	switch {
	case rangeGiven:
		if *block >= 0 {
			return c.failUsage("范围评论参数不能与 --block 同时使用")
		}
		if *startBlock < 0 || *startOffset < 0 || *endBlock < 0 || *endOffset < 0 {
			return c.failUsage("范围评论需要完整的 --start-block --start-offset --end-block --end-offset")
		}
		if *startBlock >= len(doc.blocks) || *endBlock >= len(doc.blocks) || *startBlock < 0 || *endBlock < 0 {
			return c.failBusiness("块索引超出范围: %d / %d（共 %d 块）", *startBlock, *endBlock, len(doc.blocks))
		}
		startText := doc.blocks[*startBlock].Text
		endText := doc.blocks[*endBlock].Text
		startRunes, endRunes := len([]rune(startText)), len([]rune(endText))
		if *startOffset < 0 || *startOffset > startRunes || *endOffset < 0 || *endOffset > endRunes {
			return c.failBusiness("偏移超出块文本范围: 起始 %d/%d，结束 %d/%d", *startOffset, startRunes, *endOffset, endRunes)
		}
		if *startBlock == *endBlock && *startOffset > *endOffset {
			return c.failBusiness("结束偏移不能小于起始偏移")
		}
		var quoteSpan string
		if *startBlock == *endBlock {
			quoteSpan = sliceRunesCLI(startText, *startOffset, *endOffset)
		} else {
			quoteSpan = strings.TrimSpace(sliceRunesCLI(startText, *startOffset, startRunes) + sliceRunesCLI(endText, 0, *endOffset))
		}
		th.Anchor = &comment.Anchor{
			BlockIndex:  *startBlock,
			BlockTag:    doc.blocks[*startBlock].Tag,
			RangeStart:  *startOffset,
			RangeEnd:    *endOffset,
			Quote:       quoteSpan,
			QuoteHash:   comment.HashQuote(quoteSpan),
			StartBlock:  *startBlock,
			EndBlock:    *endBlock,
			StartOffset: *startOffset,
			EndOffset:   *endOffset,
		}
		th.Quote = quoteSpan
	case *block >= 0:
		if *block >= len(doc.blocks) {
			return c.failBusiness("%s", c.t("cli.comment.blockOOR", map[string]any{
				"Block": *block, "Count": len(doc.blocks),
			}))
		}
		b := doc.blocks[*block]
		blockQuote := quoteText
		if blockQuote == "" {
			blockQuote = strings.TrimSpace(b.Text)
		}
		th.Anchor = &comment.Anchor{
			BlockIndex: *block,
			BlockTag:   b.Tag,
			RangeStart: 0,
			RangeEnd:   len([]rune(b.Text)),
			Quote:      blockQuote,
			QuoteHash:  comment.HashQuote(blockQuote),
		}
		th.Quote = blockQuote
	case quoteText != "":
		// Quote-only anchor: the resolver relocates it to a block/range, or
		// flags the thread orphaned when the quote disappeared.
		th.Anchor = nil
	default:
		th.Whole = true
	}

	doc.resolveThread(th)
	th.Replies = []comment.Reply{{
		ID:     comment.NewID("r", ids),
		Author: c.commentAuthor(*author),
		At:     time.Now().Unix(),
		Text:   text,
	}}
	th.ID = comment.NewID("c", ids)
	doc.threads = append(doc.threads, th)

	if code := doc.save(c); code != 0 {
		return code
	}
	row := threadRow(th)
	if !c.json {
		fmt.Fprintf(c.stdout, "%s #%s\n", c.t("cli.comment.added", nil), th.ID)
	}
	c.emit(map[string]any{"rel": doc.f.Rel, "thread": row})
	return exitOK
}

func (c *cli) commentReply(argv []string) int {
	fs := newFlagSet("comment reply", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.comment")) })
	body := fs.String("body", "", "回复正文")
	author := fs.String("author", "", "回复作者（默认取偏好或 USER）")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"body", "author"})); err != nil {
		return c.failUsage("解析 comment reply 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 2 {
		return c.failUsage("comment reply 需要文档路径和评论 id")
	}
	text := strings.TrimSpace(*body)
	if text == "" {
		return c.failBusiness("%s", c.t("cli.comment.bodyRequired", nil))
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	doc, code := c.openCommentDoc(res, args[0])
	if code != 0 {
		return code
	}
	th, _ := doc.find(args[1])
	if th == nil {
		return c.failBusiness("%s", c.t("cli.comment.notFound", map[string]any{"ID": args[1]}))
	}

	ids := comment.ReplyIDs(doc.threads)
	th.Replies = append(th.Replies, comment.Reply{
		ID:     comment.NewID("r", ids),
		Author: c.commentAuthor(*author),
		At:     time.Now().Unix(),
		Text:   text,
	})
	if code := doc.save(c); code != 0 {
		return code
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "%s #%s\n", c.t("cli.comment.replied", nil), th.ID)
	}
	c.emit(map[string]any{"rel": doc.f.Rel, "thread": threadRow(th)})
	return exitOK
}

func (c *cli) commentSetSolved(argv []string, solved bool) int {
	fs := newFlagSet("comment resolve", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.comment")) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 comment 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 2 {
		return c.failUsage("命令需要文档路径和评论 id")
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	doc, code := c.openCommentDoc(res, args[0])
	if code != 0 {
		return code
	}
	th, _ := doc.find(args[1])
	if th == nil {
		return c.failBusiness("%s", c.t("cli.comment.notFound", map[string]any{"ID": args[1]}))
	}

	who := prefs.Load(c.root).AuthorName()
	if solved {
		th.Solved = true
		th.SolvedBy = who
		th.SolvedAt = time.Now().Unix()
	} else {
		th.Solved = false
		th.SolvedBy = ""
		th.SolvedAt = 0
	}
	if code := doc.save(c); code != 0 {
		return code
	}
	key := "cli.comment.resolved"
	if !solved {
		key = "cli.comment.reopened"
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "%s #%s\n", c.t(key, nil), th.ID)
	}
	c.emit(map[string]any{"rel": doc.f.Rel, "thread": threadRow(th)})
	return exitOK
}

func (c *cli) commentDelete(argv []string) int {
	fs := newFlagSet("comment delete", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.comment")) })
	yes := fs.Bool("yes", false, "确认删除（不加则只预览并以退出码 1 结束）")
	if err := fs.Parse(reorderArgs(argv, []string{"yes"}, nil)); err != nil {
		return c.failUsage("解析 comment delete 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 2 {
		return c.failUsage("comment delete 需要文档路径和评论 id")
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	doc, code := c.openCommentDoc(res, args[0])
	if code != 0 {
		return code
	}
	th, idx := doc.find(args[1])
	if th == nil {
		return c.failBusiness("%s", c.t("cli.comment.notFound", map[string]any{"ID": args[1]}))
	}

	replies := len(th.Replies) - 1
	if replies < 0 {
		replies = 0
	}
	preview := ""
	if first := th.FirstReply(); first != nil {
		preview = truncateRunesCLI(first.Text, 40)
	}
	if !*yes {
		msg := c.t("cli.comment.willDelete", map[string]any{
			"ID": th.ID, "Replies": replies, "Text": preview,
		})
		if c.json {
			_ = json.NewEncoder(c.stderr).Encode(map[string]any{
				"would_delete": true, "id": th.ID, "replies": replies, "text": preview,
			})
		} else {
			fmt.Fprintln(c.stderr, msg)
		}
		return exitBusiness
	}

	doc.threads = append(doc.threads[:idx], doc.threads[idx+1:]...)
	if code := doc.save(c); code != 0 {
		return code
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "%s #%s\n", c.t("cli.comment.deleted", nil), th.ID)
	}
	c.emit(map[string]any{"rel": doc.f.Rel, "deleted": th.ID, "replies": replies})
	return exitOK
}

func (c *cli) commentReact(argv []string) int {
	fs := newFlagSet("comment react", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.comment")) })
	if err := fs.Parse(argv); err != nil {
		return c.failUsage("解析 comment react 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 3 {
		return c.failUsage("comment react 需要文档路径、评论 id 和表情")
	}
	emoji := strings.TrimSpace(args[2])
	allowed := false
	for _, e := range comment.AllowedReactions {
		if e == emoji {
			allowed = true
			break
		}
	}
	if !allowed {
		return c.failBusiness("%s", c.t("cli.comment.badEmoji", map[string]any{
			"Emoji": emoji, "List": strings.Join(comment.AllowedReactions, " "),
		}))
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	doc, code := c.openCommentDoc(res, args[0])
	if code != 0 {
		return code
	}
	th, _ := doc.find(args[1])
	if th == nil {
		return c.failBusiness("%s", c.t("cli.comment.notFound", map[string]any{"ID": args[1]}))
	}

	who := prefs.Load(c.root).AuthorName()
	before := reactionSet(th.Reactions, who)
	th.Reactions = comment.ToggleReaction(th.Reactions, emoji, who)
	after := reactionSet(th.Reactions, who)
	added := !before[emoji] && after[emoji]
	if code := doc.save(c); code != 0 {
		return code
	}
	action := c.t("cli.comment.reactAdded", nil)
	if !added {
		action = c.t("cli.comment.reactRemoved", nil)
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "%s: %s #%s\n", action, emoji, th.ID)
	}
	c.emit(map[string]any{
		"rel": doc.f.Rel, "id": th.ID, "emoji": emoji, "active": added,
		"reactions": th.Reactions,
	})
	return exitOK
}

func reactionSet(list []comment.Reaction, who string) map[string]bool {
	out := map[string]bool{}
	for _, rx := range list {
		if rx.Who == who {
			out[rx.Emoji] = true
		}
	}
	return out
}
