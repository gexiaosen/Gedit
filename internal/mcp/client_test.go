package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"
)

type reqMsg struct {
	ID     *int64          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

func TestMain(m *testing.M) {
	// When GEDIT_MCP_FAKE is set, this test binary acts as a stdio MCP fake
	// server instead of running the suite. Dial exercises the real subprocess
	// path against it.
	if os.Getenv("GEDIT_MCP_FAKE") == "1" {
		fakeServerStdio()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// pipeClient wires a client over in-memory pipes and returns the reader the
// fake server should consume and the writer it should reply to.
func pipeClient(t *testing.T, timeout time.Duration) (*Client, io.ReadCloser, io.WriteCloser) {
	t.Helper()
	stdinR, stdinW, _ := os.Pipe()
	stdoutR, stdoutW, _ := os.Pipe()
	stderrR, stderrW, _ := os.Pipe()
	c := newPipeClient(stdinW, stdoutR, stderrR, timeout)
	t.Cleanup(func() {
		c.Close()
		_ = stdinR.Close()
		_ = stdoutW.Close()
		_ = stderrW.Close()
	})
	return c, stdinR, stdoutW
}

// servePipe runs one fake server: handle returns the result for requests; a
// nil result means the method has no result payload. Notifications are ignored.
func servePipe(t *testing.T, r io.ReadCloser, w io.WriteCloser, handle func(reqMsg) any) {
	t.Helper()
	go func() {
		dec := NewDecoder(MaxFrameSize)
		buf := make([]byte, 8192)
		for {
			n, err := r.Read(buf)
			if n > 0 {
				frames, ferr := dec.Feed(buf[:n])
				if ferr != nil {
					return
				}
				for _, f := range frames {
					var req reqMsg
					if json.Unmarshal(f, &req) != nil || req.ID == nil {
						continue
					}
					result := handle(req)
					if result == nil {
						result = map[string]any{}
					}
					msg := map[string]any{"jsonrpc": "2.0", "id": *req.ID, "result": result}
					data, _ := json.Marshal(msg)
					_ = WriteFrame(w, data)
				}
			}
			if err != nil {
				return
			}
		}
	}()
}

func fakeHandle(req reqMsg) any {
	switch req.Method {
	case "initialize":
		return map[string]any{
			"protocolVersion": ProtocolVersion,
			"capabilities":    map[string]any{},
			"serverInfo":      map[string]any{"name": "fake", "version": "test"},
		}
	case "tools/list":
		return map[string]any{"tools": []Tool{{
			Name:        "echo",
			Description: "把输入文本原样返回",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`),
		}}}
	case "tools/call":
		var args struct {
			Arguments map[string]any `json:"arguments"`
		}
		_ = json.Unmarshal(req.Params, &args)
		text := fmt.Sprint(args.Arguments["text"])
		return map[string]any{
			"content": []ContentBlock{{Type: "text", Text: "echo: " + text}},
			"isError": false,
		}
	}
	return map[string]any{}
}

func TestHandshakeAndToolCall(t *testing.T) {
	ctx := context.Background()
	c, r, w := pipeClient(t, time.Second)
	servePipe(t, r, w, fakeHandle)

	if err := c.handshake(ctx); err != nil {
		t.Fatalf("handshake: %v", err)
	}
	tools, err := c.ListTools(ctx)
	if err != nil || len(tools) != 1 || tools[0].Name != "echo" {
		t.Fatalf("tools = %+v err = %v", tools, err)
	}
	res, err := c.CallTool(ctx, "echo", map[string]any{"text": "hi"})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if res.IsError || res.Text() == "" || !contains(res.Text(), "echo: hi") {
		t.Fatalf("result = %+v", res)
	}
}

// TestIDMatch replies to the second request first; each response must still
// land on the request that carries its id.
func TestIDMatch(t *testing.T) {
	ctx := context.Background()
	c, r, w := pipeClient(t, time.Second)

	go func() {
		dec := NewDecoder(MaxFrameSize)
		buf := make([]byte, 8192)
		var first, second reqMsg
		for {
			n, _ := r.Read(buf)
			if n == 0 {
				return
			}
			frames, _ := dec.Feed(buf[:n])
			for _, f := range frames {
				var req reqMsg
				if json.Unmarshal(f, &req) != nil || req.ID == nil {
					continue
				}
				if first.ID == nil {
					first = req
				} else {
					second = req
					// Reply second first, then first.
					for _, req := range []reqMsg{second, first} {
						msg := map[string]any{"jsonrpc": "2.0", "id": *req.ID,
							"result": map[string]any{"echoID": *req.ID}}
						data, _ := json.Marshal(msg)
						_ = WriteFrame(w, data)
					}
					first, second = reqMsg{}, reqMsg{}
				}
			}
		}
	}()

	type out struct {
		res json.RawMessage
		err error
	}
	ch1, ch2 := make(chan out, 1), make(chan out, 1)
	go func() {
		res, err := c.Call(ctx, "one", nil)
		ch1 <- out{res, err}
	}()
	go func() {
		res, err := c.Call(ctx, "two", nil)
		ch2 <- out{res, err}
	}()

	o1, o2 := <-ch1, <-ch2
	if o1.err != nil || o2.err != nil {
		t.Fatalf("errs = %v %v", o1.err, o2.err)
	}
	var v1, v2 struct {
		EchoID int64 `json:"echoID"`
	}
	_ = json.Unmarshal(o1.res, &v1)
	_ = json.Unmarshal(o2.res, &v2)
	if v1.EchoID == v2.EchoID {
		t.Fatalf("responses matched to the wrong request: %d %d", v1.EchoID, v2.EchoID)
	}
}

// TestTimeout makes the server never reply; the request must time out and the
// client must be reclaimed.
func TestRequestTimeout(t *testing.T) {
	c, r, w := pipeClient(t, 40*time.Millisecond)
	defer r.Close()
	defer w.Close()

	ctx := context.Background()
	start := time.Now()
	_, err := c.Call(ctx, "hang", nil)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	if elapsed := time.Since(start); elapsed < 30*time.Millisecond || elapsed > 2*time.Second {
		t.Fatalf("timeout elapsed = %v", elapsed)
	}
	select {
	case <-c.done:
	default:
		t.Fatal("client did not shut down after timeout")
	}
}

// TestSubprocessExit reports the process exit as a lifecycle error and keeps
// stderr for diagnostics.
func TestSubprocessExit(t *testing.T) {
	cmd := exec.Command("/bin/sh", "-c", "echo boom >&2; exit 2")
	cfg := ServerConfig{Name: "crash", Command: cmd.Path, Args: cmd.Args[1:]}
	_, err := Dial(context.Background(), cfg, WithTimeout(time.Second))
	if err == nil {
		t.Fatal("expected handshake failure when the subprocess exits")
	}
	msg := err.Error()
	if !contains(msg, "subprocess") && !contains(msg, "EOF") && !contains(msg, "pipe") {
		t.Fatalf("err = %q", msg)
	}
}

// TestDialSubprocessFake starts this test binary as a real stdio MCP server and
// completes the handshake, tools/list and tools/call over the subprocess.
func TestDialSubprocessFake(t *testing.T) {
	cfg := ServerConfig{
		Name:    "fake",
		Command: os.Args[0],
		Env:     map[string]string{"GEDIT_MCP_FAKE": "1"},
	}
	ctx := context.Background()
	c, err := Dial(ctx, cfg, WithTimeout(2*time.Second))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()

	tools, err := c.ListTools(ctx)
	if err != nil {
		t.Logf("child stderr: %q", c.Stderr())
	}
	if err != nil || len(tools) != 1 || tools[0].Name != "echo" {
		t.Fatalf("tools = %+v err = %v", tools, err)
	}
	res, err := c.CallTool(ctx, "echo", map[string]any{"text": "subprocess"})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if !contains(res.Text(), "echo: subprocess") {
		t.Fatalf("result text = %q", res.Text())
	}
}

// fakeServerStdio is the subprocess entry point: a minimal MCP server that
// speaks the same frame protocol on stdin/stdout. It keeps one decoder across
// reads so several frames arriving in a single OS read are all dispatched.
func fakeServerStdio() {
	dec := NewDecoder(MaxFrameSize)
	buf := make([]byte, 8192)
	for {
		n, err := os.Stdin.Read(buf)
		if n > 0 {
			frames, ferr := dec.Feed(buf[:n])
			if ferr != nil {
				return
			}
			for _, frame := range frames {
				var req reqMsg
				if json.Unmarshal(frame, &req) != nil {
					continue
				}
				if req.ID == nil {
					continue // notification
				}
				result := fakeHandle(req)
				if result == nil {
					result = map[string]any{}
				}
				msg := map[string]any{"jsonrpc": "2.0", "id": *req.ID, "result": result}
				data, _ := json.Marshal(msg)
				_ = WriteFrame(os.Stdout, data)
			}
		}
		if err != nil {
			return
		}
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
