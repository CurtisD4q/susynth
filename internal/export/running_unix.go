//go:build unix

package export

import (
	"errors"
	"syscall"
)

// running says whether a program of that number is running here.
func running(pid int) bool {
	return !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}
