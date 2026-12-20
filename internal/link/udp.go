package link

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"syscall"
)

// The group and port every Link program meets on.
var (
	groupAddr = netip.MustParseAddr("224.76.78.75")
	groupPort = uint16(20808)
)

type udpGateway struct {
	gw     Gateway
	prefix netip.Prefix
	conn   *net.UDPConn // packets leave from here; answers and pings arrive here
}

// UDP is the real network: one socket that hears the group on every
// network this machine is on, and one per network to send from.
type UDP struct {
	group *net.UDPConn
	out   chan Packet
	done  chan struct{}

	mu  sync.Mutex
	gws map[netip.Addr]*udpGateway
}

// NewUDP opens the network. Several Link programs can run on one machine:
// the port is shared.
func NewUDP() (*UDP, error) {
	lc := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		var serr error
		if err := c.Control(func(fd uintptr) { serr = shareAddr(fd) }); err != nil {
			return err
		}
		return serr
	}}
	pc, err := lc.ListenPacket(context.Background(), "udp4", net.JoinHostPort("0.0.0.0", "20808"))
	if err != nil {
		return nil, errors.New("Link could not open its network port (20808): " + err.Error())
	}
	u := &UDP{group: pc.(*net.UDPConn), out: make(chan Packet, 1024), done: make(chan struct{}), gws: map[netip.Addr]*udpGateway{}}
	go u.read(u.group, netip.Addr{})
	return u, nil
}

// read passes on what arrives on one socket. For the group socket the
// gateway is worked out from who sent the packet.
func (u *UDP) read(c *net.UDPConn, gw netip.Addr) {
	buf := make([]byte, 2048)
	for {
		n, from, err := c.ReadFromUDPAddrPort(buf)
		if err != nil {
			return
		}
		if n > maxPacket {
			continue
		}
		from = netip.AddrPortFrom(from.Addr().Unmap(), from.Port())
		to := gw
		if !to.IsValid() {
			to = u.gatewayFor(from.Addr())
			if !to.IsValid() {
				continue
			}
		}
		p := Packet{Gateway: to, From: from, Data: append([]byte(nil), buf[:n]...)}
		select {
		case u.out <- p:
		case <-u.done:
			return
		default: // flooded: drop, as UDP may anyway
		}
	}
}

// gatewayFor picks the network a sender is on.
func (u *UDP) gatewayFor(from netip.Addr) netip.Addr {
	u.mu.Lock()
	defer u.mu.Unlock()
	var only netip.Addr
	for a, g := range u.gws {
		if g.prefix.Contains(from) {
			return a
		}
		only = a
	}
	if len(u.gws) == 1 {
		return only
	}
	return netip.Addr{}
}

// onSocket runs set on conn's socket. A socket that cannot be reached is
// an error as much as a setting that fails, so a network is never kept as
// joined when it was not.
func onSocket(conn *net.UDPConn, set func(fd uintptr) error) error {
	rc, err := conn.SyscallConn()
	if err != nil {
		return err
	}
	var serr error
	if err := rc.Control(func(fd uintptr) { serr = set(fd) }); err != nil {
		return err
	}
	return serr
}

// localNets lists this machine's IPv4 networks that can multicast.
func localNets() (map[netip.Addr]netip.Prefix, map[netip.Addr]string) {
	nets, names := map[netip.Addr]netip.Prefix{}, map[netip.Addr]string{}
	ifs, _ := net.Interfaces()
	for _, ifi := range ifs {
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagMulticast == 0 || ifi.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifi.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip, ok := netip.AddrFromSlice(ipn.IP)
			if !ok || !ip.Unmap().Is4() {
				continue
			}
			ones, _ := ipn.Mask.Size()
			nets[ip.Unmap()] = netip.PrefixFrom(ip.Unmap(), ones).Masked()
			names[ip.Unmap()] = ifi.Name
		}
	}
	return nets, names
}

// Gateways is Transport's: it opens a socket on each network that has
// appeared and closes those of networks that have gone.
func (u *UDP) Gateways() []Gateway {
	nets, names := localNets()
	u.mu.Lock()
	defer u.mu.Unlock()
	for a, g := range u.gws {
		if _, ok := nets[a]; !ok {
			g.conn.Close()
			delete(u.gws, a)
		}
	}
	for a, pfx := range nets {
		if u.gws[a] != nil {
			continue
		}
		conn, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(a, 0)))
		if err != nil {
			continue
		}
		if err := onSocket(conn, func(fd uintptr) error { return sendOn(fd, a) }); err != nil {
			conn.Close()
			continue
		}
		if err := onSocket(u.group, func(fd uintptr) error { return joinGroup(fd, groupAddr, a) }); err != nil {
			conn.Close()
			continue
		}
		port := uint16(conn.LocalAddr().(*net.UDPAddr).Port)
		u.gws[a] = &udpGateway{gw: Gateway{Name: names[a], Addr: netip.AddrPortFrom(a, port)}, prefix: pfx, conn: conn}
		go u.read(conn, a)
	}
	out := make([]Gateway, 0, len(u.gws))
	for _, g := range u.gws {
		out = append(out, g.gw)
	}
	return out
}

func (u *UDP) conn(gw netip.Addr) *net.UDPConn {
	u.mu.Lock()
	defer u.mu.Unlock()
	if g := u.gws[gw]; g != nil {
		return g.conn
	}
	return nil
}

// Multicast is Transport's.
func (u *UDP) Multicast(gw netip.Addr, b []byte) error {
	return u.Send(gw, netip.AddrPortFrom(groupAddr, groupPort), b)
}

// Send is Transport's.
func (u *UDP) Send(gw netip.Addr, to netip.AddrPort, b []byte) error {
	c := u.conn(gw)
	if c == nil {
		return errors.New("link: that network has gone")
	}
	_, err := c.WriteToUDPAddrPort(b, to)
	return err
}

// Packets is Transport's.
func (u *UDP) Packets() <-chan Packet { return u.out }

// Close is Transport's.
func (u *UDP) Close() error {
	close(u.done)
	u.mu.Lock()
	for a, g := range u.gws {
		g.conn.Close()
		delete(u.gws, a)
	}
	u.mu.Unlock()
	return u.group.Close()
}
