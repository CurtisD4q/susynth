package glicol

import "testing"

// Glicol's drums and samples are named for the engine here, and nowhere in
// the engine: a synth plays pitches, and is no drum.
func TestDrum(t *testing.T) {
	for _, c := range []struct{ voice, drum, shown string }{
		{"bd", "bd", "bd"},
		{"sn", "sn", "sn"},
		{"hh", "hh", "hh"},
		{"sp:808sd", "808sd", "@sp.808sd"},
		{"sp:guitar", "guitar", "@sp.guitar"},
		{"sawsynth", "", ""},
		{"sp:", "", ""},
		{"", "", ""},
	} {
		if d, s := Drum(c.voice); d != c.drum || s != c.shown {
			t.Errorf("Drum(%q) = %q, %q, want %q, %q", c.voice, d, s, c.drum, c.shown)
		}
	}
}
