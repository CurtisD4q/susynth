package synth

import (
	"math"
	"testing"
)

// Code gives an effect's frequencies in Hz; the effects take MIDI notes.
func TestFXFromHz(t *testing.T) {
	o := map[string]float64{"cutoff": 440, "centre": 880, "mid_freq": 220, "phase": 0.5, "note": 60}
	FXFromHz(o)
	want := map[string]float64{"cutoff": 69, "centre": 81, "mid_note": 57, "phase": 0.5, "note": 60}
	if len(o) != len(want) {
		t.Fatalf("%v", o)
	}
	for k, v := range want {
		if math.Abs(o[k]-v) > 1e-9 {
			t.Errorf("%s: %v, want %v", k, o[k], v)
		}
	}
}
