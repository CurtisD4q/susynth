//go:build !linux

package engine

import (
	"errors"
	"time"
)

// realtime is not written for this system yet: the render thread runs at
// ordinary priority.
func realtime() (restore func(), err error) {
	return func() {}, errors.New("real-time priority is asked for on Linux only so far")
}

func sleepUntil(t time.Time) { time.Sleep(time.Until(t)) }

// threadCPU is not measured on this system.
func threadCPU() time.Duration { return 0 }
