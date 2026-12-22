package synth

import (
	"fmt"
	"math"
	"math/cmplx"
	"strings"
	"sync"
)

// The voice: a singer the built-in player plays as it plays an SFZ
// instrument (// lead plays voice ah oo ee). Each vowel is sung at each
// pitch it is asked for the first time a note needs it: a source with a
// voice's harmonics and slight breath, through the five formants of the
// vowel (the vowel effect's tables), with a scoop into the note and a
// vibrato that grows. The part it goes round while a note is held is a whole
// number of vibrato cycles and of the voice's own cycles, so a held note
// has no seam.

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

// VoiceSpec is what a voice line asks for.
type VoiceSpec struct {
	Vowels []int // in turn, one a note; none is ah
	Kind   int   // a voice from voiceKinds, or -1: by each note's pitch
	Choir  bool  // four voices, each a little out from the others
}

// VoiceHow says how a voice line reads.
const VoiceHow = "plays voice, then vowels in turn, one a note (ah eh ee oh oo, or a e i o u), soprano, alto, countertenor, tenor or bass for one voice, and choir for four"

// ParseVoice reads the words after "voice" in a plays line.
func ParseVoice(words string) (VoiceSpec, error) {
	v := VoiceSpec{Kind: -1}
	for _, w := range strings.Fields(strings.ToLower(words)) {
		switch k, isKind := voiceKinds[w]; {
		case isKind:
			v.Kind = k
		case w == "choir":
			v.Choir = true
		default:
			n, ok := voiceVowels[w]
			if !ok {
				return v, fmt.Errorf("voice: %q is not a vowel or a voice: %s", w, VoiceHow)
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
func (v VoiceSpec) String() string {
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

// kindFor is the voice that sings MIDI note n best.
func kindFor(n int) int {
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

// The notes a voice is sung at: one every voiceStep semitones, the notes
// between played a little faster or slower.
const (
	voiceRMS = 0.2 // how loud a held note is

	voiceLow, voiceHigh, voiceStep = 28, 100, 2
	voiceZones                     = (voiceHigh-voiceLow)/voiceStep + 1
)

// choirLayers are the four of a choir: cents out, side, how fast each
// one's vibrato goes and its own breath.
var choirLayers = []struct{ cents, pan, vib float64 }{
	{-7, -0.55, 5.1}, {6, 0.55, 5.6}, {-2, -0.2, 5.9}, {9, 0.25, 5.3},
}

var voices struct {
	sync.Mutex
	byKey map[string]*SFZ
}

// VoiceSFZ is the voice the words ask for (those after "voice" in a plays
// line), as an instrument the SFZ player plays. The same words give the
// same instrument; nothing is sung until a note asks for it.
func VoiceSFZ(words string) (*SFZ, VoiceSpec, error) {
	spec, err := ParseVoice(words)
	if err != nil {
		return nil, spec, err
	}
	key := fmt.Sprint(spec.Vowels, spec.Kind, spec.Choir)
	voices.Lock()
	defer voices.Unlock()
	if z := voices.byKey[key]; z != nil {
		return z, spec, nil
	}
	if voices.byKey == nil {
		voices.byKey = map[string]*SFZ{}
	}
	bank := fmt.Sprintf("@voice%d", len(voices.byKey)+1)
	layers := 1
	if spec.Choir {
		layers = len(choirLayers)
	}
	z := &SFZ{Path: "voice " + words, bank: bank, rrAll: true, seq: map[[5]int]int{}, turnOf: map[int]int{}}
	for i, v := range spec.Vowels {
		if z.turnOf[v] == 0 {
			z.turnOf[v] = i + 1
		}
	}
	type sung struct{ vowel, kind, note, layer int }
	var plan []sung
	for l := range layers {
		for vi, vowel := range spec.Vowels {
			for zn := range voiceZones {
				note := voiceLow + zn*voiceStep
				kind := spec.Kind
				if kind < 0 {
					kind = kindFor(note)
				}
				r := sfzRegion{index: len(plan), lokey: note - voiceStep/2, hikey: note + (voiceStep-1)/2, lovel: 1, hivel: 127,
					center: note, keytrack: 100, veltrack: 0.6, loop: true, attack: 0.015, release: 0.15, hirand: 1,
					seqLen: len(spec.Vowels), seqPos: vi + 1}
				if zn == 0 {
					r.lokey = 0
				}
				if zn == voiceZones-1 {
					r.hikey = 127
				}
				if spec.Choir {
					r.volume = -6
					r.pan = choirLayers[l].pan
				}
				plan = append(plan, sung{vowel, kind, note, l})
				z.regions = append(z.regions, r)
			}
		}
	}
	b := &Bank{Name: bank}
	for i, p := range plan {
		vib := 5.4
		cents := 0.0
		if spec.Choir {
			vib, cents = choirLayers[p.layer].vib, choirLayers[p.layer].cents
		}
		f0 := 440 * math.Pow(2, (float64(p.note)-69+cents/100)/12)
		// the length of the voice's turn is known before it is sung, for
		// the region's loop and tuning
		v := planVoice(f0, vib)
		r := &z.regions[i]
		r.frames, r.loopA, r.loopB = int64(v.frames), int64(v.a), int64(v.b)
		r.tune = 1200 * math.Log2(f0/v.f0) // f0 has the singer's cents in it
		seed := uint64(i)*0x9E3779B97F4A7C15 + 1
		vowel, kind := p.vowel, p.kind
		s := &Sample{Name: fmt.Sprintf("%s:%d", bank, i), frames: int64(v.frames), fileRate: PlayRate}
		s.gen = func() *Sample {
			return &Sample{Name: s.Name, Rate: PlayRate, Data: singVoice(v, vowel, kind, seed)}
		}
		b.Samples = append(b.Samples, s)
	}
	reg.Lock()
	if reg.banks == nil {
		reg.banks = map[string]*Bank{}
	}
	reg.banks[bank] = b
	reg.Unlock()
	voices.byKey[key] = z
	return z, spec, nil
}

// voicePlan is how one sung note is laid out, in frames at PlayRate.
type voicePlan struct {
	f0, vib    float64 // as sung: f0 makes the turn a whole number of cycles
	a, b       int     // the turn: a whole number of vibrato and voice cycles
	frames     int
	period     int // frames of the turn
	cycles     int // voice cycles in it
	vibCycles  int
	steadyFrom int // where the scoop and the growing vibrato are done
}

func planVoice(f0, vib float64) voicePlan {
	const sr = PlayRate
	p := voicePlan{vibCycles: 2}
	// the turn is two vibrato cycles; its voice cycles are a whole number,
	// and f0 is moved (a fraction of a cent) so they fill it to the frame
	p.cycles = max(1, int(math.Round(f0*float64(p.vibCycles)/vib)))
	p.period = int(math.Round(float64(p.cycles) * sr / f0))
	p.f0 = float64(p.cycles) * sr / float64(p.period)
	p.vib = float64(p.vibCycles) * sr / float64(p.period)
	p.steadyFrom = int(0.5 * sr)
	p.a = int(0.55 * sr)
	p.b = p.a + p.period
	p.frames = p.b + int(0.03*sr)
	return p
}

// singVoice sings vowel in voice kind as p lays it out.
func singVoice(p voicePlan, vowel, kind int, seed uint64) []float32 {
	const sr = float64(PlayRate)
	out := make([]float32, p.frames)
	base := 25*kind + 5*vowel
	// harmonics up to 7 kHz, falling as a voice's do once it leaves the
	// mouth (as a saw's: the formants do the rest)
	nh := max(1, int(7000/p.f0))
	amp := make([]float64, nh+1)
	for k := 1; k <= nh; k++ {
		amp[k] = 1 / float64(k)
	}
	// the formants: the vowel's five, one after another (a cascade, as
	// Klatt's synthesizer has them): each passes the others' sound, so the
	// vowel's peaks and the dips between them come out as a voice's do,
	// with no gain to set for each. Each is 1 at 0 Hz.
	type res struct{ a, b, c, y1, y2 float64 }
	var fs [5]res
	for k := range fs {
		f := vowelFreqs[base+k]
		bw := math.Max(1/vowelBWs[base+k], 60) // the table's width, 60 Hz at least
		r := math.Exp(-math.Pi * bw / sr)
		b, c := 2*r*math.Cos(2*math.Pi*f/sr), -r*r
		fs[k] = res{a: 1 - b - c, b: b, c: c}
	}
	// breath: noise that repeats with the turn, so the turn has no seam
	noise := make([]float64, p.period)
	for i := range noise {
		seed ^= seed << 13
		seed ^= seed >> 7
		seed ^= seed << 17
		noise[i] = float64(seed>>11)/(1<<52) - 1
	}
	depth := math.Pow(2, 0.25/12) - 1 // a quarter-tone either way at most
	phase := 0.0
	var sum float64
	for n := range out {
		t := float64(n) / sr
		// a scoop up into the note, done in 0.3 s; the vibrato grows from
		// 0.2 s and is whole by steadyFrom
		scoop := 0.0
		if t < 0.3 {
			x := 1 - t/0.3
			scoop = -0.35 / 12 * x * x
		}
		d := 0.0
		if n >= p.steadyFrom {
			d = depth
		} else if t > 0.2 {
			x := (t - 0.2) / (float64(p.steadyFrom)/sr - 0.2)
			d = depth * x * x
		}
		vibPhase := 2 * math.Pi * float64(n-p.a) * p.vib / sr
		f := p.f0 * math.Pow(2, scoop) * (1 + d*math.Sin(vibPhase))
		phase += f / sr
		phase -= math.Floor(phase)
		// the harmonics by the sines' own recurrence
		th := 2 * math.Pi * phase
		c2 := 2 * math.Cos(th)
		s0, s1 := 0.0, math.Sin(th)
		src := amp[1] * s1
		for k := 2; k <= nh; k++ {
			s0, s1 = s1, c2*s1-s0
			src += amp[k] * s1
		}
		breath := noise[((n-p.a)%p.period+p.period)%p.period]
		x := 0.6*src + 0.03*breath*(1+0.8*math.Max(0, s1))
		y := x
		for k := range fs {
			q := &fs[k]
			o := q.a*y + q.b*q.y1 + q.c*q.y2
			q.y2, q.y1 = q.y1, o
			y = o
		}
		if n < 1920 { // 40 ms in
			y *= 0.5 - 0.5*math.Cos(math.Pi*float64(n)/1920)
		}
		out[n] = float32(y)
		if n >= p.a && n < p.b {
			sum += y * y
		}
	}
	// every vowel at every pitch as loud as the others while held
	if rms := math.Sqrt(sum / float64(p.period)); rms > 0 {
		g := voiceRMS / rms
		for i := range out {
			out[i] *= float32(g)
		}
	}
	return out
}

// Own is the same instrument, on the same samples, with a round robin of
// its own, at its start.
func (z *SFZ) Own() *SFZ {
	z.mu.Lock()
	defer z.mu.Unlock()
	return &SFZ{Path: z.Path, bank: z.bank, regions: z.regions, skipped: z.skipped, trim: z.trim, rrAll: z.rrAll, turnOf: z.turnOf, seq: map[[5]int]int{}}
}

// Warm sings ahead every vowel the instrument has at the MIDI notes given
// (each the first time), so their first playing live is not missed while it
// is sung. It may take a while: run it aside.
func (z *SFZ) Warm(notes []int) {
	for i := range z.regions {
		r := &z.regions[i]
		for _, n := range notes {
			if n >= r.lokey && n <= r.hikey {
				PreloadSample(fmt.Sprintf("%s:%d", z.bank, r.index))
				break
			}
		}
	}
}

// Formant is one resonance of a vowel, for a low-pass filter to make: its
// frequency, its Q, and how much of the filter's sound to mix in.
type Formant struct{ Hz, Q, Mul float64 }

// VoiceFormants are the first three formants of vowel (0 to 4: ah eh ee oh
// oo) as the voice of kind sings it, for three resonant low-passes side by
// side on a saw: their Muls make a saw under an envperc, which is louder
// for a higher note, as loud at the notes given, taken together, as the
// voice is while held.
func VoiceFormants(vowel, kind int, notes []int) []Formant {
	base := 25*kind + 5*vowel
	// res is a two-pole resonance at f, q, heard at hz
	res := func(f, q, hz float64) complex128 {
		x := hz / f
		return 1 / complex(1-x*x, x/q)
	}
	var f, q [5]float64
	for k := range f {
		f[k] = vowelFreqs[base+k]
		q[k] = f[k] / math.Max(1/vowelBWs[base+k], 60)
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
		out[k].Mul *= voiceRMS / math.Sqrt(sum/float64(max(1, len(notes))))
	}
	return out
}

// VoiceKind is the voice that sings note for a line that names kind (below
// 0: none, so the one whose range the note is in).
func VoiceKind(kind, note int) int {
	if kind < 0 {
		return kindFor(note)
	}
	return kind
}

// ChoirCents are how far out each singer of a choir is.
func ChoirCents() []float64 {
	var out []float64
	for _, l := range choirLayers {
		out = append(out, l.cents)
	}
	return out
}

// VowelName says a vowel's number in a word.
func VowelName(v int) string { return vowelSaid[v] }

// IsVowel reports whether w is a vowel the voice sings, and Vowel is its
// number.
func IsVowel(w string) bool { _, ok := voiceVowels[strings.ToLower(w)]; return ok }

// Vowel is the number of the vowel w (0, ah, for no vowel).
func Vowel(w string) int { return voiceVowels[strings.ToLower(w)] }

// VoiceWords is a voice line's words with vowels in place of those it has:
// what it needs to sing them.
func VoiceWords(words string, vowels []string) string {
	var out []string
	for _, w := range strings.Fields(words) {
		if !IsVowel(w) {
			out = append(out, w)
		}
	}
	seen := map[int]bool{}
	for _, v := range vowels {
		if n := Vowel(v); !seen[n] {
			seen[n] = true
			out = append(out, vowelSaid[n])
		}
	}
	return strings.Join(out, " ")
}

// PlayWord is Play for a note that sings word: the vowel asked for, where
// the instrument is a voice that has it, whatever its turn. Its turn is
// then not taken.
func (z *SFZ) PlayWord(key, velocity, chance float64, word string) []SFZNote {
	z.mu.Lock()
	turn, ok := -1, false
	if word != "" {
		turn, ok = z.turnOf[Vowel(word)], z.turnOf[Vowel(word)] > 0
	}
	if !ok {
		z.mu.Unlock()
		return z.Play(key, velocity, chance)
	}
	id := [5]int{}
	var was int
	for i := range z.regions {
		if n := z.regions[i].seqLen; n > 1 {
			id = [5]int{0, 0, 0, 0, n}
		}
	}
	was = z.seq[id]
	z.seq[id] = turn - 1
	z.mu.Unlock()
	out := z.Play(key, velocity, chance)
	z.mu.Lock()
	z.seq[id] = was
	z.mu.Unlock()
	return out
}
