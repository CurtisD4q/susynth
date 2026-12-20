package ui

import (
	"math"
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/plugin"
)

// A pitch shifter's face is its shift, a panner's the sound going from
// side to side.
func TestPitchAndPanFaces(t *testing.T) {
	ps := params("blur", "window", "ratio", "xfade")
	ps[2].Min, ps[2].Max = 0.25, 4
	m := buildModel("MaPitchshift", false, ps, plugin.Desc{}, noFav, plugOverride{})
	c := faceCtx{m: m, val: func(i int) float64 { return []float64{0, 100, 2, 1}[i] }, text: func(int, float64) (string, bool) { return "", false }}
	sk := c.sketches()
	if m.kind != "pitch shifter" || len(sk) != 1 || !strings.HasPrefix(sk[0].title, "pitch · +12.0 semitones · ×2") || sk[0].handles[0].y != 0.75 {
		t.Errorf("%s: %+v", m.kind, sk)
	}
	pp := params("Frequency", "Width")
	m = buildModel("Ping Pong Pan", false, pp, plugin.Desc{}, noFav, plugOverride{})
	c = faceCtx{m: m, val: func(i int) float64 { return 0.75 }, text: func(int, float64) (string, bool) { return "", false }}
	if sk = c.sketches(); m.kind != "stereo" || len(sk) != 1 || !strings.Contains(sk[0].title, "width 75%") {
		t.Errorf("%s: %+v", m.kind, sk)
	}
	if k := buildModel("Expander Mono", false, params("Threshold", "Ratio"), plugin.Desc{}, noFav, plugOverride{}).kind; k == "stereo" {
		t.Error("an expander is no panner")
	}
}

// A handle goes where the pointer is when its place follows its control.
func TestSolveAndSpectrum(t *testing.T) {
	f, ok := solve(func(f float64) float64 { return f * f }, 0.25) // a curved scale
	if !ok || math.Abs(f-0.5) > 0.01 {
		t.Errorf("solve: %v %v", f, ok)
	}
	if _, ok := solve(func(float64) float64 { return 0.3 }, 0.9); ok {
		t.Error("a handle that does not move with its control cannot follow the pointer")
	}
	// a 3 kHz sine is a peak at 3 kHz
	a, fp := plugApp(t)
	fp.wave = make([]float32, 1024)
	for i := range fp.wave {
		fp.wave[i] = float32(0.5 * math.Sin(2*math.Pi*3000*float64(i)/48000))
	}
	sp := a.spectrumOf("Dexed", 60)
	top := 0
	for x, h := range sp {
		if h > sp[top] {
			top = x
		}
	}
	if hz := xHz((float64(top) + 0.5) / 60); len(sp) != 60 || hz < 2500 || hz > 3600 || sp[top] < 0.8 || sp[5] > 0.5 {
		t.Errorf("the peak is at %.0f Hz (%v): %v", hz, sp[top], sp)
	}
	fp.wave = make([]float32, 1024)
	if a.spectrumOf("Dexed", 60) != nil {
		t.Error("silence has no spectrum")
	}
}

func TestKnobNames(t *testing.T) {
	for name, want := range map[string]string{
		"Cutoff": "Cutoff", "A Filter 1 Cutoff": "Cutoff", "A Amp EG Decay": "Decay", "Frequency 0": "Freque 0", "Filter type 0": "type 0",
		"Input gain": "In gain", "Output gain": "Out gain", "Attack time": "Att time", "Release time": "Rel time", "Attack threshold": "Att thre", "Dry Level": "Dry Leve", "A Filter 1 Resonance": "Resonanc",
		"Lfo Pm Depth": "Pm Depth", "A Volume": "A Volume",
	} {
		if got := knobName(name, 8); got != want {
			t.Errorf("%q is %q, want %q", name, got, want)
		}
	}
}
