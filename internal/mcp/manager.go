package mcp

import (
	"context"
	"errors"
	"sync"
	"time"
)

// State constants for ServerStatus.State, rendered in the panel and CLI.
const (
	StateDisabled  = "disabled"
	StateConnected = "connected"
	StateError     = "error"
)

// Status is the panel/CLI view of one configured server: its connection
// state, diagnostics and whatever listings the server exposed.
type Status struct {
	Name      string     `json:"name"`
	Enabled   bool       `json:"enabled"`
	Connected bool       `json:"connected"`
	State     string     `json:"state"`
	Detail    string     `json:"detail,omitempty"`
	Tools     []Tool     `json:"tools,omitempty"`
	Resources []Resource `json:"resources,omitempty"`
	Prompts   []Prompt   `json:"prompts,omitempty"`
	// ResourcesUnsupported / PromptsUnsupported record that the server does
	// not implement the listing method, so the panel shows "不支持" rather
	// than an empty-but-supported list.
	ResourcesUnsupported bool `json:"resourcesUnsupported,omitempty"`
	PromptsUnsupported   bool `json:"promptsUnsupported,omitempty"`
}

// Manager owns the live clients for one library and keeps them cached across
// refreshes. It never executes anything returned by a server; tool results
// are exposed to callers as text only.
type Manager struct {
	Root    string
	Timeout time.Duration

	mu      sync.Mutex
	clients map[string]*Client
}

// NewManager returns a manager bound to library root root.
func NewManager(root string) *Manager {
	return &Manager{Root: root, Timeout: DefaultCallTimeout, clients: map[string]*Client{}}
}

// Load reads mcp.json. A corrupt file falls back to an empty configuration;
// the returned error is surfaced by the settings panel, not fatal.
func (m *Manager) Load() (Config, error) {
	return LoadConfig(m.Root)
}

// Save writes mcp.json atomically.
func (m *Manager) Save(cfg Config) error {
	return SaveConfig(m.Root, cfg)
}

// Connect returns a live client for the named server, reusing a cached
// connection when it has not exited yet.
func (m *Manager) Connect(ctx context.Context, name string) (*Client, error) {
	cfg, _ := LoadConfig(m.Root)
	var sc ServerConfig
	found := false
	for _, s := range cfg.Servers {
		if s.Name == name {
			sc, found = s, true
			break
		}
	}
	if !found {
		return nil, errors.New("mcp: unknown server: " + name)
	}

	m.mu.Lock()
	if old, ok := m.clients[name]; ok {
		if alive(old) {
			m.mu.Unlock()
			return old, nil
		}
		old.Close()
		delete(m.clients, name)
	}
	m.mu.Unlock()

	c, err := Dial(ctx, sc, WithTimeout(m.Timeout))
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.clients[name] = c
	m.mu.Unlock()
	return c, nil
}

// Refresh connects every enabled server (reusing cached clients) and collects
// its listings. Disabled servers are reported without being started.
func (m *Manager) Refresh(ctx context.Context) []Status {
	cfg, _ := LoadConfig(m.Root)
	out := make([]Status, 0, len(cfg.Servers))
	for _, sc := range cfg.Servers {
		st := Status{Name: sc.Name, Enabled: sc.Enabled}
		if !sc.Enabled {
			m.disconnect(sc.Name)
			st.State = StateDisabled
			out = append(out, st)
			continue
		}
		c, err := m.Connect(ctx, sc.Name)
		if err != nil {
			st.State = StateError
			st.Detail = err.Error()
			if c != nil {
				if tail := c.Stderr(); tail != "" {
					st.Detail += "\nstderr: " + tail
				}
				c.Close()
			}
			out = append(out, st)
			continue
		}
		st.Connected = true
		st.State = StateConnected

		if tools, err := c.ListTools(ctx); err == nil {
			st.Tools = tools
		} else if !unsupported(err) {
			st.Detail = appendDetail(st.Detail, "tools/list: "+err.Error())
		}
		if res, err := c.ListResources(ctx); err == nil {
			st.Resources = res
		} else {
			st.ResourcesUnsupported = unsupported(err)
		}
		if pr, err := c.ListPrompts(ctx); err == nil {
			st.Prompts = pr
		} else {
			st.PromptsUnsupported = unsupported(err)
		}
		out = append(out, st)
	}
	return out
}

// CloseAll disconnects every cached client.
func (m *Manager) CloseAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for name, c := range m.clients {
		c.Close()
		delete(m.clients, name)
	}
}

func (m *Manager) disconnect(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.clients[name]; ok {
		c.Close()
		delete(m.clients, name)
	}
}

func alive(c *Client) bool {
	select {
	case <-c.done:
		return false
	default:
		return true
	}
}

func unsupported(err error) bool {
	rpc, ok := err.(*RPCError)
	return ok && rpc.IsUnsupported()
}

func appendDetail(prev, next string) string {
	if prev == "" {
		return next
	}
	return prev + "; " + next
}
