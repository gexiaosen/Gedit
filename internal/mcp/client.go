package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
)

// DefaultCallTimeout is how long a request waits for its response before the
// subprocess is killed. The MCP transport has no request-level cancellation
// on the wire, so a hung server is reclaimed by killing the child process.
const DefaultCallTimeout = 30 * time.Second

// handshakeTimeout bounds the initialize exchange when a client connects.
const handshakeTimeout = 10 * time.Second

// stderrCap keeps the last 4 KiB of server stderr for diagnostics only.
const stderrCap = 4 << 10

// Shared client lifecycle errors.
var (
	ErrClosed        = errors.New("mcp: client closed")
	ErrTimeout       = errors.New("mcp: request timed out")
	ErrProcessExited = errors.New("mcp: subprocess exited")
)

// Client speaks JSON-RPC 2.0 over the stdio transport of one MCP server
// subprocess. One Client owns one child process; requests are matched to
// responses by their numeric id, and every outstanding request fails when the
// process exits or the request times out.
type Client struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	stderr io.ReadCloser

	// writeMu serialises whole frames on stdin: two concurrent writers would
	// otherwise interleave a Content-Length header with the other request's
	// body and the server could not decode either.
	writeMu   sync.Mutex
	mu        sync.Mutex
	nextID    int64
	pending   map[int64]chan *rpcResponse
	closed    bool
	closeErr  error
	stderrLog []byte
	timeout   time.Duration

	stopOnce sync.Once
	done     chan struct{}
}

// Option adjusts a client at construction time; tests use it to shorten the
// timeout so a hung server fails fast.
type Option func(*Client)

// WithTimeout overrides the per-request timeout.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) { c.timeout = d }
}

type rpcEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      *int64          `json:"id"`
	Method  string          `json:"method"`
	Result  json.RawMessage `json:"result"`
	Error   *RPCError       `json:"error"`
}

// Dial starts the server subprocess, completes the MCP handshake
// (initialize followed by notifications/initialized), and returns a ready
// client. A failed handshake kills the subprocess before returning.
func Dial(ctx context.Context, cfg ServerConfig, opts ...Option) (*Client, error) {
	if cfg.Command == "" {
		return nil, errors.New("mcp: server has no command")
	}
	cmd := exec.Command(cfg.Command, cfg.Args...)
	cmd.Env = execEnv(cfg.Env)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		stdin.Close()
		stdout.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		stdin.Close()
		stdout.Close()
		stderr.Close()
		return nil, err
	}

	c := &Client{
		cmd:     cmd,
		stdin:   stdin,
		stdout:  stdout,
		stderr:  stderr,
		pending: map[int64]chan *rpcResponse{},
		timeout: DefaultCallTimeout,
		done:    make(chan struct{}),
	}
	for _, o := range opts {
		o(c)
	}
	go c.pumpStderr()
	go c.pump()

	hctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	if err := c.handshake(hctx); err != nil {
		c.shutdown()
		return nil, err
	}
	return c, nil
}

// newPipeClient builds a client over already-connected pipes. Tests use it to
// drive the protocol against an in-test fake server without a real process.
func newPipeClient(stdin io.WriteCloser, stdout io.ReadCloser, stderr io.ReadCloser, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = DefaultCallTimeout
	}
	c := &Client{
		stdin:   stdin,
		stdout:  stdout,
		stderr:  stderr,
		pending: map[int64]chan *rpcResponse{},
		timeout: timeout,
		done:    make(chan struct{}),
	}
	go c.pump()
	go c.pumpStderr()
	return c
}

func (c *Client) handshake(ctx context.Context) error {
	_, err := c.Call(ctx, "initialize", map[string]any{
		"protocolVersion": ProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "gedit", "version": "0.1.0"},
	})
	if err != nil {
		return err
	}
	return c.notify("notifications/initialized", nil)
}

// Call sends a request and waits for the matching response. The response
// result is returned as raw JSON so callers decide how to decode it. An RPC
// error from the server is returned as *RPCError.
func (c *Client) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, ErrClosed
	}
	c.nextID++
	id := c.nextID
	ch := make(chan *rpcResponse, 1)
	c.pending[id] = ch
	c.mu.Unlock()

	defer func() {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
	}()

	if err := c.write(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	}); err != nil {
		c.fail(err)
		c.shutdown()
		return nil, err
	}

	timer := time.NewTimer(c.timeout)
	defer timer.Stop()
	select {
	case resp := <-ch:
		if resp.Error != nil {
			return resp.Result, resp.Error
		}
		return resp.Result, nil
	case <-timer.C:
		c.fail(ErrTimeout)
		c.shutdown()
		return nil, ErrTimeout
	case <-c.done:
		return nil, c.closeErr
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// ListTools returns the tools advertised by the server.
func (c *Client) ListTools(ctx context.Context) ([]Tool, error) {
	res, err := c.callList(ctx, "tools/list")
	if err != nil {
		return nil, err
	}
	var out toolsResult
	_ = json.Unmarshal(res, &out)
	return out.Tools, nil
}

// ListResources returns the advertised resources. A server without the
// resources capability reports ErrUnsupported via an *RPCError.
func (c *Client) ListResources(ctx context.Context) ([]Resource, error) {
	res, err := c.callList(ctx, "resources/list")
	if err != nil {
		return nil, err
	}
	var out resourcesResult
	_ = json.Unmarshal(res, &out)
	return out.Resources, nil
}

// ListPrompts returns the advertised prompt templates.
func (c *Client) ListPrompts(ctx context.Context) ([]Prompt, error) {
	res, err := c.callList(ctx, "prompts/list")
	if err != nil {
		return nil, err
	}
	var out promptsResult
	_ = json.Unmarshal(res, &out)
	return out.Prompts, nil
}

// CallTool invokes a server tool with the given arguments. The arguments map
// is passed through untouched; the result text is untrusted display data.
func (c *Client) CallTool(ctx context.Context, name string, arguments map[string]any) (CallResult, error) {
	res, err := c.Call(ctx, "tools/call", map[string]any{
		"name":      name,
		"arguments": arguments,
	})
	if err != nil {
		return CallResult{}, err
	}
	var out callToolResult
	_ = json.Unmarshal(res, &out)
	return CallResult{Content: out.Content, IsError: out.IsError, Raw: res}, nil
}

// Stderr returns the tail of the server's stderr captured so far, for
// diagnostics in the settings panel and CLI error output.
func (c *Client) Stderr() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return string(c.stderrLog)
}

// Close kills the subprocess and releases the pipes. It is safe to call
// more than once.
func (c *Client) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	c.mu.Unlock()
	c.shutdown()
	return nil
}

// callList is the shared decoder path for the three listing methods.
func (c *Client) callList(ctx context.Context, method string) (json.RawMessage, error) {
	return c.Call(ctx, method, nil)
}

// notify sends a server notification: a JSON-RPC message without an id, so
// the server must not answer.
func (c *Client) notify(method string, params any) error {
	msg := map[string]any{"jsonrpc": "2.0", "method": method}
	if params != nil {
		msg["params"] = params
	}
	return c.write(msg)
}

func (c *Client) write(msg any) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return ErrClosed
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := WriteFrame(c.stdin, data); err != nil {
		// A broken pipe means the subprocess is gone; report the lifecycle
		// error rather than a raw write error so callers can tell the two
		// failure modes apart.
		c.fail(ErrProcessExited)
		return ErrProcessExited
	}
	return nil
}

// pump reads stdout frames and dispatches responses until the stream ends or
// a frame is unreadable; either way the client shuts down and fails all
// outstanding requests.
func (c *Client) pump() {
	dec := NewDecoder(MaxFrameSize)
	buf := make([]byte, 8192)
	for {
		n, err := c.stdout.Read(buf)
		if n > 0 {
			frames, ferr := dec.Feed(buf[:n])
			if ferr != nil {
				c.fail(ferr)
				c.shutdown()
				return
			}
			for _, f := range frames {
				c.dispatch(f)
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				c.fail(err)
			} else {
				c.fail(ErrProcessExited)
			}
			c.shutdown()
			return
		}
	}
}

// dispatch matches one decoded response to its pending request. Responses
// with an unknown id (or server notifications) are ignored.
func (c *Client) dispatch(frame []byte) {
	var env rpcEnvelope
	if err := json.Unmarshal(frame, &env); err != nil || env.ID == nil {
		return
	}
	c.mu.Lock()
	ch, ok := c.pending[*env.ID]
	c.mu.Unlock()
	if !ok {
		return
	}
	select {
	case ch <- &rpcResponse{Result: env.Result, Error: env.Error}:
	default:
	}
}

// pumpStderr captures the diagnostic tail without blocking the server.
func (c *Client) pumpStderr() {
	buf := make([]byte, 1024)
	for {
		n, err := c.stderr.Read(buf)
		if n > 0 {
			c.mu.Lock()
			c.stderrLog = append(c.stderrLog, buf[:n]...)
			if len(c.stderrLog) > stderrCap {
				c.stderrLog = c.stderrLog[len(c.stderrLog)-stderrCap:]
			}
			c.mu.Unlock()
		}
		if err != nil {
			return
		}
	}
}

// fail records the lifecycle error returned to waiters, if no error was set.
func (c *Client) fail(err error) {
	c.mu.Lock()
	if c.closeErr == nil {
		c.closeErr = err
	}
	c.mu.Unlock()
}

// shutdown closes the done channel, kills the child and waits for it to exit.
// It is idempotent.
func (c *Client) shutdown() {
	c.stopOnce.Do(func() {
		close(c.done)
		if c.cmd != nil && c.cmd.Process != nil {
			_ = c.cmd.Process.Kill()
			_, _ = c.cmd.Process.Wait()
		}
		if c.stdin != nil {
			_ = c.stdin.Close()
		}
		if c.stdout != nil {
			_ = c.stdout.Close()
		}
		if c.stderr != nil {
			_ = c.stderr.Close()
		}
	})
}

// rpcResponse is the decoded response envelope kept beside the pending
// channel; it mirrors rpcEnvelope without the method field.
type rpcResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *RPCError       `json:"error"`
}

func execEnv(extra map[string]string) []string {
	env := os.Environ()
	for k, v := range extra {
		env = append(env, k+"="+v)
	}
	return env
}
