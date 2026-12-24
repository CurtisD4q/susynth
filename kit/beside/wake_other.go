//go:build !linux

package beside

import "time"

// Fast says whether this system has the wake-up (wake_linux.go):
// not yet, and a block's answer is a line of text.
const Fast = false

// wordWait waits a little, and its caller looks at the word again: with
// no wake-up, that is how the word's change is seen.
func wordWait(_ *uint32, _ uint32, d time.Duration) {
	time.Sleep(min(d, 100*time.Microsecond))
}

func wordWake(*uint32) {}
