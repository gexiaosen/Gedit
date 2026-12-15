package main

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gexiaosen/gedit/internal/inbox"
	"github.com/gexiaosen/gedit/internal/safety"
)

// twoDocLibrary writes two Markdown notes in a fresh temporary library and
// returns its root.
func twoDocLibrary(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "甲.md"), []byte("# 甲\n\n内容甲。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "乙.md"), []byte("# 乙\n\n内容乙。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestSplitStateMachineAndPersistence(t *testing.T) {
	root := twoDocLibrary(t)
	a := newApp(root)
	if a.splitOn {
		t.Fatal("split starts closed")
	}

	a.toggleSplit()
	if !a.splitOn {
		t.Fatal("toggleSplit did not open the split")
	}
	if a.splitPane.hist == nil || a.splitPane.pinned == nil {
		t.Fatal("second pane keeps its own history and tabs")
	}
	a.toggleSplitOrientation()
	if !a.splitVertical {
		t.Fatal("orientation did not switch to stacked")
	}

	second, ok := a.fileByRel("乙.md")
	if !ok {
		t.Fatal("second document missing from scan")
	}
	a.splitRatio = 62
	if !a.openInPane(&a.splitPane, second.Path) {
		t.Fatal("openInPane failed")
	}
	if a.splitPane.active != second.Path {
		t.Fatalf("second pane active = %q", a.splitPane.active)
	}
	a.saveSession()

	// A fresh app restores the split layout, direction, ratio and the
	// second pane's tabs and active document from the session file.
	b := newApp(root)
	if !b.splitOn {
		t.Fatal("split not restored")
	}
	if !b.splitVertical {
		t.Fatal("split orientation not restored")
	}
	if b.splitRatio != 62 {
		t.Fatalf("split ratio = %v, want 62", b.splitRatio)
	}
	if b.splitPane.active != second.Path {
		t.Fatalf("restored second pane active = %q, want %q", b.splitPane.active, second.Path)
	}
	if len(b.splitPane.tabs) == 0 {
		t.Fatal("second pane tabs not restored")
	}

	b.closeSplit()
	if b.splitOn {
		t.Fatal("closeSplit did not close the split")
	}
}

func TestFocusPaneOpensSplitAndSwitchesFocus(t *testing.T) {
	root := twoDocLibrary(t)
	a := newApp(root)
	a.focusPane(1)
	if !a.splitOn || a.splitFocus != 1 {
		t.Fatal("focusPane(1) did not open the split on the second pane")
	}
	a.focusPane(0)
	if a.splitFocus != 0 {
		t.Fatal("focusPane(0) did not move focus back to the main pane")
	}
}

func TestSecondaryWindowSessionRoundtrip(t *testing.T) {
	root := twoDocLibrary(t)
	a := newApp(root)
	second, ok := a.fileByRel("乙.md")
	if !ok {
		t.Fatal("second document missing")
	}
	w := a.openNewWindow("乙.md")
	if w.pane.active != second.Path {
		t.Fatalf("new window active = %q, want %q", w.pane.active, second.Path)
	}
	if len(a.windows) != 1 {
		t.Fatalf("windows = %d, want 1", len(a.windows))
	}
	a.saveSession()

	// The secondary window is persisted as a session record; it is turned
	// back into a native window once the primary window exists.
	b := newApp(root)
	if len(b.pendingWindows) != 1 {
		t.Fatalf("pending windows = %d, want 1", len(b.pendingWindows))
	}
	if b.pendingWindows[0].Main.Active != second.Path {
		t.Fatalf("restored window active = %q", b.pendingWindows[0].Main.Active)
	}
}

func TestLockSharedAcrossWindowsReleasedOnLastClose(t *testing.T) {
	root := t.TempDir()
	lock, err := safety.Acquire(root, os.Getpid(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var g lockGuard
	g.attach(lock)
	g.add() // A second window opens over the same library.

	// The guard never acquires its own lock: a second Acquire for the same
	// library still fails with ErrLocked while the first lock is held.
	if _, err := safety.Acquire(root, os.Getpid()+1, time.Now()); !errors.Is(err, safety.ErrLocked) {
		t.Fatalf("second acquire = %v, want ErrLocked", err)
	}
	if !g.locked() {
		t.Fatal("guard reports the lock released before any window closed")
	}

	g.close() // The secondary window closes; the primary still needs the lock.
	if !g.locked() {
		t.Fatal("lock released when the secondary window closed")
	}
	if _, err := safety.Acquire(root, os.Getpid()+1, time.Now()); !errors.Is(err, safety.ErrLocked) {
		t.Fatalf("lock still held after secondary close: %v", err)
	}

	g.close() // The last window closes: the lock goes with it.
	if g.locked() {
		t.Fatal("lock not released on the last window close")
	}
}

func TestQuickNoteAppendsToInbox(t *testing.T) {
	root := t.TempDir()
	a := newApp(root)

	a.submitQuickNote("买牛奶")
	data, err := os.ReadFile(inbox.Path(root))
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	prefix := regexp.MustCompile(`^# 收件箱\n\n- \d{4}-\d{2}-\d{2} \d{2}:\d{2} 买牛奶\n$`)
	if !prefix.MatchString(got) {
		t.Errorf("first note = %q", got)
	}
	if a.quickDraft != "" {
		t.Error("draft not cleared after submit")
	}
	if a.noteStatus == "" {
		t.Error("success status missing")
	}

	a.submitQuickNote("第二件")
	data, _ = os.ReadFile(inbox.Path(root))
	got = string(data)
	if !strings.Contains(got, "买牛奶") || !strings.Contains(got, "第二件") {
		t.Errorf("second append overwrote the first note: %q", got)
	}
	if strings.Count(got, "- ") != 2 {
		t.Errorf("note lines = %d, want 2: %q", strings.Count(got, "- "), got)
	}
}

func TestQuickNoteBlankKeepsDraftAndFile(t *testing.T) {
	root := t.TempDir()
	a := newApp(root)
	a.quickDraft = "   "
	a.submitQuickNote(a.quickDraft)
	if _, err := os.Stat(inbox.Path(root)); !os.IsNotExist(err) {
		t.Fatal("blank note must not create the inbox")
	}
	if a.quickDraft == "" {
		t.Error("blank submit cleared the draft")
	}
}
