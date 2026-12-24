// Package voice is the grammar of the two instruments the program makes
// itself, a singer (plays voice ah oo, choir) and a plain tone (plays tone
// bell), and the figures of the singer's vowels: what a language needs to
// read such a line, to check it, and to write the singer in its own words
// for a site that has no such instrument. The sound itself is made by the
// program (internal/synth), from these same figures.
package voice

import (
	"fmt"
	"math"
	"math/cmplx"
	"strings"
)

// Vowels, in the formant tables' order, by the words a set may use.
var voiceVowels = map[string]int{
	"a": 0, "ah": 0, "aa": 0,
	"e": 1, "eh": 1,
	"i": 2, "ee": 2, "ih": 2,
	"o": 3, "oh": 3,
	"u": 4, "oo": 4, "uu": 4,
}

var vowelSaid = [5]string{"ah", "eh", "ee", "oh", "oo"}

// Voices, in the formant tables' order (25 numbers each).
var voiceKinds = map[string]int{"soprano": 0, "alto": 1, "countertenor": 2, "counter-tenor": 2, "tenor": 3, "bass": 4}

var kindSaid = [5]string{"soprano", "alto", "counter-tenor", "tenor", "bass"}

// Spec is what a voice line asks for.
type Spec struct {
	Vowels []int // in turn, one a note; none is ah
	Kind   int   // a voice from voiceKinds, or -1: by each note's pitch
	Choir  bool  // four voices, each a little out from the others
}

// How says how a voice line reads.
const How = "plays voice, then vowels in turn, one a note (ah eh ee oh oo, or a e i o u), soprano, alto, countertenor, tenor or bass for one voice, and choir for four"

// Parse reads the words after "voice" in a plays line.
func Parse(words string) (Spec, error) {
	v := Spec{Kind: -1}
	for _, w := range strings.Fields(strings.ToLower(words)) {
		switch k, isKind := voiceKinds[w]; {
		case isKind:
			v.Kind = k
		case w == "choir":
			v.Choir = true
		default:
			n, ok := voiceVowels[w]
			if !ok {
				return v, fmt.Errorf("voice: %q is not a vowel or a voice: %s", w, How)
			}
			v.Vowels = append(v.Vowels, n)
		}
	}
	if len(v.Vowels) == 0 {
		v.Vowels = []int{0}
	}
	if len(v.Vowels) > 64 {
		return v, fmt.Errorf("voice: %d vowels; 64 at most", len(v.Vowels))
	}
	return v, nil
}

// String says the spec in words, as a log line has it.
func (v Spec) String() string {
	var w []string
	for _, n := range v.Vowels {
		w = append(w, vowelSaid[n])
	}
	s := strings.Join(w, " ")
	if v.Kind >= 0 {
		s += ", " + kindSaid[v.Kind]
	} else {
		s += ", the voice by each note's pitch"
	}
	if v.Choir {
		s += ", a choir of four"
	}
	return s
}

// KindFor is the voice that sings MIDI note n best.
func KindFor(n int) int {
	switch {
	case n < 50:
		return 4
	case n < 57:
		return 3
	case n < 63:
		return 2
	case n < 69:
		return 1
	}
	return 0
}

// RMS is how loud a held note of the voice is.
const RMS = 0.2

// choirCents are how far out each of the four singers of a choir is.
var choirCents = []float64{-7, 6, -2, 9}

// Formant is one resonance of a vowel, for a low-pass filter to make: its
// frequency, its Q, and how much of the filter's sound to mix in.
type Formant struct{ Hz, Q, Mul float64 }

// Formants are the first three formants of vowel (0 to 4: ah eh ee oh
// oo) as the voice of kind sings it, for three resonant low-passes side by
// side on a saw: their Muls make a saw under an envperc, which is louder
// for a higher note, as loud at the notes given, taken together, as the
// voice is while held.
func Formants(vowel, kind int, notes []int) []Formant {
	base := 25*kind + 5*vowel
	// res is a two-pole resonance at f, q, heard at hz
	res := func(f, q, hz float64) complex128 {
		x := hz / f
		return 1 / complex(1-x*x, x/q)
	}
	var f, q [5]float64
	for k := range f {
		f[k] = VowelFreqs[base+k]
		q[k] = f[k] / math.Max(1/VowelBWs[base+k], 60)
	}
	out := make([]Formant, 3)
	for k := range out {
		// what the voice's five in a row give at this one's peak
		at := 1.0
		for j := range f {
			at *= cmplx.Abs(res(f[j], q[j], f[k]))
		}
		wide := math.Min(q[k], 14) // narrower rings on a note that is not on it
		out[k] = Formant{Hz: f[k], Q: wide, Mul: at / wide}
	}
	var sum float64
	for _, note := range notes {
		f0 := 440 * math.Pow(2, float64(note-69)/12)
		for h := 1; float64(h)*f0 < 7000; h++ {
			var z complex128
			for _, o := range out {
				z += complex(o.Mul, 0) * res(o.Hz, o.Q, float64(h)*f0)
			}
			a := cmplx.Abs(z) * 2 / math.Pi / float64(h) * math.Pow(2, float64(note-60)/12)
			sum += a * a / 2
		}
	}
	for k := range out {
		out[k].Mul *= RMS / math.Sqrt(sum/float64(max(1, len(notes))))
	}
	return out
}

// Kind is the voice that sings note for a line that names kind (below
// 0: none, so the one whose range the note is in).
func Kind(kind, note int) int {
	if kind < 0 {
		return KindFor(note)
	}
	return kind
}

// ChoirCents are how far out each singer of a choir is.
func ChoirCents() []float64 {
	return append([]float64(nil), choirCents...)
}

// VowelName says a vowel's number in a word.
func VowelName(v int) string { return vowelSaid[v] }

// IsVowel reports whether w is a vowel the voice sings, and Vowel is its
// number.
func IsVowel(w string) bool { _, ok := voiceVowels[strings.ToLower(w)]; return ok }

// Vowel is the number of the vowel w (0, ah, for no vowel).
func Vowel(w string) int { return voiceVowels[strings.ToLower(w)] }
