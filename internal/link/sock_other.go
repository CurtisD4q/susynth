//go:build !unix && !windows

package link

import (
	"errors"
	"net/netip"
)

var errNoSockets = errors.New("Link is not supported on this system")

func shareAddr(uintptr) error                         { return errNoSockets }
func joinGroup(uintptr, netip.Addr, netip.Addr) error { return errNoSockets }
func sendOn(uintptr, netip.Addr) error                { return errNoSockets }
