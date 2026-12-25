package synth

import (
	"math"
	"slices"
)

// Band-limited sample-rate conversion for loading samples: a windowed-sinc
// (Kaiser) filter, so a 44.1 kHz or 96 kHz file plays at 48 kHz without the
// dulling and aliasing of interpolating between neighbours. It runs once per
// file at load time, never while audio is rendering.

const (
	sincZeros = 24  // zero crossings each side of the kernel's centre
	sincRes   = 512 // table points per zero crossing
	sincBeta  = 9.0 // Kaiser window shape: stopband ~-90 dB
	passband  = 0.95
)

// sincTable holds the windowed sinc for u = 0 .. sincZeros, sincRes per unit.
var sincTable = func() []float64 {
	t := make([]float64, sincZeros*sincRes+2)
	i0b := besselI0(sincBeta)
	for i := range t {
		u := float64(i) / sincRes
		if u >= sincZeros {
			continue
		}
		w := besselI0(sincBeta*math.Sqrt(1-(u/sincZeros)*(u/sincZeros))) / i0b
		s := 1.0
		if u > 0 {
			s = math.Sin(math.Pi*u) / (math.Pi * u)
		}
		t[i] = s * w
	}
	return t
}()

func besselI0(x float64) float64 {
	sum, term := 1.0, 1.0
	for k := 1; k < 64; k++ {
		term *= (x / 2) / float64(k)
		sum += term * term
		if term*term < sum*1e-17 {
			break
		}
	}
	return sum
}

func kernel(u float64) float64 {
	u = math.Abs(u) * sincRes
	i := int(u)
	if i >= sincZeros*sincRes {
		return 0
	}
	f := u - float64(i)
	return sincTable[i]*(1-f) + sincTable[i+1]*f
}

// resample converts x from rate in to rate out. Content above 95% of the
// lower rate's Nyquist frequency is removed first, so nothing folds back.
// Common ratios (44.1 to 48 kHz has 160 phases, halving has one) use a table
// of per-phase coefficients, so the work is plain multiply-adds.
func resample(x []float32, in, out int) []float32 {
	if in == out || len(x) == 0 {
		return append([]float32(nil), x...)
	}
	r := newResampler(in, out)
	for p := range slices.Chunk(x, blockSize/4) {
		r.add(p)
	}
	return r.end()
}

// resampler is resample for a sound that comes in pieces: it holds what is
// made and the little of the sound that what comes next needs. However it is
// cut, the result is the same, to the bit.
type resampler struct {
	in, out int
	fc      float64     // cutoff, in input Nyquists
	taps    int         // each side
	l, m    int         // output j sits at input j*m/l
	coef    [][]float64 // by phase; nil at an odd rate, where each is worked out as needed

	x  []float32 // the sound from its sample at on
	at int
	n  int // samples come so far

	y    [][]float32 // what is made, in blocks, so that it is never moved to grow
	made int
}

const blockSize = 1 << 16

func newResampler(in, out int) *resampler {
	r := &resampler{in: in, out: out}
	if in == out {
		return r
	}
	r.fc = passband * math.Min(1, float64(out)/float64(in))
	r.taps = int(math.Ceil(float64(sincZeros) / r.fc))
	g := gcd(in, out)
	r.l, r.m = out/g, in/g
	if r.l > 4096 {
		return r
	}
	r.coef = make([][]float64, r.l)
	for p := range r.coef {
		c := make([]float64, 2*r.taps)
		frac := float64(p) / float64(r.l)
		for q := range c { // tap q reads x[base-taps+1+q], at distance frac+taps-1-q
			c[q] = r.fc * kernel(r.fc*(frac+float64(r.taps-1-q)))
		}
		r.coef[p] = c
	}
	return r
}

// length is how many samples n make.
func (r *resampler) length(n int) int { return int(int64(n) * int64(r.out) / int64(r.in)) }

// base is the sample of the sound that output j sits at or just after.
func (r *resampler) base(j int) int {
	if r.coef == nil {
		return int(float64(j) * (float64(r.in) / float64(r.out)))
	}
	return int(int64(j) * int64(r.m) / int64(r.l))
}

// add takes the next piece of the sound, which it does not keep.
func (r *resampler) add(x []float32) {
	r.n += len(x)
	if r.in == r.out {
		for _, v := range x {
			r.put(v)
		}
		return
	}
	r.x = append(r.x, x...)
	for r.base(r.made)+r.taps < r.n { // all that this output reads is here
		r.next()
	}
	from := max(r.base(r.made)-r.taps+1, r.at)
	r.x = r.x[:copy(r.x, r.x[from-r.at:])]
	r.at = from
}

// end is the whole result: what is left reads past the end of the sound,
// which is silence.
func (r *resampler) end() []float32 {
	for n := r.length(r.n); r.made < n; {
		r.next()
	}
	y := make([]float32, 0, r.made)
	for _, b := range r.y {
		y = append(y, b...)
	}
	return y
}

func (r *resampler) put(v float32) {
	if r.made%blockSize == 0 {
		r.y = append(r.y, make([]float32, 0, blockSize))
	}
	b := &r.y[len(r.y)-1]
	*b = append(*b, v)
	r.made++
}

func (r *resampler) next() {
	j := r.made
	var acc float64
	if r.coef == nil {
		t := float64(j) * (float64(r.in) / float64(r.out))
		base := int(t)
		for k := max(base-r.taps+1, 0); k <= min(base+r.taps, r.n-1); k++ {
			acc += float64(r.x[k-r.at]) * kernel(r.fc*(t-float64(k)))
		}
		r.put(float32(acc * r.fc))
		return
	}
	c := r.coef[int64(j)*int64(r.m)%int64(r.l)]
	lo := r.base(j) - r.taps + 1
	if lo >= 0 && lo+len(c) <= r.n {
		x := r.x[lo-r.at:][:len(c)]
		for q, w := range c {
			acc += float64(x[q]) * w
		}
	} else {
		for q, w := range c {
			if k := lo + q; k >= 0 && k < r.n {
				acc += float64(r.x[k-r.at]) * w
			}
		}
	}
	r.put(float32(acc))
}

// clone is a second one that has come as far.
func (r *resampler) clone() *resampler {
	c := *r
	c.x, c.y = slices.Clone(r.x), make([][]float32, len(r.y))
	for i, b := range r.y {
		c.y[i] = append(make([]float32, 0, blockSize), b...)
	}
	return &c
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// Playback interpolation, for samples played at other than normal speed: a
// short windowed sinc (24 taps), read from a table with the value and the
// step to the next point side by side. It is far cleaner than a cubic for
// bright sounds (a tone at a quarter of the rate: ~94 dB clean, cubic 23 dB).
const (
	playZeros = 12
	playRes   = 256
	playBeta  = 8.0
)

var playTable = func() [][2]float32 {
	n := playZeros*playRes + 2
	v := make([]float64, n)
	i0b := besselI0(playBeta)
	for i := range v {
		u := float64(i) / playRes
		if u >= playZeros {
			continue
		}
		w := besselI0(playBeta*math.Sqrt(1-(u/playZeros)*(u/playZeros))) / i0b
		s := 1.0
		if u > 0 {
			s = math.Sin(math.Pi*u) / (math.Pi * u)
		}
		v[i] = s * w
	}
	t := make([][2]float32, n)
	for i := 0; i+1 < n; i++ {
		t[i] = [2]float32{float32(v[i]), float32(v[i+1] - v[i])}
	}
	return t
}()

// interpolate reads x between x[i] and x[i+1], f (0..1) of the way.
func interpolate(x []float32, i int, f float32) float32 {
	uf := f * playRes
	iu := int(uf)
	fr := uf - float32(iu)
	if iu >= playRes { // f rounded up to 1 in float32
		iu, fr = playRes-1, 1
	} else if iu < 0 {
		iu, fr = 0, 0
	}
	gr := 1 - fr
	var acc float32
	if i-playZeros+1 >= 0 && i+playZeros < len(x) {
		for m := 0; m < playZeros; m++ { // x[i-m], distance m+f
			e := playTable[m*playRes+iu]
			acc += x[i-m] * (e[0] + e[1]*fr)
		}
		for m := 1; m <= playZeros; m++ { // x[i+m], distance m-f
			e := playTable[m*playRes-iu-1]
			acc += x[i+m] * (e[0] + e[1]*gr)
		}
		return acc
	}
	for m := 0; m < playZeros; m++ { // near an end: outside is silence
		if j := i - m; j >= 0 && j < len(x) {
			e := playTable[m*playRes+iu]
			acc += x[j] * (e[0] + e[1]*fr)
		}
	}
	for m := 1; m <= playZeros; m++ {
		if j := i + m; j >= 0 && j < len(x) {
			e := playTable[m*playRes-iu-1]
			acc += x[j] * (e[0] + e[1]*gr)
		}
	}
	return acc
}
