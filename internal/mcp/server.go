package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/gexiaosen/gedit/internal/agent"
	"github.com/gexiaosen/gedit/internal/appver"
	"github.com/gexiaosen/gedit/internal/library"
)

// ServerVersion is advertised in the initialize handshake serverInfo block.
const ServerVersion = appver.Version

// Server is the MCP stdio server that exposes a Gedit library to external
// clients such as Claude Code or Codex. It reuses the client-side frame
// codec (Content-Length, 4 MiB cap) and the internal agent Runner for
// actions. Every mutating action is a dry-run unless the tool call passes
// apply: true; applied writes go through the Runner's snapshot + atomic
// write path, and all paths are validated against the library root.
type Server struct {
	Root   string
	runner *agent.Runner

	outMu sync.Mutex
	out   io.Writer
	wg    sync.WaitGroup

	// lineMode selects newline-delimited JSON on the output side; it is fixed
	// once at Serve entry, before any response goroutine exists.
	lineMode bool
}

// NewServer binds a server to one library root.
func NewServer(root string) *Server {
	return &Server{Root: root, runner: agent.New(root)}
}

// Serve reads JSON-RPC messages from in and writes responses to out. Each
// request is handled on its own goroutine; whole messages written to out are
// serialized through outMu so concurrent responses can never interleave.
//
// Two framings are accepted, picked from the first bytes on the stream: MCP
// stdio clients (Claude Code, Codex, the reference SDKs) send one JSON object
// per line, while Gedit's own editor-side client uses LSP style
// `Content-Length` headers. A server that only understood the latter would
// hang on the first message from a real client.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	s.out = out
	br := bufio.NewReaderSize(in, 64*1024)
	head, _ := br.Peek(64)
	if looksLikeLSPFrame(head) {
		s.lineMode = false
		return s.serveFrames(ctx, br)
	}
	s.lineMode = true
	return s.serveLines(ctx, br)
}

// looksLikeLSPFrame reports whether the stream starts with a Content-Length
// header. Leading whitespace is tolerated because some clients pad the first
// frame.
func looksLikeLSPFrame(head []byte) bool {
	trimmed := bytes.TrimLeft(head, " \r\n\t")
	if len(trimmed) == 0 {
		return false
	}
	const prefix = "content-length"
	if len(trimmed) < len(prefix) {
		return strings.HasPrefix(prefix, strings.ToLower(string(trimmed)))
	}
	return strings.HasPrefix(strings.ToLower(string(trimmed[:len(prefix)])), prefix)
}

// serveLines reads newline-delimited JSON, the MCP stdio default.
func (s *Server) serveLines(ctx context.Context, br *bufio.Reader) error {
	scanner := bufio.NewScanner(br)
	scanner.Buffer(make([]byte, 0, 64*1024), MaxFrameSize)
	for scanner.Scan() {
		select {
		case <-ctx.Done():
			s.wg.Wait()
			return ctx.Err()
		default:
		}
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		s.dispatch(ctx, append([]byte(nil), line...))
	}
	s.wg.Wait()
	return scanner.Err()
}

// serveFrames reads LSP style Content-Length frames.
func (s *Server) serveFrames(ctx context.Context, in io.Reader) error {
	dec := NewDecoder(MaxFrameSize)
	buf := make([]byte, 4096)
	for {
		select {
		case <-ctx.Done():
			s.wg.Wait()
			return ctx.Err()
		default:
		}
		n, err := in.Read(buf)
		if n > 0 {
			frames, ferr := dec.Feed(buf[:n])
			if ferr != nil {
				s.wg.Wait()
				return ferr
			}
			for _, frame := range frames {
				s.dispatch(ctx, frame)
			}
		}
		if err != nil {
			s.wg.Wait()
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

type srvEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
	Result  json.RawMessage `json:"result"`
	Error   *RPCError       `json:"error,omitempty"`
}

func (s *Server) dispatch(ctx context.Context, frame []byte) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		var msg srvEnvelope
		if err := json.Unmarshal(frame, &msg); err != nil {
			s.writeEnvelope(srvEnvelope{JSONRPC: "2.0", Error: &RPCError{Code: -32700, Message: "parse error: " + err.Error()}})
			return
		}
		if len(msg.ID) == 0 {
			s.handleNotification(msg.Method)
			return
		}
		result, rpcErr := s.handleRequest(ctx, msg)
		resp := srvEnvelope{JSONRPC: "2.0", ID: msg.ID, Result: result}
		if rpcErr != nil {
			resp.Error = rpcErr
			resp.Result = nil
		}
		s.writeEnvelope(resp)
	}()
}

func (s *Server) handleNotification(method string) {
	switch method {
	case "notifications/initialized":
		// Handshake complete; nothing to answer.
	}
}

func (s *Server) handleRequest(ctx context.Context, msg srvEnvelope) (json.RawMessage, *RPCError) {
	switch msg.Method {
	case "initialize":
		return rawJSON(map[string]any{
			"protocolVersion": ProtocolVersion,
			"capabilities": map[string]any{
				"tools":     map[string]any{},
				"resources": map[string]any{},
				"prompts":   map[string]any{},
			},
			"serverInfo": map[string]any{"name": "gedit", "version": ServerVersion},
		}), nil
	case "tools/list":
		return rawJSON(map[string]any{"tools": s.tools()}), nil
	case "tools/call":
		return s.handleToolCall(ctx, msg.Params)
	case "resources/list":
		return s.handleResourcesList()
	case "prompts/list":
		return rawJSON(map[string]any{"prompts": []any{}}), nil
	default:
		return nil, &RPCError{Code: -32601, Message: "method not found: " + msg.Method}
	}
}

// mcpTool is the public shape of one advertised tool.
type mcpTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

func (s *Server) tools() []mcpTool {
	out := make([]mcpTool, 0, len(agent.Registry))
	for _, act := range agent.Registry {
		props := map[string]any{}
		required := []string{}
		for _, p := range act.Params {
			props[p.Name] = map[string]any{
				"type":        schemaType(p.Type),
				"description": p.Hint,
			}
			if p.Required {
				required = append(required, p.Name)
			}
		}
		if !act.ReadOnly {
			props["apply"] = map[string]any{
				"type":        "boolean",
				"description": "显式 true 才落盘；默认 dry-run 只返回预览。",
				"default":     false,
			}
		}
		schema := map[string]any{
			"type":       "object",
			"properties": props,
			"required":   required,
		}
		schemaJSON, _ := json.Marshal(schema)
		out = append(out, mcpTool{Name: act.ID, Description: act.Description, InputSchema: schemaJSON})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func schemaType(agentType string) string {
	switch agentType {
	case "multiline", "select":
		return "string"
	default:
		return "string"
	}
}

type toolCallParams struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

// toolCallResult is the tools/call result envelope. DryRun is an extra flag
// MCP clients ignore; it keeps the dry-run boundary explicit in the payload.
type toolCallResult struct {
	Content []ContentBlock `json:"content"`
	IsError bool           `json:"isError"`
	DryRun  bool           `json:"dryRun"`
	Files   []string       `json:"files,omitempty"`
}

func (s *Server) handleToolCall(ctx context.Context, params json.RawMessage) (json.RawMessage, *RPCError) {
	var p toolCallParams
	if len(params) > 0 {
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &RPCError{Code: -32602, Message: "invalid arguments: " + err.Error()}
		}
	}
	act, ok := agent.Find(p.Name)
	if !ok {
		return nil, &RPCError{Code: -32602, Message: "unknown tool: " + p.Name}
	}

	args := map[string]string{}
	apply := false
	for k, v := range p.Arguments {
		if k == "apply" {
			apply, _ = v.(bool)
			continue
		}
		args[k] = argString(v)
	}

	plan, err := s.runner.Plan(p.Name, args)
	if err != nil {
		return rawJSON(toolCallResult{Content: []ContentBlock{{Type: "text", Text: err.Error()}}, IsError: true}), nil
	}

	if act.ReadOnly || !apply {
		// A read-only action is not a preview: only a deferred write earns the
		// dry-run marker, so a client reading a document sees its text alone.
		return rawJSON(toolCallResult{
			Content: []ContentBlock{{Type: "text", Text: planSummary(plan, !act.ReadOnly && !apply)}},
			DryRun:  !act.ReadOnly,
		}), nil
	}

	res, err := s.runner.Apply(plan)
	if err != nil {
		return rawJSON(toolCallResult{Content: []ContentBlock{{Type: "text", Text: err.Error()}}, IsError: true}), nil
	}
	return rawJSON(toolCallResult{
		Content: []ContentBlock{{Type: "text", Text: res.Message}},
		Files:   res.Files,
	}), nil
}

func (s *Server) handleResourcesList() (json.RawMessage, *RPCError) {
	var resources []Resource
	res, err := library.Scan(s.Root)
	if err != nil {
		// A broken library still answers the listing with an empty set rather
		// than killing the connection; the error surfaces through the tool
		// layer when a document is actually read.
		return rawJSON(map[string]any{"resources": resources}), nil
	}
	for _, f := range res.Files {
		if f.Kind == library.Unsupported {
			continue
		}
		resources = append(resources, Resource{
			URI:         "gedit://doc/" + url.PathEscape(f.Rel),
			Name:        f.Rel,
			Description: f.Title,
			MIMEType:    "text/markdown",
		})
	}
	sort.Slice(resources, func(i, j int) bool { return resources[i].URI < resources[j].URI })
	if resources == nil {
		resources = []Resource{}
	}
	return rawJSON(map[string]any{"resources": resources}), nil
}

// writeEnvelope serializes one response frame under the output mutex. The
// mutex covers the whole header+body write: two concurrent goroutines must
// never interleave Content-Length headers and JSON bodies.
func (s *Server) writeEnvelope(resp srvEnvelope) {
	data, err := json.Marshal(resp)
	if err != nil {
		return
	}
	s.outMu.Lock()
	defer s.outMu.Unlock()
	if s.lineMode {
		// Newline-delimited framing: one JSON object per line.
		_, _ = s.out.Write(append(data, '\n'))
		return
	}
	_ = WriteFrame(s.out, data)
}

func rawJSON(v any) json.RawMessage {
	data, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage("{}")
	}
	return data
}

func planSummary(plan agent.Plan, dryRun bool) string {
	var sb strings.Builder
	if dryRun {
		sb.WriteString("[dry-run] ")
	}
	sb.WriteString(plan.Action + ": " + plan.Message)
	for _, ch := range plan.Changes {
		sb.WriteString("\n- " + ch.Rel)
		if ch.Summary != "" {
			sb.WriteString(" — " + ch.Summary)
		}
	}
	return sb.String()
}

func argString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case float64:
		if t == math.Trunc(t) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'g', -1, 64)
	default:
		b, _ := json.Marshal(t)
		return string(b)
	}
}
