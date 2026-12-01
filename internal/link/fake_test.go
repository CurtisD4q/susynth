package link

import (
	"net/netip"
	"sync"
	"time"
)

// fakeNet is a network made of channels: every transport on it hears every
// other's multicast, each packet arriving after delay.
type fakeNet struct {
	mu    sync.Mutex
	nodes map[netip.AddrPort]*fakeTransport
	next  byte
	delay time.Duration
	cut   bool // nothing gets through
}

type fakeTransport struct {
	net  *fakeNet
	addr netip.AddrPort
	in   chan Packet
	off  bool
}

func newFakeNet(delay time.Duration) *fakeNet {
	return &fakeNet{nodes: map[netip.AddrPort]*fakeTransport{}, delay: delay}
}

func (f *fakeNet) join() *fakeTransport {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.next++
	t := &fakeTransport{net: f, addr: netip.AddrPortFrom(netip.AddrFrom4([4]byte{10, 0, 0, f.next}), 20000+uint16(f.next)), in: make(chan Packet, 4096)}
	f.nodes[t.addr] = t
	return t
}

func (f *fakeNet) deliver(from netip.AddrPort, to *fakeTransport, b []byte) {
	if f.cut || to.off {
		return
	}
	p := Packet{Gateway: to.addr.Addr(), From: from, Data: append([]byte(nil), b...)}
	time.AfterFunc(f.delay, func() {
		select {
		case to.in <- p:
		default:
		}
	})
}

func (t *fakeTransport) Gateways() []Gateway    { return []Gateway{{Name: "fake", Addr: t.addr}} }
func (t *fakeTransport) Packets() <-chan Packet { return t.in }
func (t *fakeTransport) Close() error {
	t.net.mu.Lock()
	t.off = true
	delete(t.net.nodes, t.addr)
	t.net.mu.Unlock()
	return nil
}

func (t *fakeTransport) Multicast(gw netip.Addr, b []byte) error {
	t.net.mu.Lock()
	defer t.net.mu.Unlock()
	for _, o := range t.net.nodes {
		t.net.deliver(t.addr, o, b) // its own too, as real multicast does
	}
	return nil
}

func (t *fakeTransport) Send(gw netip.Addr, to netip.AddrPort, b []byte) error {
	t.net.mu.Lock()
	defer t.net.mu.Unlock()
	if o := t.net.nodes[to]; o != nil {
		t.net.deliver(t.addr, o, b)
	}
	return nil
}
