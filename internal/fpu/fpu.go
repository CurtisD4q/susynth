// Package fpu sets the processor to treat numbers too small to matter as
// zero on the thread that makes sound.
//
// A reverb's tail, a filter's memory or an envelope's last moments decay
// towards zero through "denormal" numbers (below about 1e-308 for float64,
// 1e-38 for float32), which processors compute many times slower than
// ordinary ones: an effect that takes 3% of a core with sound in it can
// take 70% once its input goes quiet. Every audio program turns them off
// for its audio thread; so does this.
package fpu

import "runtime"

// NoDenormals locks the calling goroutine to its thread and has that
// thread flush denormal numbers to zero, until the function it returns is
// called (from the same goroutine), which puts the thread back as it was.
// Where the processor cannot be told (see Supported), it only locks.
func NoDenormals() (restore func()) {
	runtime.LockOSThread()
	old := flushOn()
	return func() {
		flushSet(old)
		runtime.UnlockOSThread()
	}
}
