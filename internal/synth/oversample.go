package synth

import (
	"math"
	"strconv"
	"sync"
)

// Saturating stages (distortion, krush, tanh, and the drive in a few synths)
// make harmonics far above the top of the audio band, which fold back down as
// harsh, unrelated tones. An oversampler runs just that stage at a higher
// rate, removes everything above the audio band, and comes back down.
//
// osStages is how many 2x stages it uses: 2 (4x) normally. It is a string so
// a measurement build can set it with -ldflags -X (0: off, 4: 16x).
var osStages = "2"

func oversampleStages() int {
	n, err := strconv.Atoi(osStages)
	if err != nil || n < 0 {
		return 71
	}
	return n
}

// halfband filters are the up- and down-sampling filters of one 2x stage:
// Kaiser-windowed, linear phase, cutting at a quarter of their rate.
var (
	halfbands   = map[int][]float64{}
	halfbandsMu sync.Mutex // effects are made on more than one thread
)

func halfband(n int) []float64 {
	halfbandsMu.Lock()
	defer halfbandsMu.Unlock()
	if h, ok := halfbands[n]; ok {
		return h
	}
	h := make([]float64, n)
	m := float64(n-1) / 2
	const beta = 8.0
	var sum float64
	for i := range h {
		x := float64(i) - m
		s := 0.5
		if x != 0 {
			s = math.Sin(math.Pi*x/2) / (math.Pi * x)
		}
		r := x / m
		h[i] = s * besselI0(beta*math.Sqrt(math.Max(0, 1-r*r))) / besselI0(beta)
		sum += h[i]
	}
	for i := range h {
		h[i] /= sum
	}
	halfbands[n] = h
	return h
}

// tap is one coefficient that is not zero, and how far back it reaches.
type tap struct {
	k int
	h float64
}

// hbUp upsamples by two through a halfband filter, working only on the taps
// that are not zero and the inputs that are not zero-stuffed: the even
// outputs use the even taps, the odd outputs the odd ones.
type hbUp struct {
	even, odd []tap
	x         []float64 // the last inputs, newest at pos (twice over, so a window never wraps)
	pos, n    int
}

func newHBUp(h []float64) *hbUp {
	u := &hbUp{n: (len(h) + 1) / 2}
	for i, c := range h {
		if math.Abs(c) < 1e-12 {
			continue
		}
		if i%2 == 0 {
			u.even = append(u.even, tap{i / 2, 2 * c})
		} else {
			u.odd = append(u.odd, tap{(i - 1) / 2, 2 * c})
		}
	}
	u.x = make([]float64, 2*u.n)
	return u
}

func (u *hbUp) push(x float64) (float64, float64) {
	u.pos = (u.pos + 1) % u.n
	u.x[u.pos], u.x[u.pos+u.n] = x, x
	at := u.pos + u.n
	var a, b float64
	for _, t := range u.even {
		a += t.h * u.x[at-t.k]
	}
	for _, t := range u.odd {
		b += t.h * u.x[at-t.k]
	}
	return a, b
}

// hbDown filters a stream at twice the rate and keeps every other sample.
type hbDown struct {
	taps   []tap
	x      []float64
	pos, n int
}

func newHBDown(h []float64) *hbDown {
	d := &hbDown{n: len(h)}
	for i, c := range h {
		if math.Abs(c) >= 1e-12 {
			d.taps = append(d.taps, tap{i, c})
		}
	}
	d.x = make([]float64, 2*d.n)
	return d
}

func (d *hbDown) push(x float64) {
	d.pos = (d.pos + 1) % d.n
	d.x[d.pos], d.x[d.pos+d.n] = x, x
}

func (d *hbDown) out() float64 {
	at := d.pos + d.n
	var s float64
	for _, t := range d.taps {
		s += t.h * d.x[at-t.k]
	}
	return s
}

// stage lengths: the first 2x stage needs a sharp edge just above 20 kHz;
// later ones have room to spare.
func stageTaps(i int) int {
	if i == 0 {
		return 71
	}
	return 17
}

// oversampler runs a function at 2^stages times the rate.
type oversampler struct {
	up    []*hbUp
	down  []*hbDown
	quiet int     // inputs in a row that were exactly zero
	last  float64 // the output then, which no longer changes
}

// quietAfter is longer than all the filters' memory together (about 80
// samples at the base rate): after that many zeros every filter holds its
// steady state, so skipping the work changes nothing.
const quietAfter = 128

func newOversampler() *oversampler { return newOversamplerN(oversampleStages()) }

// newOversamplerN runs at 2^stages times the rate.
func newOversamplerN(stages int) *oversampler {
	o := &oversampler{}
	for i := 0; i < stages; i++ {
		h := halfband(stageTaps(i))
		o.up = append(o.up, newHBUp(h))
		o.down = append(o.down, newHBDown(h))
	}
	return o
}

// latency is the delay the filters add, in samples at the base rate (whole).
func (o *oversampler) latency() int {
	var l float64
	r := 1.0
	for i := range o.up {
		r *= 2
		l += float64(stageTaps(i)-1) / r // up and down: (n-1)/2 each at this stage's rate
	}
	return int(math.Round(l))
}

func (o *oversampler) run(x float64, f func(float64) float64) float64 {
	if x == 0 {
		if o.quiet >= quietAfter {
			return o.last
		}
		o.quiet++
	} else {
		o.quiet = 0
	}
	o.last = o.level(0, x, f)
	return o.last
}

// level i upsamples x by two, runs the rest at the higher rate, and returns
// one output at this level's rate (kept on the input's own sample, so the
// delay is whole).
func (o *oversampler) level(i int, x float64, f func(float64) float64) float64 {
	if i == len(o.up) {
		return f(x)
	}
	a, b := o.up[i].push(x)
	d := o.down[i]
	d.push(o.level(i+1, a, f))
	y := d.out()
	d.push(o.level(i+1, b, f))
	return y
}
