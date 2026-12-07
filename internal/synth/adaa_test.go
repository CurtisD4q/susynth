package synth

import (
	"math"
	"testing"
)

// Each antiderivative is the shape's: its slope, measured, is the shape.
func TestADAAAntiderivatives(t *testing.T) {
	for _, c := range []struct {
		kind adaaKind
		k, c float64
	}{
		{adaaDistortion, 0, 0}, {adaaDistortion, 2, 0}, {adaaDistortion, 199998, 0},
		{adaaTanh, 25, 1 + 25.0/8}, {adaaTanh, 0.0005, 1},
		{adaaKrush, 5, 0}, {adaaKrush, 20, 0}, {adaaKrush, 1.5, 0}, {adaaKrush, 3, 0}, {adaaKrush, -0.5, 0},
		{adaaCrush, 8, 0}, {adaaCrush, 128, 0},
	} {
		var a adaa
		a.set(c.kind, c.k, c.c)
		for x := -1.5; x <= 1.5; x += 0.0137 {
			const h = 1e-6
			slope := (a.anti(x+h) - a.anti(x-h)) / (2 * h)
			if c.kind == adaaCrush && math.Abs(math.Mod(math.Abs(x)*c.k-0.5, 1)) < 1e-3 {
				continue // on a step
			}
			want := a.shape(x)
			if math.Abs(slope-want) > 1e-4*math.Max(1, math.Abs(want)) {
				t.Errorf("kind %d k %g at %.4f: slope %.6f, shape %.6f", c.kind, c.k, x, slope, want)
				break
			}
		}
	}
}

// A slow input comes out as the shape gives it (half a sample late).
func TestADAAFollowsTheShape(t *testing.T) {
	var a adaa
	a.set(adaaTanh, 25, 1+25.0/8)
	for i := 0; i < 2000; i++ {
		x := math.Sin(2 * math.Pi * float64(i) / 2000)
		y := a.run(x)
		mid := math.Sin(2 * math.Pi * (float64(i) - 0.5) / 2000)
		if i > 0 && math.Abs(y-a.shape(mid)) > 2e-3 {
			t.Fatalf("at %d: %.5f, the shape %.5f", i, y, a.shape(mid))
		}
	}
}
