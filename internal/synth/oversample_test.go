package synth

import (
	"math"
	"testing"
)

// The oversampler passes the audio band unchanged, delayed by latency().
func TestOversampler(t *testing.T) {
	const sr = 48000.0
	id := func(x float64) float64 { return x }
	for _, hz := range []float64{1000, 10000, 18000, 20000} {
		o := newOversamplerN(2)
		d := o.latency()
		n := 4800
		var se, ss float64
		for i := 0; i < n+d; i++ {
			y := o.run(math.Sin(2*math.Pi*hz*float64(i)/sr), id)
			if i >= d+1000 {
				x := math.Sin(2 * math.Pi * hz * float64(i-d) / sr)
				se += (y - x) * (y - x)
				ss += x * x
			}
		}
		if e := 10 * math.Log10(se/ss); e > map[float64]float64{1000: -60, 10000: -60, 18000: -40, 20000: -20}[hz] {
			t.Errorf("%.0f Hz: differs from the input by %.1f dB after %d samples' delay", hz, e, d)
		}
	}
}
