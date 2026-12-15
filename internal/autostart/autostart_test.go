package autostart

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newFake(t *testing.T, goos, exec string) (*Manager, *int) {
	t.Helper()
	dir := t.TempDir()
	m := New(goos, exec, filepath.Join(dir, "agent.plist"), filepath.Join(dir, "autostart.desktop"))
	writes := 0
	m.WriteFile = func(path string, data []byte, perm os.FileMode) error {
		writes++
		return os.WriteFile(path, data, perm)
	}
	m.Run = func(name string, args ...string) error { return nil }
	m.Log = func(string, ...any) {}
	return m, &writes
}

func TestPlistAndDesktopContent(t *testing.T) {
	plist := PlistContent("com.eason.gedit", "/Applications/Gedit.app/Contents/MacOS/gedit")
	for _, want := range []string{"<key>Label</key>", "<string>com.eason.gedit</string>",
		"<key>ProgramArguments</key>", "/Applications/Gedit.app/Contents/MacOS/gedit", "<key>RunAtLoad</key>", "<true/>"} {
		if !strings.Contains(plist, want) {
			t.Errorf("plist missing %q", want)
		}
	}
	desk := DesktopContent("/usr/bin/gedit")
	for _, want := range []string{"[Desktop Entry]", "Type=Application", `Exec="/usr/bin/gedit"`, "X-GNOME-Autostart-enabled=true"} {
		if !strings.Contains(desk, want) {
			t.Errorf("desktop missing %q", want)
		}
	}
}

func TestEnableIdempotentDarwin(t *testing.T) {
	m, writes := newFake(t, "darwin", "/opt/gedit")
	if err := m.Enable(); err != nil {
		t.Fatal(err)
	}
	if !m.Enabled() {
		t.Fatal("manager should report enabled after Enable")
	}
	if err := m.Enable(); err != nil {
		t.Fatal(err)
	}
	if *writes != 1 {
		t.Fatalf("second Enable must not rewrite the file, writes = %d", *writes)
	}
	if err := m.Disable(); err != nil {
		t.Fatal(err)
	}
	if m.Enabled() {
		t.Fatal("manager should report disabled after Disable")
	}
	if _, err := os.Stat(m.Target()); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("registration file must be removed")
	}
}

func TestLinuxDesktopEntry(t *testing.T) {
	m, _ := newFake(t, "linux", "/usr/local/bin/gedit")
	if err := m.Enable(); err != nil {
		t.Fatal(err)
	}
	if !m.Enabled() {
		t.Fatal("linux manager should report enabled")
	}
	data, _ := os.ReadFile(m.Target())
	if !strings.Contains(string(data), "Exec=\"/usr/local/bin/gedit\"") {
		t.Fatalf("desktop Exec not quoted: %s", data)
	}
	if err := m.Disable(); err != nil {
		t.Fatal(err)
	}
}

func TestExecPathChangeTriggersRewrite(t *testing.T) {
	dir := t.TempDir()
	old := New("darwin", "/old/location/gedit", filepath.Join(dir, "a.plist"), "")
	old.WriteFile = os.WriteFile
	old.Run = func(string, ...string) error { return nil }
	old.Log = func(string, ...any) {}
	if err := old.Enable(); err != nil {
		t.Fatal(err)
	}
	fresh := New("darwin", "/new/location/gedit", filepath.Join(dir, "a.plist"), "")
	fresh.WriteFile = os.WriteFile
	fresh.Run = func(string, ...string) error { return nil }
	fresh.Log = func(string, ...any) {}
	if fresh.Enabled() {
		t.Fatal("stale exec path must count as disabled")
	}
	if err := fresh.Reconcile(true); err != nil {
		t.Fatal(err)
	}
	if !fresh.Enabled() {
		t.Fatal("reconcile must rewrite the registration to the current exec")
	}
}

func TestUnsupportedPlatformIsNoOp(t *testing.T) {
	m, _ := newFake(t, "windows", "C:\\gedit.exe")
	if m.Supported() {
		t.Fatal("windows must be unsupported")
	}
	if err := m.Enable(); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Enable = %v, want ErrUnsupported", err)
	}
	if err := m.Reconcile(true); err != nil {
		t.Fatalf("Reconcile on unsupported must be a no-op, got %v", err)
	}
	if m.Enabled() {
		t.Fatal("unsupported manager must report disabled")
	}
}
