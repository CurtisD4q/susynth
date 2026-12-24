package ui

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
)

func deskApp(t *testing.T, wide bool) *App {
	t.Helper()
	a := layoutApp(t, "default", pageMixer)
	busyDesk(a)
	// the page learns its shape when it is drawn. On the smallest
	// terminal the Mixer page is still a desk: the layout with a row for
	// each strip is the one a short pane or window gets.
	if wide {
		a.drawText(140, 40)
	} else {
		toolText(a, "mixer", 80, 8)
	}
	if a.ps.wide != wide {
		t.Fatalf("wide is %v", a.ps.wide)
	}
	return a
}

func track(a *App, name string) engine.TrackView {
	for _, t := range a.eng.Snapshot().Tracks {
		if t.Name == name {
			return t
		}
	}
	return engine.TrackView{}
}

func rk(r rune) key { return key{kind: kRune, r: r} }

// On the desk the arrows walk the strips and move the selected fader, and
// u, s, the filter keys and 0 act on that strip alone.
func TestMixerStripKeys(t *testing.T) {
	a := deskApp(t, true)
	if a.ps.strip != 0 {
		t.Fatal("the cursor starts on the first strip")
	}
	a.mixerKey(key{kind: kRight})
	a.mixerKey(key{kind: kRight}) // hats
	before := track(a, "hats")
	if !before.Mute {
		t.Fatal("hats starts muted in this set")
	}
	a.mixerKey(rk('u'))
	if track(a, "hats").Mute {
		t.Error("u should unmute the selected strip")
	}
	a.mixerKey(key{kind: kDown})
	a.mixerKey(key{kind: kDown})
	if got := track(a, "hats").Level; got < 0.89 || got > 0.91 {
		t.Errorf("two steps down from 100%% is %v, want 90%%", got)
	}
	if track(a, "drums").Level != 1 {
		t.Error("another strip's fader moved")
	}
	a.mixerKey(rk('0'))
	if got := track(a, "hats").Level; got != 1 {
		t.Errorf("0 should put the fader back at 100%%, not %v", got)
	}
	a.mixerKey(rk('s'))
	if !track(a, "hats").Solo {
		t.Error("s should solo the strip")
	}
	a.mixerKey(rk('s'))
	if track(a, "hats").Solo {
		t.Error("s again should clear the solo")
	}
	a.mixerKey(rk(','))
	a.mixerKey(rk(','))
	closed := track(a, "hats").LPF
	if closed == 0 {
		t.Fatal(", should close the filter")
	}
	a.mixerKey(rk('.'))
	if got := track(a, "hats").LPF; got <= closed {
		t.Errorf(". should open the filter: %v then %v", closed, got)
	}
	// the last strip is the master: its fader is the volume
	a.mixerKey(key{kind: kEnd})
	a.mixerKey(key{kind: kDown})
	if got := a.eng.Mixer().Amp; got < 0.94 || got > 0.96 {
		t.Errorf("the master fader one step down is %v, want 0.95", got)
	}
	a.mixerKey(rk('u'))
	if track(a, "drums").Mute {
		t.Error("u on the master must not mute a loop")
	}
	// Tab goes to the master's controls and back
	a.mixerKey(key{kind: kTab})
	if !a.ps.master {
		t.Fatal("Tab should reach the master's controls")
	}
	a.mixerKey(key{kind: kDown}) // Drive
	a.mixerKey(key{kind: kRight})
	if got := engine.PreAmpToDrive(a.eng.Mixer().PreAmp); got < 0.54 || got > 0.56 {
		t.Errorf("drive is %v, want 55%%", got)
	}
	a.mixerKey(key{kind: kTab})
	if a.ps.master {
		t.Error("Tab should go back to the strips")
	}
}

// On a screen too small for upright faders the desk is one list: the
// strips, then the master's controls; left and right move whatever is
// selected.
func TestMixerRowsKeys(t *testing.T) {
	a := deskApp(t, false)
	a.mixerKey(key{kind: kDown}) // bass
	was := track(a, "bass").Level
	a.mixerKey(key{kind: kRight})
	if got := track(a, "bass").Level; got <= was {
		t.Errorf("right should raise the level: %v then %v", was, got)
	}
	for i := 0; i < 5; i++ {
		a.mixerKey(key{kind: kDown})
	}
	if !a.ps.master || a.ps.sel != mixVolume {
		t.Fatalf("past the last strip is the master's Volume: master %v sel %d", a.ps.master, a.ps.sel)
	}
	a.mixerKey(key{kind: kLeft})
	if got := a.eng.Mixer().Amp; got < 0.94 || got > 0.96 {
		t.Errorf("volume is %v, want 0.95", got)
	}
	a.mixerKey(key{kind: kUp})
	if a.ps.master || a.ps.strip != 5 {
		t.Errorf("up from Volume is the last strip: master %v strip %d", a.ps.master, a.ps.strip)
	}
}

// The desk says what each strip is: a plug-in that is ready, one still
// loading, one a built-in synth is standing in for; a clip; the limiter.
func TestMixerShowsWhatIsPlaying(t *testing.T) {
	a := deskApp(t, true)
	text := strings.Join(a.drawText(140, 40), "\n")
	for _, want := range []string{"◆ Dexed", "◌ Surge", "! Vital", "0.0 !", "M s", "lim -", "MASTER", "Swap channels", "-3.7", "+2.3", "lp 4.8k"} {
		if !strings.Contains(text, want) {
			t.Errorf("the desk should show %q\n%s", want, text)
		}
	}
	a.ps.strip = 5 // pad, whose plug-in is missing
	if hint := a.mixerHint(); !strings.Contains(hint, "would not load") || !strings.Contains(hint, "Glicol's own sound") {
		t.Errorf("the hint for a stand-in: %q", hint)
	}
	if hint := strings.Join(toolText(a, "mixer", 80, 8), "\n"); !strings.Contains(hint, "! Vital") || !strings.Contains(hint, "limiting") {
		t.Errorf("the desk in rows:\n%s", hint)
	}
}

// Narrower or shorter than the full desk, the Mixer stays a desk: the
// faders upright, the strips drawn closer, with what the full desk writes
// over and under each strip said on the line under it for the strip the
// cursor is on. The arrows work as on the full desk, and Tab brings the
// master's controls in beside the strips.
func TestMixerSlimsButStaysUpright(t *testing.T) {
	a := layoutApp(t, "default", pageMixer)
	busyDesk(a)
	for _, sz := range [][2]int{{80, 24}, {60, 20}, {120, 19}, {99, 40}} {
		text := strings.Join(a.drawText(sz[0], sz[1]), "\n")
		if !a.ps.wide || !a.ps.slim {
			t.Fatalf("%dx%d: upright %v, slim %v", sz[0], sz[1], a.ps.wide, a.ps.slim)
		}
		if n := strings.Count(text, "┃"); n < 20 {
			t.Errorf("%dx%d: %d cells of upright fader:\n%s", sz[0], sz[1], n, text)
		}
		for _, want := range []string{"MASTER", "0.0 !", "lim -", "-3.7", "+2.3", "-12", "off"} {
			if !strings.Contains(text, want) {
				t.Errorf("%dx%d: the slim desk should show %q\n%s", sz[0], sz[1], want, text)
			}
		}
		if strings.Contains(text, "━━━") {
			t.Errorf("%dx%d: a fader lies on its side:\n%s", sz[0], sz[1], text)
		}
	}
	text := strings.Join(a.drawText(80, 24), "\n")
	for _, name := range []string{"drums", "bass", "hats", "keys", "lead", "pad"} {
		if !strings.Contains(text, name) {
			t.Errorf("80x24: no strip for %s:\n%s", name, text)
		}
	}
	if strings.Contains(text, "Swap channels") {
		t.Errorf("the master's controls are shown before Tab asks:\n%s", text)
	}
	// the arrows are the full desk's: ←→ a strip, ↑↓ its fader
	a.mixerKey(key{kind: kRight})
	a.mixerKey(key{kind: kDown})
	if got := track(a, "bass").Level; a.ps.strip != 1 || got > 0.62 {
		t.Errorf("→ then ↓: strip %d, bass at %v", a.ps.strip, got)
	}
	a.ps.strip = 5 // pad, whose plug-in is missing
	if hint := a.mixerHint(); !strings.Contains(hint, "! Vital") || !strings.Contains(hint, "no fx") || !strings.Contains(hint, "6 pad") {
		t.Errorf("the desk's band: %q", hint)
	}
	a.mixerKey(key{kind: kTab})
	text = strings.Join(a.drawText(80, 24), "\n")
	if !strings.Contains(text, "Limiter") || !strings.Contains(text, "Swap channels") || !strings.Contains(text, "┃") {
		t.Errorf("Tab brings the master's controls beside the strips:\n%s", text)
	}
	// with room for every strip beside them, they are always there
	a.mixerKey(key{kind: kTab})
	if text = strings.Join(a.drawText(120, 20), "\n"); !strings.Contains(text, "Swap channels") {
		t.Errorf("120x20 has room for the master's controls:\n%s", text)
	}
}
