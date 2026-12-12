package synth

import "math"

// pitchNear is the frequency of the strongest partial within a semitone of
// want, found to a hundredth of a cent: a Hann-windowed DFT searched in
// cents, then the peak's parabola.
func pitchNear(x []float64, want float64) float64 {
	const sr = 48000.0
	w := make([]float64, len(x))
	for i := range x {
		w[i] = x[i] * (0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(len(x)-1)))
	}
	mag := func(f float64) float64 {
		// a phasor turned a step a sample (renewed every 4096, so its
		// rounding cannot build up), in place of a cosine and sine each
		var re, im float64
		step := 2 * math.Pi * f / sr
		sn, cs := math.Sincos(step)
		for i0 := 0; i0 < len(w); i0 += 4096 {
			pi, pr := math.Sincos(step * float64(i0))
			for _, v := range w[i0:min(i0+4096, len(w))] {
				re += v * pr
				im -= v * pi
				pr, pi = pr*cs-pi*sn, pr*sn+pi*cs
			}
		}
		return math.Hypot(re, im)
	}
	best, bc := -1.0, 0.0
	for c := -100.0; c <= 100; c += 1 {
		if m := mag(want * math.Pow(2, c/1200)); m > best {
			best, bc = m, c
		}
	}
	for _, step := range []float64{0.1, 0.01} {
		lo, hi := bc-10*step, bc+10*step
		for c := lo; c <= hi; c += step {
			if m := mag(want * math.Pow(2, c/1200)); m > best {
				best, bc = m, c
			}
		}
	}
	return want * math.Pow(2, bc/1200)
}

func cents(got, want float64) float64 { return 1200 * math.Log2(got/want) }

func midiHz(n float64) float64 { return 440 * math.Pow(2, (n-69)/12) }
