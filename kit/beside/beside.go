// Package beside is how susynth and a program that runs beside it hand a
// block of sound over and back in time: the plug-in host is such a
// program, and so is a module's helper. The sound lies in memory the two
// share; one word of that memory says which block the helper has
// finished, and the other how it went. The helper stores them and wakes
// susynth (Finish); susynth sleeps on the word until then, or until time
// is up (Await).
//
// Where the system can wake a sleeper on a shared word (Fast), the render
// thread is woken by the kernel itself the moment the helper is done.
// Elsewhere Await looks again every little while.
package beside

import (
	"sync/atomic"
	"time"
)

// Finish is the helper's side: block seq is done, and went as status.
func Finish(done, status *uint32, seq, how uint32) {
	atomic.StoreUint32(status, how)
	atomic.StoreUint32(done, seq)
	wordWake(done)
}

// Await is susynth's side: it waits until the helper has finished block
// seq, until the time is up, or until gone says the helper has died. It
// reports whether the block is done, and how it went.
func Await(done, status *uint32, seq uint32, until time.Time, gone *atomic.Bool) (finished bool, how uint32) {
	for {
		d := atomic.LoadUint32(done)
		if d == seq {
			return true, atomic.LoadUint32(status)
		}
		left := time.Until(until)
		if left <= 0 || gone.Load() {
			return false, 0
		}
		// in short sleeps, so a helper that dies is noticed
		wordWait(done, d, min(left, 20*time.Millisecond))
	}
}

// Sleep waits while the word is still what it was, for so long at most. It may
// wake for no reason: look at the word again. It is for two programs that hand
// over more than a block at a time (kit/voicehelp).
func Sleep(word *uint32, was uint32, most time.Duration) { wordWait(word, was, most) }

// Wake wakes whoever sleeps on the word, which has been changed.
func Wake(word *uint32) { wordWake(word) }
