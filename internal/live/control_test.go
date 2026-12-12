package live

import (
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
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
