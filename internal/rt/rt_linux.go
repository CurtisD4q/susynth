// Package rt asks the system to run a thread that makes sound ahead of
// ordinary programs, and has what such a thread needs: a sleep in the
// kernel, and its own processor time.
package rt

import (
	"errors"
	"runtime"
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

// processors is how many this program may run on, by the system's word as it began
// (a variable so that a test can say).
var processors = runtime.NumCPU()

// errOneProcessor is why a computer with one processor, or a susynth tied to one, gets no
// real-time priority. Go's own runtime has a thread wait, busy, for another in places (as a
// thread comes back from the kernel while garbage is collected). Ahead of all the rest on the only
// processor, it waits for one that never gets a turn, until the system takes the processor from it
// after 0.95 s: a second without sound.
var errOneProcessor = errors.New("there is one processor, which the rest of susynth needs too")

// Realtime asks the system to run the calling thread (which must be locked
// to its goroutine) ahead of ordinary programs at priority, so the screen,
// Glicol or another program cannot hold the sound up. restore puts the
// thread back.
// The system refuses unless susynth is allowed real-time priority (see
// the README: "Real-time priority").
//
// It is not asked for on one processor (processors): see errOneProcessor.
func Realtime(priority int) (restore func(), err error) {
	if processors < 2 {
		return func() {}, errOneProcessor
	}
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

// Queue reads how long a thread has stood ready to run while others had the
// processors. That is the system's doing, where the rest of the time off a
// processor can be the program's own waiting: for a lock, or for a helper.
// The zero Queue is ready to use, by one thread at a time.
type Queue struct {
	tid, fd int // the thread fd is of; fd is -1 where the system does not say
	buf     [96]byte
}

// Waited is that time for the calling thread since it began, and whether the
// system says.
func (q *Queue) Waited() (time.Duration, bool) {
	if tid := unix.Gettid(); tid != q.tid {
		q.Close()
		fd, err := unix.Open("/proc/thread-self/schedstat", unix.O_RDONLY|unix.O_CLOEXEC, 0)
		if err != nil {
			fd = -1
		}
		q.tid, q.fd = tid, fd
	}
	if q.fd < 0 {
		return 0, false
	}
	n, err := unix.Pread(q.fd, q.buf[:], 0)
	if err != nil || n <= 0 {
		return 0, false
	}
	// "ran waited times", the first two in nanoseconds
	var ns int64
	field, digits := 0, 0
	for _, c := range q.buf[:n] {
		switch {
		case c == ' ':
			field++
		case field == 1 && c >= '0' && c <= '9':
			ns = ns*10 + int64(c-'0')
			digits++
		}
	}
	return time.Duration(ns), field == 2 && digits > 0
}

// Close lets go of what Waited opened; Waited opens it again.
func (q *Queue) Close() {
	if q.tid != 0 && q.fd >= 0 {
		unix.Close(q.fd)
	}
	q.tid = 0
}
