package safety

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func lockPath(t *testing.T, root string) string {
	t.Helper()
	return filepath.Join(root, ".gedit", "lock")
}

func writeLock(t *testing.T, root string, pid int, at time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, ".gedit"), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	content := []byte(fmt.Sprintf("%d %d\n", pid, at.UnixNano()))
	if err := os.WriteFile(lockPath(t, root), content, 0o644); err != nil {
		t.Fatalf("WriteFile lock: %v", err)
	}
}

func TestAcquireExclusiveReturnsErrLocked(t *testing.T) {
	root := t.TempDir()
	now := time.Now()

	first, err := Acquire(root, os.Getpid(), now)
	if err != nil {
		t.Fatalf("first Acquire: %v", err)
	}
	defer first.Release()

	if _, err := Acquire(root, os.Getpid()+1, now); !errors.Is(err, ErrLocked) {
		t.Fatalf("second Acquire = %v, want ErrLocked", err)
	}
}

// TestStaleLockDetectsPidReuse reproduces P2-5: a live pid whose recorded
// process start time does not match the lock holder's means the pid was
// recycled after the holder died; the lock must be treated stale even
// though signal 0 succeeds.
func TestStaleLockDetectsPidReuse(t *testing.T) {
	pid := os.Getpid()

	// Live pid, but the start time recorded in the lock belongs to a dead
	// process: pid reuse.
	if !staleLock(pid, 1, time.Now().Add(-time.Minute), time.Now()) {
		t.Error("pid 存活但启动时间不符，应判为 stale（pid 复用）")
	}

	start, ok := processStartTicks(pid)
	if !ok {
		t.Skip("/proc 不可用，跳过启动时间一致性校验")
	}
	if staleLock(pid, start, time.Now(), time.Now()) {
		t.Error("同一进程且启动时间一致，不应判为 stale")
	}
	if !staleLock(999999, start, time.Now(), time.Now().Add(-time.Minute)) {
		t.Error("pid 已退出应判 stale")
	}
}

// TestAcquireTakesOverReusedPidLock writes a lock whose holder pid is alive
// now but whose recorded start time never matches, then Acquire must take
// it over instead of returning ErrLocked.
func TestAcquireTakesOverReusedPidLock(t *testing.T) {
	root := t.TempDir()
	now := time.Now()

	if err := os.MkdirAll(filepath.Join(root, ".gedit"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := []byte(fmt.Sprintf("%d %d %d\n", os.Getpid(), 1, now.Add(-time.Minute).UnixNano()))
	if err := os.WriteFile(lockPath(t, root), content, 0o644); err != nil {
		t.Fatal(err)
	}

	l, err := Acquire(root, os.Getpid()+1, now)
	if err != nil {
		t.Fatalf("pid 复用留下的旧锁应被接管: %v", err)
	}
	defer l.Release()
}

func TestReleaseFreesLock(t *testing.T) {
	root := t.TempDir()
	now := time.Now()

	first, err := Acquire(root, os.Getpid(), now)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	if err := first.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if _, err := os.Stat(lockPath(t, root)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lock still on disk, stat = %v", err)
	}

	second, err := Acquire(root, os.Getpid(), now)
	if err != nil {
		t.Fatalf("Acquire after Release: %v", err)
	}
	second.Release()
}

func TestStaleLockTakenOver(t *testing.T) {
	now := time.Now()
	deadPid := 2147483647

	cases := []struct {
		name string
		pid  int
		at   time.Time
	}{
		{"older than 24h", os.Getpid(), now.Add(-25 * time.Hour)},
		{"holder pid gone", deadPid, now},
		{"unreadable content", 0, now},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if tc.name == "unreadable content" {
				if err := os.MkdirAll(filepath.Join(root, ".gedit"), 0o755); err != nil {
					t.Fatalf("MkdirAll: %v", err)
				}
				if err := os.WriteFile(lockPath(t, root), []byte("not a lock"), 0o644); err != nil {
					t.Fatalf("WriteFile: %v", err)
				}
			} else {
				writeLock(t, root, tc.pid, tc.at)
			}

			const newPid = 4321
			l, err := Acquire(root, newPid, now)
			if err != nil {
				t.Fatalf("Acquire stale: %v", err)
			}
			defer l.Release()

			b, err := os.ReadFile(lockPath(t, root))
			if err != nil {
				t.Fatalf("Read new lock: %v", err)
			}
			fields := strings.Fields(string(b))
			gotPid, _ := strconv.Atoi(fields[0])
			if gotPid != newPid {
				t.Fatalf("lock pid = %d, want takeover pid %d", gotPid, newPid)
			}
		})
	}
}

func TestReleaseDoesNotDropForeignLock(t *testing.T) {
	root := t.TempDir()
	now := time.Now()

	first, err := Acquire(root, os.Getpid(), now)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}

	// Another instance takes over: the lock file now names a foreign pid.
	writeLock(t, root, 998877, now)

	if err := first.Release(); !errors.Is(err, ErrNotOwner) {
		t.Fatalf("Release = %v, want ErrNotOwner", err)
	}
	if _, err := os.Stat(lockPath(t, root)); err != nil {
		t.Errorf("foreign lock was removed: %v", err)
	}
	os.Remove(lockPath(t, root))
}

func TestReleaseAlreadyGoneIsClean(t *testing.T) {
	root := t.TempDir()
	l, err := Acquire(root, os.Getpid(), time.Now())
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	os.Remove(lockPath(t, root))
	if err := l.Release(); err != nil {
		t.Fatalf("Release after external removal: %v", err)
	}
}
