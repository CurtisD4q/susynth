package synth

// DSP building blocks the built-in effects share: SuperCollider's filters,
// shelves and peaks, a normaliser, Freeverb's comb and all-pass.

import "math"

// bBandPass is SuperCollider's BBandPass (bw is the width in octaves).
func bBandPass(freq, bw, sr float64) biq {
	w := 2 * math.Pi * freq / sr
	sn := math.Sin(w)
	al := sn * math.Sinh(0.34657359*bw*w/sn)
	var q biq
	q.set(al, 0, -al, 1+al, -2*math.Cos(w), 1-al)
	return q
}

// hiShelf is SuperCollider's BHiShelf.
func hiShelf(freq, rs, db, sr float64) biq {
	a := math.Pow(10, db/40)
	w := 2 * math.Pi * freq / sr
	cs, sn := math.Cos(w), math.Sin(w)
	al := sn / 2 * math.Sqrt((a+1/a)*(1/rs-1)+2)
	sa := 2 * math.Sqrt(a) * al
	var q biq
	q.set(a*((a+1)+(a-1)*cs+sa), -2*a*((a-1)+(a+1)*cs), a*((a+1)+(a-1)*cs-sa),
		(a+1)-(a-1)*cs+sa, 2*((a-1)-(a+1)*cs), (a+1)-(a-1)*cs-sa)
	return q
}

func clamp(x, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, x)) }

// linlin maps x from a..b onto c..d.
func linlin(x, a, b, c, d float64) float64 { return c + (x-a)/(b-a)*(d-c) }

// scRLPF is SuperCollider's RLPF: a resonant two-pole low-pass.
type scRLPF struct {
	y1, y2, fr, rq, a0, b1, b2 float64
}

func (f *scRLPF) run(in, freq, rq, sr float64) float64 {
	if freq != f.fr || rq != f.rq {
		f.fr, f.rq = freq, rq
		pf := math.Min(freq, sr*0.49) * 2 * math.Pi / sr
		q := math.Max(0.001, rq)
		d := math.Tan(pf * q * 0.5)
		c := (1 - d) / (1 + d)
		f.b1 = (1 + c) * math.Cos(pf)
		f.b2 = -c
		f.a0 = (1 + c - f.b1) * 0.25
	}
	y0 := f.a0*in + f.b1*f.y1 + f.b2*f.y2
	out := y0 + 2*f.y1 + f.y2
	if math.IsNaN(out) || math.IsInf(out, 0) {
		f.y1, f.y2 = 0, 0
		return 0
	}
	f.y2, f.y1 = f.y1, y0
	return out
}

// biq is a biquad (transposed direct form II).
type biq struct{ b0, b1, b2, a1, a2, z1, z2 float64 }

func (q *biq) run(x float64) float64 {
	y := q.b0*x + q.z1
	q.z1 = q.b1*x - q.a1*y + q.z2
	q.z2 = q.b2*x - q.a2*y
	return y
}

func (q *biq) set(b0, b1, b2, a0, a1, a2 float64) {
	q.b0, q.b1, q.b2, q.a1, q.a2 = b0/a0, b1/a0, b2/a0, a1/a0, a2/a0
}

// lowShelf is SuperCollider's BLowShelf (rs is the shelf slope).
func lowShelf(freq, rs, db, sr float64) biq {
	a := math.Pow(10, db/40)
	w := 2 * math.Pi * freq / sr
	cs, sn := math.Cos(w), math.Sin(w)
	al := sn / 2 * math.Sqrt((a+1/a)*(1/rs-1)+2)
	sa := 2 * math.Sqrt(a) * al
	var q biq
	q.set(a*((a+1)-(a-1)*cs+sa), 2*a*((a-1)-(a+1)*cs), a*((a+1)-(a-1)*cs-sa),
		(a+1)+(a-1)*cs+sa, -2*((a-1)+(a+1)*cs), (a+1)+(a-1)*cs-sa)
	return q
}

// peakEQ is SuperCollider's BPeakEQ (rq is the reciprocal of Q).
func peakEQ(freq, rq, db, sr float64) biq {
	a := math.Pow(10, db/40)
	w := 2 * math.Pi * freq / sr
	cs, al := math.Cos(w), math.Sin(w)*rq/2
	var q biq
	q.set(1+al*a, -2*cs, 1-al*a, 1+al/a, -2*cs, 1-al/a)
	return q
}

// leakDC is SuperCollider's LeakDC.
type leakDC struct{ x1, y1, coef float64 }

func (l *leakDC) run(x float64) float64 {
	y := x - l.x1 + l.coef*l.y1
	l.x1, l.y1 = x, y
	return y
}

// normalizer is SuperCollider's Normalizer (and, with limit set, Limiter):
// the sound is delayed by two blocks of dur, and each block is scaled by a
// gain that moves from the one its first neighbour allows to the one its
// second allows, so the loudest sample reaches level.
type normalizer struct {
	level         float64
	n, pos        int
	mid, cur, out []float64
	prevMax, cMax float64
	gA, gB        float64
	flips         int
	limit         bool // a Limiter: it only turns loud sound down
}

func newNormalizer(level, dur, sr float64) *normalizer {
	n := int(math.Max(2, dur*sr))
	return &normalizer{level: level, n: n, mid: make([]float64, n), cur: make([]float64, n), out: make([]float64, n), gA: 1, gB: 1}
}

func (z *normalizer) run(x float64) float64 {
	var y float64
	if z.flips >= 2 {
		y = z.out[z.pos] * (z.gA + (z.gB-z.gA)*float64(z.pos)/float64(z.n))
	}
	z.cur[z.pos] = x
	z.cMax = math.Max(z.cMax, math.Abs(x))
	z.pos++
	if z.pos == z.n {
		z.pos = 0
		z.flips++
		gNew := z.level / math.Max(math.Max(z.prevMax, z.cMax), 1e-5)
		if z.limit && gNew > 1 {
			gNew = 1
		}
		z.gA, z.gB = z.gB, gNew
		z.prevMax, z.cMax = z.cMax, 0
		z.out, z.mid, z.cur = z.mid, z.cur, z.out
	}
	return y
}

type fvComb struct {
	buf   []float64
	i     int
	store float64
}

type fvAllp struct {
	buf []float64
	i   int
}

// scBPF is SuperCollider's BPF (rq is bandwidth over frequency).
type scBPF struct{ y1, y2 float64 }

func (b *scBPF) run(x, freq, rq, sr float64) float64 {
	pf := freq * 2 * math.Pi / sr
	pbw := rq * pf * 0.5
	c := 1 / math.Tan(pbw)
	d := 2 * math.Cos(pf)
	a0 := 1 / (1 + c)
	b1, b2 := c*d*a0, (1-c)*a0
	y0 := x + b1*b.y1 + b2*b.y2
	out := a0 * (y0 - b.y2)
	b.y2, b.y1 = b.y1, y0
	return out
}
