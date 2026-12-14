package safety

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ErrLocked means the library root already holds a live lock from another
// instance.
var ErrLocked = errors.New("gedit: library is locked by another instance")

// ErrNotOwner means Release was asked to drop a lock held by another
// process.
var ErrNotOwner = errors.New("gedit: lock is held by another process")

// lockStaleAfter is how old a lock may be before its holder is presumed
// gone. A lock older than this, or whose pid no longer exists, may be taken
// over by the next Acquire.
const lockStaleAfter = 24 * time.Hour

// Lock is the single-instance lock Acquire took out. The lock file on disk
// is the source of truth, so two goroutines or two processes inside the same
// executable still contend through the file rather than an in-memory flag.
type Lock struct {
	path string
	pid  int
}

// Acquire takes the single-instance lock for root. A lock still held by a
// live process and younger than lockStaleAfter makes it return ErrLocked. A
// stale lock — holder pid gone, or older than 24h — is removed once and the
// exclusive create is retried once.
func Acquire(root string, pid int, now time.Time) (*Lock, error) {
	meta := filepath.Join(root, ".gedit")
	if err := os.MkdirAll(meta, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(meta, "lock")
	start, _ := processStartTicks(pid)
	content := []byte(fmt.Sprintf("%d %d %d\n", pid, start, now.UnixNano()))

	l, err := createLockFile(path, pid, content)
	if err == nil {
		return l, nil
	}
	if !errors.Is(err, os.ErrExist) {
		return nil, err
	}

	owner, ownerStart, at, ok := readLockFile(path)
	if ok && !staleLock(owner, ownerStart, at, now) {
		return nil, ErrLocked
	}

	// Stale (or unreadable): drop it and retry the exclusive create once.
	_ = os.Remove(path)
	l, err = createLockFile(path, pid, content)
	if errors.Is(err, os.ErrExist) {
		return nil, ErrLocked
	}
	if err != nil {
		return nil, err
	}
	return l, nil
}

// Release removes the lock, but only if it still belongs to this Lock. A
// lock held by someone else — including an instance that took over a stale
// lock — is left alone and returns ErrNotOwner. A lock that is already gone
// releases cleanly.
func (l *Lock) Release() error {
	if _, err := os.ReadFile(l.path); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	owner, _, _, ok := readLockFile(l.path)
	if !ok || owner != l.pid {
		return ErrNotOwner
	}
	return os.Remove(l.path)
}

func createLockFile(path string, pid int, content []byte) (*Lock, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	if _, err := f.Write(content); err != nil {
		f.Close()
		os.Remove(path)
		return nil, err
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return nil, err
	}
	return &Lock{path: path, pid: pid}, nil
}

// readLockFile parses a lock file. The modern format records the holder's
// pid, its process start time in clock ticks and the lock time; an older
// two-field lock has no start time, in which case ownerStart is zero and the
// pid-reuse check is skipped.
func readLockFile(path string) (pid int, ownerStart int64, at time.Time, ok bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, time.Time{}, false
	}
	fields := strings.Fields(string(b))
	if len(fields) < 2 {
		return 0, 0, time.Time{}, false
	}
	pid, err = strconv.Atoi(fields[0])
	if err != nil {
		return 0, 0, time.Time{}, false
	}
	switch len(fields) {
	case 2:
		nanos, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return 0, 0, time.Time{}, false
		}
		return pid, 0, time.Unix(0, nanos), true
	default:
		ownerStart, err = strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return 0, 0, time.Time{}, false
		}
		nanos, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil {
			return 0, 0, time.Time{}, false
		}
		return pid, ownerStart, time.Unix(0, nanos), true
	}
}

// staleLock reports whether a lock held by pid can be taken over. The holder
// is gone when its pid no longer exists, or when the pid was reused: the
// live process's start time no longer matches the one recorded in the lock.
func staleLock(pid int, ownerStart int64, at time.Time, now time.Time) bool {
	return now.Sub(at) > lockStaleAfter || !pidAlive(pid, ownerStart)
}
