package ui

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/susynth/susynth-sonicpi/internal/link"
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
	for _, want := range []string{"Link bar length", "4 beats", "Link offset", "+0 ms", "Look for plug-ins", "on · 0 peers · 128.0 bpm"} {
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

// On Play, a loop that plays a plug-in says which and how it is; Sounds
// lists the plug-ins with their kind; Help explains the new words.
func TestPluginsShowOnPlaySoundsAndHelp(t *testing.T) {
	a, _ := plugApp(t)
	a.gotoPage(pagePlay)
	text := strings.Join(a.drawText(160, 45), "\n")
	for _, want := range []string{"◆ Dexed", "◌ Surge XT", "! Vital"} {
		if !strings.Contains(text, want) {
			t.Errorf("the Tracks pane should show %q\n%s", want, text)
		}
	}
	var sounds []string
	for _, it := range a.sounds() {
		if it.group == "Plug-ins" {
			sounds = append(sounds, it.name+" | "+it.desc+" | "+it.plug+" | "+it.example)
		}
	}
	text = strings.Join(sounds, "\n")
	for _, want := range []string{"Odin2 | CLAP · TheWaveWarden | Odin2", "sfizz | VST3 · SFZTools", "Dexed | CLAP · Digital Suburban · loaded", "Surge XT | CLAP · Surge Synth Team · loading", `use_plugin "Odin2"`} {
		if !strings.Contains(text, want) {
			t.Errorf("Sounds should list %q\n%s", want, text)
		}
	}
	if strings.Contains(text, "Some Reverb") {
		t.Error("Sounds lists instruments, not effects")
	}
	var help []string
	for _, l := range helpLines {
		help = append(help, l.key+" "+l.text)
	}
	all := strings.Join(help, "\n")
	for _, want := range []string{"use_plugin", "with_plugin", "plugin_set", "preset:", "use_bpm :link", "set_link_bpm!", "Link offset", "Mixer", "Plug-ins", "u mute"} {
		if !strings.Contains(all, want) {
			t.Errorf("Help should explain %q", want)
		}
	}
}
