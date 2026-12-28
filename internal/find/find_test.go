package find

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/internal/testsamples"
)

// made is a sound at 48000: a tone or hiss, over attack and decay seconds.
func made(hz, attack, decay float64) []float32 {
	r := rand.New(rand.NewPCG(1, 2))
	x := make([]float32, int(48000*(attack+decay*2)))
	for i := range x {
		t := float64(i) / 48000
		v := r.Float64()*2 - 1
		if hz > 0 {
			v = math.Sin(2*math.Pi*hz*t) + .3*math.Sin(4*math.Pi*hz*t)
		}
		x[i] = float32(.5 * v * min(1, t/max(attack, 1e-4)) * math.Pow(10, -max(0, t-attack)/decay))
	}
	return x
}

func TestMeasures(t *testing.T) {
	for _, c := range []struct {
		hz, attack, decay float64
		note              string
	}{{440, .002, 1, "A4"}, {55, .002, .5, "A1"}, {65.4, .3, 2, "C2"}, {1975.5, .001, .3, "B6"}, {0, .002, .1, ""}, {0, .4, 1, ""}} {
		f, ok := Measure(made(c.hz, c.attack, c.decay), 48000)
		if !ok || f.Note != c.note {
			t.Errorf("%v: %+v", c, f)
		}
		if f.Decay < c.decay*.8 || f.Decay > c.decay*1.3 {
			t.Errorf("%v: 20 dB down after %g s", c, f.Decay)
		}
		if c.attack > .1 != (f.Attack > 100) {
			t.Errorf("%v: begins over %g ms", c, f.Attack)
		}
		if c.hz == 0 != (f.Noise > .4) || c.hz > 0 && f.Noise > .1 {
			t.Errorf("%v: noise %g", c, f.Noise)
		}
	}
	for _, x := range [][]float32{nil, make([]float32, 9000), {float32(math.NaN()), 1}, made(440, .001, .001)[:3]} {
		Measure(x, 48000) // and does not fall over
	}
	// a sound that is over before its hit is (a rim shot, a maraca) has no
	// note, and is measured all the same
	for _, long := range []float64{.0005, .002, .005, .01, .02, .03} {
		x := append(made(0, .0005, long), make([]float32, 9000)...)
		if f, ok := Measure(x, 48000); !ok || f.Length <= 0 || long <= .005 && f.Note != "" {
			t.Errorf("a hit of %g s: %+v, %v", long, f, ok)
		}
	}
	if _, ok := Measure(make([]float32, 9000), 48000); ok {
		t.Error("silence is a sound")
	}
}

// On the tests' own samples, each made to be what it is called.
func TestFinds(t *testing.T) {
	var out []Sound
	{
		for _, r := range synth.Recordings() {
			if !r.Own {
				continue
			}
			f, ok := Measure(r.Read())
			if !ok {
				t.Errorf("%s was not measured", r.Name)
				continue
			}
			out = append(out, Sound{Name: r.Name, Facts: &f})
		}
	}
	all := func() []Sound { return slices.Clone(out) }
	for words, want := range map[string]string{
		"deep sub":           testsamples.Sub,
		"kick, short":        testsamples.Kick,
		"clap":               testsamples.Clap,
		"open bright hat":    testsamples.OpenHat,
		"dark pad":           testsamples.Pad,
		"glassy bell":        testsamples.Bell,
		"short bright noise": testsamples.Hat,
	} {
		best, unknown := For(words, all(), 5)
		if len(best) == 0 || best[0].Name != want {
			t.Errorf("%s: %s is not the first of %v (%v)", words, want, best, unknown)
		}
	}
	if best, unknown := For("spooky and lonely", all(), 5); len(best) > 0 || !slices.Equal(unknown, []string{"spooky", "lonely"}) {
		t.Errorf("made something up: %v %v", best, unknown)
	}
	for _, s := range all() {
		if s.Name == testsamples.Hat {
			if near := Like(*s.Facts, s.Name, all(), 4); len(near) == 0 || near[0].Name != testsamples.Tick {
				t.Errorf("like the hat: %v", near)
			}
		}
	}
}
