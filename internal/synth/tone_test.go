package synth

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// level is how loud data is at hz, against its loudest there can be.
func levelAt(data []float32, hz float64) float64 {
	var re, im float64
	for i, v := range data {
		w := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(len(data)))
		s, c := math.Sincos(2 * math.Pi * hz * float64(i) / PlayRate)
		re, im = re+w*float64(v)*c, im+w*float64(v)*s
	}
	return 4 * math.Hypot(re, im) / float64(len(data))
}

func toneNote(t *testing.T, words string, note int) (sfzRegion, []float32) {
	t.Helper()
	z, err := ToneSFZ(words)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range z.regions {
		if note >= r.lokey && note <= r.hikey {
			name, i := split(fmt.Sprintf("%s:%d", z.bank, r.index))
			s := findSample(name, i)
			return r, s.gen().Data
		}
	}
	t.Fatalf("%s has no note %d", words, note)
	return sfzRegion{}, nil
}

func TestTones(t *testing.T) {
	// a sine is one pitch and nothing else; the rest have what their shape has
	for _, c := range []struct {
		wave       string
		two, three float64 // the second and third harmonic, against the first
	}{{"sine", 0, 0}, {"triangle", 0, 1. / 9}, {"square", 0, 1. / 3}, {"saw", 1. / 2, 1. / 3}} {
		r, d := toneNote(t, c.wave, 58)
		turn := d[r.loopA:r.loopB]
		hz := 440 * math.Pow(2, (58-69-r.tune/100)/12)
		long := make([]float32, 0, 48000)
		for len(long) < 48000 {
			long = append(long, turn...) // round and round, as it is held
		}
		one := levelAt(long, hz)
		if one < 0.1 {
			t.Errorf("%s: nothing at %.1f Hz (%.3f)", c.wave, hz, one)
		}
		if g := levelAt(long, 2*hz) / one; math.Abs(g-c.two) > 0.01 {
			t.Errorf("%s: second harmonic %.3f, want %.3f", c.wave, g, c.two)
		}
		if g := levelAt(long, 3*hz) / one; math.Abs(g-c.three) > 0.01 {
			t.Errorf("%s: third harmonic %.3f, want %.3f", c.wave, g, c.three)
		}
		// no seam where it goes round
		step := 0.0
		for i := 1; i < len(turn); i++ {
			step = math.Max(step, math.Abs(float64(turn[i]-turn[i-1])))
		}
		if s := math.Abs(float64(turn[0] - turn[len(turn)-1])); s > step+1e-6 {
			t.Errorf("%s: a jump of %.4f where it goes round, %.4f elsewhere", c.wave, s, step)
		}
	}
	// a bell is bright as it is struck and pure as it dies
	_, d := toneNote(t, "bell attack 1 decay 1000", 68)
	hz := 440 * math.Pow(2, -1./12)
	if a, b := levelAt(d[100:6100], 4.5*hz)/levelAt(d[100:6100], hz), levelAt(d[30000:36000], 4.5*hz)/levelAt(d[30000:36000], hz); a < 0.1 || b > a/20 {
		t.Errorf("the bell's overtone is %.3f of it at first and %.3f later", a, b)
	}
	if len(d) != 48+48000+1 || d[len(d)-1] != 0 {
		t.Errorf("the bell is %d frames, ending at %v", len(d), d[len(d)-1])
	}
	for bad, want := range map[string]string{"": "plays tone", "organ": "no \"organ\"", "sine attack": "no number", "sine attack x": "not a number", "sine wide 3": "not one of its settings", "sine decay NaN": "not a number"} {
		if _, err := ParseTone(bad); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestTheFilter(t *testing.T) {
	through := func(o map[string]float64, hz float64) float64 {
		f := NewFX("filter", PlayRate, o)
		in, out := make([]float32, 2*24000), make([]float32, 2*24000)
		for i := range 24000 {
			v := float32(0.5 * math.Sin(2*math.Pi*hz*float64(i)/PlayRate))
			in[2*i], in[2*i+1] = v, v
		}
		f.Process(out, in)
		var a, b float64
		for i := 24000; i < 48000; i++ {
			a, b = a+float64(in[i])*float64(in[i]), b+float64(out[i])*float64(out[i])
		}
		return 10 * math.Log10(b/a)
	}
	for _, c := range []struct {
		o        map[string]float64
		hz, want float64
	}{
		{nil, 1000, 0},
		{map[string]float64{"high_cut": 1000}, 100, 0},
		{map[string]float64{"high_cut": 1000}, 1000, -3},
		{map[string]float64{"high_cut": 1000}, 4000, -48.6},
		{map[string]float64{"low_cut": 1000}, 8000, 0},
		{map[string]float64{"low_cut": 1000}, 250, -48.2},
		{map[string]float64{"high_cut": 1000, "res": 0.6}, 1000, 11.3},
	} {
		if g := through(c.o, c.hz); math.Abs(g-c.want) > 1 {
			t.Errorf("%v at %g Hz: %.1f dB, want %.1f", c.o, c.hz, g, c.want)
		}
	}
}

// Reading the samples folder again leaves the instruments made here, and
// those read from files, with their sounds.
func TestReadingSamplesAgainKeepsTheInstruments(t *testing.T) {
	z, err := ToneSFZ("sine")
	if err != nil {
		t.Fatal(err)
	}
	v, _, err := VoiceSFZ("ah")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadSamples(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	for _, b := range []string{z.bank, v.bank} {
		if findSample(b, 0) == nil {
			t.Errorf("%s has lost its sounds", b)
		}
	}
}
