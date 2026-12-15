package mcp

import "encoding/json"

// ProtocolVersion is the MCP handshake version this client speaks.
const ProtocolVersion = "2024-11-05"

// RPCError is the error object carried by a JSON-RPC 2.0 response.
type RPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// Error implements the error interface.
func (e *RPCError) Error() string {
	if e == nil {
		return ""
	}
	if e.Code != 0 {
		return "mcp: rpc error " + itoa(e.Code) + ": " + e.Message
	}
	return "mcp: " + e.Message
}

// IsUnsupported reports whether the server rejected a method as unknown,
// which the panel renders as "不支持" instead of a hard failure.
func (e *RPCError) IsUnsupported() bool {
	return e != nil && e.Code == -32601
}

// Tool is one callable tool advertised by an MCP server. InputSchema is the
// raw JSON Schema object; the panel simplifies it for display and the CLI
// passes arguments straight through to tools/call.
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
}

// Resource is one readable resource advertised by a server.
type Resource struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description"`
	MIMEType    string `json:"mimeType,omitempty"`
}

// PromptArgument describes one parameter of a prompt template.
type PromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Required    bool   `json:"required"`
}

// Prompt is one prompt template advertised by a server.
type Prompt struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Arguments   []PromptArgument `json:"arguments,omitempty"`
}

// ContentBlock is one piece of a tool-call or prompt result. Text blocks
// are rendered as plain text; every block arrives from an external server, so
// the panel treats it strictly as untrusted display text and never executes
// it or feeds it back into a file path.
type ContentBlock struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
	Data string `json:"data,omitempty"`
}

// CallResult is the normalized result of tools/call.
type CallResult struct {
	Content []ContentBlock `json:"content"`
	IsError bool           `json:"isError"`
	// Raw is the untouched server response, kept for the CLI --json output.
	Raw json.RawMessage `json:"-"`
}

// Text joins the text blocks of a result into one display string.
func (r CallResult) Text() string {
	var b []byte
	for _, c := range r.Content {
		if c.Type == "text" {
			b = append(b, c.Text...)
			b = append(b, '\n')
		}
	}
	return string(b)
}

// List wrappers used to decode the result envelopes of the listing methods.

type toolsResult struct {
	Tools []Tool `json:"tools"`
}

type resourcesResult struct {
	Resources []Resource `json:"resources"`
}

type promptsResult struct {
	Prompts []Prompt `json:"prompts"`
}

type callToolResult struct {
	Content []ContentBlock `json:"content"`
	IsError bool           `json:"isError"`
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
