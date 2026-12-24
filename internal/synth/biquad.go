package synth

import "math"

// The second-order filter the program's own voices and meters are made
// with: the bands the mix is measured in, and the built-in singer.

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

func clamp(x, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, x)) }
