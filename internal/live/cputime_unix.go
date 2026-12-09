//go:build linux || darwin

package live

import (
	"syscall"
	"time"
)

// cpuTime is the processor time this program has had, all its threads.
func cpuTime() time.Duration {
	var u syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &u) != nil {
		return -1
	}
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}
