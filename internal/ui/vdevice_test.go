package ui

import (
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/midi"
)

// Alt+K shows the virtual MIDI device, and its keys write the set's
// // midi lines: what the letters play, what a pad does, what a fader moves.
func TestAltKTheMidiDeviceWritesTheMidiLines(t *testing.T) {
	a := testApp()
	a.ed = newEditor("// section a 4 bars: all\n// section b 4 bars: all\n\nlead: seq 60 >> sawsynth 0.01 0.1\nbass: seq 36 >> sawsynth 0.01 0.1\n")
	a.lineSnap = a.ed.Lines()
	a.ed.row = 3
	a.handleKey(key{kind: kRune, r: 'K', alt: true})
	if a.side != sideDevice || !a.tp.focus {
		t.Fatalf("the pane: %v %v", a.side, a.tp.focus)
	}
	got := paneText(a, 60, 27)
	for _, want := range []string{"MIDI DEVICE · keys play nothing yet (m)", "octave 4 · velocity 100 · held 0.5 beats", "[a] [s] [d] [f] [g] [h] [j] [k] [l] [;]", "[w] [e]", " C4 to E5", "PADS", "FADERS", " 1 ████████░░ 100  —"} {
		if !strings.Contains(got, want) {
			t.Fatalf("no %q in\n%s", want, got)
		}
	}
	has := func(what, line string) {
		t.Helper()
		if !strings.Contains(a.ed.Text(), line+"\n") {
			t.Fatalf("%s: no line %q in\n%s\n(said %q)", what, line, a.ed.Text(), lastSaid(a))
		}
	}
	// a key before anything plays it
	hit(a, 'a')
	if !said(a, "C4 plays nothing yet") {
		t.Errorf("a key with no chain: %q", lastSaid(a))
	}
	// m: the keys play the cursor's chain, offered
	hit(a, 'm')
	if a.prompt == nil || string(a.prompt.buf) != "lead" {
		t.Fatalf("the chain offered: %+v", a.prompt)
	}
	typeIn(a, "lead")
	has("the keys play", "// midi notes play lead\nlead: seq 60 >> sawsynth 0.01 0.1")
	hit(a, 'm')
	typeIn(a, "bass")
	has("the keys play another", "// midi notes play bass\nbass: seq 36 >> sawsynth 0.01 0.1")
	if strings.Contains(a.ed.Text(), "play lead") {
		t.Error("lead still plays the keys")
	}
	hit(a, 'm')
	typeIn(a, "nothing here")
	if !said(a, "no chain called") {
		t.Errorf("a chain that is not there: %q", lastSaid(a))
	}
	hit(a, 'w')
	if !said(a, "C#4: the set is not playing") {
		t.Errorf("a key while nothing runs: %q", lastSaid(a))
	}
	// octave, velocity, length
	hit(a, 'x', 'x', 'x', 'x', 'x', 'x', 'v', 'v', 'v', 'c', 'n', 'n', 'n', 'n', 'b')
	if a.vd.octave != 8 || a.vd.velocity != 117 || vdLengths[a.vd.length] != 2 {
		t.Errorf("octave %d, velocity %d, length %v", a.vd.octave, a.vd.velocity, vdLengths[a.vd.length])
	}
	hit(a, ';') // the top key of the top octave
	if !said(a, "E9") {
		t.Errorf("the top key: %q", lastSaid(a))
	}
	hit(a, 'z', 'z', 'z', 'z')
	// pad 2: Enter says what it does
	hit(a, '2')
	if a.vd.sel != 1 || !said(a, "pad 2 does nothing yet") {
		t.Fatalf("pad 2: sel %d, %q", a.vd.sel, lastSaid(a))
	}
	hit(a, kEnter)
	typeIn(a, "section b")
	has("a pad", "// midi note 37 section b")
	if !strings.Contains(paneText(a, 60, 27), " 2  section b") {
		t.Errorf("the pad does not say what it does:\n%s", paneText(a, 60, 27))
	}
	hit(a, kEnter)
	typeIn(a, "section z")
	if !said(a, "no section called z") {
		t.Errorf("a section that is not there: %q", lastSaid(a))
	}
	// fader 1: Enter says what it moves, and moving it says so
	for a.vd.sel < vdPads {
		hit(a, kRight)
	}
	hit(a, kEnter)
	typeIn(a, "level lead")
	has("a fader", "// midi cc 20 level lead")
	hit(a, kDown, kDown, kPgDn)
	if a.vd.faders[0] != 76 || !said(a, "fader 1 at 76 · level lead") {
		t.Errorf("fader 1: %d, %q", a.vd.faders[0], lastSaid(a))
	}
	hit(a, kRight, kUp)
	if a.vd.faders[1] != 104 || !said(a, "moves nothing yet") {
		t.Errorf("fader 2: %d, %q", a.vd.faders[1], lastSaid(a))
	}
	hit(a, kLeft, kEnter)
	typeIn(a, "nothing")
	if strings.Contains(a.ed.Text(), "cc 20") {
		t.Errorf("the fader still moves something:\n%s", a.ed.Text())
	}
	if ms := glicol.Mistakes(a.ed.Text()); len(ms) != 0 {
		t.Errorf("mistakes: %+v", ms)
	}
	hit(a, kEsc)
	if a.tp.focus {
		t.Error("Esc did not give the keys back")
	}
}

// A fader of the device is learnt as a controller's is: l on a strip, then
// the fader moved, and from then on it moves the strip.
func TestAFaderOfTheDeviceIsLearnt(t *testing.T) {
	a := testApp()
	a.learn("track:drums")
	if a.learning != "track:drums" {
		t.Fatalf("not learning with no controller plugged in: %q", lastSaid(a))
	}
	a.handleKey(key{kind: kRune, r: 'K', alt: true})
	a.midiCC = make(chan midi.Message, 8)
	hit(a, kRight, kRight, kUp)
	if a.learning != "" || a.vdLearnt(a.vd.sel-vdPads) != "drums' level" && a.vdLearnt(a.vd.sel-vdPads) == "" {
		t.Fatalf("not learnt: %q, %q", a.learning, lastSaid(a))
	}
	if !strings.Contains(paneText(a, 60, 27), "(learnt)") {
		t.Errorf("the fader does not say what it learnt:\n%s", paneText(a, 60, 27))
	}
}

// The device goes to the output with the least delay by itself when
// nothing plays, says how late a key is heard, and where there is no such
// output says that.
func TestTheDeviceSaysHowLateAKeyIsHeard(t *testing.T) {
	a := testApp()
	a.handleKey(key{kind: kRune, r: 'K', alt: true})
	if !said(a, "about a tenth of a second on: this computer has no quicker output") {
		t.Errorf("with no quick output: %q", lastSaid(a))
	}
	old := quickest
	quickest = func() (string, bool) { return "none", true } // an output that opens here, and is not the quick one
	t.Cleanup(func() { quickest = old })
	hit(a, 'q')
	if a.cfg.Sink != "none" || !said(a, "the quick output would not open") {
		t.Errorf("q: output %q, %q", a.cfg.Sink, lastSaid(a))
	}
}
