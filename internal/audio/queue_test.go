package audio

import (
	"testing"
	"time"
)

// The queue the macOS and Windows inputs leave sound in gives it in order,
// in whole frames, keeps only the newest half second, and lets a waiting
// reader go when the input closes.
func TestInQueue(t *testing.T) {
	q := newInQueue()
	q.put([]float32{1, 2, 3, 4, 5, 6})
	p := make([]float32, 5)
	if n, err := q.read(p); n != 4 || err != nil || p[3] != 4 {
		t.Fatalf("read %d %v %v", n, err, p)
	}
	if n, _ := q.read(p); n != 2 || p[0] != 5 {
		t.Fatalf("the rest: %d %v", n, p)
	}
	big := make([]float32, inQueueMax+10)
	big[len(big)-2] = 9
	q.put(big)
	all := make([]float32, inQueueMax+100)
	if n, _ := q.read(all); n != inQueueMax || all[n-2] != 9 {
		t.Fatalf("kept %d, want the newest %d", n, inQueueMax)
	}
	done := make(chan error)
	go func() { _, err := q.read(p); done <- err }()
	time.Sleep(10 * time.Millisecond)
	q.close()
	select {
	case err := <-done:
		if err == nil {
			t.Error("a closed input should end the read")
		}
	case <-time.After(time.Second):
		t.Fatal("the reader was left waiting")
	}
}
