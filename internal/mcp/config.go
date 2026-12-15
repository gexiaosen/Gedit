package mcp

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/gexiaosen/gedit/internal/safety"
)

// ServerConfig is one external MCP server entry in mcp.json. Command runs as
// a subprocess; args and env are passed verbatim. Disabled servers are listed
// but never started.
type ServerConfig struct {
	Name    string            `json:"name"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env,omitempty"`
	Enabled bool              `json:"enabled"`
}

// Config is the whole on-disk MCP configuration: a flat list of servers.
type Config struct {
	Servers []ServerConfig `json:"servers"`
}

// ConfigPath returns the mcp.json path for a library root:
// <library>/.gedit/mcp.json.
func ConfigPath(root string) string {
	return filepath.Join(root, ".gedit", "mcp.json")
}

// ErrBadConfig means mcp.json exists but cannot be parsed. LoadConfig still
// returns an empty configuration instead of failing the editor; callers that
// care can surface the error in the settings panel.
var ErrBadConfig = errors.New("mcp: cannot parse mcp.json")

// LoadConfig reads mcp.json. A missing file means no servers; a corrupt file
// falls back to an empty configuration and reports ErrBadConfig.
func LoadConfig(root string) (Config, error) {
	var cfg Config
	data, err := os.ReadFile(ConfigPath(root))
	if err != nil {
		if os.IsNotExist(err) {
			return Config{}, nil
		}
		return Config{}, err
	}
	if len(bytesTrimSpace(data)) == 0 {
		return Config{}, nil
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, ErrBadConfig
	}
	for i := range cfg.Servers {
		if cfg.Servers[i].Args == nil {
			cfg.Servers[i].Args = []string{}
		}
	}
	return cfg, nil
}

// SaveConfig writes mcp.json through a sibling temp file that is renamed into
// place, matching the crash-safe writes used elsewhere in the library.
func SaveConfig(root string, cfg Config) error {
	if cfg.Servers == nil {
		cfg.Servers = []ServerConfig{}
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return safety.WriteFileAtomic(ConfigPath(root), data)
}

// bytesTrimSpace is a tiny helper kept local so config.go stays dependency
// free apart from encoding/json and the safety atomic writer.
func bytesTrimSpace(b []byte) []byte {
	start, end := 0, len(b)
	for start < end && (b[start] == ' ' || b[start] == '\t' || b[start] == '\n' || b[start] == '\r') {
		start++
	}
	for end > start && (b[end-1] == ' ' || b[end-1] == '\t' || b[end-1] == '\n' || b[end-1] == '\r') {
		end--
	}
	return b[start:end]
}
