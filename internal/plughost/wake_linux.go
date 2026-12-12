package plughost

import (
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// A block's answer comes back as a word in the memory susynth-sonicpi and the
// helper share, and a wake-up on it (a futex): the kernel wakes the render
// thread itself, at its real-time priority, the moment the helper is done.
// As a line of text the answer went by way of a reader that is an ordinary
// thread among all the others, and reached the render up to 6 ms after
// the helper had finished.

// fastAnswers says whether this system has the wake-up.
const fastAnswers = true

const (
	futexWaitOp = 0 // FUTEX_WAIT, on memory two programs share
	futexWakeOp = 1 // FUTEX_WAKE
)

// wordWait sleeps while *addr is still val, for at most d.
func wordWait(addr *uint32, val uint32, d time.Duration) {
	if d <= 0 {
		return
	}
	ts := unix.NsecToTimespec(int64(d))
	unix.Syscall6(unix.SYS_FUTEX, uintptr(unsafe.Pointer(addr)), futexWaitOp, uintptr(val), uintptr(unsafe.Pointer(&ts)), 0, 0)
}

// wordWake wakes whoever sleeps on addr.
func wordWake(addr *uint32) {
	unix.Syscall6(unix.SYS_FUTEX, uintptr(unsafe.Pointer(addr)), futexWakeOp, 1<<30, 0, 0, 0)
}
