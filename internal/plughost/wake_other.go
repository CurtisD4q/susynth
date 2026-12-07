//go:build !linux

package plughost

import "time"

// fastAnswers says whether this system has the wake-up (wake_linux.go):
// not yet, and a block's answer is a line of text.
const fastAnswers = false

func wordWait(*uint32, uint32, time.Duration) {}
func wordWake(*uint32)                        {}
