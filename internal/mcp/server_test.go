package mcp

import (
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
