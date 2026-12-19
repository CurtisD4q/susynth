package live

import (
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
)

// A note that comes in by MIDI is heard on a chain of Glicol's own synth
// that the set says plays them, through the chain's own effects, while the
// chain's seq plays on; four sound together; and the set is as written.
func TestNotesThatComeInPlayGlicolsOwnSynth(t *testing.T) {
	code := "// bpm 120\n// midi notes play lead\nlead: seq _ >> sawsynth 0.005 0.6 >> lpf 3000.0 1.0 >> mul 0.4\nkick: seq 60 _ >> bd 0.1 >> mul 0.5\n"
	eng := engine.New()
	s := New(eng, testCache)
	defer s.Close()
	<-s.Ready()
	if s.feed.liveBuses() != 4 {
		t.Fatalf("Glicol has %d buses for notes played by hand", s.feed.liveBuses())
	}
	s.Run(code, 1)
	play(s, 4) // Glicol's synths sound once as they start: past that
	for _, n := range s.Notes() {
		if n.Kind == "err" || n.Warn {
			t.Fatalf("%+v", n)
		}
	}
	if !s.Voiced("lead") || s.Voiced("kick") {
		t.Fatalf("voiced: lead %v, kick %v", s.Voiced("lead"), s.Voiced("kick"))
	}
	if l := levels(s)["lead"]; l > 0.001 {
		t.Fatalf("the lead sounds before a note is played: %v", l)
	}
	s.MidiIn("note_on", 1, []int{69, 127})
	play(s, 0.15)
	one := levels(s)["lead"]
	if one < 0.01 {
		t.Fatalf("the note is not heard: %v", one)
	}
	play(s, 3)
	if l := levels(s)["lead"]; l > one/4 {
		t.Errorf("the note is still heard long after: %v, from %v", l, one)
	}
	// softer played softer; four at once louder than one
	s.MidiIn("note_on", 1, []int{69, 32})
	play(s, 0.15)
	if soft := levels(s)["lead"]; soft > one*0.6 || soft < one*0.05 {
		t.Errorf("played softly: %v, hard: %v", soft, one)
	}
	play(s, 3)
	for _, n := range []int{57, 61, 64, 69} {
		s.MidiIn("note_on", 1, []int{n, 127})
	}
	play(s, 0.15)
	if chord := levels(s)["lead"]; chord < one*1.4 {
		t.Errorf("four notes together: %v, one: %v", chord, one)
	}
	// run again while it plays: the voices are there still
	s.SetChangeOn(OnNow)
	s.Run(code+"// more\n", 2)
	play(s, 3)
	s.MidiIn("note_on", 1, []int{69, 127})
	play(s, 0.15)
	if l := levels(s)["lead"]; l < one/2 {
		t.Errorf("after a run the note is not heard: %v", l)
	}
	for _, n := range s.Notes() {
		if n.Kind == "err" || n.Warn {
			t.Errorf("said: %s", n.Text)
		}
	}
}
