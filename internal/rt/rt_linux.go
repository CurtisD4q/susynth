// Package rt asks the system to run a thread that makes sound ahead of
// ordinary programs, and has what such a thread needs: a sleep in the
// kernel, and its own processor time.
package rt

import (
	"time"

	"golang.org/x/sys/unix"
)

// The real-time priorities asked for: above every ordinary program, below
// the system's own real-time work (a sound server's threads are usually a
// little above or beside these). The engine's render is above the plug-in
// helpers it waits for, so a plug-in that runs away cannot hold it up.
const (
	Render = 10
	Helper = 9
)

// Realtime asks the system to run the calling thread (which must be locked
// to its goroutine) ahead of ordinary programs at priority, so the screen,
// Ruby or another program cannot hold the sound up. restore puts the
// thread back.
// The system refuses unless susynth-sonicpi is allowed real-time priority (see
// the README: "Real-time priority").
func Realtime(priority int) (restore func(), err error) {
	a := &unix.SchedAttr{Size: unix.SizeofSchedAttr, Policy: unix.SCHED_FIFO,
		Flags: unix.SCHED_FLAG_RESET_ON_FORK, Priority: uint32(priority)}
	if err := unix.SchedSetAttr(0, a, 0); err != nil {
		return func() {}, err
	}
	return func() {
		unix.SchedSetAttr(0, &unix.SchedAttr{Size: unix.SizeofSchedAttr, Policy: unix.SCHED_NORMAL}, 0)
	}, nil
}

// SleepUntil sleeps the calling thread itself until t, in the kernel: the
// kernel wakes a real-time thread at its priority, where a Go timer waits
// its turn among everything else the program is doing.
func SleepUntil(t time.Time) {
	if d := time.Until(t); d > 0 {
		ts := unix.NsecToTimespec(int64(d))
		unix.Nanosleep(&ts, nil)
	}
}

// ThreadCPU is the processor time the calling thread has used. A render
// that took far longer by the clock than by this was not working: it was
// off the processor, waiting for the system to run it again.
func ThreadCPU() time.Duration {
	var ts unix.Timespec
	if unix.ClockGettime(unix.CLOCK_THREAD_CPUTIME_ID, &ts) != nil {
		return 0
	}
	return time.Duration(ts.Nano())
}
