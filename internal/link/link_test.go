package link

import (
	"encoding/hex"
	"math"
	"net/netip"
	"testing"
	"time"
)

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("waited too long for %s", what)
}

func start(t *testing.T, net *fakeNet, bpm float64) *Link {
	t.Helper()
	l, err := Start(Config{Tempo: bpm, Transport: net.join()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Stop)
	return l
}

// agree says how far apart, in beats, two peers put the same moment.
func agree(a, b *Link) float64 {
	now := time.Now().Add(time.Second)
	return math.Abs(a.BeatAt(now) - b.BeatAt(now))
}

// Two peers that meet end up in one session: the one that started later
// takes the tempo and the beat of the one that was there first.
func TestTheYoungerSessionJoinsTheOlder(t *testing.T) {
	net := newFakeNet(200 * time.Microsecond)
	a := start(t, net, 97)
	time.Sleep(700 * time.Millisecond) // a's session is clearly the older
	b := start(t, net, 140)
	waitFor(t, "the two to meet", func() bool { return a.State().Peers == 1 && b.State().Peers == 1 })
	waitFor(t, "b to take a's tempo", func() bool { return math.Abs(b.State().Tempo-97) < 0.01 })
	if math.Abs(a.State().Tempo-97) > 0.01 {
		t.Errorf("the older session's tempo moved to %v", a.State().Tempo)
	}
	// the fake network's packets take 0.2 ms each way, evenly, so the two
	// clocks should agree to a small part of a millisecond: 97 bpm is
	// 1.6 beats a second, so 1 ms is 0.0016 beats
	if d := agree(a, b); d > 0.0016 {
		t.Errorf("the peers are %v beats apart", d)
	}
	if b.BeatAt(time.Now()) < 1 {
		t.Errorf("b should have taken a's beat, well past 1: %v", b.BeatAt(time.Now()))
	}
}

// A tempo change by either peer reaches the other, and the beat carries on
// without a jump.
func TestTempoChangesReachEveryone(t *testing.T) {
	net := newFakeNet(200 * time.Microsecond)
	a := start(t, net, 120)
	b := start(t, net, 120)
	waitFor(t, "the two to meet", func() bool { return a.State().Peers == 1 && b.State().Peers == 1 && agree(a, b) < 0.002 })
	for i, who := range []*Link{b, a, b} {
		bpm := []float64{90, 151.5, 60}[i]
		at := time.Now()
		before := who.BeatAt(at)
		who.SetTempo(bpm, at)
		waitFor(t, "the tempo to reach both", func() bool {
			return math.Abs(a.State().Tempo-bpm) < 0.01 && math.Abs(b.State().Tempo-bpm) < 0.01
		})
		if d := math.Abs(who.BeatAt(at) - before); d > 1e-4 {
			t.Errorf("the beat jumped by %v at the change to %v", d, bpm)
		}
		if d := agree(a, b); d > 0.004 {
			t.Errorf("after the change to %v the peers are %v beats apart", bpm, d)
		}
	}
	// TimeAt undoes BeatAt
	at := time.Now().Add(3 * time.Second)
	if d := a.TimeAt(a.BeatAt(at)).Sub(at); d > 5*time.Microsecond || d < -5*time.Microsecond {
		t.Errorf("TimeAt(BeatAt(t)) is %v off", d)
	}
}

// A peer that leaves says so and is gone at once; one that just vanishes is
// dropped when its word runs out; a peer left alone keeps tempo and beat.
func TestPeersComeAndGo(t *testing.T) {
	net := newFakeNet(100 * time.Microsecond)
	a := start(t, net, 100)
	time.Sleep(600 * time.Millisecond)
	b := start(t, net, 100)
	c := start(t, net, 133)
	waitFor(t, "three to meet", func() bool {
		return a.State().Peers == 2 && b.State().Peers == 2 && c.State().Peers == 2 && math.Abs(c.State().Tempo-100) < 0.01
	})
	c.Stop()
	waitFor(t, "the goodbye to arrive", func() bool { return a.State().Peers == 1 && b.State().Peers == 1 })
	// a (the session's founder) leaves; b carries on alone, in time
	at := time.Now().Add(2 * time.Second)
	want := b.BeatAt(at)
	a.Stop()
	waitFor(t, "b to be alone", func() bool { return b.State().Peers == 0 })
	time.Sleep(50 * time.Millisecond)
	if d := math.Abs(b.BeatAt(at) - want); d > 0.001 {
		t.Errorf("left alone, the beat moved by %v", d)
	}
	if math.Abs(b.State().Tempo-100) > 0.01 {
		t.Errorf("left alone, the tempo became %v", b.State().Tempo)
	}
}

func TestStartStopIsShared(t *testing.T) {
	net := newFakeNet(100 * time.Microsecond)
	a := start(t, net, 120)
	b := start(t, net, 120)
	waitFor(t, "the two to meet", func() bool { return a.State().Peers == 1 && b.State().Peers == 1 })
	a.SetPlaying(true, time.Now())
	waitFor(t, "play to reach b", func() bool { return b.State().Playing })
	b.SetPlaying(false, time.Now())
	waitFor(t, "stop to reach a", func() bool { return !a.State().Playing })
}

func TestNextBoundary(t *testing.T) {
	for _, c := range [][3]float64{{0, 4, 0}, {0.01, 4, 4}, {3.999, 4, 4}, {4, 4, 4}, {4.2, 4, 8}, {-0.5, 4, 0}, {-4.5, 4, -4}, {7, 3, 9}, {5.5, 0, 5.5}} {
		if got := NextBoundary(c[0], c[1]); got != c[2] {
			t.Errorf("NextBoundary(%v, %v) = %v, want %v", c[0], c[1], got, c[2])
		}
	}
}

// realAlive is an "alive" packet as a peer running Ableton's own library
// sends it (its LinkHut example, heard on a test network): 120 bpm, beat
// 2.00302 at ghost time 0, stopped, answering pings at 10.9.0.2:44326.
const realAlive = "5f617364705f76010105000021502560437d4941746d6c6e00000018000000000007a12000000000001e904c0000000000000000" +
	"736573730000000821502560437d4941737473740000001100000000000000000000000000000000006d657034000000060a090002ad26"

// What Ableton's library sends is read right, and what this writes for the
// same state is the same bytes.
func TestReadsARealPeer(t *testing.T) {
	b, err := hex.DecodeString(realAlive)
	if err != nil {
		t.Fatal(err)
	}
	kind, st, err := decodeDiscovery(b)
	if err != nil || kind != msgAlive {
		t.Fatal(kind, err)
	}
	want := peerState{node: ID{0x21, 0x50, 0x25, 0x60, 0x43, 0x7d, 0x49, 0x41}, session: ID{0x21, 0x50, 0x25, 0x60, 0x43, 0x7d, 0x49, 0x41},
		ttl: 5, timeline: timeline{500000, 2003020, 0}, endpoint: netip.MustParseAddrPort("10.9.0.2:44326")}
	if st != want {
		t.Fatalf("got  %+v\nwant %+v", st, want)
	}
	if st.timeline.bpm() != 120 {
		t.Errorf("tempo %v", st.timeline.bpm())
	}
	if got := hex.EncodeToString(encodeDiscovery(msgAlive, st)); got != realAlive {
		t.Errorf("writes\n%s\nwant\n%s", got, realAlive)
	}
}

func TestCodec(t *testing.T) {
	st := peerState{node: ID{'a', 'b', 'c', 'd', 'e', 'f', 'g', 'h'}, session: ID{1, 2, 3, 4, 5, 6, 7, 8}, ttl: 5,
		timeline: timeline{500000, 12_500000, 987654321},
		ss:       startStop{true, 4_000000, 777},
		endpoint: netip.MustParseAddrPort("10.9.0.2:43210")}
	b := encodeDiscovery(msgAlive, st)
	kind, got, err := decodeDiscovery(b)
	if err != nil || kind != msgAlive || got != st {
		t.Fatalf("%v %v\n%+v\n%+v", kind, err, got, st)
	}
	if string(b[:8]) != "_asdp_v\x01" || b[8] != 1 || b[9] != 5 || string(b[12:20]) != "abcdefgh" || string(b[20:24]) != "tmln" {
		t.Errorf("header % x", b[:24])
	}
	if k, p, err := decodeDiscovery(encodeDiscovery(msgByeBye, st)); err != nil || k != msgByeBye || p.node != st.node {
		t.Errorf("bye-bye: %v %v", k, err)
	}
	// an entry this does not know is stepped over
	extra := putEntry(append([]byte(nil), b...), 0x61657034, []byte{1, 2, 3, 4, 5, 6})
	if _, got, err := decodeDiscovery(extra); err != nil || got != st {
		t.Errorf("an unknown entry should be skipped: %v", err)
	}
	for _, bad := range [][]byte{nil, b[:19], b[:len(b)-1], append([]byte("_asdp_v\x02"), b[8:]...), make([]byte, 600)} {
		if _, _, err := decodeDiscovery(bad); err == nil {
			t.Errorf("a broken packet was accepted: % x", bad)
		}
	}
	ping := encodePing(1111, 2222, true)
	k, pg, body, err := decodeMeasure(ping)
	if err != nil || k != msgPing || pg.host != 1111 || pg.prevGhost != 2222 || !pg.hasPrev || len(body) != 32 {
		t.Fatalf("%v %+v %d %v", k, pg, len(body), err)
	}
	k, pg, _, err = decodeMeasure(encodePong(st.session, 3333, body))
	if err != nil || k != msgPong || pg.session != st.session || pg.ghost != 3333 || pg.host != 1111 || pg.prevGhost != 2222 {
		t.Fatalf("%v %+v %v", k, pg, err)
	}
	if _, _, _, err := decodeMeasure(b); err == nil {
		t.Error("a discovery packet is not a ping")
	}
}

func FuzzDecode(f *testing.F) {
	f.Add(encodeDiscovery(msgAlive, peerState{ttl: 5, timeline: timeline{500000, 0, 0}}))
	f.Add(encodePing(1, 2, true))
	f.Add(encodePong(ID{}, 3, encodePing(1, 2, true)[measureHead:]))
	f.Fuzz(func(t *testing.T, b []byte) {
		decodeDiscovery(b)
		decodeMeasure(b)
	})
}
