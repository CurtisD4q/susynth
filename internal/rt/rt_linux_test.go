package rt

import (
	"runtime"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// The time a thread waits for a processor is counted, and the time it
// sleeps is not; asking costs no memory.
func TestQueueCountsOnlyTheWaitForAProcessor(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var q Queue
	defer q.Close()
	was, ok := q.Waited()
	if !ok {
		t.Skip("this system does not say how long a thread waited")
	}
	began := time.Now()
	SleepUntil(began.Add(300 * time.Millisecond))
	now, ok := q.Waited()
	if slept := time.Since(began); !ok || now < was || now-was > slept/2 {
		t.Errorf("asleep for %v, it is said to have waited %v (%v)", slept, now-was, ok)
	}
	if n := testing.AllocsPerRun(100, func() { q.Waited() }); n != 0 {
		t.Errorf("asking makes %v allocations", n)
	}
	q.Close()
	if again, ok := q.Waited(); !ok || again < now {
		t.Errorf("after Close: %v (%v), and it was %v", again, ok, now)
	}
}

// On one processor a thread ahead of all others can wait for ever for one of them, so none is put there.
func TestNoPriorityOnOneProcessor(t *testing.T) {
	was := processors
	defer func() { processors = was }()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	processors = 1
	restore, err := Realtime(Render)
	if err != errOneProcessor {
		t.Fatalf("Realtime on one processor: %v", err)
	}
	if a, err := unix.SchedGetAttr(0, 0); err != nil || a.Policy != unix.SCHED_NORMAL {
		t.Errorf("the thread's policy is %+v (%v)", a, err)
	}
	restore()
	processors = 2
	restore, err = Realtime(Render)
	restore()
	if err == errOneProcessor {
		t.Error("refused on two processors")
	}
}
