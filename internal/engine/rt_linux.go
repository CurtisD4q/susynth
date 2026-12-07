package engine

import (
	"time"

	"golang.org/x/sys/unix"
)

// rtPriority is the real-time priority the render thread asks for: above
// every ordinary program, below the system's own real-time work (the
// sound server's threads are usually 5 to 20 above this or beside it).
const rtPriority = 10

// realtime asks the system to run the calling thread (which must be locked
// to its goroutine) ahead of ordinary programs, so the screen, Ruby or
// another program cannot hold the sound up. restore puts the thread back.
// The system refuses unless susynth is allowed real-time priority (see
// the README: "Real-time priority").
func realtime() (restore func(), err error) {
	a := &unix.SchedAttr{Size: unix.SizeofSchedAttr, Policy: unix.SCHED_FIFO,
		Flags: unix.SCHED_FLAG_RESET_ON_FORK, Priority: rtPriority}
	if err := unix.SchedSetAttr(0, a, 0); err != nil {
		return func() {}, err
	}
	return func() {
		unix.SchedSetAttr(0, &unix.SchedAttr{Size: unix.SizeofSchedAttr, Policy: unix.SCHED_NORMAL}, 0)
	}, nil
}

// sleepUntil sleeps the calling thread itself until t, in the kernel: the
// kernel wakes a real-time thread at its priority, where a Go timer waits
// its turn among everything else the program is doing.
func sleepUntil(t time.Time) {
	if d := time.Until(t); d > 0 {
		ts := unix.NsecToTimespec(int64(d))
		unix.Nanosleep(&ts, nil)
	}
}

// threadCPU is the processor time the calling thread has used. A render
// that took far longer by the clock than by this was not working: it was
// off the processor, waiting for the system to run it again.
func threadCPU() time.Duration {
	var ts unix.Timespec
	if unix.ClockGettime(unix.CLOCK_THREAD_CPUTIME_ID, &ts) != nil {
		return 0
	}
	return time.Duration(ts.Nano())
}
