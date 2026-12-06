package plughost

import (
	"fmt"
	"testing"
	"time"
)

// Every line is kept, however many come before they are read: a dropped
// "ok" would make every later answer be read as the one before it.
func TestLineQueueKeepsEveryLine(t *testing.T) {
	q := newLineQueue()
	for i := 0; i < 5000; i++ {
		q.push(fmt.Sprint(i))
	}
	q.push("ok")
	never := make(chan time.Time)
	for i := 0; i < 5000; i++ {
		if l, ok := q.next(never); !ok || l != fmt.Sprint(i) {
			t.Fatalf("line %d: %q %v", i, l, ok)
		}
	}
	if l, _ := q.next(never); l != "ok" {
		t.Fatalf("the last line: %q", l)
	}
	// nothing more: next gives up when its time is up, and a line that
	// comes later is still there
	if _, ok := q.next(time.After(10 * time.Millisecond)); ok {
		t.Error("a line from nowhere")
	}
	go func() { time.Sleep(5 * time.Millisecond); q.push("late") }()
	if l, ok := q.next(time.After(time.Second)); !ok || l != "late" {
		t.Errorf("a line that comes while waiting: %q %v", l, ok)
	}
	q.push("a")
	q.clear()
	if _, ok := q.pop(); ok {
		t.Error("clear leaves nothing")
	}
}
