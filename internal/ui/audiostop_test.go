package ui

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// stuckSink is an output whose device has stopped taking sound: Write
// waits until Close.
type stuckSink struct {
	mu      sync.Mutex
	cond    *sync.Cond
	closed  bool
	writing chan struct{}
	once    sync.Once
}

func newStuckSink() *stuckSink {
	s := &stuckSink{writing: make(chan struct{})}
	s.cond = sync.NewCond(&s.mu)
	return s
}

func (s *stuckSink) Name() string           { return "stuck" }
func (s *stuckSink) Latency() time.Duration { return 0 }
func (s *stuckSink) Write([]float32) error {
	s.once.Do(func() { close(s.writing) })
	s.mu.Lock()
	defer s.mu.Unlock()
	for !s.closed {
		s.cond.Wait()
	}
	return errors.New("closed")
}
func (s *stuckSink) Close() error {
	s.mu.Lock()
	s.closed = true
	s.cond.Broadcast()
	s.mu.Unlock()
	return nil
}

// A device that stops taking sound does not freeze susynth-sonicpi when the
// output is changed or susynth-sonicpi quits: stopping the sound wakes the
// engine waiting on it.
func TestStopAudioWithAStuckDevice(t *testing.T) {
	a := testApp()
	s := newStuckSink()
	a.runAudio(s)
	select {
	case <-s.writing:
	case <-time.After(5 * time.Second):
		t.Fatal("the engine never wrote to the output")
	}
	done := make(chan struct{})
	go func() { a.stopAudio(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("stopping the sound froze, waiting for a device that takes none")
	}
	if a.sink != nil || a.cancel != nil {
		t.Fatal("the output is still held after stopping")
	}
}
