package synth

import "math"

// pitch_shift: two overlapping grains read from a delay line at a
// different speed, a new one every half window.
//
// SuperCollider's PitchShift overlaps four. Four grains read a steady tone
// at fixed offsets from each other, and at some pitches they cancel all
// but entirely (a tone came out 7 to 28 dB down on average); with two, the
// worst is a partial dip. They cross-fade at equal power once they read
// different sound, so the level holds (four played noise 5 dB down), and
// at equal gain while they still read the same (unshifted, or nearly),
// where an equal-power fade would swell. Between the two, how alike the
// grains are is measured as they play (each one's power and the two
// together, over 20 ms), and the sum is scaled to the power of one: two
// grains of a steady tone that meet in phase would swell by 3 dB, and out
// of phase would dip.

func init() {
	type grain struct {
		pos float64 // 0..1 through the grain
		d0  float64 // delay at its start, in samples
		r   float64 // its pitch ratio (pitch_dis: moves it at random)
	}
	type shifter struct {
		d     [2]*delayC
		g     [2]grain
		cnt   int
		stage int
		rng   uint64
		pw    [2][3]float64 // per channel: each grain's power, and the two together
	}
	rnd := func(s *shifter) float64 {
		s.rng ^= s.rng << 13
		s.rng ^= s.rng >> 7
		s.rng ^= s.rng << 17
		return float64(s.rng>>11) / (1 << 53)
	}
	defFX("pitch_shift", 1, map[string]float64{"pitch": 0, "window_size": 0.2, "pitch_dis": 0, "time_dis": 0},
		func(sr float64) any {
			s := &shifter{rng: 1}
			for k := range s.g {
				s.g[k].pos = 1 // not started yet
			}
			s.cnt = -1 // set on the first sample: the first grain starts a quarter window in
			for i := range s.d {
				s.d[i] = newDelayC(1.0, sr)
			}
			return s
		},
		func(f *simpleFX, out, in []float32) {
			s := f.st.(*shifter)
			ratio := math.Pow(2, f.g("pitch")/12)
			win := math.Max(f.g("window_size"), 0.01) * f.sr
			for i := 0; i+1 < len(in); i += 2 {
				if s.cnt < 0 { // the first grain starts half a window in
					s.cnt = int(win / 2)
					s.stage = 0
				}
				if s.cnt == 0 {
					s.cnt = int(win / 2)
					k := s.stage & 1
					s.stage++
					gr := ratio
					if pd := f.g("pitch_dis"); pd > 0 {
						gr = math.Max(0, ratio+pd*(2*rnd(s)-1))
					}
					d0 := math.Max(0, gr-1) * win
					s.g[k] = grain{pos: 0, r: gr, d0: d0 + f.g("time_dis")*win*rnd(s)}
				}
				s.cnt--
				// how far apart the two grains read: none, and they are the
				// same sound (fade at equal gain); a millisecond or more,
				// and they are not (fade at equal power)
				apart := math.Min(1, math.Abs(ratio-1)*win/2/(0.001*f.sr)+f.g("pitch_dis")+f.g("time_dis"))
				var x [2][2]float64 // [grain][channel]
				var w [2]float64
				both := true
				for k := range s.g {
					g := &s.g[k]
					if g.pos >= 1 {
						both = false
						continue
					}
					w[k] = (1-apart)*(1-math.Abs(2*g.pos-1)) + apart*math.Sin(math.Pi*g.pos)
					delay := g.d0 - (g.r-1)*g.pos*win
					for ch := 0; ch < 2; ch++ {
						x[k][ch] = s.d[ch].read(math.Max(delay, 3))
					}
					g.pos += 1 / win
				}
				a := math.Exp(-1 / (0.02 * f.sr))
				for ch := 0; ch < 2; ch++ {
					s.d[ch].write(float64(in[i+ch]))
					x0, x1 := x[0][ch], x[1][ch]
					p := &s.pw[ch]
					p[0] = a*p[0] + (1-a)*x0*x0
					p[1] = a*p[1] + (1-a)*x1*x1
					p[2] = a*p[2] + (1-a)*x0*x1
					y := w[0]*x0 + w[1]*x1
					if both {
						// one grain's power, over what the two make together
						w2 := w[0]*w[0] + w[1]*w[1]
						one := (w[0]*w[0]*p[0] + w[1]*w[1]*p[1]) / math.Max(w2, 1e-9)
						sum := w[0]*w[0]*p[0] + w[1]*w[1]*p[1] + 2*w[0]*w[1]*p[2]
						if sum > 1e-12 && one > 1e-12 {
							y *= math.Min(2, math.Max(0.5, math.Sqrt(one/sum)))
						}
					}
					out[i+ch] = float32(y)
				}
			}
		})
}
