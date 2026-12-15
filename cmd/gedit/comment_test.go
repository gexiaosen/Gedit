package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gexiaosen/gedit/internal/comment"
)

// seedGuiSidecar writes a thread exactly like the GUI would through
// comment.SaveSidecar, so the CLI has to load and operate on a GUI-produced
// Markdown sidecar.
func seedGuiSidecar(t *testing.T, root, rel, body string) *comment.Thread {
	t.Helper()
	th := &comment.Thread{
		ID:      comment.NewID("c", nil),
		Quote:   "第一行",
		Replies: []comment.Reply{{ID: comment.NewID("r", nil), Author: "gui-author", At: time.Now().Unix(), Text: body}},
	}
	if err := comment.SaveSidecar(root, rel, []*comment.Thread{th}); err != nil {
		t.Fatalf("seed sidecar: %v", err)
	}
	return th
}

func listThreadIDs(t *testing.T, root, rel, state string) []string {
	t.Helper()
	args := []string{"--json", "comment", "list", rel}
	if state != "" {
		args = append(args, "--state", state)
	}
	code, out, err := runCLI(t, root, args...)
	if code != 0 {
		t.Fatalf("comment list 退出码 = %d, stderr: %s", code, err)
	}
	m := decodeJSON(t, out)
	threads, _ := m["threads"].([]any)
	ids := make([]string, 0, len(threads))
	for _, x := range threads {
		ids = append(ids, x.(map[string]any)["id"].(string))
	}
	return ids
}

func listThreadRow(t *testing.T, root, rel, state, wantID string) map[string]any {
	t.Helper()
	args := []string{"--json", "comment", "list", rel}
	if state != "" {
		args = append(args, "--state", state)
	}
	code, out, err := runCLI(t, root, args...)
	if code != 0 {
		t.Fatalf("comment list 退出码 = %d, stderr: %s", code, err)
	}
	m := decodeJSON(t, out)
	threads, _ := m["threads"].([]any)
	for _, x := range threads {
		row := x.(map[string]any)
		if row["id"] == wantID {
			return row
		}
	}
	return map[string]any{}
}

func TestCommentCLIMarkdownFlow(t *testing.T) {
	root := t.TempDir()
	rel := "notes/plan.md"
	writeDoc(t, root, rel, "---\ntags: [测试]\n---\n# 笔记\n紫云英计划第一行。\n第二行。\n")
	guiTh := seedGuiSidecar(t, root, rel, "GUI 留下的评论")

	if ids := listThreadIDs(t, root, rel, ""); len(ids) != 1 || ids[0] != guiTh.ID {
		t.Fatalf("GUI sidecar 对 CLI 不可见: %v", ids)
	}

	// add: CLI creates a thread, persisted through the Markdown sidecar.
	code, out, stderr := runCLI(t, root, "--json", "comment", "add", rel,
		"--body", "先看这里", "--author", "张三", "--quote", "紫云英计划第一行")
	if code != 0 {
		t.Fatalf("comment add 退出码 = %d, stderr: %s", code, stderr)
	}
	added := decodeJSON(t, out)
	thread, ok := added["thread"].(map[string]any)
	if !ok {
		t.Fatalf("thread 缺失: %s", out)
	}
	id, _ := thread["id"].(string)
	if !strings.HasPrefix(id, "c") || len(id) != 13 {
		t.Fatalf("评论 id 格式 = %q", id)
	}
	if thread["state"] != "open" {
		t.Errorf("state = %v, want open", thread["state"])
	}
	if thread["quote"] != "紫云英计划第一行" {
		t.Errorf("quote = %v", thread["quote"])
	}

	// Cross-check the sidecar on disk: CLI id and GUI id both round-trip.
	sidePath := comment.SidecarPath(root, rel)
	data, err := os.ReadFile(sidePath)
	if err != nil {
		t.Fatalf("sidecar 未写入: %v", err)
	}
	var side struct {
		Threads []struct {
			ID      string `json:"id"`
			Replies []struct {
				Author string `json:"author"`
				Text   string `json:"text"`
			} `json:"replies"`
		} `json:"threads"`
	}
	if err := json.Unmarshal(data, &side); err != nil {
		t.Fatalf("sidecar JSON: %v", err)
	}
	sideIDs := map[string]string{}
	for _, th := range side.Threads {
		sideIDs[th.ID] = th.Replies[0].Author + "/" + th.Replies[0].Text
	}
	if sideIDs[id] != "张三/先看这里" {
		t.Errorf("CLI 线程 sidecar = %v", sideIDs)
	}
	if sideIDs[guiTh.ID] != "gui-author/GUI 留下的评论" {
		t.Errorf("GUI 线程 sidecar 被改动: %v", sideIDs)
	}

	if ids := listThreadIDs(t, root, rel, ""); len(ids) != 2 {
		t.Fatalf("添加后评论数 = %d, want 2", len(ids))
	}
	row := listThreadRow(t, root, rel, "open", id)
	if row["reply_count"].(float64) != 0 {
		t.Errorf("reply_count = %v, want 0", row["reply_count"])
	}

	// reply
	if code, _, stderr = runCLI(t, root, "--json", "comment", "reply", rel, id,
		"--body", "跟进一下", "--author", "李四"); code != 0 {
		t.Fatalf("comment reply: %s", stderr)
	}
	row = listThreadRow(t, root, rel, "", id)
	if row["reply_count"].(float64) != 1 {
		t.Fatalf("回复后 reply_count = %v", row["reply_count"])
	}

	// resolve then reopen round-trip the solved state through the sidecar.
	if code, _, stderr = runCLI(t, root, "comment", "resolve", rel, id); code != 0 {
		t.Fatalf("resolve: %s", stderr)
	}
	if ids := listThreadIDs(t, root, rel, "resolved"); len(ids) != 1 || ids[0] != id {
		t.Fatalf("resolve 后 resolved 列表 = %v", ids)
	}
	if ids := listThreadIDs(t, root, rel, "open"); len(ids) != 1 || ids[0] != guiTh.ID {
		t.Fatalf("resolve 后 open 列表 = %v", ids)
	}
	if code, _, stderr = runCLI(t, root, "comment", "reopen", rel, id); code != 0 {
		t.Fatalf("reopen: %s", stderr)
	}
	if ids := listThreadIDs(t, root, rel, "open"); len(ids) != 2 {
		t.Fatalf("reopen 后 open 评论数 = %d", len(ids))
	}

	// react: toggle a fixed emoji, persisted on the thread.
	if code, out, stderr = runCLI(t, root, "--json", "comment", "react", rel, id, "👍"); code != 0 {
		t.Fatalf("react: %s", stderr)
	}
	reacted := decodeJSON(t, out)
	if reacted["active"] != true {
		t.Errorf("active = %v, want true", reacted["active"])
	}
	reactions, _ := reacted["reactions"].([]any)
	if len(reactions) != 1 || reactions[0].(map[string]any)["emoji"] != "👍" {
		t.Errorf("reactions = %v", reactions)
	}
	if code, _, _ = runCLI(t, root, "comment", "react", rel, id, "🐱"); code != 1 {
		t.Errorf("未知表情退出码 = %d, want 1", code)
	}

	// delete without --yes previews and exits 1; both threads survive.
	if code, _, stderr = runCLI(t, root, "comment", "delete", rel, id); code != 1 {
		t.Errorf("无 --yes 删除退出码 = %d, want 1", code)
	}
	if !strings.Contains(stderr, id) {
		t.Errorf("预览未包含评论 id: %s", stderr)
	}
	if ids := listThreadIDs(t, root, rel, ""); len(ids) != 2 {
		t.Fatalf("预览删除后线程仍应存在, ids = %v", ids)
	}
	// delete with --yes removes the CLI thread; the GUI thread stays in place.
	if code, _, stderr = runCLI(t, root, "comment", "delete", rel, id, "--yes"); code != 0 {
		t.Fatalf("delete --yes: %s", stderr)
	}
	if ids := listThreadIDs(t, root, rel, ""); len(ids) != 1 || ids[0] != guiTh.ID {
		t.Fatalf("删除后应只剩 GUI 线程: %v", ids)
	}
	data, _ = os.ReadFile(sidePath)
	if strings.Contains(string(data), id) {
		t.Errorf("CLI 线程仍残留在 sidecar: %s", data)
	}
}

// TestCommentCLIXMLFlow exercises the DocxXML <comments> backend: the CLI
// parses and injects the same block the GUI reads and writes.
func TestCommentCLIXMLFlow(t *testing.T) {
	root := t.TempDir()
	rel := "docs/Today.xml"
	writeDoc(t, root, rel, "<title>今日</title><p>归档目录下的 XML 文档。</p><h2>小节</h2>\n")

	guiTh := seedGuiSidecarXML(t, root, rel)

	if ids := listThreadIDs(t, root, rel, ""); len(ids) != 1 || ids[0] != guiTh.ID {
		t.Fatalf("GUI XML 评论对 CLI 不可见: %v", ids)
	}

	code, out, stderr := runCLI(t, root, "--json", "comment", "add", rel,
		"--body", "XML 评论", "--block", "0", "--author", "CLI")
	if code != 0 {
		t.Fatalf("comment add XML: %s", stderr)
	}
	added := decodeJSON(t, out)
	thread := added["thread"].(map[string]any)
	id := thread["id"].(string)
	anchor, _ := thread["anchor"].(map[string]any)
	bi, _ := anchor["blockIndex"].(float64)
	if anchor == nil || bi != 0 {
		t.Errorf("block 锚点 = %v", anchor)
	}

	if code, _, stderr = runCLI(t, root, "comment", "reply", rel, id, "--body", "跟进"); code != 0 {
		t.Fatalf("XML reply: %s", stderr)
	}
	if code, _, stderr = runCLI(t, root, "comment", "resolve", rel, id); code != 0 {
		t.Fatalf("XML resolve: %s", stderr)
	}

	abs := filepath.Join(root, filepath.FromSlash(rel))
	content, err := os.ReadFile(abs)
	if err != nil {
		t.Fatal(err)
	}
	threads, err := comment.ParseThreads(string(content))
	if err != nil {
		t.Fatalf("ParseThreads: %v", err)
	}
	if len(threads) != 2 {
		t.Fatalf("XML 线程数 = %d, want 2", len(threads))
	}
	var cliTh *comment.Thread
	for _, th := range threads {
		if th.ID == id {
			cliTh = th
		}
	}
	if cliTh == nil {
		t.Fatalf("CLI 评论未写回 XML: %s", content)
	}
	if !cliTh.Solved || len(cliTh.Replies) != 2 {
		t.Errorf("XML 线程 solved = %v, replies = %d", cliTh.Solved, len(cliTh.Replies))
	}

	// Delete the CLI thread with --yes; the GUI thread survives in the XML.
	if code, _, stderr = runCLI(t, root, "comment", "delete", rel, id, "--yes"); code != 0 {
		t.Fatalf("XML delete: %s", stderr)
	}
	threads, _ = comment.ParseThreads(string(mustReadFile(t, abs)))
	if len(threads) != 1 || threads[0].ID != guiTh.ID {
		t.Fatalf("删除后 XML 线程 = %+v, 应只剩 GUI 线程", threads)
	}
}

// TestCommentStateFlag rejects an unknown filter as a usage error (exit 2).
func TestCommentBadState(t *testing.T) {
	root := t.TempDir()
	writeDoc(t, root, "a.md", "# A\n正文。\n")
	code, _, _ := runCLI(t, root, "comment", "list", "a.md", "--state", "nope")
	if code != 2 {
		t.Errorf("非法 state 退出码 = %d, want 2", code)
	}
}

func seedGuiSidecarXML(t *testing.T, root, rel string) *comment.Thread {
	t.Helper()
	th := &comment.Thread{
		ID:      comment.NewID("c", nil),
		Quote:   "归档目录下的 XML 文档",
		Whole:   false,
		Replies: []comment.Reply{{ID: comment.NewID("r", nil), Author: "gui-author", At: time.Now().Unix(), Text: "GUI 留下的评论"}},
	}
	threads := []*comment.Thread{th}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	old, err := os.ReadFile(abs)
	if err != nil {
		t.Fatal(err)
	}
	next, err := comment.InjectXML(string(old), threads)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(next), 0o644); err != nil {
		t.Fatal(err)
	}
	return th
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
