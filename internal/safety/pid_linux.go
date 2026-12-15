//go:build linux

package safety

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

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
