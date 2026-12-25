package synth

import (
	"fmt"
	"github.com/CurtisD4q/susynth/kit/voice"
	"math"
	"sync"
)

// The tone: a plain synth the built-in player plays as it plays an SFZ
// instrument (// lead plays tone bell attack 2 decay 1200). It has the
// sounds Glicol has no synth for (a sine, a struck bell, noise), and holds a
// note as long as it is held, which Glicol's synths, all attack and decay,
// do not. Each pitch is made the first time a note asks for it.

// ToneSpec is what a tone line asks for; the grammar of the line is the
// kit's (kit/voice), where a language reads it too.
type ToneSpec = voice.ToneSpec

// ToneWaves are its sounds, and ToneHow says how a tone line reads.
var ToneWaves = voice.ToneWaves

const ToneHow = voice.ToneHow

// ParseTone reads the words after "tone" in a plays line.
func ParseTone(words string) (ToneSpec, error) { return voice.ParseTone(words) }

const (
	toneLow, toneHigh, toneStep = 12, 112, 2
	toneRMS                     = 0.2 // how loud a held tone is, as the voice
)

var tones struct {
	sync.Mutex
	byKey map[ToneSpec]*SFZ
}

// ToneSFZ is the tone the words ask for (those after "tone" in a plays
// line), as an instrument the SFZ player plays.
func ToneSFZ(words string) (*SFZ, error) {
	spec, err := ParseTone(words)
	if err != nil {
		return nil, err
	}
	tones.Lock()
	defer tones.Unlock()
	if z := tones.byKey[spec]; z != nil {
		return z, nil
	}
	if tones.byKey == nil {
		tones.byKey = map[ToneSpec]*SFZ{}
	}
	bank := fmt.Sprintf("@tone%d", len(tones.byKey)+1)
	z := &SFZ{Path: "tone " + words, bank: bank, seq: map[[5]int]int{}, turnOf: map[int]int{}}
	b := &Bank{Name: bank}
	layers := []float64{0}
	if spec.Detune > 0 {
		layers = []float64{-1, 1}
	}
	for _, side := range layers {
		for note := toneLow; note <= toneHigh; note += toneStep {
			r := sfzRegion{index: len(z.regions), lokey: note - toneStep/2, hikey: note + (toneStep-1)/2, lovel: 1, hivel: 127,
				center: note, keytrack: 100, veltrack: 1, release: 0.03, hirand: 1, pan: 0.7 * side}
			if side != 0 {
				r.volume = -3
			}
			if note == toneLow {
				r.lokey = 0
			}
			if note+toneStep > toneHigh {
				r.hikey = 127
			}
			if spec.Wave == "noise" { // one sound for every key
				r.lokey, r.hikey, r.keytrack = 0, 127, 0
			}
			p := planTone(spec, 440*math.Pow(2, (float64(note)-69+side*spec.Detune/200)/12))
			r.frames = int64(p.frames)
			r.tune = side*spec.Detune/2 - 1200*math.Log2(p.f0/(440*math.Pow(2, (float64(note)-69)/12)))
			if spec.Decay == 0 {
				r.loop, r.loopA, r.loopB = true, int64(p.a), int64(p.b)
			}
			if spec.Wave == "noise" {
				r.tune = 0
			}
			seed := uint64(len(z.regions)+1) * 0x9E3779B97F4A7C15
			s := &Sample{Name: fmt.Sprintf("%s:%d", bank, r.index), frames: int64(p.frames), fileRate: PlayRate}
			s.gen = func() *Sample { return &Sample{Name: s.Name, Rate: PlayRate, Data: p.sound(seed)} }
			b.Samples = append(b.Samples, s)
			z.regions = append(z.regions, r)
			if spec.Wave == "noise" {
				break
			}
		}
	}
	reg.Lock()
	if reg.banks == nil {
		reg.banks = map[string]*Bank{}
	}
	reg.banks[bank] = b
	reg.Unlock()
	tones.byKey[spec] = z
	return z, nil
}

// tonePlan is how one note of a tone is laid out, in frames at PlayRate.
type tonePlan struct {
	ToneSpec
	f0     float64 // moved a hair, so a whole number of cycles fills turn
	turn   int     // frames after which the wave is where it began
	cycles int
	a, b   int // the part a held note goes round
	frames int
}

func planTone(spec ToneSpec, f0 float64) tonePlan {
	const sr = float64(PlayRate)
	p := tonePlan{ToneSpec: spec}
	if spec.Wave == "noise" {
		p.cycles, p.turn = 1, 2*PlayRate
	} else {
		p.cycles = max(1, int(math.Round(f0*0.05))) // about a twentieth of a second
		p.turn = max(2, int(math.Round(float64(p.cycles)*sr/f0)))
	}
	p.f0 = float64(p.cycles) * sr / float64(p.turn)
	attack := int(spec.Attack * sr)
	if spec.Decay > 0 {
		p.frames = attack + int(spec.Decay*sr) + 1
		return p
	}
	p.a = attack + 1
	p.b = p.a + p.turn
	p.frames = p.b + 64
	return p
}

// sound makes the note.
func (p tonePlan) sound(seed uint64) []float32 {
	const sr = float64(PlayRate)
	out := make([]float32, p.frames)
	attack, decay := p.Attack*sr, p.Decay*sr
	env := func(n int) float64 { // as Glicol's envperc: straight up, straight down
		t := float64(n)
		switch {
		case t < attack:
			return t / attack
		case decay == 0:
			return 1
		}
		return math.Max(0, 1-(t-attack)/decay)
	}
	if p.Wave == "bell" {
		// a carrier shaken by another at 3.5 times its pitch, hard as it is
		// struck and less and less after: bright first, and pure at the end
		w := 2 * math.Pi * p.f0 / sr
		bright := math.Min(1.6, 5000/p.f0) // high notes shaken less, so nothing folds back
		for n := range out {
			e := env(n)
			hit := math.Max(0, 1-float64(n)/(attack+0.35*decay))
			if float64(n) >= attack {
				e *= e
			}
			out[n] = float32(toneRMS * math.Sqrt2 * e * math.Sin(w*float64(n)+bright*hit*hit*math.Sin(3.5*w*float64(n))))
		}
		return out
	}
	wave := make([]float64, p.turn)
	if p.Wave == "noise" {
		for i := range wave {
			seed ^= seed << 13
			seed ^= seed >> 7
			seed ^= seed << 17
			wave[i] = float64(seed>>11)/(1<<52) - 1
		}
	} else {
		most := 1
		if p.Wave != "sine" {
			most = max(1, int(18000/p.f0))
		}
		for k := 1; k <= most; k++ {
			amp := 1 / float64(k)
			if p.Wave != "saw" && k%2 == 0 {
				continue
			}
			if p.Wave == "triangle" {
				amp /= float64(k)
				if k%4 == 3 {
					amp = -amp
				}
			}
			// each harmonic by a sine's own recurrence
			th := 2 * math.Pi * float64(k) * float64(p.cycles) / float64(p.turn)
			c2, s0, s1 := 2*math.Cos(th), -math.Sin(th), 0.0
			for i := range wave {
				wave[i] += amp * s1
				s0, s1 = s1, c2*s1-s0
			}
		}
	}
	var sum float64
	for _, v := range wave {
		sum += v * v
	}
	g := toneRMS / math.Sqrt(sum/float64(len(wave)))
	for n := range out {
		out[n] = float32(g * env(n) * wave[n%p.turn])
	}
	return out
}
