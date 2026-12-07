package synth

import (
	"math"
	"strings"
	"testing"
)

// hannMean is the steady offset of x: a Hann-weighted mean, which slow
// parts of the sound (a sub-octave, a vibrato) do not leak into.
func hannMean(x []float64) float64 {
	var m, ws float64
	for i, v := range x {
		w := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(len(x)-1))
		m += w * v
		ws += w
	}
	return m / ws
}

// No synth leans to one side: a steady offset takes headroom and pushes
// the limiter, and is never heard. (Twelve synths did, by -29 to -53 dB of
// their peak.)
func TestNoSynthHasAnOffset(t *testing.T) {
	for _, s := range SonicSynths {
		for _, n := range []float64{36, 60, 84} {
			v, err := New("c4", 48000, 0, 48000*4, Params{Wave: s.Wave, Gain: 1, Note: n}, 3)
			if err != nil {
				continue
			}
			x := make([]float64, 48000*3)
			pk := 0.0
			for i := range x {
				l, r := v.Next()
				x[i] = float64(l+r) / 2
				pk = math.Max(pk, math.Abs(x[i]))
			}
			if pk < 1e-6 {
				continue
			}
			// A noise synth's average over a few seconds lands off zero by
			// chance (chipnoise holds random levels at a slow clock), so
			// it is held to what chance allows, not to a steady offset.
			want := -60.0
			if strings.Contains(s.Name, "noise") {
				want = -50
			}
			if db := 20 * math.Log10(math.Abs(hannMean(x[24000:]))/pk+1e-12); db > want {
				t.Errorf("%s note %.0f: steady offset %.1f dB of its peak, want under %.0f", s.Name, n, db, want)
			}
		}
	}
}
