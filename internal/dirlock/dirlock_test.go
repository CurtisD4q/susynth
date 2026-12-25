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

// Long says once that it waits, and goes on without a lock where there is
// no folder to lock.
func TestLong(t *testing.T) {
	dir := t.TempDir()
	unlock, err := Try(dir)
	if err != nil {
		t.Skip("no locks here: ", err)
	}
	said := 0
	go func() { time.Sleep(60 * time.Millisecond); unlock() }()
	done, locked, err := Long(context.Background(), dir, func() { said++ })
	if err != nil || !locked || said != 1 {
		t.Fatalf("%v %v, said %d times", locked, err, said)
	}
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer stop()
	if _, _, err := Long(ctx, dir, func() {}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("stopped, and: %v", err)
	}
	done()
	if done, locked, err := Long(context.Background(), dir+"/none", nil); err != nil || locked {
		t.Errorf("no folder: %v %v", locked, err)
	} else {
		done()
	}
}
