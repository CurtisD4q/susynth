package live

import (
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/synth/sfztest"
)

// A note that comes in by MIDI plays the chain the set says plays them, on
// its instrument; a fader the set ties to the chain's level moves it; a pad
// on the drum channel does what its line says, and is not played as a note.
func TestNotesThatComeInPlayAChain(t *testing.T) {
	file, err := sfztest.Write(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	code := "// bpm 120\n// keys plays sfz " + file + "\n// midi notes play keys\n// midi cc 20 level keys\n// midi cc 21 filter keys\n// midi note 36 toggles keys\n" +
		"keys: seq _ >> sawsynth 0.01 0.4 >> mul 0.5\nown: seq _ >> sawsynth 0.01 0.4 >> mul 0.5\n"
	eng := engine.New()
	eng.SetSFZWait(true)
	s := New(eng, testCache)
	defer s.Close()
	<-s.Ready()
	s.Run(code, 1)
	play(s, 0.5)
	for _, n := range s.Notes() {
		if n.Kind == "err" || n.Warn {
			t.Fatalf("%+v", n)
		}
	}
	if l := levels(s)["keys"]; l > 0.001 {
		t.Fatalf("keys sounds before a note is played: %v", l)
	}
	s.mu.Lock()
	got := s.midiPlays
	s.mu.Unlock()
	if len(got) != 1 || got[0] != "keys" {
		t.Fatalf("plays: %v", got)
	}
	if eng.Instrument("keys") != "sfz" || eng.Instrument("own") != engine.OwnSound || eng.Instrument("nothing") != "" {
		t.Errorf("instruments: %q %q %q", eng.Instrument("keys"), eng.Instrument("own"), eng.Instrument("nothing"))
	}
	s.SetLiveLength(1)
	s.MidiIn("note_on", 1, []int{69, 100})
	play(s, 0.2)
	heard := levels(s)["keys"]
	if heard < 0.01 {
		t.Fatalf("the note is not heard: %v", heard)
	}
	play(s, 3) // held a beat, then released and died away
	after := levels(s)["keys"]
	if after > heard/4 {
		t.Errorf("the note is still heard long after its end: %v, from %v", after, heard)
	}
	// a pad on the drum channel mutes the chain, and plays no note
	s.MidiIn("note_on", DrumChannel, []int{36, 127})
	play(s, 0.3)
	if !trackView(t, eng, "keys").Mute {
		t.Error("the pad did not mute the chain")
	}
	if l := levels(s)["keys"]; l > after {
		t.Errorf("the pad's note was played: %v, from %v", l, after)
	}
	s.MidiIn("note_on", DrumChannel, []int{36, 127})
	// the fader: 100 is the chain as it is
	s.MidiIn("control_change", 1, []int{20, 50})
	play(s, 0.1)
	if lv := trackView(t, eng, "keys").Level; lv != 0.5 {
		t.Errorf("the fader at 50: level %v", lv)
	}
	s.MidiIn("control_change", 1, []int{20, 127})
	s.MidiIn("control_change", 1, []int{21, 0})
	play(s, 0.1)
	if v := trackView(t, eng, "keys"); v.Level != 1.27 || v.LPF == 0 {
		t.Errorf("the fader at 127 and the filter closed: %+v", v)
	}
	s.MidiIn("control_change", 1, []int{21, 127})
	play(s, 0.1)
	if v := trackView(t, eng, "keys"); v.LPF != 0 {
		t.Errorf("the filter at 127 is not open: %+v", v)
	}
	// a note out of range, and one when nothing runs, are let be
	s.MidiIn("note_on", 1, []int{0, 100})
	s.Stop(false)
	s.MidiIn("note_on", 1, []int{69, 100})
}
