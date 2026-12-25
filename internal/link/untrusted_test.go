package link

import (
	"math"
	"net/netip"
	"testing"
)

// quiet is a network that takes what is sent and delivers nothing.
type quiet struct{ gw netip.AddrPort }

func (q quiet) Gateways() []Gateway                         { return []Gateway{{Name: "quiet", Addr: q.gw}} }
func (quiet) Packets() <-chan Packet                        { return nil }
func (quiet) Multicast(netip.Addr, []byte) error            { return nil }
func (quiet) Send(netip.Addr, netip.AddrPort, []byte) error { return nil }
func (quiet) Close() error                                  { return nil }

// Anyone on the network can send Link packets. However many peers and
// sessions are made up, only so many are remembered, and however far off a
// session's beat is said to be, the beat is a number.
func TestMadeUpPeersAreForgottenAndBeatsAreNumbers(t *testing.T) {
	gw := netip.MustParseAddrPort("10.0.0.1:20001")
	n := newNode(quiet{gw}, func() int64 { return 1_000_000 }, 120)
	n.timers()
	send := func(id, session ID, tl timeline) {
		b := encodeDiscovery(msgAlive, peerState{node: id, ttl: 5, session: session, timeline: tl})
		n.handle(Packet{Gateway: gw.Addr(), From: netip.MustParseAddrPort("10.0.0.2:20002"), Data: b})
	}
	for i := range 5000 {
		id := ID{byte(i), byte(i >> 8), 1}
		send(id, id, timeline{500000, int64(i), 0})
	}
	if len(n.peers) > maxPeers || len(n.others) > maxOthers || len(n.measure) > maxOthers+1 {
		t.Errorf("%d peers, %d sessions and %d measurements are remembered", len(n.peers), len(n.others), len(n.measure))
	}
	n = newNode(quiet{gw}, func() int64 { return 1_000_000 }, 120)
	n.timers()
	for i, tl := range []timeline{{500000, math.MaxInt64, math.MinInt64}, {60061, math.MaxInt64, math.MaxInt64}, {3000000, math.MaxInt64 - 1, 0}} {
		send(ID{9, byte(i)}, n.cur.id, tl)
		if bpm := n.cur.timeline.bpm(); math.IsNaN(bpm) || bpm < minTempo-0.01 || bpm > maxTempo+0.5 {
			t.Errorf("the tempo is %v", bpm)
		}
	}
}
