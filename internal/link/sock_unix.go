//go:build unix

package link

import (
	"net/netip"
	"syscall"
)

// shareAddr lets several Link programs on one machine hear the same port.
func shareAddr(fd uintptr) error {
	if err := syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1); err != nil {
		return err
	}
	return sharePort(int(fd))
}

// joinGroup has a socket hear the group on the network whose address is on.
func joinGroup(fd uintptr, group, on netip.Addr) error {
	err := syscall.SetsockoptIPMreq(int(fd), syscall.IPPROTO_IP, syscall.IP_ADD_MEMBERSHIP,
		&syscall.IPMreq{Multiaddr: group.As4(), Interface: on.As4()})
	if err == syscall.EADDRINUSE { // already joined there
		return nil
	}
	return err
}

// sendOn has a socket's multicast leave by the network whose address is on,
// and be heard by other programs on this machine too.
func sendOn(fd uintptr, on netip.Addr) error {
	if err := syscall.SetsockoptInet4Addr(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_IF, on.As4()); err != nil {
		return err
	}
	return syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_LOOP, 1)
}
