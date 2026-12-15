// Package autostart manages Gedit's "launch on login" registration. The
// registration itself is platform specific: a LaunchAgent plist on macOS and
// an XDG autostart .desktop entry on Linux. All target paths and the exec
// path are injectable, and every side effect goes through small function
// fields, so tests can write into temporary directories without touching a
// real user home.
package autostart

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/gexiaosen/gedit/internal/appver"
)

// Label is the LaunchAgent label registered on macOS.
const Label = "com.eason.gedit"

// ErrUnsupported is returned on platforms Gedit has no autostart contract
// for; the settings switch stays disabled there instead of failing loudly.
var ErrUnsupported = errors.New("autostart is not supported on this platform")

// Manager writes, removes and inspects the login registration. The zero
// value is not usable: construct it through Default or New with explicit
// paths.
type Manager struct {
	GOOS        string
	Exec        string
	Label       string
	PlistPath   string
	DesktopPath string

	// DebugBuild skips registration: development and prerelease builds must
	// not add the user's login items, even when the preference is on.
	DebugBuild bool

	// WriteFile, Remove and Run are seams tests replace with fakes. WriteFile
	// receives the final path, bytes and mode; Run wraps a launchctl call.
	WriteFile func(path string, data []byte, perm os.FileMode) error
	Remove    func(path string) error
	Run       func(name string, args ...string) error
	Log       func(format string, args ...any)
}

// New builds a manager with explicit target paths and executable. Empty
// paths fall back to the platform defaults resolved through Default.
func New(goos, exec, plistPath, desktopPath string) *Manager {
	m := &Manager{
		GOOS: goos, Exec: exec, Label: Label,
		PlistPath: plistPath, DesktopPath: desktopPath,
	}
	m.finalize()
	return m
}

// Default resolves the real manager for the current process: the executable
// path comes from os.Executable (os.Args[0] as a fallback), and the target
// paths honor GEDIT_AUTOSTART_PLIST / GEDIT_AUTOSTART_DESKTOP so tests and
// packaging can redirect them away from the real user directory.
func Default() *Manager {
	execPath, err := os.Executable()
	if err != nil || execPath == "" {
		execPath = os.Args[0]
	}
	home, _ := os.UserHomeDir()
	plist := filepath.Join(home, "Library", "LaunchAgents", Label+".plist")
	desktop := filepath.Join(home, ".config", "autostart", "gedit.desktop")
	if v := os.Getenv("GEDIT_AUTOSTART_PLIST"); v != "" {
		plist = v
	}
	if v := os.Getenv("GEDIT_AUTOSTART_DESKTOP"); v != "" {
		desktop = v
	}
	if v := os.Getenv("GEDIT_AUTOSTART_EXEC"); v != "" {
		execPath = v
	}
	m := New(runtime.GOOS, execPath, plist, desktop)
	if os.Getenv("GEDIT_DEBUG_BUILD") == "1" || appver.IsPrerelease() {
		m.DebugBuild = true
	}
	return m
}

func (m *Manager) finalize() {
	if m.Label == "" {
		m.Label = Label
	}
	if m.WriteFile == nil {
		m.WriteFile = os.WriteFile
	}
	if m.Remove == nil {
		m.Remove = os.Remove
	}
	if m.Run == nil {
		m.Run = func(name string, args ...string) error {
			cmd := exec.Command(name, args...)
			return cmd.Run()
		}
	}
	if m.Log == nil {
		m.Log = func(format string, args ...any) { log.Printf("autostart: "+format, args...) }
	}
}

// Supported reports whether the platform has a login registration Gedit
// can write.
func (m *Manager) Supported() bool {
	return m.GOOS == "darwin" || m.GOOS == "linux"
}

// RegisterAllowed reports whether this build may write a login registration.
// Unsupported platforms and debug/prerelease builds stay out of the user's
// login items; the preference is preserved for when a release build runs.
func (m *Manager) RegisterAllowed() bool {
	return m.Supported() && !m.DebugBuild
}

// Uninstall removes the registration and any leftover registration file. It is
// the cleanup an uninstaller or "disable forever" action calls; unlike
// Disable it also clears a stale entry that points at a missing executable.
func (m *Manager) Uninstall() error {
	if !m.Supported() {
		return ErrUnsupported
	}
	path := m.Target()
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if m.GOOS == "darwin" {
		m.unloadPlist(path)
	}
	if err := m.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Target returns the registration file for the platform, or an empty string
// when the platform is unsupported.
func (m *Manager) Target() string {
	switch m.GOOS {
	case "darwin":
		return m.PlistPath
	case "linux":
		return m.DesktopPath
	}
	return ""
}

// PlistContent renders the LaunchAgent plist for label and executable.
func PlistContent(label, exec string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
</dict>
</plist>
`, label, exec)
}

// DesktopContent renders the XDG autostart desktop entry for executable.
func DesktopContent(exec string) string {
	return fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Gedit
Exec="%s"
X-GNOME-Autostart-enabled=true
`, exec)
}

// desired returns the registration content and whether the platform knows
// one at all.
func (m *Manager) desired() (string, bool) {
	switch m.GOOS {
	case "darwin":
		return PlistContent(m.Label, m.Exec), true
	case "linux":
		return DesktopContent(m.Exec), true
	}
	return "", false
}

// Enable writes the registration. It is idempotent: when the existing file
// already carries the same content and points at the current executable, no
// rewrite happens. A path change (the app moved) is detected and the file is
// updated. LaunchAgent bootstrap is best effort: a failure is logged only.
func (m *Manager) Enable() error {
	if !m.Supported() {
		return ErrUnsupported
	}
	content, _ := m.desired()
	path := m.Target()
	if existing, err := os.ReadFile(path); err == nil && string(existing) == content {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := m.WriteFile(path, []byte(content), 0o644); err != nil {
		return err
	}
	if m.GOOS == "darwin" {
		m.bootstrapPlist(path)
	}
	return nil
}

// Disable removes the registration if it exists. Unload is best effort.
func (m *Manager) Disable() error {
	if !m.Supported() {
		return ErrUnsupported
	}
	path := m.Target()
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if m.GOOS == "darwin" {
		m.unloadPlist(path)
	}
	if err := m.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Enabled reports whether a registration file exists and points at the
// current executable. A stale entry from a previous install location
// counts as disabled, so Reconcile rewrites it.
func (m *Manager) Enabled() bool {
	if !m.Supported() {
		return false
	}
	path := m.Target()
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	s := string(data)
	switch m.GOOS {
	case "darwin":
		return strings.Contains(s, "<string>"+m.Exec+"</string>")
	case "linux":
		return strings.Contains(s, "Exec=\""+m.Exec+"\"") || strings.Contains(s, "Exec="+m.Exec)
	}
	return false
}

// Reconcile makes the registration match want: on it enables (rewriting a
// stale or missing entry), off it disables. Unsupported and debug builds are
// a no-op on the enable path, so a prerelease never touches login items.
func (m *Manager) Reconcile(want bool) error {
	if !m.Supported() {
		return nil
	}
	if want && !m.RegisterAllowed() {
		m.Log("autostart skipped: debug build or unsupported platform")
		return nil
	}
	if want {
		if m.Enabled() {
			return nil
		}
		return m.Enable()
	}
	return m.Disable()
}

func (m *Manager) bootstrapPlist(path string) {
	uid := "0"
	if u, err := user.Current(); err == nil {
		uid = u.Uid
	}
	if err := m.Run("launchctl", "bootstrap", "gui/"+uid, path); err != nil {
		m.Log("launchctl bootstrap: %v", err)
		if err := m.Run("launchctl", "load", path); err != nil {
			m.Log("launchctl load: %v", err)
		}
	}
}

func (m *Manager) unloadPlist(path string) {
	uid := "0"
	if u, err := user.Current(); err == nil {
		uid = u.Uid
	}
	if err := m.Run("launchctl", "bootout", "gui/"+uid, path); err != nil {
		m.Log("launchctl bootout: %v", err)
		if err := m.Run("launchctl", "unload", path); err != nil {
			m.Log("launchctl unload: %v", err)
		}
	}
}
