//go:build !unix

package safety

// pidExists on platforms without a signal-0 probe conservatively reports the
// holder alive; staleness there is decided by lock age alone.
func pidExists(pid int) bool {
	return true
}
