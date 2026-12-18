package ui

import (
	"io"
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/midi"
)

type nopCloser struct{}

func (nopCloser) Close() error { return nil }

// MIDI learn: l, then a knob that moves, ties the knob to the thing under
// the cursor; after that the knob moves it; and what was learnt is kept.
func TestMidiLearn(t *testing.T) {
	a, f := plugApp(t)
	a.midiCC = make(chan midi.Message, 16)
	// with no controller plugged in it learns all the same: the MIDI
	// device (Alt+K) has faders to learn from
	a.learn("master")
	if a.learning != "master" {
		t.Fatal("not learning without a controller")
	}
	a.learn("master") // asked again, it stops waiting
	var in io.Closer = nopCloser{}
	a.midiIn = in

	// the master volume
	a.learn("master")
	a.midiGot("pad", midi.Message{Kind: "control_change", Channel: 1, Values: []int{7, 10}})
	a.midiGot("pad", midi.Message{Kind: "note_on", Channel: 1, Values: []int{60, 100}}) // not a knob
	a.pollMidi()
	if a.learning != "" || len(a.cfg.MidiMap) != 1 || a.cfg.MidiMap[0].Target != "master" || a.cfg.MidiMap[0].Control != 7 {
		t.Fatalf("learnt %+v", a.cfg.MidiMap)
	}
	a.midiGot("pad", midi.Message{Kind: "control_change", Channel: 1, Values: []int{7, 64}})
	a.pollMidi()
	if amp := a.eng.Mixer().Amp; amp != 0.5 {
		t.Errorf("the knob half way put the master at %v, want 0.5", amp)
	}
	a.midiGot("pad", midi.Message{Kind: "control_change", Channel: 1, Values: []int{7, 127}})
	a.pollMidi()
	if amp := a.eng.Mixer().Amp; amp != 1 {
		t.Errorf("the knob at the top put the master at %v, want 1", amp)
	}
	a.midiGot("pad", midi.Message{Kind: "control_change", Channel: 2, Values: []int{7, 0}}) // another channel: not it
	a.pollMidi()
	if amp := a.eng.Mixer().Amp; amp != 1 {
		t.Errorf("a knob on another channel moved the master to %v", amp)
	}

	_ = f // the plug-in host, for the part below
	// a plug-in's control, from its page
	a.gotoPage(pagePlugins)
	a.openPlug(nil, "Dexed")
	a.ps.sel = 0
	a.plugKey(rk('l'))
	a.midiControl(1, 21, 64)
	a.midiControl(1, 21, 127)
	if len(f.sets) != 1 || !strings.HasPrefix(f.sets[0], "Dexed Cutoff=") {
		t.Errorf("the knob should move Cutoff: %v", f.sets)
	}
	if text := strings.Join(a.drawText(140, 40), "\n"); !strings.Contains(text, "cc21") {
		t.Errorf("the control should show its knob:\n%s", text)
	}
	// the same knob learnt for something else leaves the first
	a.learn("master")
	a.midiControl(1, 21, 0)
	if len(a.cfg.MidiMap) != 1 || a.cfg.MidiMap[0].Target != "master" || a.cfg.MidiMap[0].Control != 21 {
		t.Errorf("one knob, one thing: %+v", a.cfg.MidiMap)
	}
	a.forget("master")
	if len(a.cfg.MidiMap) != 0 {
		t.Errorf("forgotten: %+v", a.cfg.MidiMap)
	}
}
