package engine

import (
	"math"
	"math/rand"
	"testing"
)

// Below the ceiling the limiter passes the sound unchanged, 1.5 ms late; over
// it, the output never goes above the ceiling, whatever comes in.
func TestLimiterIsTransparentAndHoldsTheCeiling(t *testing.T) {
	const ceil = 0.9
	l := newLookahead(SampleRate, ceil)
	if d := l.latency(); d != 72 {
		t.Fatalf("latency %d samples, want 72 (1.5 ms)", d)
	}
	rng := rand.New(rand.NewSource(1))
	in := make([]float32, 20000)
	for i := range in {
		in[i] = float32(rng.Float64()*1.6 - 0.8) // under the ceiling
	}
	for i, x := range in {
		y, _ := l.next(x, -x)
		if i >= 72 && y != in[i-72] {
			t.Fatalf("sample %d: %v, want %v (unchanged, 72 samples late)", i, y, in[i-72])
		}
	}
	l = newLookahead(SampleRate, ceil)
	worst := 0.0
	for i := 0; i < 200000; i++ {
		x := rng.Float64()*2 - 1
		if i%5000 < 300 { // bursts up to 30 times over
			x *= 1 + 30*rng.Float64()
		}
		a, b := l.next(float32(x), float32(-0.5*x))
		worst = math.Max(worst, math.Max(math.Abs(float64(a)), math.Abs(float64(b))))
	}
	if worst > ceil*1.000001 {
		t.Fatalf("output reached %.6f, over the %.2f ceiling", worst, ceil)
	}
}

// A steady tone pushed far over the ceiling comes out at the ceiling with
// almost no distortion: the level is turned down rather than the wave bent.
func TestLimiterDoesNotBendTheWave(t *testing.T) {
	const ceil = 0.9
	l := newLookahead(SampleRate, ceil)
	n := 48000
	out := make([]float64, n)
	for i := range out {
		x := 4 * math.Sin(2*math.Pi*441*float64(i)/SampleRate)
		y, _ := l.next(float32(x), float32(x))
		out[i] = float64(y)
	}
	// fit the fundamental over the last half second and see what is left
	seg := out[n/2:]
	var c, s float64
	for i, v := range seg {
		a := 2 * math.Pi * 441 * float64(i+n/2-72) / SampleRate
		c += v * math.Cos(a)
		s += v * math.Sin(a)
	}
	c, s = 2*c/float64(len(seg)), 2*s/float64(len(seg))
	var rest, all float64
	for i, v := range seg {
		a := 2 * math.Pi * 441 * float64(i+n/2-72) / SampleRate
		f := c*math.Cos(a) + s*math.Sin(a)
		rest += (v - f) * (v - f)
		all += v * v
	}
	if d := math.Sqrt(rest / all); d > 0.001 {
		t.Fatalf("%.3f%% left over besides the tone, want under 0.1%%", d*100)
	}
	if amp := math.Hypot(c, s); amp > ceil*1.001 || amp < ceil*0.98 {
		t.Fatalf("tone comes out at %.3f, want just under the %.2f ceiling", amp, ceil)
	}
}
