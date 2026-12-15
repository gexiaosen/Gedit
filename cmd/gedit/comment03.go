package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/comment"
)

// ---- comment edit / export / import (X04) ----

func (c *cli) commentEdit(argv []string) int {
	fs := newFlagSet("comment edit", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.comment")) })
	replyID := fs.String("reply", "", "要编辑的回复 id（省略则编辑评论首条）")
	body := fs.String("body", "", "新正文")
	author := fs.String("author", "", "操作作者（默认取偏好或 USER），用于核对是否本人回复")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"reply", "body", "author"})); err != nil {
		return c.failUsage("解析 comment edit 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 2 {
		return c.failUsage("comment edit 需要文档路径和评论 id")
	}
	text := strings.TrimSpace(*body)
	if text == "" {
		return c.failBusiness("评论新正文不能为空（--body）")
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

	actor := c.commentAuthor(*author)
	target := -1
	for i := range th.Replies {
		if *replyID == "" || th.Replies[i].ID == *replyID {
			target = i
			break
		}
	}
	if target < 0 {
		return c.failBusiness("回复未找到: %s", *replyID)
	}
	reply := &th.Replies[target]
	if reply.Author != "" && actor != "" && reply.Author != actor {
		return c.failBusiness("只能编辑自己的回复：该回复作者为 %q", reply.Author)
	}

	reply.Text = text
	reply.Edited = time.Now().Unix()
	if code := doc.save(c); code != 0 {
		return code
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "已编辑评论 #%s\n", th.ID)
	}
	c.emit(map[string]any{"rel": doc.f.Rel, "thread": threadRow(th), "reply": reply.ID})
	return exitOK
}

func (c *cli) commentExport(argv []string) int {
	fs := newFlagSet("comment export", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.comment")) })
	out := fs.String("out", "", "导出 JSON 目标文件")
	if err := fs.Parse(reorderArgs(argv, nil, []string{"out"})); err != nil {
		return c.failUsage("解析 comment export 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("comment export 需要一个文档路径")
	}
	if *out == "" {
		return c.failUsage("comment export 需要 --out <文件>")
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	doc, code := c.openCommentDoc(res, args[0])
	if code != 0 {
		return code
	}
	payload := map[string]any{"rel": doc.f.Rel, "threads": doc.threads}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return c.failBusiness("序列化评论失败: %v", err)
	}
	if err := os.WriteFile(*out, append(data, '\n'), 0o644); err != nil {
		return c.failBusiness("写入导出文件失败: %v", err)
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "已导出 %d 条评论到 %s\n", len(doc.threads), *out)
	}
	c.emit(map[string]any{"rel": doc.f.Rel, "threads": len(doc.threads), "out": *out})
	return exitOK
}

func (c *cli) commentImport(argv []string) int {
	fs := newFlagSet("comment import", c.stdout, c.stderr, func(w io.Writer) { fmt.Fprint(w, c.helpText("cli.help.comment")) })
	in := fs.String("in", "", "导入 JSON 文件（comment export 产物）")
	apply := fs.Bool("apply", false, "替换文档评论（默认只预览）")
	if err := fs.Parse(reorderArgs(argv, []string{"apply"}, []string{"in"})); err != nil {
		return c.failUsage("解析 comment import 参数: %v", err)
	}
	args := fs.Args()
	if len(args) != 1 {
		return c.failUsage("comment import 需要一个文档路径")
	}
	if *in == "" {
		return c.failUsage("comment import 需要 --in <文件>")
	}

	data, err := os.ReadFile(*in)
	if err != nil {
		return c.failBusiness("读取导入文件失败: %v", err)
	}
	var payload struct {
		Threads []*comment.Thread `json:"threads"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return c.failBusiness("导入 JSON 解析失败: %v", err)
	}
	for _, t := range payload.Threads {
		if t == nil || len(t.Replies) == 0 {
			return c.failBusiness("导入评论无效：每条线程至少需要一条回复")
		}
	}

	res, code := c.scan()
	if code != 0 {
		return code
	}
	doc, code := c.openCommentDoc(res, args[0])
	if code != 0 {
		return code
	}

	if !*apply {
		if !c.json {
			fmt.Fprintf(c.stdout, "预览：将导入 %d 条评论（覆盖现有 %d 条；加 --apply 执行）\n", len(payload.Threads), len(doc.threads))
		}
		c.emit(map[string]any{"dry_run": true, "rel": doc.f.Rel, "imported": len(payload.Threads), "existing": len(doc.threads)})
		return exitOK
	}

	doc.threads = payload.Threads
	if code := doc.save(c); code != 0 {
		return code
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "已导入 %d 条评论: %s\n", len(doc.threads), doc.f.Rel)
	}
	c.emit(map[string]any{"applied": true, "rel": doc.f.Rel, "threads": len(doc.threads)})
	return exitOK
}
