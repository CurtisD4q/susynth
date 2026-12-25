//go:build linux

package term

import (
	"syscall"
	"time"
)

const (
	ioctlGetTermios = syscall.TCGETS
	ioctlSetTermios = 0x5403 // TCSETSW (TCSADRAIN, as stty uses)
)

// makeRaw applies GNU stty's "raw -echo".
func makeRaw(t *syscall.Termios) {
	t.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.IGNPAR | syscall.PARMRK |
		syscall.INPCK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL |
		syscall.IXON | syscall.IXOFF | syscall.IUCLC | syscall.IXANY | syscall.IMAXBEL
	t.Oflag &^= syscall.OPOST
	t.Lflag &^= syscall.ICANON | syscall.ISIG | syscall.ECHO
}

// inputWithin waits up to d for something to read on the terminal, and
// reports whether there is. The terminal's own timeout (VTIME) counts in
// tenths of a second, which is too long for a screen that moves.
func inputWithin(d time.Duration) bool {
	for end := time.Now().Add(d); ; {
		left := syscall.NsecToTimeval(int64(max(0, time.Until(end))))
		var in syscall.FdSet
		in.Bits[0] = 1 // the terminal is file 0
		n, err := syscall.Select(1, &in, nil, nil, &left)
		if err != syscall.EINTR { // a signal, as Go's own scheduler sends: wait on
			return n > 0 || err != nil // what is wrong, reading says
		}
	}
}
