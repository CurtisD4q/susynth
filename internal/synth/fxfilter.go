package synth

import "math"

// The filter effect: a low cut and a high cut in one, 24 dB an octave, for
// any chain whatever plays it. A high cut after a distortion takes off the
// highs the distortion made, which a filter inside the chain cannot.

// biquad is a second-order filter with its coefficients.
type biquad struct {
	b0, b1, b2, a1, a2 float64
	x1, x2, y1, y2     [2]float64
}

// set makes it a low-pass (or a high-pass) at hz, with q.
func (b *biquad) set(high bool, hz, q, sr float64) {
	w := 2 * math.Pi * clamp(hz, 5, sr*0.49) / sr
	c, al := math.Cos(w), math.Sin(w)/(2*q)
	k := (1 - c) / 2
	b.b1 = 2 * k
	if high {
		k = (1 + c) / 2
		b.b1 = -2 * k
	}
	a0 := 1 + al
	b.b0, b.b1, b.b2, b.a1, b.a2 = k/a0, b.b1/a0, k/a0, -2*c/a0, (1-al)/a0
}

func (b *biquad) run(ch int, x float64) float64 {
	y := b.b0*x + b.b1*b.x1[ch] + b.b2*b.x2[ch] - b.a1*b.y1[ch] - b.a2*b.y2[ch]
	if math.IsNaN(y) || math.IsInf(y, 0) {
		b.x1, b.x2, b.y1, b.y2 = [2]float64{}, [2]float64{}, [2]float64{}, [2]float64{}
		return 0
	}
	b.x2[ch], b.x1[ch], b.y2[ch], b.y1[ch] = b.x1[ch], x, b.y1[ch], y
	return y
}

// The two halves of a fourth-order Butterworth.
const bwQ1, bwQ2 = 0.54119610, 1.3065630

type filterSt struct {
	low, high     [2]biquad
	lo, hi, ring  float64 // what the coefficients are for
	hasLow, hasHi bool
}

func init() {
	defFX("filter", 1, map[string]float64{"low_cut": 0, "high_cut": 0, "res": 0}, func(float64) any { return &filterSt{lo: -1} }, func(f *simpleFX, out, in []float32) {
		st := f.st.(*filterSt)
		if lo, hi, ring := f.g("low_cut"), f.g("high_cut"), clamp(f.g("res"), 0, 1); lo != st.lo || hi != st.hi || ring != st.ring {
			st.lo, st.hi, st.ring = lo, hi, ring
			if st.hasLow = lo > 0; st.hasLow {
				st.low[0].set(true, lo, bwQ1, f.sr)
				st.low[1].set(true, lo, bwQ2, f.sr)
			}
			if st.hasHi = hi > 0; st.hasHi {
				st.high[0].set(false, hi, bwQ1, f.sr)
				st.high[1].set(false, hi, bwQ2*(1+7*ring), f.sr)
			}
		}
		stereo(out, in, func(ch int, x float64) float64 {
			if st.hasLow {
				x = st.low[1].run(ch, st.low[0].run(ch, x))
			}
			if st.hasHi {
				x = st.high[1].run(ch, st.high[0].run(ch, x))
			}
			return x
		})
	})
}
