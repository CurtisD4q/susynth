package synth

import (
	"math"
	"testing"

	"github.com/susynth/susynth-sonicpi/internal/audiotest"
)

// toneOf plays a note of wave and returns the mono sound from skip seconds
// in, for secs seconds.
func toneOf(t *testing.T, wave string, note float64, gain, skip, secs float64) []float64 {
	t.Helper()
	const sr = 48000
	v, err := New("c4", sr, 0, int(sr*(skip+secs+1)), Params{Wave: wave, Gain: gain, Note: note}, 7)
	if err != nil {
		t.Fatal(err)
	}
	x := make([]float64, int(sr*(skip+secs)))
	for i := range x {
		l, r := v.Next()
		x[i] = float64(l+r) / 2
	}
	return x[int(sr*skip):]
}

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

// pluck's string is tuned to a fraction of a sample: high notes are in
// tune. (Its length a whole number of samples, C7 was over a semitone
// sharp.)
func TestPluckIsInTune(t *testing.T) {
	for _, n := range []float64{48, 60, 72, 78, 84, 90, 96} {
		f := midiHz(n)
		got := pitchNear(toneOf(t, "pluck", n, 1, 0.05, 0.25), f)
		if c := cents(got, f); math.Abs(c) > 1 {
			t.Errorf("pluck note %.0f: %+.2f cents out", n, c)
		}
	}
}

// chipbass plays its note at any pitch (stepped one step a sample at most,
// it could not go above 1500 Hz), and its steps do not fold back into
// tones that are not in the music.
func TestChipbassAtAnyPitch(t *testing.T) {
	for _, n := range []float64{36, 60, 84, 90, 93, 96, 108} {
		f := midiHz(n)
		x := toneOf(t, "chipbass", n, 1, 0.1, 0.25)
		if c := cents(pitchNear(x, f), f); math.Abs(c) > 1 {
			t.Errorf("chipbass note %.0f: %+.2f cents out", n, c)
		}
	}
	for _, c := range []struct{ note, want float64 }{{84.37, 60}, {96.37, 60}} {
		f := midiHz(c.note)
		got := audiotest.Inharmonic(toneOf(t, "chipbass", c.note, 1, 0.25, 1.4), 48000, f, 20000)
		if got < c.want {
			t.Errorf("chipbass %.0f Hz: aliasing only %.1f dB down, want %.0f", f, got, c.want)
		}
	}
}

// amp is not capped at 4: twice the amp is twice the level, up to the
// limiter, which is the master's business.
func TestAmpIsNotCapped(t *testing.T) {
	a := audiotest.Peak(toneOf(t, "beep", 69, 4, 0.1, 0.3))
	b := audiotest.Peak(toneOf(t, "beep", 69, 8, 0.1, 0.3))
	if d := 20 * math.Log10(b/a); math.Abs(d-6.02) > 0.05 {
		t.Errorf("amp 8 is %.2f dB over amp 4, want 6.02", d)
	}
	if x := toneOf(t, "beep", 69, math.NaN(), 0.1, 0.1); audiotest.Peak(x) != 0 {
		t.Error("amp NaN made sound")
	}
}

// hoover does not lean to one side. (Measured over four seconds, so its
// 2 to 3 Hz vibrato averages out of the measurement.)
func TestHooverHasNoDC(t *testing.T) {
	for _, n := range []float64{36, 60, 84} {
		x := toneOf(t, "hoover", n, 0.5, 0.5, 4)
		m := hannMean(x)
		if db := 20 * math.Log10(math.Abs(m)/audiotest.Peak(x)+1e-12); db > -60 {
			t.Errorf("hoover note %.0f: steady offset %.1f dB of its peak, want under -60", n, db)
		}
	}
}
