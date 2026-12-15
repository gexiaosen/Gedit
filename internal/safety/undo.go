package safety

import (
	"sync"
	"time"
)

// Undo entry kinds.
const (
	KindRename  = "rename"
	KindDelete  = "delete"
	KindRestore = "restore"
	KindCreate  = "create"
)

// UndoEntry records one reversible file operation for the undo stack.
// From and To hold the operation's endpoints; which one matters depends on
// Kind. For a cross-library move, FromRoot/ToRoot and FromRel/ToRel identify
// the two sides so the undo can relocate the comment sidecar and pin record
// back to the originating library; Sidecar reports whether a sidecar moved
// and IsDir reports a folder move.
type UndoEntry struct {
	Kind     string
	From     string
	To       string
	FromRoot string
	ToRoot   string
	FromRel  string
	ToRel    string
	Sidecar  bool
	IsDir    bool
	At       time.Time
}

// Undo is a mutex-guarded LIFO stack of UndoEntry. The zero value is ready
// to use.
type Undo struct {
	mu    sync.Mutex
	stack []UndoEntry
}

// Push adds e to the top of the stack.
func (u *Undo) Push(e UndoEntry) {
	u.mu.Lock()
	u.stack = append(u.stack, e)
	u.mu.Unlock()
}

// Pop removes and returns the top entry. It returns ok=false on an empty
// stack.
func (u *Undo) Pop() (UndoEntry, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	n := len(u.stack)
	if n == 0 {
		return UndoEntry{}, false
	}
	e := u.stack[n-1]
	u.stack = u.stack[:n-1]
	return e, true
}

// Peek returns the top entry without removing it. It returns ok=false on an
// empty stack.
func (u *Undo) Peek() (UndoEntry, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	n := len(u.stack)
	if n == 0 {
		return UndoEntry{}, false
	}
	return u.stack[n-1], true
}

// Len returns the number of entries on the stack.
func (u *Undo) Len() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return len(u.stack)
}
