//go:build !unix

package safety

// pidExists on platforms without a signal-0 probe conservatively reports the
// holder alive; staleness there is decided by lock age alone.
func pidExists(pid int) bool {
	return true
}

// pidAlive matches pidExists on platforms without a process start time
// probe: pid reuse cannot be detected there, so liveness alone decides.
func pidAlive(pid int, ownerStart int64) bool {
	return pidExists(pid)
}

// processStartTicks is unavailable without /proc; the caller treats ok=false
// as "skip the start-time check".
func processStartTicks(pid int) (int64, bool) {
	return 0, false
}
