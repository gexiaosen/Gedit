package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func writeTestDoc(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFrameOrFail(t *testing.T, r io.Reader) map[string]any {
	t.Helper()
	type res struct {
		data []byte
		err  error
	}
	ch := make(chan res, 1)
	go func() {
		d, e := ReadFrame(r, MaxFrameSize)
		ch <- res{d, e}
	}()
	select {
	case x := <-ch:
		if x.err != nil {
			t.Fatal(x.err)
		}
		var msg map[string]any
		if err := json.Unmarshal(x.data, &msg); err != nil {
			t.Fatal(err)
		}
		return msg
	case <-time.After(5 * time.Second):
		t.Fatal("read frame timed out")
	}
	return nil
}

func TestServerFullChain(t *testing.T) {
	root := t.TempDir()
	writeTestDoc(t, root, "笔记.md", "# 笔记\n旧文本在这。\n")

	stdinR, stdinW := io.Pipe()
	stdoutR, stdoutW := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go NewServer(root).Serve(ctx, stdinR, stdoutW)

	id := 1
	send := func(method string, params any) map[string]any {
		t.Helper()
		req := map[string]any{"jsonrpc": "2.0", "id": id, "method": method}
		id++
		if params != nil {
			req["params"] = params
		}
		data, _ := json.Marshal(req)
		if err := WriteFrame(stdinW, data); err != nil {
			t.Fatal(err)
		}
		return readFrameOrFail(t, stdoutR)
	}

	init := send("initialize", nil)
	if init["error"] != nil {
		t.Fatalf("initialize error: %v", init["error"])
	}
	result := init["result"].(map[string]any)
	if result["protocolVersion"] != ProtocolVersion {
		t.Errorf("protocolVersion = %v", result["protocolVersion"])
	}
	info := result["serverInfo"].(map[string]any)
	if info["name"] != "gedit" {
		t.Errorf("serverInfo = %v", info)
	}

	// Handshake notification: no response is expected, so skip a read.
	notify := map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}
	data, _ := json.Marshal(notify)
	if err := WriteFrame(stdinW, data); err != nil {
		t.Fatal(err)
	}

	list := send("tools/list", nil)
	tools := list["result"].(map[string]any)["tools"].([]any)
	names := map[string]bool{}
	for _, tt := range tools {
		names[tt.(map[string]any)["name"].(string)] = true
	}
	for _, want := range []string{"read-doc", "search-library", "replace-text", "new-doc", "insert-block", "organize-tags"} {
		if !names[want] {
			t.Errorf("tool %q missing from %v", want, names)
		}
	}

	read := send("tools/call", map[string]any{"name": "read-doc", "arguments": map[string]any{"path": "笔记.md"}})
	readRes := read["result"].(map[string]any)
	if readRes["isError"].(bool) {
		t.Fatalf("read-doc error: %v", readRes)
	}
	readText := readRes["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(readText, "旧文本") {
		t.Errorf("read-doc text = %q", readText)
	}

	// Dry-run replace must not touch the file.
	dry := send("tools/call", map[string]any{"name": "replace-text", "arguments": map[string]any{
		"path": "笔记.md", "old": "旧文本", "new": "新文本", "apply": false,
	}})
	dryRes := dry["result"].(map[string]any)
	if dryRes["isError"].(bool) {
		t.Fatalf("dry replace error: %v", dryRes)
	}
	if dryRes["dryRun"] != true {
		t.Errorf("dryRun = %v, want true", dryRes["dryRun"])
	}
	if body, _ := os.ReadFile(filepath.Join(root, "笔记.md")); !strings.Contains(string(body), "旧文本") {
		t.Error("dry-run replace wrote the file")
	}

	// Explicit apply:true writes through snapshot + atomic write.
	applied := send("tools/call", map[string]any{"name": "replace-text", "arguments": map[string]any{
		"path": "笔记.md", "old": "旧文本", "new": "新文本", "apply": true,
	}})
	appRes := applied["result"].(map[string]any)
	if appRes["isError"].(bool) {
		t.Fatalf("applied replace error: %v", appRes)
	}
	if body, _ := os.ReadFile(filepath.Join(root, "笔记.md")); !strings.Contains(string(body), "新文本") {
		t.Error("applied replace did not write the file")
	}
	if _, err := os.Stat(filepath.Join(root, ".gedit", "versions")); err != nil {
		t.Error("applied write did not leave a snapshot")
	}

	resList := send("resources/list", nil)
	resources := resList["result"].(map[string]any)["resources"].([]any)
	if len(resources) != 1 {
		t.Errorf("resources = %v", resources)
	}

	unknown := send("no/such/method", nil)
	if unknown["error"] == nil {
		t.Error("unknown method should return an RPC error")
	}
}

func TestServerConcurrentRequestsKeepFramesIntact(t *testing.T) {
	root := t.TempDir()
	writeTestDoc(t, root, "a.md", "# A\n")
	writeTestDoc(t, root, "b.md", "# B\n")

	stdinR, stdinW := io.Pipe()
	stdoutR, stdoutW := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go NewServer(root).Serve(ctx, stdinR, stdoutW)

	var mu sync.Mutex
	const n = 8
	var wg sync.WaitGroup
	got := map[int]map[string]any{}
	var gmu sync.Mutex
	var readMu sync.Mutex
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			req := map[string]any{"jsonrpc": "2.0", "id": float64(i + 1), "method": "tools/list"}
			data, _ := json.Marshal(req)
			mu.Lock()
			_ = WriteFrame(stdinW, data)
			mu.Unlock()
			readMu.Lock()
			resp := readFrameOrFail(t, stdoutR)
			readMu.Unlock()
			gmu.Lock()
			got[int(resp["id"].(float64))] = resp
			gmu.Unlock()
		}(i)
	}
	wg.Wait()
	if len(got) != n {
		t.Fatalf("got %d responses, want %d", len(got), n)
	}
	for id, resp := range got {
		if resp["error"] != nil {
			t.Errorf("response %d error: %v", id, resp["error"])
		}
		tools := resp["result"].(map[string]any)["tools"].([]any)
		if len(tools) == 0 {
			t.Errorf("response %d has no tools", id)
		}
	}
}

// readLineOrFail reads one newline-delimited JSON response.
func readLineOrFail(t *testing.T, r *bufio.Reader) map[string]any {
	t.Helper()
	type res struct {
		line []byte
		err  error
	}
	ch := make(chan res, 1)
	go func() {
		l, e := r.ReadBytes('\n')
		ch <- res{l, e}
	}()
	select {
	case x := <-ch:
		if len(x.line) == 0 {
			t.Fatalf("no line: %v", x.err)
		}
		var msg map[string]any
		if err := json.Unmarshal(x.line, &msg); err != nil {
			t.Fatalf("line is not JSON: %v (%q)", err, x.line)
		}
		return msg
	case <-time.After(5 * time.Second):
		t.Fatal("read line timed out")
	}
	return nil
}

// TestServerNewlineDelimitedJSON covers the framing real MCP clients use:
// one JSON object per line, no Content-Length header. A server that only
// accepted LSP frames would block forever on the first initialize.
func TestServerNewlineDelimitedJSON(t *testing.T) {
	root := t.TempDir()
	writeTestDoc(t, root, "笔记.md", "# 笔记\n正文。\n")

	stdinR, stdinW := io.Pipe()
	stdoutR, stdoutW := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := NewServer(root)
	go func() { _ = srv.Serve(ctx, stdinR, stdoutW) }()
	reader := bufio.NewReader(stdoutR)

	send := func(line string) {
		if _, err := io.WriteString(stdinW, line+"\n"); err != nil {
			t.Fatal(err)
		}
	}

	send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"claude-code","version":"2.0"}}}`)
	init := readLineOrFail(t, reader)
	info, _ := init["result"].(map[string]any)
	if info == nil || info["protocolVersion"] == nil {
		t.Fatalf("initialize result missing: %v", init)
	}

	send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	send(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	tools := readLineOrFail(t, reader)
	res, _ := tools["result"].(map[string]any)
	list, _ := res["tools"].([]any)
	if len(list) == 0 {
		t.Fatal("tools/list returned no tools")
	}
	for _, item := range list {
		tool, _ := item.(map[string]any)
		schema, _ := tool["inputSchema"].(map[string]any)
		props, _ := schema["properties"].(map[string]any)
		name, _ := tool["name"].(string)
		if name == "read-doc" && props["apply"] != nil {
			t.Error("read-only tool should not advertise apply")
		}
		if name == "replace-text" && props["apply"] == nil {
			t.Error("mutating tool should advertise apply")
		}
	}

	send(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"read-doc","arguments":{"path":"笔记.md"}}}`)
	call := readLineOrFail(t, reader)
	cres, _ := call["result"].(map[string]any)
	content, _ := cres["content"].([]any)
	if len(content) == 0 {
		t.Fatalf("tools/call returned no content: %v", call)
	}
	block, _ := content[0].(map[string]any)
	text, _ := block["text"].(string)
	if strings.Contains(text, "[dry-run]") {
		t.Errorf("read-only result should not carry a dry-run marker: %q", text)
	}
	if !strings.Contains(text, "正文") {
		t.Errorf("read-doc content missing: %q", text)
	}

	// A mutating tool without apply still previews.
	send(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"replace-text","arguments":{"path":"笔记.md","old":"正文","new":"改后"}}}`)
	preview := readLineOrFail(t, reader)
	pres, _ := preview["result"].(map[string]any)
	pcontent, _ := pres["content"].([]any)
	pblock, _ := pcontent[0].(map[string]any)
	ptext, _ := pblock["text"].(string)
	if !strings.Contains(ptext, "dry-run") {
		t.Errorf("mutating tool without apply should preview: %q", ptext)
	}

	_ = stdinW.Close()
	_ = stdoutR.Close()
}

// TestServerStillSpeaksContentLengthFrames keeps the editor-side client
// working: the same server must accept LSP framing when the stream starts with
// a Content-Length header.
func TestServerStillSpeaksContentLengthFrames(t *testing.T) {
	root := t.TempDir()
	writeTestDoc(t, root, "笔记.md", "# 笔记\n")

	stdinR, stdinW := io.Pipe()
	stdoutR, stdoutW := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := NewServer(root)
	go func() { _ = srv.Serve(ctx, stdinR, stdoutW) }()

	go func() {
		_ = WriteFrame(stdinW, []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
	}()
	msg := readFrameOrFail(t, stdoutR)
	if msg["id"] == nil {
		t.Fatalf("no id in framed response: %v", msg)
	}
	_ = stdinW.Close()
	_ = stdoutR.Close()
}
