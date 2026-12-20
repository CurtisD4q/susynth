package ui

import (
	"github.com/susynth/susynth-glicol/internal/config"
	"github.com/susynth/susynth-glicol/internal/live"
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

// What is learnt for every song leaves a control alone while the song
// that runs has a line of its own for it: a knob moves one thing.
func TestTheSongsLineWinsOverWhatIsLearnt(t *testing.T) {
	a := testApp()
	a.midiCC = make(chan midi.Message, 16)
	a.cfg.MidiMap = []config.MidiBinding{{Channel: 1, Control: 7, Target: "master"}}
	a.ed = newEditor("// midi cc 7 level tone\ntone: sin 440 >> mul 0.1\n")
	a.midiGot(midi.DevicePort, midi.Message{Kind: "control_change", Channel: 1, Values: []int{7, 64}})
	a.pollMidi()
	if amp := a.eng.Mixer().Amp; amp != 1 {
		t.Fatalf("the song has cc 7 for tone's level, run or not: the master should stay at 1, and is at %v", amp)
	}
	if got := a.ccFrom(1, 7); got != "MIDI device" {
		t.Errorf("where control 7 came from: %q", got)
	}
	if got := a.ccFrom(1, 20); got != "" {
		t.Errorf("a control that has not moved came from %q", got)
	}
	a.midiGot(midi.DevicePort, midi.Message{Kind: "control_change", Channel: 1, Values: []int{21, 1}})
	if got := a.ccFrom(1, 21); got != "fader 2, MIDI device" {
		t.Errorf("where control 21 came from: %q", got)
	}
	if testing.Short() {
		return // the rest starts Glicol
	}
	a.seq = live.New(a.eng, engineCache)
	defer a.seq.Close()
	<-a.seq.Ready()
	a.eval(true)
	if !a.seq.MidiBinds(true, 7, 1) {
		t.Fatalf("the set did not run: %q", lastSaid(a))
	}
	a.midiGot(midi.DevicePort, midi.Message{Kind: "control_change", Channel: 1, Values: []int{7, 127}})
	a.pollMidi()
	if amp := a.eng.Mixer().Amp; amp != 1 {
		t.Errorf("the song has cc 7 for tone's level: the master should stay at 1, and is at %v", amp)
	}
	// a song with no line for the control leaves it to what is learnt
	a.ed = newEditor("tone: sin 440 >> mul 0.1\n")
	a.eval(true)
	a.midiGot(midi.DevicePort, midi.Message{Kind: "control_change", Channel: 1, Values: []int{7, 64}})
	a.pollMidi()
	if amp := a.eng.Mixer().Amp; amp != 0.5 {
		t.Errorf("with no line of the song's, what is learnt moves the master: %v", amp)
	}
}
