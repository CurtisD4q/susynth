// Package find finds a sound by what it is like. Names are no help to
// whoever cannot listen (what is "boip"?), so each sound is measured, and
// words are matched to what was measured. It belongs to no language.
package find

import (
	"math"
	"math/cmplx"

	"github.com/CurtisD4q/susynth/kit/music"
)

// Bands are the shares of a sound under 120 Hz, to 500, to 2000, to 8000
// and over.
var bandEdges = [4]float64{120, 500, 2000, 8000}

// Facts are what is measured of a sound.
type Facts struct {
	Length float64    `json:"seconds"`        // until it is 40 dB under its loudest
	Attack float64    `json:"attack_ms"`      // until it is at its loudest, nearly
	Decay  float64    `json:"decay_s"`        // from there until it is 20 dB down
	Centre float64    `json:"centre_hz"`      // half its sound is under this
	Bands  [5]float64 `json:"bands"`          // its share in each
	Noise  float64    `json:"noise"`          // 0 is all tone, 1 all hiss
	Pitch  float64    `json:"pitch_hz"`       // 0 for none
	Note   string     `json:"note,omitempty"` // the nearest, C4 being 60
}

const frame = 2048

// Measure is the facts of a sound; false for silence. Eight seconds of it
// are heard.
func Measure(x []float32, rate int) (Facts, bool) {
	var f Facts
	if rate <= 0 {
		return f, false
	}
	sr := float64(rate)
	x = x[:min(len(x), 8*rate)]
	step := max(1, rate/400)
	var env []float64
	top := 0.0
	for i := 0; i < len(x); i += step {
		s := 0.0
		for _, v := range x[i:min(i+2*step, len(x))] {
			s += float64(v) * float64(v)
		}
		e := math.Sqrt(s / float64(2*step))
		env = append(env, e)
		top = max(top, e)
	}
	if top < 1e-5 || math.IsNaN(top) || math.IsInf(top, 0) {
		return f, false
	}
	at := func(i int) float64 { return float64(i*step) / sr }
	begin, peak, down, end := -1, -1, len(env), 0
	for i, e := range env {
		if begin < 0 && e > top*.05 {
			begin = i
		}
		if peak < 0 && e > top*.85 {
			peak = i
		}
		if e > top*.1 {
			down = i + 1
		}
		if e > top*.01 {
			end = i + 1
		}
	}
	f.Attack, f.Decay, f.Length = at(peak-begin)*1000, at(down-peak), at(end-begin)

	// its spectrum, each stretch counting for as much as it is loud
	power := make([]float64, frame/2)
	from := begin * step
	buf := make([]complex128, frame)
	for i := from; i < len(x) && i < end*step; i += frame / 2 {
		for j := range buf {
			v := 0.0
			if i+j < len(x) {
				v = float64(x[i+j]) * (.5 - .5*math.Cos(2*math.Pi*float64(j)/frame))
			}
			buf[j] = complex(v, 0)
		}
		fft(buf)
		for k := 1; k < frame/2; k++ {
			a := cmplx.Abs(buf[k])
			power[k] += a * a
		}
	}
	all := 0.0
	for _, p := range power {
		all += p
	}
	if all == 0 {
		return f, false
	}
	so, geo, ari, n := 0.0, 0.0, 0.0, 0.0
	for k := 1; k < len(power); k++ {
		hz := float64(k) * sr / frame
		b := 0
		for b < 4 && hz >= bandEdges[b] {
			b++
		}
		f.Bands[b] += power[k] / all
		if so < all/2 && so+power[k] >= all/2 {
			f.Centre = hz
		}
		so += power[k]
	}
	// how flat it is, over the octaves about its middle: hiss is flat
	for k := 1; k < len(power); k++ {
		if hz := float64(k) * sr / frame; hz > f.Centre/2 && hz < f.Centre*2 {
			geo += math.Log(power[k] + all*1e-12)
			ari += power[k] + all*1e-12
			n++
		}
	}
	if n >= 4 {
		f.Noise = min(1, math.Exp(geo/n)/(ari/n)*1.6)
	}
	var holds float64 // what lines up with itself is no hiss, however low and smeared it is
	// from a fiftieth of a second past its peak; a sound that is over by
	// then (a rim shot) is all hit and has no note
	stop := min(len(x), end*step)
	f.Pitch, holds = pitch(x[min(stop, peak*step+rate/50):stop], sr)
	f.Noise = min(f.Noise, max(0, 1.2*(1-holds)))
	if f.Pitch > 0 {
		m := int(math.Round(69 + 12*math.Log2(f.Pitch/440)))
		f.Note = music.Name(((m%12)+12)%12, true) + itoa(m/12-1)
	}
	return f, true
}

// pitch is the note x holds, by how well it lines up with itself moved
// along (1: exactly); 0 where it does not.
func pitch(x []float32, sr float64) (hz, holds float64) {
	const lo = 35.0
	win := int(sr / lo)
	if len(x) < 2*win {
		win = len(x) / 2
	}
	win = min(win, 2048)
	if win < 64 {
		return 0, 0
	}
	n := min(len(x)-win, win)
	r := make([]float64, win)
	best := 0.0
	for lag := 1; lag < win; lag++ {
		ab, aa := 0.0, 1e-20
		for i := range n {
			a, b := float64(x[i]), float64(x[i+lag])
			ab += a * b
			aa += a*a + b*b
		}
		r[lag] = 2 * ab / aa
	}
	first := 1
	for first < win && r[first] > 0 { // past the hill at no lag at all
		first++
	}
	for _, v := range r[min(first, win):] {
		best = max(best, v)
	}
	if best < .85 {
		return 0, best
	}
	for i := first; i < win-1; i++ { // the first that is nearly as good is the note, not its half
		if r[i] >= best*.93 && r[i] >= r[i-1] && r[i] >= r[i+1] {
			d := r[i-1] - 2*r[i] + r[i+1]
			off := 0.0
			if d != 0 {
				off = .5 * (r[i-1] - r[i+1]) / d
			}
			if hz := sr / (float64(i) + off); hz < 5000 {
				return hz, best
			}
			return 0, best
		}
	}
	return 0, best
}

// fft is the transform of a, in place; its length is a power of two.
func fft(a []complex128) {
	n := len(a)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		if j ^= bit; i < j {
			a[i], a[j] = a[j], a[i]
		}
	}
	for l := 2; l <= n; l <<= 1 {
		w := cmplx.Rect(1, -2*math.Pi/float64(l))
		for i := 0; i < n; i += l {
			t := complex(1, 0)
			for k := range l / 2 {
				u, v := a[i+k], a[i+k+l/2]*t
				a[i+k], a[i+k+l/2] = u+v, u-v
				t *= w
			}
		}
	}
}
