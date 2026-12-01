package audio

import (
	"errors"
	"sync"
)

// inQueue is where a system's input callback or polling loop leaves sound
// for Read: interleaved stereo, the newest half second of it. Older sound
// is dropped, so a reader that stalls catches up instead of falling behind.
type inQueue struct {
	mu     sync.Mutex
	more   *sync.Cond
	buf    []float32
	closed bool
}

const inQueueMax = 48000 / 2 * 2

func newInQueue() *inQueue {
	q := &inQueue{}
	q.more = sync.NewCond(&q.mu)
	return q
}

func (q *inQueue) put(p []float32) {
	q.mu.Lock()
	q.buf = append(q.buf, p...)
	if over := len(q.buf) - inQueueMax; over > 0 {
		over += over & 1
		q.buf = append(q.buf[:0], q.buf[over:]...)
	}
	q.mu.Unlock()
	q.more.Broadcast()
}

// read waits for sound, then gives as much as fits, in whole frames.
func (q *inQueue) read(frames []float32) (int, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.buf) < 2 && !q.closed {
		q.more.Wait()
	}
	if q.closed && len(q.buf) < 2 {
		return 0, errors.New("the input stream ended")
	}
	n := copy(frames[:len(frames)&^1], q.buf) &^ 1
	q.buf = append(q.buf[:0], q.buf[n:]...)
	return n, nil
}

func (q *inQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.more.Broadcast()
}
