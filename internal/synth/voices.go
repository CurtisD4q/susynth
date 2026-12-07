// Package synth contains the built-in drum and tone voices. Everything is
// synthesised: no samples, so no sample licences.
package synth

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

var drumAlias = map[string]string{
	"bd": "bd", "kick": "bd",
	"sn": "sn", "snare": "sn",
	"cp": "cp", "clap": "cp",
	"hh": "hh", "hat": "hh", "ch": "hh",
	"oh": "oh", "openhat": "oh",
	"rim": "rim",
	"tom": "tom",
	"cb":  "cb", "cowbell": "cb",
	"clave": "clave", "claves": "clave",
	"conga": "conga",
	"cym":   "cym", "cymbal": "cym",
	"maracas": "maracas",
}

var noteBase = map[byte]int{'c': 0, 'd': 2, 'e': 4, 'f': 5, 'g': 7, 'a': 9, 'b': 11}

// Drums lists the canonical drum names.
var Drums = []string{"bd", "sn", "cp", "hh", "oh", "rim", "tom", "cb"}

// Waves lists the tone voices usable with "# voice <name>".
var Waves = []string{"sine", "tri", "saw", "square", "pluck", "fm", "supersaw", "organ", "noise"}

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

// Send is a share of a sound that also goes to a bus.
type Send struct {
	Bus   int64
	Level float32
}

// Known reports whether the engine can play the word, for eval-time errors.
func Known(word string) error {
	name, _ := split(word)
	if findSample(name, 0) != nil {
		return nil
	}
	if _, ok := drumAlias[strings.ToLower(name)]; ok {
		return nil
	}
	if _, ok := ParseNote(name); ok {
		return nil
	}
	return fmt.Errorf("unknown sound %q (try bd sn cp hh oh rim tom cb a note like c3, or a sample bank)", word)
}

// Params shape one voice.
type Params struct {
	Gain  float64 // 0..2, default 1
	Pan   float64 // -1..1
	Speed float64 // pitch/time multiplier, default 1
	Wave  string  // tone voice for notes

	LPF, HPF float64 // filter cutoffs in Hz, 0 = off
	Res      float64 // low-pass resonance 0..1 (res:)
	Release  float64 // tone release in seconds, 0 = default
	Attack   float64 // tone attack in seconds, 0 = a 3 ms click guard
	Decay    float64 // tone decay in seconds (the gate holds attack+decay+sustain)

	// AttackLevel, DecayLevel and SustainLevel are the envelope's levels;
	// 0 means the default (see EnvTimes).
	AttackLevel, DecayLevel, SustainLevel float64
	// EnvShape and EnvCurve are the envelope's SuperCollider shape (see
	// EnvFor); 0 keeps the older mixed shape.
	EnvShape int
	EnvCurve float64

	// CutoffMin turns on the filter envelope (tb303): the low-pass cutoff
	// moves between CutoffMin and LPF (Hz) as CutoffEnv goes from 0 to 1.
	CutoffMin float64
	CutoffEnv EnvTimes
	Note      float64 // exact MIDI note for tones (fractions allowed), 0 = from the word

	// Samples: Start and Finish pick the part to play (fractions of the
	// sample; Finish 0 means the end, Finish before Start plays backwards),
	// and Reverse plays it backwards (a negative rate:).
	Start, Finish float64
	Reverse       bool
	// LoopA and LoopB are a part of the sample to go round while the note
	// is held (fractions of the sample; LoopB 0 means no loop).
	LoopA, LoopB float64
	// Held is how long (seconds) a sample plays before its release, when
	// sustain: was given; 0 plays to the end.
	Held float64

	// Opt holds synth-specific options by key (synthopts.go); a missing key
	// is the synth's default.
	Opt map[string]float64

	// Mods are the with_fx effects that run inside the voice (mods.go),
	// innermost first.
	Mods []Mod
}

type kind int

const (
	kBD kind = iota
	kSN
	kCP
	kHH
	kOH
	kRim
	kTom
	kCB
	kTone
	kSample
	kClave
	kConga
	kCym
	kMaracas
)

// Voice is one sounding note. Create with New; read with Next.
type Voice struct {
	Track int
	ID    int64   // the Ruby node that started it, for control (0: none)
	Bus   int64   // the with_fx unit it plays into (0: its track)
	Sends []Send  // shares of it that also go to buses
	Gain  float32 // the track gain the engine mixer last applied

	k         kind
	sr        float64
	delay     int
	t         int
	gl, gr    float32
	speed     float64
	phase     float64
	phase2    float64
	fmDown    *hbDown // fm: twice the rate and back, for a note whose sidebands pass half the rate
	fmChosen  bool
	freq      float64
	rng       uint32
	prev      float32
	lp        float32
	gate      int
	env       Envelope
	fenv      Envelope // the filter envelope, when cutoffMin > 0
	cutoffMin float64
	cutoffMax float64
	res       float64
	killed    bool
	killStart int
	done      bool
	wave      string
	ks        []float32
	ksPos     int
	ksA       float32 // the string's tuning all-pass, and its last input and output
	ksX, ksY  float32
	// dc takes a steady offset out of the synth's own sound, before its
	// envelope: twelve synths leaned to one side (pulses not half and
	// half, a noise burst that does not average to nothing, saws that run
	// 0 to 1), which takes headroom and pushes the limiter. Taken out
	// before the envelope, nothing trails after the note ends.
	dc      [2]dcBlock
	variant float64
	loopA   int // a sample's loop, in its frames (loopB 0: none)
	loopB   int

	// live input (sound_in): the engine hands each block over with SetInput
	isInput  bool
	inStereo bool
	inChan   int // sound_in's input: 1 left, 2 right
	inBuf    []float32
	inPos    int
	inL, inR float32

	// per-voice effects and sample playback
	fl        [2]filterState // left (or mono), right
	ph        [6]float64
	smp       *Sample
	chL, chR  []float32 // the sample's channels at the octave being played
	stereo    bool
	right     float32 // the right channel of the current stereo frame
	pos, step float64
	begin     int     // the first frame of the part being played
	end       int     // one past its last frame
	sAtk      float64 // sample envelope (frames): attack, release, held length (0: to the end)
	sRel      float64
	sGate     float64
	sEnv      bool

	// control (control.go): nil until a control touches the voice
	amp0, pan0, lpf0, res0 float64
	ctl                    *controlled
	pend                   []pendingCtl
	mods                   []*modState
	ext                    *toneState // tones.go
	so                     synthOpts  // synthopts.go
	nat                    *native    // native.go: a Sonic Pi design ported as it is
	envNow                 float64    // the amplitude envelope now, for a native that uses it inside
	trim                   float32    // this wave's level against Sonic Pi's (waveTrim)
	lvl                    float32    // this wave's level in v0.4.1 against today's (oldLevel)
}

type filterState struct{ lp, hp Filter }

// fastStep is the fastest a sample is read before playback moves to a
// half-rate octave copy. Reading at up to 1.2x keeps whatever could fold back
// above ~20.6 kHz, and moving down an octave still leaves at least ~13.7 kHz
// of the sample's top end, whatever the speed.
const fastStep = 1.2

// New builds a voice for a sound word. delay is the number of frames before
// it starts sounding; gate is how long a tone is held (frames).
func New(word string, sr, delay, gate int, p Params, seed uint32) (*Voice, error) {
	name, variant := split(word)
	v := &Voice{sr: float64(sr), delay: delay, gate: gate, rng: seed*2654435761 + 12345, wave: p.Wave}
	v.speed = p.Speed
	v.trim = 1
	if x, ok := waveTrim[p.Wave]; ok {
		v.trim = x
	}
	v.lvl = 1
	if x, ok := oldLevel[p.Wave]; ok {
		v.lvl = x
	}
	if db, ok := houseLevel[p.Wave]; ok {
		v.lvl *= float32(math.Pow(10, db/20))
	}
	if v.speed <= 0 {
		v.speed = 1
	}
	g := ampOf(p.Gain)
	pan := math.Max(-1, math.Min(1, p.Pan))
	ang := (pan + 1) * math.Pi / 4
	v.gl = float32(g * math.Cos(ang))
	v.gr = float32(g * math.Sin(ang))
	v.amp0, v.pan0, v.lpf0, v.res0 = g, pan, p.LPF, p.Res
	v.variant = 1 + 0.06*float64(variant)
	for ch := range v.fl {
		if p.LPF > 0 {
			v.fl[ch].lp = NewLowPass(p.LPF, p.Res, v.sr)
		}
		if p.HPF > 0 {
			v.fl[ch].hp = NewHighPass(p.HPF, 0, v.sr)
		}
	}
	if len(p.Mods) > 0 {
		v.AddMods(p.Mods)
	}

	if sm := lookupSample(name, variant); sm != nil {
		v.k = kSample
		v.smp = sm
		v.chL, v.chR = sm.Data, sm.Right
		v.step = float64(sm.Rate) / float64(sr) * v.speed
		for _, o := range sm.oct { // fast playback reads a band-limited copy
			if v.step <= fastStep {
				break
			}
			v.chL, v.chR = o.l, o.r
			v.step = float64(o.rate) / float64(sr) * v.speed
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
		v.sEnv = true // always: even with no attack or release it ramps the edges
		v.sAtk, v.sRel, v.sGate = p.Attack*v.sr, p.Release*v.sr, p.Held*v.sr
		return v, nil
	}

	if d, ok := drumAlias[strings.ToLower(name)]; ok {
		v.k = map[string]kind{"bd": kBD, "sn": kSN, "cp": kCP, "hh": kHH, "oh": kOH, "rim": kRim, "tom": kTom, "cb": kCB,
			"clave": kClave, "conga": kConga, "cym": kCym, "maracas": kMaracas}[d]
		return v, nil
	}
	n, ok := ParseNote(name)
	if !ok {
		return nil, fmt.Errorf("unknown sound %q", word)
	}
	v.k = kTone
	if p.Wave == "sound_in" || p.Wave == "sound_in_stereo" {
		v.isInput, v.inStereo = true, p.Wave == "sound_in_stereo"
		v.stereo = v.inStereo
		v.inChan = 1
		if c, ok := p.Opt["input"]; ok && c >= 2 {
			v.inChan = 2
		}
	}
	note := float64(n)
	if p.Note > 0 {
		note = p.Note
	}
	v.freq = 440 * math.Pow(2, (note-69)/12) * v.speed
	v.initOpts(p.Opt)
	if mk, ok := natives[v.wave]; ok {
		v.nat = mk(v, func(k string, d float64) float64 {
			if x, ok := p.Opt[k]; ok {
				return x
			}
			if k == "note" && p.Note > 0 { // the drums tune to the note played
				return p.Note
			}
			return d
		})
		v.stereo = v.nat.lr != nil
	}
	if v.wave == "" {
		v.wave = "saw"
	}
	rel := 0.08
	if p.Release > 0 {
		rel = p.Release
	}
	// the gate holds attack + decay + sustain; sustain is what is left
	sus := math.Max(0, float64(v.gate)/v.sr-math.Max(p.Attack, minAttack)-p.Decay)
	v.env = NewEnvelope(v.sr, EnvTimes{Attack: p.Attack, Decay: p.Decay, Sustain: sus, Release: rel,
		AttackLevel: p.AttackLevel, DecayLevel: p.DecayLevel, SustainLevel: p.SustainLevel,
		Shape: p.EnvShape, Curve: p.EnvCurve})
	if p.CutoffMin > 0 && p.LPF > p.CutoffMin {
		v.fenv = NewEnvelope(v.sr, p.CutoffEnv)
		v.cutoffMin, v.cutoffMax, v.res = p.CutoffMin, p.LPF, p.Res
		v.sweep()
	}
	if v.nat != nil && v.nat.done != nil { // a drum rings by itself until it goes quiet
		v.env = NewEnvelope(v.sr, EnvTimes{Sustain: 30, Release: 0.005, Shape: 1})
	}
	if v.wave == "pluck" {
		// The string's length is the note's period: the delay line, less
		// the half sample the averaging filter takes off (it averages in
		// the sample about to come round), and a fraction of a sample made
		// up by an all-pass filter (Jaffe and Smith's tuning). A whole
		// number of samples alone played high notes sharp: over a
		// semitone at C7.
		p := v.sr/v.freq + 0.5
		n := max(2, int(p-0.418)) // keeps the fraction in [0.418, 1.418), where the all-pass is steady
		frac := p - float64(n)
		v.ksA = float32((1 - frac) / (1 + frac))
		v.ks = make([]float32, n)
		for i := range v.ks {
			v.ks[i] = v.noise()
		}
	}
	return v, nil
}

// SetDelay sets the frames before the voice starts within its first
// block: a voice made ahead of time is told when it is put to work.
func (v *Voice) SetDelay(frames int) { v.delay = max(0, frames) }

func (v *Voice) noise() float32 {
	v.rng ^= v.rng << 13
	v.rng ^= v.rng >> 17
	v.rng ^= v.rng << 5
	return float32(v.rng)/float32(math.MaxUint32)*2 - 1
}

// WantsInput says whether the voice plays live input (sound_in).
func (v *Voice) WantsInput() bool { return v.isInput }

// SetInput hands the voice the live input for the block about to be
// rendered: interleaved stereo, one frame per Next.
func (v *Voice) SetInput(block []float32) { v.inBuf, v.inPos = block, 0 }

// Kill fades the voice out over a few milliseconds (hush / stop).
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
	if v.pend != nil || v.ctl != nil {
		v.stepCtl()
	}
	if v.isInput { // keep in step with the input block, even while waiting
		if v.inPos*2+1 < len(v.inBuf) {
			v.inL, v.inR = v.inBuf[v.inPos*2], v.inBuf[v.inPos*2+1]
		} else {
			v.inL, v.inR = 0, 0
		}
		v.inPos++
	}
	if v.delay > 0 {
		v.delay--
		return 0, 0
	}
	s := v.sample()
	v.t++
	s = v.effects(s, &v.fl[0])
	var r float32
	if v.stereo {
		r = v.effects(v.right, &v.fl[1])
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
	if v.stereo { // pan works as balance
		if v.mods != nil {
			return v.runMods(s*v.gl, r*v.gr)
		}
		return s * v.gl, r * v.gr
	}
	if v.mods != nil {
		return v.runMods(s*v.gl, s*v.gr)
	}
	return s * v.gl, s * v.gr
}

// effects runs the per-voice filters on one channel.
func (v *Voice) effects(s float32, f *filterState) float32 {
	if f.lp.Active() {
		s = f.lp.Process(s)
	}
	if f.hp.Active() {
		s = f.hp.Process(s)
	}
	return s
}

func exp(x float64) float32 { return float32(math.Exp(-x)) }

func (v *Voice) sample() float32 {
	tau := float64(v.t) / v.sr * v.speed // time in seconds, scaled by speed
	dt := 2 * math.Pi / v.sr
	switch v.k {
	case kBD:
		f := (45 + 120*math.Exp(-tau*28)) * v.variant * v.speed
		v.phase += f * dt
		s := float32(math.Sin(v.phase)) * exp(tau*8) * 0.95
		s += v.noise() * exp(tau*400) * 0.25
		if tau > 0.6 {
			v.done = true
		}
		return s
	case kSN:
		f := 185 * v.variant * v.speed
		v.phase += f * dt
		n := v.noise()
		hp := n - v.prev*0.6
		v.prev = n
		s := float32(math.Sin(v.phase))*exp(tau*28)*0.45 + hp*exp(tau*20)*0.6
		if tau > 0.4 {
			v.done = true
		}
		return s
	case kCP:
		n := v.noise()
		hp := n - v.prev*0.8
		v.prev = n
		env := float32(0)
		for _, b := range []float64{0, 0.011, 0.022} {
			if tau >= b {
				env += exp((tau-b)*160) * 0.5
			}
		}
		if tau >= 0.033 {
			env += exp((tau-0.033)*22) * 0.5
		}
		if tau > 0.45 {
			v.done = true
		}
		return hp * env * 0.9
	case kHH, kOH:
		n := v.noise()
		hp := n - v.prev
		v.prev = n
		decay, end := 75.0, 0.14
		if v.k == kOH {
			decay, end = 9.0, 0.7
		}
		if tau > end {
			v.done = true
		}
		return hp * 0.5 * exp(tau*decay)
	case kRim:
		v.phase += 1700 * v.speed * dt
		s := float32(math.Sin(v.phase))*exp(tau*110)*0.6 + v.noise()*exp(tau*300)*0.3
		if tau > 0.12 {
			v.done = true
		}
		return s
	case kTom:
		f := (90 + 90*math.Exp(-tau*12)) * v.variant * v.speed
		v.phase += f * dt
		if tau > 0.6 {
			v.done = true
		}
		return float32(math.Sin(v.phase)) * exp(tau*7) * 0.8
	case kCB:
		v.phase += 540 * v.speed * dt
		v.phase2 += 800 * v.speed * dt
		sq := func(p float64) float32 {
			if math.Sin(p) >= 0 {
				return 1
			}
			return -1
		}
		if tau > 0.45 {
			v.done = true
		}
		return (sq(v.phase) + sq(v.phase2)) * 0.2 * exp(tau*14)
	}
	switch v.k {
	case kClave: // the 808's claves: a short, bright wooden ring
		v.phase += 2500 * v.speed * dt
		if tau > 0.08 {
			v.done = true
		}
		return float32(math.Sin(v.phase)) * exp(tau*60) * 0.55
	case kConga: // a tuned skin that bends down a little as it rings
		f := 200 * v.variant * v.variant * (1 + 0.15*math.Exp(-tau*40)) * v.speed
		v.phase += f * dt
		if tau > 0.5 {
			v.done = true
		}
		return float32(math.Sin(v.phase)) * exp(tau*11) * 0.75
	case kCym: // six detuned square partials, high-passed: the 808's metal
		var m float32
		for k, fr := range [6]float64{205.3, 304.4, 369.6, 522.7, 540, 800} {
			v.ph[k] += fr * 1.7 * v.speed / v.sr
			v.ph[k] -= math.Floor(v.ph[k])
			if v.ph[k] < 0.5 {
				m++
			} else {
				m--
			}
		}
		hp := m - v.prev
		v.prev = m
		if tau > 1.6 {
			v.done = true
		}
		return hp * 0.12 * exp(tau*2.4)
	case kMaracas: // a quick burst of bright noise
		n := v.noise()
		hp := n - v.prev
		v.prev = n
		if tau > 0.06 {
			v.done = true
		}
		return hp * 0.4 * exp(tau*70)
	}
	if v.k == kSample {
		i := int(v.pos)
		if i+1 >= v.end || i < v.begin || v.pos < 0 {
			v.done = true
			return 0
		}
		var l, r float32
		if v.step == 1 { // a loaded sample at normal speed: no interpolation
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
		v.pos += v.step
		if v.loopB > 0 && v.pos >= float64(v.loopB) { // a held note goes round its loop
			v.pos -= float64(v.loopB - v.loopA)
		}
		if v.sEnv {
			e := v.sampleEnv()
			if e <= 0 && float64(v.t) > v.sAtk {
				v.done = true
			}
			l, r = l*e, r*e
		}
		v.right = r * ToneGain
		return l * ToneGain
	}
	return v.tone()
}

// ToneGain is the level every voice is played at: v0.4.1's 0.9, which leaves
// 4 dB of headroom below Sonic Pi's level (1 / (0.8 * 28800/32768), where a
// full-scale sample peaks at full scale). The hotter level made mixes run
// into the limiter.
// waveTrim brings the modelled waves to the level of the real synth (measured
// by rendering both): the ported designs need none.
var waveTrim = map[string]float32{"blade": 0.324, "hollow": 0.188, "ambience": 0.069,
	"tri": 1.44, "dtri": 1.72, "fm": 1.33, "pluck": 1.4, "saw": 0.785, "prophet": 0.725, "square": 1.17, "dsaw": 1.25,
	"bell": 0.83, "dullbell": 0.83}

const ToneGain = 0.9

// houseLevel evens the synths out: the dB that brings each to beep's
// loudness when code plays it with `play` at amp: 1, its own defaults and
// all (the loudest moment of a note, BS.1770, averaged over C3, C4 and C5;
// live's TestSynthsAreEvenlyLoud measures it, and with HOUSE_PRINT set
// prints what is left to fold in here). Played as they were, the synths
// spanned 43 LU, hoover 13 over beep and ambience 30 under, so changing a
// synth changed the mix. The sc808 kit moves as one, its kick still over
// its hats.
var houseLevel = map[string]float64{
	"ambience": 29.71, "bass_foundation": 6.77, "bass_highend": 1.42, "bell": 5.67, "blade": 12.65,
	"chipbass": 1.88, "chiplead": 9.55, "chipnoise": 4.91, "dpulse": -3.56, "dsaw": 1.66,
	"dtri": 0.47, "dullbell": 0.57, "fm": 2.59, "gabberkick": -0.20, "growl": 2.02, "hollow": 16.45,
	"hoover": -13.19, "kalimba": 24.96, "organ_tonewheel": 10.08, "piano": 7.22, "pluck": 5.32,
	"prophet": 10.34, "rhodey": 3.07, "rodeo": -2.46, "saw": 1.61, "sc808_bassdrum": -0.74,
	"sc808_clap": -0.74, "sc808_claves": -0.74, "sc808_closed_hihat": -0.74, "sc808_congahi": -0.74,
	"sc808_congalo": -0.74, "sc808_congamid": -0.74, "sc808_cowbell": -0.74, "sc808_cymbal": -0.74,
	"sc808_maracas": -0.74, "sc808_open_hihat": -0.74, "sc808_rimshot": -0.74, "sc808_snare": -0.74,
	"sc808_tomhi": -0.74, "sc808_tomlo": -0.74, "sc808_tommid": -0.74, "sine": -0.17,
	"sp_bnoise": 4.06, "sp_cnoise": 4.44, "sp_gnoise": 1.68, "sp_noise": 5.73, "sp_pnoise": 4.59,
	"square": 1.27, "subpulse": 5.37, "supersaw": 7.36, "tb303": 4.80, "tech_saws": 8.04, "tri": 1.47,
	"winwood_lead": 9.01, "zawa": 0.22,
}

// oldLevel puts the plain waves back at the level they had in v0.4.1, which
// was 7 to 15 dB below Sonic Pi's (measured by rendering one note in both
// versions). The ported designs keep Sonic Pi's balance.
var oldLevel = map[string]float32{"sine": 0.248, "saw": 0.316, "square": 0.211, "tri": 0.174,
	"dtri": 0.178, "dpulse": 0.285, "dsaw": 0.237, "fm": 0.188, "pluck": 0.248, "dullbell": 0.447}

// portedLevel is where the other melodic synths sit: 12.9 dB below Sonic
// Pi's level, the median of the plain waves above, so Sonic Pi's balance
// between synths is kept and mixes stay clear of the limiter. The drums stay
// at Sonic Pi's level, level with the samples, as in v0.4.1.
const portedLevel = 0.226

func init() {
	for _, s := range SonicSynths {
		if _, ok := oldLevel[s.Wave]; ok || isDrumWave(s.Wave) {
			continue
		}
		oldLevel[s.Wave] = portedLevel
	}
}

func isDrumWave(w string) bool { return strings.HasPrefix(w, "sc808_") || w == "gabberkick" }

// sampleEdge is the shortest ramp at a sample's start and end, in frames:
// Sonic Pi's sample player runs its envelope at control rate, so even with
// no attack or release it ramps over one 64-sample block rather than starting
// or stopping on whatever value the sample has there (a click).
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

// sweepEvery is how often (samples) the filter envelope moves the cutoff.
const sweepEvery = 16

// sweep sets the low-pass cutoff from the filter envelope: between the
// minimum and maximum cutoff, evenly in pitch.
func (v *Voice) sweep() {
	var e float64
	for i := 0; i < sweepEvery; i++ {
		e = float64(v.fenv.Next())
	}
	hz := v.cutoffMin * math.Pow(v.cutoffMax/v.cutoffMin, e)
	for ch := range v.fl {
		v.fl[ch].lp.Set(hz, v.res, v.sr)
		v.fl[ch].lp.Snap()
	}
}

func (v *Voice) tone() float32 {
	if v.so.mod == nil {
		return v.toneBody()
	}
	base := v.freq
	v.freq = base * math.Pow(2, v.so.mod.semis(float64(v.t)/v.sr)/12)
	s := v.toneBody()
	v.freq = base
	return s
}

func (v *Voice) toneBody() float32 {
	if v.env.Done() {
		v.done = true
		return 0
	}
	env := v.env.Next()
	if v.isInput {
		switch {
		case v.inStereo:
			v.right = v.inR * env
			return v.inL * env
		case v.inChan == 2:
			return v.inR * env
		}
		return v.inL * env
	}
	if v.cutoffMin > 0 && v.t%sweepEvery == 0 && v.t > 0 {
		v.sweep()
	}
	if v.nat != nil {
		v.envNow = float64(env)
		if v.nat.own {
			env = 1
		}
		if v.nat.lr != nil {
			l, r := v.nat.lr()
			v.right = float32(v.dc[1].run(r)) * env * ToneGain * v.lvl
			return float32(v.dc[0].run(l)) * env * ToneGain * v.lvl
		}
		x := v.dc[0].run(v.nat.next())
		if v.nat.done != nil && v.nat.done() {
			v.done = true
		}
		return float32(x) * env * ToneGain * v.lvl
	}
	var s float32
	if extWaves[v.wave] {
		x := float32(v.dc[0].run(float64(v.toneExt())))
		return x * env * ToneGain * v.trim * v.lvl * float32(v.so.velGain(v.wave))
	}
	switch v.wave {
	case "sine":
		v.phase += v.freq * 2 * math.Pi / v.sr
		s = float32(math.Sin(v.phase))
	case "tri":
		// band-limited, so high notes do not alias
		dt := v.freq / v.sr
		v.phase += dt
		v.phase -= math.Floor(v.phase)
		s = float32(triBL(v.phase, dt))
	case "square":
		dt := v.freq / v.sr
		v.phase += dt
		v.phase -= math.Floor(v.phase)
		s = float32(-0.6 * pulseRamp(v.phase, dt, v.so.pw)) // band-limited, high for pulse_width:
		v.lp += 0.35 * (s - v.lp)
		s = v.lp
	case "fm":
		// Sonic Pi's fm: the modulator is the note divided by divisor, and it
		// swings the carrier by depth times the note's own frequency, shaped
		// by the envelope, which is an index of depth*divisor
		idx := v.so.depth * v.so.divisor * float64(env)
		s = float32(v.fm(idx)) * 0.8
	case "organ":
		v.phase += v.freq * 2 * math.Pi / v.sr
		for k, w := range [5]float64{1, 0.6, 0.4, 0.3, 0.2} {
			h := float64([5]int{1, 2, 3, 4, 6}[k])
			s += float32(w * math.Sin(v.phase*h))
		}
		s *= 0.4
	case "noise":
		a := float32(math.Min(1, v.freq*2*math.Pi/v.sr*4))
		v.lp += a * (v.noise() - v.lp)
		s = v.lp * 2.5
	case "pluck":
		i := v.ksPos
		j := (i + 1) % len(v.ks)
		s = v.ks[i]
		x := 0.5 * (v.ks[i] + v.ks[j]) * 0.997
		y := v.ksA*x + v.ksX - v.ksA*v.ksY // the all-pass: the fraction of a sample
		v.ksX, v.ksY = x, y
		v.ks[i] = y
		v.ksPos = j
	default: // saw, band-limited so high notes do not alias
		dt := v.freq / v.sr
		v.phase += dt
		v.phase -= math.Floor(v.phase)
		raw := float32(rampBL(v.phase, dt))
		v.lp += 0.3 * (raw - v.lp)
		s = v.lp
	}
	return float32(v.dc[0].run(float64(s))) * env * ToneGain * v.trim * v.lvl
}

// maxAmp is the most amp a sound is given. amp is not capped at a level a
// player might want: louder goes on into the limiter, as in Sonic Pi. This
// only keeps a mistyped number (amp: 1e9) from becoming a burst of noise.
const maxAmp = 100

// ampOf is amp as a voice uses it: nothing below zero, no NaN, at most
// maxAmp.
func ampOf(a float64) float64 {
	if math.IsNaN(a) || a < 0 {
		return 0
	}
	return math.Min(a, maxAmp)
}

// fm is one sample of Sonic Pi's fm at index idx. Its sidebands spread a
// modulator's width apart, out to about (index + 1) of them either side
// (Carson's rule): high notes at a large depth: pass half the sample rate
// and fold back as tones that are not in the note (depth 10 at C7 left
// them 38 dB down). Such a note is made at twice the rate and filtered
// back down; the others, most notes, cost nothing more.
func (v *Voice) fm(idx float64) float64 {
	if !v.fmChosen {
		v.fmChosen = true
		mod := v.freq / v.so.divisor
		if v.freq+(v.so.depth*v.so.divisor+1)*mod > 0.45*v.sr {
			v.fmDown = newHBDown(halfband(stageTaps(0)))
		}
	}
	at := func(steps float64) float64 {
		v.phase2 += v.freq / v.so.divisor * 2 * math.Pi / v.sr / steps
		v.phase += v.freq * 2 * math.Pi / v.sr / steps
		if v.phase > 2*math.Pi {
			v.phase -= 2 * math.Pi
		}
		if v.phase2 > 2*math.Pi {
			v.phase2 -= 2 * math.Pi
		}
		return math.Sin(v.phase + idx*math.Sin(v.phase2))
	}
	if v.fmDown == nil {
		return at(1)
	}
	v.fmDown.push(at(2))
	v.fmDown.push(at(2))
	return v.fmDown.out()
}
