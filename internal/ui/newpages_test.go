package ui

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/link"
)

// quietNet is a network with nobody on it, for a Link in a test.
type quietNet struct{ in chan link.Packet }

func (q quietNet) Gateways() []link.Gateway                      { return nil }
func (q quietNet) Multicast(netip.Addr, []byte) error            { return nil }
func (q quietNet) Send(netip.Addr, netip.AddrPort, []byte) error { return nil }
func (q quietNet) Packets() <-chan link.Packet                   { return q.in }
func (q quietNet) Close() error                                  { return nil }

// With Link on, the transport says so and how many others are there; the
// settings offer the bar length and the offset.
func TestLinkShowsOnTheTransportAndInSettings(t *testing.T) {
	a := layoutApp(t, "default", pagePlay)
	if text := strings.Join(a.drawText(110, 32), "\n"); strings.Contains(text, "Link ·") {
		t.Error("with Link off the transport should not mention it")
	}
	l, err := link.Start(link.Config{Tempo: 128, Transport: quietNet{in: make(chan link.Packet)}})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Stop()
	a.lnk = l
	text := strings.Join(a.drawText(110, 32), "\n")
	if !strings.Contains(text, "Link · 0 peers") {
		t.Errorf("the transport should show Link and its peers:\n%s", text)
	}
	a.gotoPage(pageSettings)
	text = strings.Join(a.drawText(110, 40), "\n")
	for _, want := range []string{"Link bar length", "4 beats", "Link offset", "+0 ms", "MIDI clock", "on · 0 peers · 128.0 bpm"} {
		if !strings.Contains(text, want) {
			t.Errorf("Settings should show %q\n%s", want, text)
		}
	}
	a.changeSetting(setLinkQuantum, 1, false)
	a.changeSetting(setLinkOffset, -1, false)
	a.changeSetting(setLinkOffset, -1, false)
	if a.cfg.LinkQuantum != 5 || a.cfg.LinkOffset != -2 {
		t.Errorf("bar length %d, offset %d", a.cfg.LinkQuantum, a.cfg.LinkOffset)
	}
	for i := 0; i < 40; i++ {
		a.changeSetting(setLinkQuantum, 1, false)
	}
	if a.cfg.LinkQuantum != 16 {
		t.Errorf("the bar length should stop at 16, not %d", a.cfg.LinkQuantum)
	}
}
