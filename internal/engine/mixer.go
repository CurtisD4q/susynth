package engine

import "math"

// The master mixer: everything is summed, pushed by the drive into a
// limiter, and then the volume fader sets how loud it comes out. It can
// also high-pass and low-pass the whole mix, in Hz as Glicol's own hpf and
// lpf are, fold it to mono or swap its channels. Code moves it with
// "// move BEAT mixer CONTROL VALUE" (MixerSet names the controls).

// Mixer is the master mixer's settings. The zero value is not the default:
// use DefaultMixer.
type Mixer struct {
	PreAmp        float64 // drive into the limiter as a gain; 1 is unity (drive 0.5)
	Amp           float64 // the volume fader after the limiter, 0..1
	HPF           float64 // high-pass cutoff in Hz; 0 is off
	LPF           float64 // low-pass cutoff in Hz; 0 is off
	ForceMono     bool
	InvertStereo  bool
	LimiterBypass bool
}

// DefaultMixer is the mixer at start-up.
var DefaultMixer = Mixer{PreAmp: 1, Amp: 1}

// DriveToPreAmp is the drive control's gain: 0 is a quarter, 0.5 unity, 1
// four times.
func DriveToPreAmp(drive float64) float64 {
	return 0.25 * math.Pow(16, math.Max(0, math.Min(1, drive)))
}

// PreAmpToDrive is the inverse of DriveToPreAmp.
func PreAmpToDrive(pre float64) float64 {
	return math.Log(math.Max(pre, 1e-6)/0.25) / math.Log(16)
}

// MixerSet is a change to the mixer: only the keys present are changed.
// The keys are the controls as code names them: volume (0..1), drive
// (0..1, 0.5 unity), hpf and lpf (Hz, 0 off), mono, swap and limiter (1
// on, 0 off), and reset.
type MixerSet map[string]float64

// MixerControls are the names MixerSet takes.
var MixerControls = []string{"volume", "drive", "hpf", "lpf", "mono", "swap", "limiter", "reset"}

// Apply returns m with the change made, each control kept in its range.
func (m Mixer) Apply(s MixerSet) Mixer {
	hz := func(v float64) float64 {
		if v <= 0 {
			return 0
		}
		return math.Max(10, math.Min(v, 20000))
	}
	for k, v := range s {
		switch k {
		case "volume", "amp":
			m.Amp = math.Max(0, math.Min(v, 1))
		case "drive":
			m.PreAmp = DriveToPreAmp(v)
		case "hpf":
			m.HPF = hz(v)
		case "lpf":
			m.LPF = hz(v)
		case "mono":
			m.ForceMono = v != 0
		case "swap":
			m.InvertStereo = v != 0
		case "limiter":
			m.LimiterBypass = v == 0
		case "reset":
			m = DefaultMixer
		}
	}
	return m
}

// mixerState is the mixer's running state.
type mixerState struct {
	set      Mixer
	pre, amp float32 // the gains, gliding to the settings (about 20 ms)
	hold     int     // frames the volume does not go up for yet, and is then where it is set
	started  bool
	hp, lp   [2]mixBiquad
	hpOn     bool
	lpOn     bool
	hpAt     float64
	lpAt     float64
	meter    meter   // the output's level (meter.go)
	heldGain float64 // the limiter's least gain lately
	peak     float32 // the output peak of the last block
	limiting bool    // the limiter turned the level down in the last block

	trace *LimiterTrace // recording or replaying the limiter's gain (stems.go)
	block int           // which block of the trace is next
	lim   *lookahead
}

type mixBiquad struct{ b0, b1, b2, a1, a2, z1, z2 float64 }

func (q *mixBiquad) run(x float64) float64 {
	y := q.b0*x + q.z1
	q.z1 = q.b1*x - q.a1*y + q.z2
	q.z2 = q.b2*x - q.a2*y
	return y
}

func butter(hz float64, high bool) mixBiquad {
	w := 2 * math.Pi * math.Min(hz, SampleRate*0.49) / SampleRate
	cs, al := math.Cos(w), math.Sin(w)/math.Sqrt2
	a0 := 1 + al
	if high {
		return mixBiquad{b0: (1 + cs) / 2 / a0, b1: -(1 + cs) / a0, b2: (1 + cs) / 2 / a0, a1: -2 * cs / a0, a2: (1 - al) / a0}
	}
	return mixBiquad{b0: (1 - cs) / 2 / a0, b1: (1 - cs) / a0, b2: (1 - cs) / 2 / a0, a1: -2 * cs / a0, a2: (1 - al) / a0}
}

func newMixerState() mixerState { return mixerState{set: DefaultMixer} }

// process runs the mixer over the interleaved block in place.
func (s *mixerState) process(mix []float32) {
	m := s.set
	if !s.started {
		s.pre, s.amp, s.started = float32(m.PreAmp), float32(m.Amp), true
	}
	if m.HPF > 0 && (!s.hpOn || s.hpAt != m.HPF) {
		keep := s.hp
		c := butter(m.HPF, true)
		s.hp = [2]mixBiquad{c, c}
		if s.hpOn {
			for i := range s.hp {
				s.hp[i].z1, s.hp[i].z2 = keep[i].z1, keep[i].z2
			}
		}
		s.hpOn, s.hpAt = true, m.HPF
	} else if m.HPF == 0 {
		s.hpOn = false
	}
	if m.LPF > 0 && (!s.lpOn || s.lpAt != m.LPF) {
		keep := s.lp
		c := butter(m.LPF, false)
		s.lp = [2]mixBiquad{c, c}
		if s.lpOn {
			for i := range s.lp {
				s.lp[i].z1, s.lp[i].z2 = keep[i].z1, keep[i].z2
			}
		}
		s.lpOn, s.lpAt = true, m.LPF
	} else if m.LPF == 0 {
		s.lpOn = false
	}
	const glide = 1 / (0.02 * SampleRate)
	if s.lim == nil {
		s.lim = newLookahead(SampleRate, limLevel/float64(outScale))
	}
	var pk float32
	least := 1.0
	var rec, play []float32 // this block's limiter gains, kept or replayed
	if t := s.trace; t != nil {
		if t.replay {
			if s.block < len(t.blocks) && len(t.blocks[s.block]) == len(mix)/2 {
				play = t.blocks[s.block]
			} else if s.block < len(t.blocks) && t.blocks[s.block] == nil {
				play = nil // the full mix was not limited here
			} else {
				t.mismatch = true
			}
		} else {
			rec = make([]float32, 0, len(mix)/2)
		}
		s.block++
	}
	for i := 0; i+1 < len(mix); i += 2 {
		s.pre += (float32(m.PreAmp) - s.pre) * glide
		if to := float32(m.Amp); s.hold == 0 || to < s.amp {
			s.amp += (to - s.amp) * glide
		}
		if s.hold > 0 {
			if s.hold--; s.hold == 0 {
				s.amp = max(s.amp, float32(m.Amp))
			}
		}
		l, r := mix[i]*s.pre, mix[i+1]*s.pre
		if s.hpOn {
			l, r = float32(s.hp[0].run(float64(l))), float32(s.hp[1].run(float64(r)))
		}
		if s.lpOn {
			l, r = float32(s.lp[0].run(float64(l))), float32(s.lp[1].run(float64(r)))
		}
		if m.ForceMono {
			l = (l + r) / 2
			r = l
		}
		if m.InvertStereo {
			l, r = r, l
		}
		// the limiter's delay stays when it is bypassed, so switching it
		// doesn't move the timing
		ll, lr := s.lim.next(l, r)
		if s.trace != nil && s.trace.replay && !m.LimiterBypass {
			g := 1.0
			if play != nil {
				g = float64(play[i/2])
			}
			ll, lr = float32(g*float64(s.lim.raw[0])), float32(g*float64(s.lim.raw[1]))
		} else if rec != nil {
			rec = append(rec, float32(s.lim.gain))
		}
		if m.LimiterBypass {
			l, r = clip1(s.lim.raw[0]), clip1(s.lim.raw[1])
		} else {
			l, r = clip1(ll), clip1(lr) // a backstop: the limiter keeps it under 0.99
			least = math.Min(least, s.lim.gain)
		}
		mix[i], mix[i+1] = l*s.amp, r*s.amp
		if a := abs32(mix[i]); a > pk {
			pk = a
		}
		if a := abs32(mix[i+1]); a > pk {
			pk = a
		}
	}
	s.peak, s.limiting = pk*outScale, least < 0.999
	// for the mixer page: the output's level, and how far the limiter has
	// held it down lately (its least gain, easing back over a second)
	frames := len(mix) / 2
	var sum float64
	for _, v := range mix {
		sum += float64(v) * float64(v)
	}
	s.meter.add(float64(pk*outScale), sum*float64(outScale)*float64(outScale), len(mix), frames)
	if s.heldGain == 0 {
		s.heldGain = 1
	}
	s.heldGain = math.Min(least, s.heldGain+(1-s.heldGain)*float64(frames)/SampleRate*4)
	if s.heldGain > 0.9995 {
		s.heldGain = 1
	}
	if rec != nil {
		unity := true
		for _, g := range rec {
			if g != 1 {
				unity = false
				break
			}
		}
		if unity {
			rec = nil
		}
		s.trace.blocks = append(s.trace.blocks, rec)
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// clip1 holds the output to full scale.
func clip1(v float32) float32 {
	c := 1 / outScale
	if v > c {
		return c
	}
	if v < -c {
		return -c
	}
	return v
}

// SetMixer changes the master mixer now.
func (e *Engine) SetMixer(s MixerSet) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for k := range s { // by hand, or as a state has it: it stays when the set's moves go
		if delete(e.moved, k); k == "reset" {
			e.moved = nil
		}
	}
	e.mixer.set = e.mixer.set.Apply(s)
}

// Mixer returns the master mixer's settings.
func (e *Engine) Mixer() Mixer {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.mixer.set
}
