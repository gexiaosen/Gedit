package safety

import (
	"sync"
	"testing"
	"time"
)

func TestUndoStackLIFO(t *testing.T) {
	var u Undo
	if _, ok := u.Pop(); ok {
		t.Fatal("Pop on empty stack returned an entry")
	}
	if _, ok := u.Peek(); ok {
		t.Fatal("Peek on empty stack returned an entry")
	}
	if u.Len() != 0 {
		t.Fatalf("Len = %d, want 0", u.Len())
	}

	e1 := UndoEntry{Kind: KindRename, From: "a", To: "b", At: time.Now()}
	e2 := UndoEntry{Kind: KindDelete, From: "c", At: time.Now()}
	e3 := UndoEntry{Kind: KindCreate, To: "d", At: time.Now()}
	u.Push(e1)
	u.Push(e2)
	u.Push(e3)

	if u.Len() != 3 {
		t.Fatalf("Len = %d, want 3", u.Len())
	}
	top, ok := u.Peek()
	if !ok || top != e3 {
		t.Fatalf("Peek = %+v, %v; want e3", top, ok)
	}
	if u.Len() != 3 {
		t.Fatalf("Peek changed Len to %d", u.Len())
	}

	if e, ok := u.Pop(); !ok || e != e3 {
		t.Fatalf("Pop = %+v, %v; want e3", e, ok)
	}
	if e, ok := u.Pop(); !ok || e != e2 {
		t.Fatalf("Pop = %+v, %v; want e2", e, ok)
	}
	if e, ok := u.Pop(); !ok || e != e1 {
		t.Fatalf("Pop = %+v, %v; want e1", e, ok)
	}
	if _, ok := u.Pop(); ok {
		t.Fatal("Pop after emptying returned an entry")
	}
}

func TestUndoConcurrentPush(t *testing.T) {
	var u Undo
	const n = 200
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func(i int) {
			defer wg.Done()
			u.Push(UndoEntry{Kind: KindCreate, To: string(rune('0' + i))})
		}(i)
	}
	wg.Wait()
	if u.Len() != n {
		t.Fatalf("Len = %d, want %d after concurrent push", u.Len(), n)
	}
}
