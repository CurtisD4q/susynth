// Package synth holds what the engine plays beside Glicol: sample voices
// (an SFZ instrument's notes, Glicol's samples and the samples folder),
// the built-in effects, the metronome's click, and filters.
package synth

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

var noteBase = map[byte]int{'c': 0, 'd': 2, 'e': 4, 'f': 5, 'g': 7, 'a': 9, 'b': 11}

// ParseNote turns "c4", "fs3", "eb2", "a#5" or "60" into a MIDI note number.
func ParseNote(w string) (int, bool) {
	w = strings.ToLower(w)
	if n, err := strconv.Atoi(w); err == nil {
		return n, n >= 0 && n <= 127
	}
	if len(w) < 2 {
		return 0, false
	}
	base, ok := noteBase[w[0]]
	if !ok {
		return 0, false
	}
	i := 1
	switch w[i] {
	case 's', '#':
		base++
		i++
	case 'b', 'f':
		base--
		i++
	}
	oct, err := strconv.Atoi(w[i:])
	if err != nil || oct < -1 || oct > 9 {
		return 0, false
	}
	n := base + (oct+1)*12
	return n, n >= 0 && n <= 127
}

// split removes a ":n" variant suffix.
func split(word string) (string, int) {
	if i := strings.IndexByte(word, ':'); i > 0 {
		v, _ := strconv.Atoi(word[i+1:])
		return word[:i], v
	}
	return word, 0
}

// Params shape one voice.
type Params struct {
	Gain  float64 // the level: 1 is the sample as it is
	Pan   float64 // -1..1
	Speed float64 // rate, which moves pitch and length together; default 1

	// Wave says what plays the note, for an output that plays it on
	// synths of its own: a Glicol synth (sawsynth), or sfz.
	Wave string
	Note float64 // the MIDI note it is (fractions allowed), 0 = none

	// Start and Finish pick the part to play (fractions of the sample;
	// Finish 0 means the end, Finish before Start plays backwards), and
	// Reverse plays it backwards.
	Start, Finish float64
	Reverse       bool
	// LoopA and LoopB are a part of the sample to go round while the note
	// is held (fractions of the sample; LoopB 0 means no loop).
	LoopA, LoopB float64
	// Attack and Release are the sample's fade in and out (seconds), and
	// Held how long it plays before its release; 0 plays to the end.
	Attack, Release, Held float64
	// Bend is how many semitones off its pitch a sample begins, and Glide
	// the seconds it takes to be on it.
	Bend, Glide float64
}

type kind int

const (
	kSample kind = iota
	kClick
)

// Voice is one sounding note. Create with New; read with Next.
type Voice struct {
	Track int
	Gain  float32 // the track gain the engine mixer last applied

	k         kind
	sr        float64
	delay     int
	t         int
	gl, gr    float32
	phase     float64
	killed    bool
	killStart int
	done      bool

	smp       *Sample
	chL, chR  []float32 // the sample's channels at the octave being played
	stereo    bool
	right     float32 // the right channel of the current stereo frame
	pos, step float64
	begin     int // the first frame of the part being played
	end       int // one past its last frame
	loopA     int // a sample's loop, in its frames (loopB 0: none)
	loopB     int
	bend      float64 // how far off its speed it begins,
	glide     float64 // and the frames that takes to go
	sAtk      float64 // the envelope (frames): attack, release, held length (0: to the end)
	sRel      float64
	sGate     float64
}

// fastStep is the fastest a sample is read before playback moves to a
// half-rate octave copy. Reading at up to 1.2x keeps whatever could fold back
// above ~20.6 kHz, and moving down an octave still leaves at least ~13.7 kHz
// of the sample's top end, whatever the speed.
const fastStep = 1.2

// Click is the word for the metronome's click.
const Click = "click"

// New builds a voice: a sample by its registry name (with a ":n" variant
// for a bank's other files), or the metronome's Click. delay is the number
// of frames before it starts sounding.
func New(word string, sr, delay, gate int, p Params, seed uint32) (*Voice, error) {
	_, _ = gate, seed
	v := &Voice{sr: float64(sr), delay: delay}
	g := ampOf(p.Gain)
	pan := math.Max(-1, math.Min(1, p.Pan))
	ang := (pan + 1) * math.Pi / 4
	v.gl = float32(g * math.Cos(ang))
	v.gr = float32(g * math.Sin(ang))
	if word == Click {
		v.k = kClick
		return v, nil
	}
	name, variant := split(word)
	sm := lookupSample(name, variant)
	if sm == nil {
		return nil, fmt.Errorf("unknown sound %q", word)
	}
	speed := p.Speed
	if speed <= 0 {
		speed = 1
	}
	v.k = kSample
	v.smp = sm
	v.chL, v.chR = sm.Data, sm.Right
	v.step = float64(sm.Rate) / float64(sr) * speed
	for _, o := range sm.oct { // fast playback reads a band-limited copy
		if v.step <= fastStep {
			break
		}
		v.chL, v.chR = o.l, o.r
		v.step = float64(o.rate) / float64(sr) * speed
	}
	v.stereo = v.chR != nil
	n := len(v.chL)
	st, fi := p.Start, p.Finish
	if fi <= 0 {
		fi = 1
	}
	rev := p.Reverse
	if fi < st {
		st, fi, rev = fi, st, !rev
	}
	st, fi = math.Max(0, math.Min(1, st)), math.Max(0, math.Min(1, fi))
	v.begin, v.end = int(st*float64(n)), int(math.Ceil(fi*float64(n)))
	if v.end > n {
		v.end = n
	}
	v.pos = float64(v.begin)
	if rev {
		v.step = -v.step
		v.pos = float64(v.end - 2)
	}
	if p.LoopB > p.LoopA && !rev {
		v.loopA, v.loopB = int(p.LoopA*float64(n)), min(v.end-2, int(p.LoopB*float64(n)))
		if v.loopB-v.loopA < 8 {
			v.loopA, v.loopB = 0, 0
		}
	}
	v.sAtk, v.sRel, v.sGate = p.Attack*v.sr, p.Release*v.sr, p.Held*v.sr
	if p.Bend != 0 && p.Glide > 0 {
		v.bend, v.glide = math.Pow(2, p.Bend/12)-1, p.Glide*v.sr
	}
	return v, nil
}

// maxAmp is the most gain a voice takes: past it a sound is only
// distortion, and the limiter's to undo.
const maxAmp = 100

// ampOf is the gain a Gain asks for, from 0 to maxAmp.
func ampOf(a float64) float64 {
	if math.IsNaN(a) || a < 0 {
		return 0
	}
	return math.Min(a, maxAmp)
}

// SetDelay sets the frames before the voice starts within its first
// block: a voice made ahead of time is told when it is put to work.
func (v *Voice) SetDelay(frames int) { v.delay = max(0, frames) }

// Kill fades the voice out over a few milliseconds (stop).
func (v *Voice) Kill() {
	if !v.killed {
		v.killed = true
		v.killStart = v.t
	}
}

// Done reports that the voice has finished and can be dropped.
func (v *Voice) Done() bool { return v.done }

// Next returns the next stereo frame.
func (v *Voice) Next() (float32, float32) {
	if v.delay > 0 {
		v.delay--
		return 0, 0
	}
	s := v.sample()
	v.t++
	r := s
	if v.stereo {
		r = v.right
	}
	if v.killed {
		fade := 1 - float32(v.t-v.killStart)/(0.005*float32(v.sr))
		if fade <= 0 {
			v.done = true
			return 0, 0
		}
		s *= fade
		r *= fade
	}
	return s * v.gl, r * v.gr // on a stereo sample, pan works as balance
}

func (v *Voice) sample() float32 {
	if v.k == kClick { // a short, bright wooden ring
		tau := float64(v.t) / v.sr
		v.phase += 2500 * 2 * math.Pi / v.sr
		if tau > 0.08 {
			v.done = true
		}
		return float32(math.Sin(v.phase)*math.Exp(-tau*60)) * 0.55
	}
	i := int(v.pos)
	if i+1 >= v.end || i < v.begin || v.pos < 0 {
		v.done = true
		return 0
	}
	var l, r float32
	bent := v.bend != 0 && float64(v.t) < v.glide
	if v.step == 1 && v.pos == float64(i) { // a loaded sample at normal speed: no interpolation
		l = v.chL[i]
		if v.stereo {
			r = v.chR[i]
		}
	} else {
		f := float32(v.pos - float64(i))
		l = interpolate(v.chL, i, f)
		if v.stereo {
			r = interpolate(v.chR, i, f)
		}
	}
	if bent {
		v.pos += v.step * (1 + v.bend*(1-float64(v.t)/v.glide))
	} else {
		v.pos += v.step
	}
	if v.loopB > 0 && v.pos >= float64(v.loopB) { // a held note goes round its loop
		v.pos -= float64(v.loopB - v.loopA)
	}
	e := v.sampleEnv()
	if e <= 0 && float64(v.t) > v.sAtk {
		v.done = true
	}
	v.right = r * e * SampleGain
	return l * e * SampleGain
}

// SampleGain is the level every sample is played at, leaving a little
// headroom so full-scale samples played together do not run into the
// limiter.
const SampleGain = 0.9

// sampleEdge is the shortest ramp at a sample's start and end, in frames,
// so it never starts or stops on whatever value the sample has there (a
// click).
const sampleEdge = 64.0

// sampleEnv is the sample's own envelope at this frame: a linear attack, then
// a linear release either after the held length or ending with the sample.
func (v *Voice) sampleEnv() float32 {
	t := float64(v.t)
	e := math.Min(1, t/sampleEdge)
	if v.sAtk > 0 && t < v.sAtk {
		e = math.Min(e, t/v.sAtk)
	}
	if v.sGate > 0 {
		if t > v.sGate {
			e *= 1 - (t-v.sGate)/math.Max(v.sRel, sampleEdge)
		}
	} else {
		left := float64(v.end-v.begin) / math.Abs(v.step)
		e *= math.Min(1, (left-t)/math.Max(v.sRel, sampleEdge))
	}
	return float32(math.Max(0, e))
}

// midicps is a MIDI note's frequency in Hz.
func midicps(m float64) float64 { return 440 * math.Pow(2, (m-69)/12) }
