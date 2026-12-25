//go:build darwin || freebsd || netbsd || openbsd || dragonfly

package term

import (
	"syscall"
	"time"
)

const (
	ioctlGetTermios = syscall.TIOCGETA
	ioctlSetTermios = syscall.TIOCSETAW // TCSADRAIN, as stty uses
)

// makeRaw applies BSD stty's "raw -echo" (cfmakeraw).
func makeRaw(t *syscall.Termios) {
	t.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP |
		syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	t.Oflag &^= syscall.OPOST
	t.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	t.Cflag &^= syscall.CSIZE | syscall.PARENB
	t.Cflag |= syscall.CS8
}

// inputWithin leaves the waiting to the terminal's own timeout, a tenth of
// a second.
func inputWithin(time.Duration) bool { return true }
