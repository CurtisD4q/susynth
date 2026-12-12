package synth

import (
	"math"
	"testing"

	"github.com/susynth/susynth-sonicpi/internal/audiotest"
)

// renderTone plays a held note and returns the mono signal after its attack.
func renderTone(t *testing.T, wave string, note float64) []float64 {
	t.Helper()
	const sr, n = 48000, 65536
	v, err := New("c4", sr, 0, sr*3, Params{Wave: wave, Gain: 1, Note: note}, 1)
	if err != nil {
		t.Fatal(err)
	}
	x := make([]float64, sr/4+n)
	for i := range x {
		l, r := v.Next()
		x[i] = float64(l + r)
	}
	return x[sr/4:]
}

func TestSawDoesNotAlias(t *testing.T) {
	// read from band-limited tables: 85 to 105 dB (polyBLEP edges left
	// 45 to 60, and the plain ramp before them 30 to 50)
	for _, w := range []string{"saw", "square", "tri"} {
		for _, note := range []float64{36.37, 60.37, 72.37, 84.37, 96.37, 103.37} {
			f := 440 * math.Pow(2, (note-69)/12)
			got := audiotest.Inharmonic(renderTone(t, w, note), 48000, f, 20000)
			if got < 80 {
				t.Errorf("%s %.0f Hz: aliasing only %.1f dB down, want 80", w, f, got)
			}
		}
	}
}

// The saw keeps its level and character: only the folded-back energy goes.
func TestSawKeepsItsLevel(t *testing.T) {
	x := renderTone(t, "saw", 48)
	var s float64
	for _, v := range x {
		s += v * v
	}
	rms := math.Sqrt(s / float64(len(x)))
	// the old naive saw measured 0.279 here at a voice level of 0.35; voices
	// now play at ToneGain, trimmed to Sonic Pi's (waveTrim) and then back to
	// v0.4.1's level (oldLevel), then to the house loudness (houseLevel)
	want := 0.279 * ToneGain / 0.35 * float64(waveTrim["saw"]*oldLevel["saw"]) * math.Pow(10, houseLevel["saw"]/20)
	if rms < want*0.97 || rms > want*1.03 {
		t.Fatalf("saw C3 rms %.3f, want about %.3f", rms, want)
	}
}

// chiplead and rhodey keep what folds back 65 dB under the note from C3 to
// C7. (chiplead's polyBLEP pulse left it 34 to 44 dB down; rhodey's tine
// modulator, 30 times the note, passed half the sample rate above G5 and
// left it 38 dB down.)
func TestChipleadAndRhodeyDoNotAlias(t *testing.T) {
	for _, w := range []string{"chiplead", "rhodey"} {
		for _, n := range []float64{48.37, 60.37, 72.37, 84.37, 96.37} {
			f := 440 * math.Pow(2, (n-69)/12)
			if got := audiotest.Inharmonic(renderTone(t, w, n), 48000, f, 20000); got < 65 {
				t.Errorf("%s %.0f Hz: aliasing only %.1f dB down, want 65", w, f, got)
			}
		}
	}
}

// blIndex picks the table with the most harmonics that all fit under half
// the sample rate, for any step.
func TestBLIndexFits(t *testing.T) {
	for dt := 1e-5; dt < 0.5; dt *= 1.01 {
		j := blIndex(dt)
		if float64(blHarmonics(j))*dt >= 0.5 && blHarmonics(j) > 1 {
			t.Fatalf("dt %g: table %d keeps %d harmonics, past half the rate", dt, j, blHarmonics(j))
		}
		if j > 0 && float64(blHarmonics(j-1))*dt < 0.5 {
			t.Fatalf("dt %g: table %d, but %d fits too", dt, j, j-1)
		}
	}
}

// fmTone is fm at note n and depth, from start; twice the rate when os.
func fmTone(t *testing.T, n, depth float64, os int) []float64 {
	t.Helper()
	v, err := New("c4", 48000, 0, 48000*3, Params{Wave: "fm", Gain: 1, Note: n, Opt: map[string]float64{"dep": depth}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	switch os {
	case 1:
		v.fmChosen = true // made at the base rate, whatever the note
	case 2:
		v.fmChosen, v.fmDown = true, newHBDown(halfband(stageTaps(0)))
	}
	x := make([]float64, 12000+65536)
	for i := range x {
		l, r := v.Next()
		x[i] = float64(l + r)
	}
	return x[12000:]
}

// fm keeps what folds back 85 dB under its sidebands (which lie on the
// note over divisor) up to depth 10 from C3 to C7, by making the notes
// that need it at twice the rate; made that way, a note is as loud as it
// was.
func TestFMDoesNotAlias(t *testing.T) {
	for _, depth := range []float64{1, 4, 10} {
		for _, n := range []float64{48.37, 60.37, 72.37, 84.37, 96.37} {
			f := 440 * math.Pow(2, (n-69)/12)
			if got := audiotest.Inharmonic(fmTone(t, n, depth, 0), 48000, f/2, 20000); got < 85 {
				t.Errorf("fm depth %v at %.0f Hz: aliasing only %.1f dB down, want 85", depth, f, got)
			}
		}
	}
	one, two := audiotest.RMS(fmTone(t, 72, 1, 1)), audiotest.RMS(fmTone(t, 72, 1, 2))
	if d := 20 * math.Log10(two/one); math.Abs(d) > 0.05 {
		t.Errorf("made at twice the rate, fm is %+.2f dB", d)
	}
}

// The saturating effects keep what folds back under these, on tones up to
// 7.3 kHz at 0.9 (4x oversampled, with ADAA; oversampling alone left
// tanh at krunch 20 only 24 dB under, krush at gain 20 only 7).
func TestSaturatorsDoNotAlias(t *testing.T) {
	for _, c := range []struct {
		name string
		opts map[string]float64
		want float64
	}{
		{"distortion", map[string]float64{"distort": 0.5}, 85},
		{"distortion", map[string]float64{"distort": 0.95}, 55},
		{"tanh", map[string]float64{"krunch": 5}, 55},
		{"tanh", map[string]float64{"krunch": 20}, 48},
		{"krush", map[string]float64{"gain": 5, "cutoff": 130}, 46},
		{"krush", map[string]float64{"gain": 20, "cutoff": 130}, 34},
		{"bitcrusher", map[string]float64{"sample_rate": 48000, "bits": 4}, 32},
		{"bitcrusher", map[string]float64{"sample_rate": 48000, "bits": 8}, 64},
	} {
		for _, f := range []float64{1003.7, 2511.3, 4987.1, 7333.3} {
			in := audiotest.Sine(48000, f, 48000*2)
			for i := range in {
				in[i] *= 0.9
			}
			out := throughFX(c.name, c.opts, in, 0.25)
			if got := audiotest.Inharmonic(out[:65536], 48000, f, 20000); got < c.want {
				t.Errorf("%s %v at %.0f Hz: aliasing %.1f dB down, want %.0f", c.name, c.opts, f, got, c.want)
			}
		}
	}
}
