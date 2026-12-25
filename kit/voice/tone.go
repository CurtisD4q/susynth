package voice

import (
	"fmt"
	"math"
	"strings"
)

// The tone: a plain synth the program's own player plays as it plays a
// sampled instrument (// lead plays tone bell attack 2 decay 1200). This
// is the line's grammar; the sound is made by the program.

// ToneSpec is what a tone line asks for.
type ToneSpec struct {
	Wave   string  // one of ToneWaves
	Attack float64 // seconds
	Decay  float64 // seconds from there to nothing; 0: held while the note is
	Detune float64 // cents between two copies, left and right; 0: one
}

// ToneWaves are its sounds.
var ToneWaves = []string{"sine", "triangle", "square", "saw", "bell", "noise"}

// ToneHow says how a tone line reads.
const ToneHow = "plays tone, then sine, triangle, square, saw, bell or noise, then attack 5 and decay 900 (milliseconds; with no decay a note is held as long as its key) and detune 12 (cents, two copies left and right)"

// ParseTone reads the words after "tone" in a plays line.
func ParseTone(words string) (ToneSpec, error) {
	t := ToneSpec{Attack: 0.005}
	f := strings.Fields(strings.ToLower(words))
	for i := 0; i < len(f); i++ {
		w := f[i]
		if i == 0 {
			for _, n := range ToneWaves {
				if n == w {
					t.Wave = w
				}
			}
			if t.Wave == "" {
				return t, fmt.Errorf("tone: there is no %q: %s", w, ToneHow)
			}
			continue
		}
		var v float64
		if i+1 >= len(f) {
			return t, fmt.Errorf("tone: %s has no number: %s", w, ToneHow)
		}
		if _, err := fmt.Sscanf(f[i+1], "%g", &v); err != nil || math.IsNaN(v) || v < 0 {
			return t, fmt.Errorf("tone: %s %s is not a number: %s", w, f[i+1], ToneHow)
		}
		i++
		switch w {
		case "attack":
			t.Attack = min(v/1000, 10)
		case "decay":
			t.Decay = min(v/1000, 30)
		case "detune":
			t.Detune = min(v, 100)
		default:
			return t, fmt.Errorf("tone: %q is not one of its settings: %s", w, ToneHow)
		}
	}
	if t.Wave == "" {
		return t, fmt.Errorf("tone: %s", ToneHow)
	}
	if t.Wave == "bell" && t.Decay == 0 {
		t.Decay = 3 // a bell is struck, and dies away by itself
	}
	return t, nil
}
