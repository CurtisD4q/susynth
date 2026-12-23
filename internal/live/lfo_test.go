package live

import (
	"math"
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/plugin"
	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// lfoHost is a plug-in host with one control, Cutoff, from 0 to 100, that
// writes down what each plug-in's Cutoff is set to.
type lfoHost struct {
	*wantHost
	cut map[string][]float64
}

func (h *lfoHost) Params(string) []plugin.Param {
	return []plugin.Param{{ID: 7, Name: "Filter Cutoff", Min: 0, Max: 100, Default: 20}}
}

func (h *lfoHost) Set(name, param string, v float64, _ int) {
	if plugin.ParamKey(param) == "filtercutoff" {
		h.cut[name] = append(h.cut[name], v)
	}
}

func renderLFO(t *testing.T, code string, secs float64) (*lfoHost, []Note) {
	t.Helper()
	host := &lfoHost{wantHost: &wantHost{}, cut: map[string][]float64{}}
	eng := engine.New()
	eng.SetPlugins(host)
	notes, err := Render(eng, testCache, code, secs, func([]float32) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	return host, notes
}

func span(vs []float64) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, v := range vs {
		lo, hi = min(lo, v), max(hi, v)
	}
	return lo, hi
}

// An lfo line swings its control about the value a set line gives it, over
// the part of the control's range its depth says, one cycle in its beats;
// a group line's copies move with it; with no lfo line the control is set
// once and left.
func TestLFOMovesAControl(t *testing.T) {
	base := "// bpm 120\n// a b plays Odin2\n// set \"Odin2\" \"Filter Cutoff\" 50\n" +
		"a: seq 60 _ 64 _ >> sawsynth 0.01 0.1 >> mul 0.3\nb: seq 67 _ _ _ >> sawsynth 0.01 0.1 >> mul 0.3\n"
	plain, _ := renderLFO(t, base, 4)
	if got := plain.cut["Odin2"]; len(got) != 1 || got[0] != 50 {
		t.Fatalf("without an lfo the control is set %v", got)
	}
	host, notes := renderLFO(t, base+"// lfo \"Odin2\" \"filter cutoff\" sine 4 beats depth 0.6\n", 4)
	for _, n := range notes {
		if n.Warn {
			t.Errorf("said: %s", n.Text)
		}
	}
	for _, name := range []string{"Odin2", "Odin2#2"} {
		got := host.cut[name]
		if len(got) < 100 {
			t.Fatalf("%s's control was set %d times in 4 seconds", name, len(got))
		}
		// 0.6 of a range of 100, about 50: from 20 to 80, twice in 4 seconds
		if lo, hi := span(got[1:]); math.Abs(lo-20) > 0.5 || math.Abs(hi-80) > 0.5 {
			t.Errorf("%s swings from %.2f to %.2f, not 20 to 80", name, lo, hi)
		}
		downs := 0
		for i := 2; i < len(got); i++ {
			if got[i-1] > 50 && got[i] <= 50 {
				downs++
			}
		}
		if downs != 2 { // a cycle is 4 beats, 2 seconds: half-way through each it comes down through the middle
			t.Errorf("%s came down through its middle %d times in two cycles", name, downs)
		}
	}
}

// A section with a tempo of its own has the lfo keep its beats: at half
// the tempo a cycle takes twice as long.
func TestLFOFollowsASectionsTempo(t *testing.T) {
	code := "// bpm 120\n// section one 1 bars: a\n// section two 1 bars: a\n// two tempo 60\n// a plays Odin2\n" +
		"// set \"Odin2\" \"Filter Cutoff\" 50\n// lfo \"Odin2\" \"Filter Cutoff\" square 2 beats depth 1\n" +
		"a: seq 60 _ 64 _ >> sawsynth 0.01 0.1 >> mul 0.3\n"
	host, _ := renderLFO(t, code, 6)
	// a square is set only when it flips: 100, 0, 100, 0 in each bar
	got := host.cut["Odin2"]
	if len(got) < 9 {
		t.Fatalf("the square flipped %v", got)
	}
	for i, v := range got[1:9] {
		if want := float64(100 * ((i + 1) % 2)); v != want {
			t.Fatalf("flip %d is %g: %v", i, v, got)
		}
	}
}

// An lfo on a control its plug-in does not have is said, with the name
// near it, and moves nothing.
func TestLFOOnAControlThePluginLacks(t *testing.T) {
	code := "// bpm 120\n// a plays Odin2\n// lfo \"Odin2\" \"Cutoff\" saw 1 beats depth 0.5\n// lfo \"Odin2\" \"Drive\" saw 1 beats depth 0.5\n" +
		"a: seq 60 _ 64 _ >> sawsynth 0.01 0.1 >> mul 0.3\n"
	host, notes := renderLFO(t, code, 1)
	var said []string
	for _, n := range notes {
		if n.Warn && strings.HasPrefix(n.Text, "lfo:") {
			said = append(said, n.Text)
			if n.Line != 3 && n.Line != 4 {
				t.Errorf("line %d: %s", n.Line, n.Text)
			}
		}
	}
	if len(said) != 2 || !strings.Contains(said[0], `did you mean "Filter Cutoff"?`) || !strings.Contains(said[1], `no control named "Drive"`) {
		t.Errorf("said %q", said)
	}
	if len(host.cut) != 0 {
		t.Errorf("a control was moved: %v", host.cut)
	}
}

// Every shape stays within -1 and 1, and random holds one height through
// a cycle and is the same each time.
func TestLFOShapes(t *testing.T) {
	for _, shape := range songmodel.LFOShapes {
		l := &lfo{LFO: songmodel.LFO{Shape: shape, Beats: 2}, seed: 99}
		lo, hi := math.Inf(1), math.Inf(-1)
		for b := -4.0; b < 64; b += 0.01 {
			w := lfoWave(l, b)
			lo, hi = min(lo, w), max(hi, w)
		}
		if lo < -1 || hi > 1 || hi-lo < 1.5 {
			t.Errorf("%s runs from %g to %g", shape, lo, hi)
		}
	}
	r := &lfo{LFO: songmodel.LFO{Shape: "random", Beats: 2}, seed: 99}
	if lfoWave(r, 2.1) != lfoWave(r, 3.9) || lfoWave(r, 2.1) == lfoWave(r, 4.1) {
		t.Error("random does not hold a height for a cycle and take another for the next")
	}
}

// An lfo line taken out of the code leaves its control where it swung
// about, and the engine with nothing to ask each block.
func TestLFOLineTakenOut(t *testing.T) {
	host := &lfoHost{wantHost: &wantHost{}, cut: map[string][]float64{}}
	eng := engine.New()
	eng.SetPlugins(host)
	s := New(eng, testCache)
	defer s.Close()
	code := "// a plays Odin2\n// set \"Odin2\" \"Filter Cutoff\" 50\na: seq 60 >> sawsynth 0.01 0.1\n"
	s.setLFOs(code+"// lfo \"Odin2\" \"Filter Cutoff\" saw 4 beats depth 1\n", host)
	s.modulate(1) // a quarter of the way up a saw from 0 to 100
	s.setLFOs(code, host)
	s.modulate(2)
	if got := host.cut["Odin2"]; len(got) != 2 || got[0] != 25 || got[1] != 50 {
		t.Errorf("the control was set %v, not 25 and then back to 50", got)
	}
	if s.lfos.Load() != nil {
		t.Error("the lfo is still kept")
	}
}
