package autostart

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDebugBuildSkipsRegistration(t *testing.T) {
	dir := t.TempDir()
	m := New("linux", "/opt/gedit",
		filepath.Join(dir, "agent.plist"), filepath.Join(dir, "autostart.desktop"))
	writes := 0
	m.WriteFile = func(path string, data []byte, perm os.FileMode) error {
		writes++
		return os.WriteFile(path, data, perm)
	}
	m.Run = func(string, ...string) error { return nil }
	m.Log = func(string, ...any) {}
	m.DebugBuild = true

	if err := m.Reconcile(true); err != nil {
		t.Fatal(err)
	}
	if writes != 0 {
		t.Fatalf("debug build wrote %d registration files, want 0", writes)
	}
	if m.Enabled() {
		t.Fatal("debug build must not report registered")
	}
}

func TestUninstallRemovesRegistration(t *testing.T) {
	dir := t.TempDir()
	desktop := filepath.Join(dir, "autostart.desktop")
	m := New("linux", "/opt/gedit", filepath.Join(dir, "agent.plist"), desktop)
	m.WriteFile = os.WriteFile
	m.Run = func(string, ...string) error { return nil }
	m.Log = func(string, ...any) {}

	if err := m.Enable(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(desktop); err != nil {
		t.Fatalf("registration missing before uninstall: %v", err)
	}
	if err := m.Uninstall(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(desktop); !os.IsNotExist(err) {
		t.Fatal("uninstall did not remove the registration file")
	}
	if m.Enabled() {
		t.Fatal("manager still reports registered after uninstall")
	}
}

func TestUninstallMissingIsNoOp(t *testing.T) {
	dir := t.TempDir()
	m := New("linux", "/opt/gedit",
		filepath.Join(dir, "agent.plist"), filepath.Join(dir, "autostart.desktop"))
	m.Remove = os.Remove
	if err := m.Uninstall(); err != nil {
		t.Fatalf("uninstall of a missing registration must be a no-op: %v", err)
	}
}
