package synth

import "math"

// Antiderivative anti-aliasing (ADAA, first order): a waveshaper f is
// applied as the mean of f over the straight line from the last input to
// this one, (F(x) - F(x1)) / (x - x1), with F f's antiderivative. The
// harmonics a hard shaper makes fall away far faster above the audio band,
// so what is left to fold back is far less; on top of the oversampling the
// saturators already had, it takes the fold-back of a strong setting from
// 25-35 dB under the note to 60 dB or more. It delays by half a sample.
//
// Each shape is given by kind and its settings, not by a function value,
// so nothing is made while the sound is rendered.

type adaaKind int

const (
	adaaDistortion adaaKind = iota // (1+k) x / (1+k|x|)
	adaaTanh                       // tanh(k x) / k * c
	adaaKrush                      // krush's shaper of |x|, with gain g
	adaaCrush                      // bitcrusher's quantiser, m steps a side
)

type adaa struct {
	kind  adaaKind
	k, c  float64 // distortion and tanh: k; tanh: c. krush: g in k. crush: m in k
	plain bool    // the settings have no usable antiderivative: f as it is
	kr    krushConst
	x1    float64
	f1    float64 // F(x1)
}

// set gives the shape its settings, for the samples from here on.
func (a *adaa) set(kind adaaKind, k, c float64) {
	if a.kind == kind && a.k == k && a.c == c {
		return
	}
	a.kind, a.k, a.c = kind, k, c
	switch kind {
	case adaaDistortion:
		a.plain = k < 0 // expanding: a pole past |x| = -1/k
	case adaaKrush:
		a.plain = k-1 < -2 // the shaper has a pole for a positive input
		a.kr = newKrushConst(k - 1)
	default:
		a.plain = false
	}
	a.f1 = a.anti(a.x1)
}

func (a *adaa) run(x float64) float64 {
	if a.plain {
		a.x1 = x
		return a.shape(x)
	}
	fx := a.anti(x)
	d := x - a.x1
	var y float64
	if math.Abs(d) > 1e-6 {
		y = (fx - a.f1) / d
	} else {
		y = a.shape(0.5 * (x + a.x1))
	}
	a.x1, a.f1 = x, fx
	return y
}

func (a *adaa) shape(x float64) float64 {
	switch a.kind {
	case adaaDistortion:
		return x * (1 + a.k) / (1 + a.k*math.Abs(x))
	case adaaTanh:
		return math.Tanh(a.k*x) / a.k * a.c
	case adaaKrush:
		g, s := a.k, math.Abs(x)
		return (s*s + g*s) / (s*s + s*(g-1) + 1)
	case adaaCrush:
		m := a.k
		if x >= 0 {
			return (math.Floor(x*m-0.5) + 0.5) / m
		}
		return -(math.Floor(-x*m-0.5) + 0.5) / m
	}
	return x
}

// anti is the shape's antiderivative.
func (a *adaa) anti(x float64) float64 {
	ax := math.Abs(x)
	switch a.kind {
	case adaaDistortion:
		k := a.k
		if k < 1e-6 {
			return (1 + k) * x * x / 2
		}
		return (1 + k) / (k * k) * (k*ax - math.Log1p(k*ax))
	case adaaTanh:
		u := math.Abs(a.k * x) // log cosh u: without overflow, and without losing a small u
		var lc float64
		if u < 1 {
			sh := math.Sinh(u / 2)
			lc = math.Log1p(2 * sh * sh)
		} else {
			lc = u + math.Log1p(math.Exp(-2*u)) - math.Ln2
		}
		return a.c / (a.k * a.k) * lc
	case adaaKrush:
		// the shaper is 1 + (s-1)/(s^2 + b s + 1) of s = |x|, b = g-1; even,
		// so its antiderivative is odd
		g := a.kr.anti(ax)
		if x < 0 {
			return -g
		}
		return g
	case adaaCrush:
		// the staircase, odd: its antiderivative even. With u = |x| m and
		// n = floor(u - 1/2), the steps below are worth n^2/2, less the
		// half step under the first
		m := a.k
		u := ax * m
		if u < 0.5 {
			return -0.5 * u / (m * m)
		}
		n := math.Floor(u - 0.5)
		return (-0.25 + n*n/2 + (n+0.5)*(u-0.5-n)) / (m * m)
	}
	return x * x / 2
}

// krushConst is what krush's antiderivative needs of its b = g-1,
// worked out once a setting.
type krushConst struct {
	b, half float64 // b, and 1 + b/2
	kind    int     // the roots of t^2+bt+1: 0 one (twice), 1 none, 2 two
	q, inv0 float64 // sqrt(|b^2-4|), and the inner antiderivative at 0
}

func newKrushConst(b float64) krushConst {
	c := krushConst{b: b, half: 1 + b/2}
	d := b*b - 4
	switch {
	case math.Abs(d) < 1e-9:
		c.kind = 0
	case d < 0:
		c.kind, c.q = 1, math.Sqrt(-d)
	default:
		c.kind, c.q = 2, math.Sqrt(d)
	}
	c.inv0 = c.inv(0)
	return c
}

// inv is an antiderivative of 1/(t^2+bt+1).
func (c *krushConst) inv(t float64) float64 {
	switch c.kind {
	case 0:
		return -2 / (2*t + c.b)
	case 1:
		return 2 / c.q * math.Atan((2*t+c.b)/c.q)
	}
	return math.Log(math.Abs((2*t+c.b-c.q)/(2*t+c.b+c.q))) / c.q
}

// anti is the integral from 0 to s of krush's shaper, 1 + (t-1)/(t^2+bt+1):
// s + log(s^2+bs+1)/2 - (1+b/2) * (inv(s) - inv(0)).
func (c *krushConst) anti(s float64) float64 {
	return s + math.Log(s*s+c.b*s+1)/2 - c.half*(c.inv(s)-c.inv0)
}
