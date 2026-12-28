package rt

import (
	"runtime"
	"testing"
	"time"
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
