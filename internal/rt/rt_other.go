//go:build !linux

package rt

import (
	"errors"
	"time"
)

// The priorities asked for where the system is asked (Linux).
const (
	Render = 10
	Helper = 9
)

// Realtime is not written for this system yet: the thread runs at ordinary
// priority.
func Realtime(priority int) (restore func(), err error) {
	return func() {}, errors.New("real-time priority is asked for on Linux only so far")
}

// SleepUntil sleeps until t.
func SleepUntil(t time.Time) { time.Sleep(time.Until(t)) }

// ThreadCPU is not measured on this system.
func ThreadCPU() time.Duration { return 0 }

// Queue is how long a thread waited for a processor: not measured on this
// system.
type Queue struct{}

func (*Queue) Waited() (time.Duration, bool) { return 0, false }
func (*Queue) Close()                        {}
