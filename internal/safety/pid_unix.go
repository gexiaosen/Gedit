//go:build unix

package safety

import "syscall"

// pidExists reports whether pid still has a process alive. Signal 0 probes
// existence without sending anything; EPERM means the process exists but is
// owned by someone else.
func pidExists(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}
