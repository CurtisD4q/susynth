package plughost

import (
	"sync"
	"time"
)

// lineQueue is what a helper has said and nobody has read yet. It holds
// every line, however many: a line dropped could be the "ok" that ends an
// answer, and then every answer after it would be read as the one before.
// Its owner never waits on it either, so a helper that says a lot while
// nobody reads (the rest of a block nobody waited for) is never held up.
type lineQueue struct {
	mu    sync.Mutex
	items []string
	head  int
	ready chan struct{} // told when lines have come
}

func newLineQueue() *lineQueue { return &lineQueue{ready: make(chan struct{}, 1)} }

// push adds a line, at once.
func (q *lineQueue) push(l string) {
	q.mu.Lock()
	q.items = append(q.items, l)
	q.mu.Unlock()
	select {
	case q.ready <- struct{}{}:
	default:
	}
}

// pop is the oldest line not read, if there is one.
func (q *lineQueue) pop() (string, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.head == len(q.items) {
		return "", false
	}
	l := q.items[q.head]
	q.items[q.head] = ""
	q.head++
	if q.head == len(q.items) { // all read: start the slice again
		q.items, q.head = q.items[:0], 0
	}
	return l, true
}

// next is the oldest line not read, waiting until t fires for one to
// come; ok is false when none came in time. What has already come is
// always given, even when t has fired.
func (q *lineQueue) next(t <-chan time.Time) (string, bool) {
	for {
		if l, ok := q.pop(); ok {
			return l, true
		}
		select {
		case <-q.ready:
		case <-t:
			return q.pop() // a line may have come as the time ran out
		}
	}
}

// clear drops every line not read.
func (q *lineQueue) clear() {
	q.mu.Lock()
	q.items, q.head = q.items[:0], 0
	q.mu.Unlock()
}
