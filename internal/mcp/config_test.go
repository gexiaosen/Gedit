package mcp

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigRoundTrip(t *testing.T) {
	root := t.TempDir()
	cfg := Config{Servers: []ServerConfig{
		{Name: "local", Command: "my-mcp", Args: []string{"--port", "8080"}, Env: map[string]string{"DEBUG": "1"}, Enabled: true},
		{Name: "off", Command: "other", Enabled: false},
	}}
	if err := SaveConfig(root, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Servers) != 2 || got.Servers[0].Name != "local" || !got.Servers[0].Enabled {
		t.Fatalf("config = %+v", got)
	}
	if got.Servers[0].Args[1] != "8080" || got.Servers[0].Env["DEBUG"] != "1" {
		t.Fatalf("args/env lost: %+v", got.Servers[0])
	}
	if got.Servers[1].Enabled {
		t.Fatal("disabled flag lost")
	}
}

func TestConfigMissingFileFallsBackEmpty(t *testing.T) {
	root := t.TempDir()
	cfg, err := LoadConfig(root)
	if err != nil {
		t.Fatalf("missing file should not error: %v", err)
	}
	if len(cfg.Servers) != 0 {
		t.Fatalf("config = %+v", cfg)
	}
}

func TestConfigBadJSONFallsBackEmpty(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".gedit"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := ConfigPath(root)
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(root)
	if err != ErrBadConfig {
		t.Fatalf("err = %v, want ErrBadConfig", err)
	}
	if len(cfg.Servers) != 0 {
		t.Fatalf("corrupt config must fall back to empty: %+v", cfg)
	}
}

func TestConfigSaveIsAtomicTarget(t *testing.T) {
	root := t.TempDir()
	if err := SaveConfig(root, Config{}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(ConfigPath(root))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}
}
