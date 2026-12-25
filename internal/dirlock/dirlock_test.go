package dirlock

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// One has the lock at a time, the next has it once it is let go, and the
// waiting ends when it is to.
func TestOneAtATime(t *testing.T) {
	dir := t.TempDir()
	unlock, err := Try(dir)
	if err != nil {
		t.Skip("no locks here: ", err)
	}
	if _, err := Try(dir); !errors.Is(err, ErrHeld) {
		t.Errorf("taken twice: %v", err)
	}
	if _, err := Wait(context.Background(), dir, 30*time.Millisecond); !errors.Is(err, ErrHeld) {
		t.Errorf("waited, and: %v", err)
	}
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer stop()
	if _, err := Wait(ctx, dir, time.Minute); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("stopped, and: %v", err)
	}
	unlock()
	var in, n atomic.Int32 // a race detector sees no file lock
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			done, err := Wait(context.Background(), dir, time.Minute)
			if err != nil {
				t.Error(err)
				return
			}
			if in.Add(1) != 1 {
				t.Error("two have it")
			}
			n.Add(1)
			in.Add(-1)
			done()
		}()
	}
	wg.Wait()
	if n.Load() != 8 {
		t.Errorf("%d of 8 had it", n.Load())
	}
}
