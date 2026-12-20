package live

import (
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/plugin"
)

// MIDI moves numbers in the code and mutes chains, as the code says; a
// tempo for the Link session is the tempo here with no session.
func TestMidiAndLinkComments(t *testing.T) {
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	s.SetChangeOn(OnNow)
	code := "// link bpm 128\n// midi cc 74 sets ~amp 0 0.4\n// midi note 37 toggles pad\n" +
		"tone: sin 440 >> mul ~amp\n~amp: sig 0.0\npad: saw 110 >> lpf 800.0 1.0 >> mul 0.2"
	s.Run(code, 1)
	play(s, 0.6)
	if bpm := s.Eng.BPM(); bpm != 128 {
		t.Errorf("tempo %v", bpm)
	}
	if l := levels(s)["tone"]; l > 1e-3 {
		t.Fatalf("tone before the knob: %v", l)
	}
	s.MidiIn("control_change", 1, []int{74, 127})
	play(s, 0.6)
	if l := levels(s)["tone"]; l < 0.05 {
		t.Errorf("the knob did not bring the tone up: %v", l)
	}
	s.MidiIn("note_on", 3, []int{37, 100})
	s.MidiIn("note_off", 3, []int{37, 0})
	play(s, 0.1)
	for _, tr := range s.Eng.Snapshot().Tracks {
		if tr.Name == "pad" && !tr.Mute {
			t.Error("note 37 did not mute the pad")
		}
	}
	s.MidiIn("note_on", 3, []int{37, 100})
	play(s, 0.1)
	for _, tr := range s.Eng.Snapshot().Tracks {
		if tr.Name == "pad" && tr.Mute {
			t.Error("note 37 again did not bring the pad back")
		}
	}
}

// A MIDI pad that asks of the song what cannot be done says why, where
// before it did nothing and said nothing.
func TestAMidiPadThatCannotActSaysWhy(t *testing.T) {
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	s.Run("// midi note 40 next section\n// midi note 41 hold\ntone: sin 440 >> mul 0.1", 1)
	play(s, 0.2)
	s.Notes()
	s.MidiIn("note_on", 1, []int{40, 100})
	s.MidiIn("note_on", 1, []int{41, 100})
	var said []Note
	for _, n := range s.Notes() {
		if n.Warn {
			said = append(said, n)
		}
	}
	if len(said) != 2 || said[0].Line != 1 || said[1].Line != 2 || said[0].Text != "midi: no song is playing" {
		t.Errorf("%+v", said)
	}
}

// A fader is the master volume when the code says so, and the code's own
// line for a control is known of, for what is learnt to leave it alone.
func TestMidiMovesTheMaster(t *testing.T) {
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	s.Run("// midi cc 7 master\n// midi cc 9 channel 2 level tone\ntone: sin 440 >> mul 0.1", 1)
	play(s, 0.2)
	s.MidiIn("control_change", 1, []int{7, 64})
	if amp := s.Eng.Mixer().Amp; amp != 0.5 {
		t.Errorf("the fader half way put the master at %v, want 0.5", amp)
	}
	if !s.MidiBinds(true, 7, 5) || !s.MidiBinds(true, 9, 2) || s.MidiBinds(true, 9, 3) || s.MidiBinds(false, 7, 1) || s.MidiBinds(true, 8, 1) {
		t.Error("which controls the code has lines for")
	}
}

// What is said of a control its plug-in does not have is one thing, for
// an lfo line and a midi line alike: each begins with its own kind.
func TestAControlThePlugInLacks(t *testing.T) {
	ps := []plugin.Param{{Name: "A Filter 1 Cutoff", Min: 0, Max: 1}, {Name: "Fixed", Min: 1, Max: 1}}
	if p, why := PlugControl("midi", "Surge XT", "a filter 1 cutoff", ps); why != "" || p.Name != "A Filter 1 Cutoff" {
		t.Errorf("a control it has: %+v %q", p, why)
	}
	_, midi := PlugControl("midi", "Surge XT", "Cutoff", ps)
	_, lfo := LFOControl("Surge XT", "Cutoff", ps)
	if !strings.HasPrefix(midi, `midi: plug-in Surge XT has no control named "Cutoff", so nothing moves; did you mean "A Filter 1 Cutoff"?`) || lfo != "lfo"+strings.TrimPrefix(midi, "midi") {
		t.Errorf("a control it lacks:\n%s\n%s", midi, lfo)
	}
	if _, why := PlugControl("midi", "Surge XT", "Fixed", ps); !strings.Contains(why, "midi: Surge XT's \"Fixed\" has no range") {
		t.Errorf("a control that cannot move: %q", why)
	}
}
