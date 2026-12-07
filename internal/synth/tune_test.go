package synth

import (
	"math"
	"strings"
	"testing"
)

// notInOnePitch are the synths whose sound is not one steady pitch, by
// design, so the house's 1 cent does not apply to them.
var notInOnePitch = map[string]string{
	"dsaw": "two oscillators, detuned", "mod_dsaw": "two oscillators, detuned",
	"dpulse": "two oscillators, detuned", "dtri": "two oscillators, detuned",
	"tech_saws": "detuned saws", "hoover": "detuned saws", "growl": "detuned",
	"winwood_lead": "detuned", "zawa": "a moving sync saw", "rodeo": "a chorus",
	"blade": "vibrato", "organ_tonewheel": "a rotary speaker's pitch vibrato",
	"tb303": "a resonant filter sweeping past the harmonics", "gabberkick": "a pitch sweep",
	"hollow": "filtered noise", "dull_bell": "a bell's partials", "pretty_bell": "a bell's partials",
	"piano": "stretch tuning, as a real piano's",
}

// Every synth with one steady pitch is in tune within 1 cent from C2 to
// C7 (the house standard).
func TestSynthsAreInTune(t *testing.T) {
	for _, s := range SonicSynths {
		if _, skip := notInOnePitch[s.Name]; skip || s.Drum != "" ||
			strings.HasPrefix(s.Name, "sound_in") || s.Name == "sfz" ||
			strings.Contains(s.Name, "noise") || strings.HasPrefix(s.Name, "sc808") || strings.Contains(s.Name, "ambience") {
			continue
		}
		notes := []float64{36, 48, 60, 72, 84, 96}
		if raceOn {
			notes = []float64{36, 96}
		}
		for _, n := range notes {
			v, err := New("c4", 48000, 0, 48000*4, Params{Wave: s.Wave, Gain: 1, Note: n, Release: 3}, 3)
			if err != nil {
				t.Fatal(err)
			}
			x := make([]float64, 4800+65536)
			for i := range x {
				l, r := v.Next()
				x[i] = float64(l+r) / 2
			}
			want := midiHz(n)
			if c := cents(pitchNear(x[4800:], want), want); math.Abs(c) > 1 {
				t.Errorf(":%s at %.0f Hz: %+.2f cents", s.Name, want, c)
			}
		}
	}
}
