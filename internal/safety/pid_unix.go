//go:build unix

package safety

import (
	"fmt"
	"os"
	"strconv"
	"strings"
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

// processStartTicks reads the process's start time in clock ticks since boot
// from /proc/<pid>/stat (the 22nd field). ok is false when /proc is
// unavailable, so the caller falls back to signal-0 liveness.
func processStartTicks(pid int) (int64, bool) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, false
	}
	// comm is wrapped in parentheses and may itself contain spaces or
	// parentheses, so split after the last ')'.
	close := strings.LastIndexByte(string(data), ')')
	if close < 0 {
		return 0, false
	}
	fields := strings.Fields(string(data[close+1:]))
	// After comm: state(1) ppid(2) ... starttime is the 20th tail field,
	// i.e. the 22nd field of the whole record.
	const starttimeField = 19
	if len(fields) <= starttimeField {
		return 0, false
	}
	ticks, err := strconv.ParseInt(fields[starttimeField], 10, 64)
	if err != nil {
		return 0, false
	}
	return ticks, true
}
