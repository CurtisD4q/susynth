package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/susynth/susynth-glicol/internal/config"
	"github.com/susynth/susynth-glicol/internal/live"
	"github.com/susynth/susynth-glicol/internal/midi"
	"github.com/susynth/susynth-glicol/internal/soundfile"
)

// The device shows what it is wired to and what comes in: a played key
// lights and fades, a hit pad flashes, a controller's lamp flickers, a
// line says where it is said and when another for its control does
// nothing, a fader that sets a number says the number, and the takes of
// the chain the keys play are listed with the one in use.
func TestTheDeviceShowsWhatIsPlayedAndWired(t *testing.T) {
	a := testApp()
	now := time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)
	vdClock = func() time.Time { return now }
	defer func() { vdClock = time.Now }()
	a.midiCC = make(chan midi.Message, 16)
	a.ed = newEditor("// midi cc 20 sets ~cut 300 3000\n// midi cc 21 level lead\nlead: seq 60 _ 62 _ >> sawsynth 0.01 0.2\n~cut: sig 800\n")
	a.lineSnap = a.ed.Lines()
	sf, err := soundfile.Parse(strings.NewReader("midi notes play lead\nmidi note 36 next section\nmidi cc 20 level lead\nmidi cc 22 filter lead  # knob 3, Launchkey Mini\n" +
		"take lead 1 · 1 note over 1 bar · MIDI device · 2026-12-20 14:02 · in use\n"))
	if err != nil {
		t.Fatal(err)
	}
	a.sound = sf
	a.cfg.MidiMap = []config.MidiBinding{{Channel: 1, Control: 21, Target: "master"}, {Channel: 1, Control: 23, Target: "master"}}
	a.handleKey(key{kind: kRune, r: 'K', alt: true})
	a.handleKey(rk('4'))
	// a take, so the chain has one
	beat := 8.0
	a.vdBeat = func() float64 { return beat }
	a.vd.rec, a.vd.recFrom = true, 8
	a.recNote(64, 90)
	beat = 11.9
	hit(a, ' ')
	hw := a.heard()
	// where each line is said, and what clashes
	for sel, want := range map[int]vdBound{
		0:          {does: "next section", src: "snd"},
		vdPads:     {does: "sets ~cut 300 3000", src: "set", clash: "the sound file's line 3 (midi cc 20 level lead) does nothing"},
		vdPads + 1: {does: "level lead", src: "set", clash: "learnt for every song (the master volume): the song's line wins"},
		vdPads + 2: {does: "filter lead", src: "snd", tag: "knob 3, Launchkey Mini"},
		vdPads + 3: {does: "the master volume (learnt)", src: "all"},
		vdPads + 4: {does: "—"},
	} {
		got := a.vdBoundOf(hw, sel)
		if got.does != want.does || got.src != want.src || got.clash != want.clash || got.tag != want.tag {
			t.Errorf("pad or fader %d: %+v\nwant %+v", sel, got, want)
		}
	}
	if b := a.vdBoundOf(hw, vdPads); b.real(127) != "3000" || b.real(0) != "300" || a.vdBoundOf(hw, vdPads+1).real(64) != "" {
		t.Errorf("the number a fader sets: %q %q", b.real(127), b.real(0))
	}
	pane := paneText(a, 64, 30)
	for _, want := range []string{"!set", "snd", "all", "sets ~cut 300 3000 · 2426", "knob 3, Launchkey", "takes  0  1 ", "1 notes · 1 bars · MIDI device · 2026-12-20 14:02", "○ keys"} {
		if !strings.Contains(pane, want) {
			t.Errorf("the device lacks %q:\n%s", want, pane)
		}
	}

	// a key played lights, as hard as it was played, and fades over its length
	a.midiGot("Launchkey Mini", midi.Message{Kind: "note_on", Channel: 1, Values: []int{64, 127}})
	a.midiGot("Launchkey Mini", midi.Message{Kind: "note_on", Channel: 1, Values: []int{67, 20}})
	hard, soft := a.seen.level(64, now), a.seen.level(67, now)
	if hard <= soft || soft <= 0 || hard > 1 || a.seen.level(65, now) != 0 {
		t.Errorf("lit: hard %v, soft %v, unplayed %v", hard, soft, a.seen.level(65, now))
	}
	if later := a.seen.level(64, now.Add(100*time.Millisecond)); later >= hard || later <= 0 {
		t.Errorf("a key should fade: %v then %v", hard, later)
	}
	if a.seen.level(64, now.Add(time.Minute)) != 0 {
		t.Error("a key stays lit")
	}
	// a pad hit flashes, and is no key; the controller's lamp is lit while it sends
	a.midiGot(midi.DevicePort, midi.Message{Kind: "note_on", Channel: live.DrumChannel, Values: []int{36, 127}})
	if !a.seen.padLit(0, now) || a.seen.padLit(1, now) || a.seen.padLit(0, now.Add(time.Second)) || a.seen.level(36, now) != 0 {
		t.Error("a pad hit flashes pad 1 for a moment, and lights no key")
	}
	if !a.seen.sending("Launchkey Mini", now) || a.seen.sending("Launchkey Mini", now.Add(time.Second)) || a.seen.sending("nanoKONTROL", now) {
		t.Error("the lamp of a controller that sends")
	}
	a.midiPorts = func() []string { return []string{"Launchkey Mini"} }
	if pane := paneText(a, 64, 30); !strings.Contains(pane, "◉ keys") || !strings.Contains(pane, "◉ Launchkey Mini") {
		t.Errorf("the lamps:\n%s", pane)
	}

	// a controller's fader on the device's numbers moves the fader shown, gliding there
	a.midiGot("Launchkey Mini", midi.Message{Kind: "control_change", Channel: 1, Values: []int{24, 0}})
	a.pollMidi()
	if a.vd.faders[4] != 0 {
		t.Fatalf("fader 5 is at %d", a.vd.faders[4])
	}
	if first := a.vdShown(4); first <= 0 || first >= 100 {
		t.Errorf("a fader moved from a controller glides: drawn at %d", first)
	}
	for range 10 {
		a.vdShown(4)
	}
	if a.vdShown(4) != 0 {
		t.Errorf("it should arrive: %d", a.vdShown(4))
	}
	a.vdFader(5, 30) // moved on the device itself: at once
	if a.vdShown(5) != 30 {
		t.Errorf("a fader moved here is where it is put: %d", a.vdShown(5))
	}

	// ? shows the keys in full, and back
	hit(a, '?')
	if pane := paneText(a, 64, 30); !strings.Contains(pane, "KEYS") || !strings.Contains(pane, "octave down, up") || strings.Contains(pane, "FADERS") {
		t.Errorf("the keys in full:\n%s", pane)
	}
	hit(a, '?')
	if pane := paneText(a, 64, 30); !strings.Contains(pane, "FADERS") {
		t.Errorf("the device again:\n%s", pane)
	}
	// narrow or short, it still draws: rows where tiles and a piano have no room
	for _, size := range [][2]int{{18, 12}, {30, 16}, {44, 20}, {120, 50}} {
		for _, view := range []vdView{vdAll, vdKeyboard, vdPadGrid, vdFaderBank} {
			a.vd.view = view
			paneText(a, size[0], size[1])
		}
	}
}
