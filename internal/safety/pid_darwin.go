//go:build darwin

package safety

import "golang.org/x/sys/unix"

// processStartTicks reads the process's start time through
// sysctl(kern.proc.pid), which KERN_PROC_PID fills with the live process's
// kinfo_proc. Darwin has no /proc, so this is the only way to tell a
// recycled pid from the process that actually wrote a lock.
//
// The value is returned in microseconds since the epoch rather than clock
// ticks: it is only ever compared with another value read the same way, so
// the unit matters only for being self-consistent.
func processStartTicks(pid int) (int64, bool) {
	if pid <= 0 {
		return 0, false
	}
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || kp == nil {
		return 0, false
	}
	tv := kp.Proc.P_starttime
	if tv.Sec == 0 && tv.Usec == 0 {
		return 0, false
	}
	return int64(tv.Sec)*1e6 + int64(tv.Usec), true
}
