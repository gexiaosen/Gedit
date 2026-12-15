package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gexiaosen/gedit/internal/comment"
	"github.com/gexiaosen/gedit/internal/pins"
	"github.com/gexiaosen/gedit/internal/prefs"
	"github.com/gexiaosen/gedit/internal/safety"
)

// F05: a document moved across two mounted roots lands in the target root,
// its comment sidecar and pin record follow it, and the undo moves the whole
// thing back including the sidecar and pin.
func TestF05CrossRootMoveUndoSidecarAndPins(t *testing.T) {
	rootA := t.TempDir()
	rootB := t.TempDir()
	src := writeNavDoc(t, rootA, "甲.md", "# 甲\n\n正文\n")
	writeNavDoc(t, rootB, "乙.md", "# 乙\n")

	threads := []*comment.Thread{{
		ID:      "t1",
		Replies: []comment.Reply{{ID: "r1", Author: "我", At: time.Now().Unix(), Text: "确认措辞"}},
	}}
	if err := comment.SaveSidecar(rootA, "甲.md", threads); err != nil {
		t.Fatal(err)
	}
	if _, err := pins.Toggle(rootA, "甲.md", time.Now()); err != nil {
		t.Fatal(err)
	}

	a := newApp(rootA)
	a.mountRoot(rootB, "乙库")

	dst := filepath.Join(rootB, "收件箱")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	v := dragDoc{path: src, rel: "甲.md", root: rootA}
	a.moveDocTo(v, dst, "收件箱")
	if a.opErr != "" {
		t.Fatalf("cross-root move failed: %s", a.opErr)
	}

	moved := filepath.Join(dst, "甲.md")
	if _, err := os.Lstat(moved); err != nil {
		t.Fatalf("moved document missing: %v", err)
	}
	if _, err := os.Lstat(src); !os.IsNotExist(err) {
		t.Error("source document remains in root A")
	}
	if got := comment.LoadSidecar(rootB, "收件箱/甲.md"); len(got) == 0 {
		t.Error("comment sidecar did not follow the document to root B")
	}
	if _, err := os.Lstat(comment.SidecarPath(rootA, "甲.md")); !os.IsNotExist(err) {
		t.Error("old sidecar remains in root A")
	}
	if pins.Load(rootA).Has("甲.md") {
		t.Error("pin record remains in root A")
	}
	if !pins.Load(rootB).Has("收件箱/甲.md") {
		t.Error("pin record did not follow the document to root B")
	}

	a.undoLastFileOp()
	if _, err := os.Lstat(src); err != nil {
		t.Errorf("undo did not restore the source: %v", err)
	}
	if got := comment.LoadSidecar(rootA, "甲.md"); len(got) == 0 {
		t.Error("undo did not restore the comment sidecar to root A")
	}
	if !pins.Load(rootA).Has("甲.md") {
		t.Error("undo did not restore the pin record to root A")
	}
	if pins.Load(rootB).Has("收件箱/甲.md") {
		t.Error("undo left the pin record behind in root B")
	}
}

// F05: a cross-root drop onto a read-only target fails and leaves the source
// exactly where it was; no half-moved file appears.
func TestF05CrossRootReadOnlyTargetLeavesSource(t *testing.T) {
	rootA := t.TempDir()
	rootB := t.TempDir()
	src := writeNavDoc(t, rootA, "甲.md", "# 甲\n\n正文\n")
	writeNavDoc(t, rootB, "乙.md", "# 乙\n")

	ro := filepath.Join(rootB, "只读")
	if err := os.MkdirAll(ro, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(ro, 0o555)
	defer os.Chmod(ro, 0o755)

	a := newApp(rootA)
	a.mountRoot(rootB, "乙库")
	before, _ := os.Lstat(src)

	a.moveDocTo(dragDoc{path: src, rel: "甲.md", root: rootA}, ro, "只读")
	if a.opErr == "" {
		t.Error("read-only target should report a move failure")
	}
	after, _ := os.Lstat(src)
	if after == nil || before == nil || !os.SameFile(before, after) {
		t.Error("rejected cross-root move changed the source file")
	}
	if _, err := os.Lstat(filepath.Join(ro, "甲.md")); !os.IsNotExist(err) {
		t.Error("rejected move left a half-moved file in root B")
	}
}

// F05: a folder can be dropped onto another folder; a same-name clash and a
// drop into the folder's own subtree are rejected without touching the tree.
func TestF05FolderMoveConflictAndDescendantRejected(t *testing.T) {
	root := t.TempDir()
	srcFolder := filepath.Join(root, "项目")
	if err := os.MkdirAll(srcFolder, 0o755); err != nil {
		t.Fatal(err)
	}
	writeNavDoc(t, root, "项目/笔记.md", "# 笔记\n")
	parent := filepath.Join(root, "归档")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	clash := filepath.Join(parent, "项目")
	if err := os.MkdirAll(clash, 0o755); err != nil {
		t.Fatal(err)
	}

	a := newApp(root)
	v := dragFolder{path: srcFolder, rel: "项目", root: root}

	a.moveFolderTo(v, parent, "归档")
	if a.opErr == "" {
		t.Error("same-name folder clash should be rejected")
	}
	if _, err := os.Lstat(srcFolder); err != nil {
		t.Error("rejected conflict move removed the source folder")
	}

	// Dropping a folder into its own subtree is rejected even when the name
	// would be free.
	child := filepath.Join(srcFolder, "子目录")
	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatal(err)
	}
	a.moveFolderTo(v, child, "项目/子目录")
	if a.opErr == "" {
		t.Error("descendant drop should be rejected")
	}
	if _, err := os.Lstat(srcFolder); err != nil {
		t.Error("rejected descendant move removed the source folder")
	}

	// Removing the clash frees the destination; the folder then moves, and
	// the undo restores the tree to the source parent.
	_ = os.RemoveAll(clash)
	a.moveFolderTo(v, parent, "归档")
	if a.opErr != "" {
		t.Fatalf("folder move after clearing clash failed: %s", a.opErr)
	}
	if _, err := os.Lstat(filepath.Join(parent, "项目", "笔记.md")); err != nil {
		t.Errorf("moved folder children missing: %v", err)
	}
	a.undoLastFileOp()
	if _, err := os.Lstat(filepath.Join(srcFolder, "笔记.md")); err != nil {
		t.Errorf("folder undo did not restore the source tree: %v", err)
	}
}

// H02: the suggested budget follows the floor, the quarter-volume rule and the
// hard cap, independent of any on-disk state.
func TestH02SuggestedBudget(t *testing.T) {
	if got := suggestBudget(0); got != budgetSuggestFloor {
		t.Errorf("empty library floor = %d, want %d", got, budgetSuggestFloor)
	}
	if got := suggestBudget(160 << 20); got != 40<<20 {
		t.Errorf("quarter-volume suggestion = %d, want %d", got, 40<<20)
	}
	if got := suggestBudget(math.MaxInt64); got != prefs.MaxVersionBudgetBytes {
		t.Errorf("capped suggestion = %d, want %d", got, prefs.MaxVersionBudgetBytes)
	}
}

// H02: the over-budget status hint fires once per session; a second call does
// not rewrite the status, and the persisted configuration is untouched.
func TestH02BudgetHintShowsOnce(t *testing.T) {
	root := t.TempDir()
	a := newApp(root)

	seed := make([]byte, 33<<20)
	if _, err := (safety.Store{Root: root}).SnapshotPolicy("x.md", seed, safety.Policy{Retain: 5}); err != nil {
		t.Fatal(err)
	}
	a.budgetHintShown = false
	a.prefs.VersionBudgetBytes = 0

	a.maybeBudgetHint()
	if a.status == "" {
		t.Error("expected the one-time over-budget hint in the status bar")
	}
	a.status = ""
	a.maybeBudgetHint()
	if a.status != "" {
		t.Error("the over-budget hint fired a second time")
	}
	if a.prefs.VersionBudgetBytes != 0 {
		t.Error("the hint must not change the persisted budget")
	}
}
