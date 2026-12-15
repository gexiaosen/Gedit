//go:build unix

package safety

import (
	"syscall"
)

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

// pidAlive reports whether pid is the holder recorded in a lock. A pid can
// exist after its holder died because the number was reused, so when the lock
// recorded a start time it must match the live process's start time too.
// ownerStart <= 0 means the lock predates start-time recording; then liveness
// alone decides.
func pidAlive(pid int, ownerStart int64) bool {
	if !pidExists(pid) {
		return false
	}
	if ownerStart <= 0 {
		return true
	}
	live, ok := processStartTicks(pid)
	if !ok {
		return true
	}
	return live == ownerStart
}
