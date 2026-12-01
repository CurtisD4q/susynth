//go:build darwin || freebsd || netbsd || openbsd || dragonfly

package link

import "syscall"

// On the BSDs and macOS a port is only shared when every program asks for
// SO_REUSEPORT as well.
func sharePort(fd int) error {
	return syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_REUSEPORT, 1)
}
