package ui

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/min-kit/term"
	"github.com/susynth/susynth-glicol/internal/plughost"
	"github.com/susynth/susynth-glicol/internal/plugin"
)

func TestQuantity(t *testing.T) {
	for _, c := range []struct {
		in   string
		v    float64
		unit string
	}{
		{"12.5 ms", 0.0125, "s"}, {"1.20 s", 1.2, "s"}, {"2.1 kHz", 2100, "hz"}, {"440Hz", 440, "hz"},
		{"-6.0 dB", -6, "db"}, {"4.0:1", 4, "ratio"}, {"35 %", 0.35, "frac"}, {"0.7", 0.7, ""},
		{"12 semitones", 12, ""}, // not seconds
	} {
		v, u, ok := quantity(c.in)
		if !ok || u != c.unit || math.Abs(v-c.v) > 1e-9 {
			t.Errorf("%q: %v %q %v, want %v %q", c.in, v, u, ok, c.v, c.unit)
		}
	}
	if _, _, ok := quantity("-inf dB"); ok {
		t.Error("-inf dB is no number to draw")
	}
}

// synthy is a synth whose controls say their values in units.
func synthy(t *testing.T) (*App, *fakePlugs) {
	a, f := plugApp(t)
	ps := params("Amp Attack", "Amp Decay", "Amp Sustain", "Amp Release", "Cutoff", "Resonance", "Glide", "Volume")
	ps[4].Min, ps[4].Max = 20, 20000
	f.params = map[string][]plugin.Param{"Synthy": ps}
	f.feats = []string{"instrument", "synthesizer"}
	f.now = map[uint32]float64{1: 0.01, 2: 0.3, 3: 0.5, 4: 1, 5: 1000, 6: 0.2}
	f.text = func(id uint32, v float64) (string, bool) {
		switch id {
		case 1, 2, 4:
			return fmt.Sprintf("%g s", v), true
		case 3:
			return fmt.Sprintf("%g %%", v*100), true
		case 5:
			return fmt.Sprintf("%g Hz", v), true
		}
		return "", false
	}
	return a, f
}

// A synth's face is its envelope and filter, drawn from the values its
// controls show, and its Play strip as knobs; v hides it.
func TestPluginFace(t *testing.T) {
	was := term.TestProfile().ASCIIOnly
	term.TestProfile().ASCIIOnly = false // braille needs a terminal with Unicode
	t.Cleanup(func() { term.TestProfile().ASCIIOnly = was })
	a, _ := synthy(t)
	a.openPlug(nil, "Synthy")
	text := strings.Join(a.drawText(140, 40), "\n")
	for _, want := range []string{"env · A10ms D300ms S50% R1s", "low-pass · 1k", " Attack "} {
		if !strings.Contains(text, want) {
			t.Errorf("the face should show %q\n%s", want, text)
		}
	}
	if !strings.ContainsAny(text, "⣀⣤⣶⣿⡇⢸") {
		t.Errorf("the face should be drawn in braille\n%s", text)
	}
	a.plugKey(rk('v'))
	if text := strings.Join(a.drawText(140, 40), "\n"); strings.Contains(text, "env ·") {
		t.Errorf("v should hide the face\n%s", text)
	}
	if text := strings.Join(a.drawText(140, 16), "\n"); strings.Contains(text, "env ·") {
		t.Error("a short panel has no room for a face")
	}
	a.plugKey(rk('v'))
	term.TestProfile().ASCIIOnly = true
	if text := strings.Join(a.drawText(140, 40), "\n"); strings.Contains(text, "env ·") {
		t.Error("a terminal without Unicode has no braille to draw a face in")
	}
}

// A compressor's curve bends at its threshold by its ratio.
func TestCompressorSketch(t *testing.T) {
	ps := params("Threshold", "Ratio")
	m := &plugModel{kind: "dynamics", params: ps}
	c := faceCtx{m: m, val: func(int) float64 { return 0 },
		text: func(i int, _ float64) (string, bool) { return []string{"-20 dB", "4:1"}[i], true }}
	s, ok := c.dynamics()
	if !ok || len(s.pts) != 61 {
		t.Fatal("no transfer curve")
	}
	if top := s.pts[60][1]; math.Abs(top-45.0/60) > 1e-9 { // 0 dB in: -20 + 20/4 = -15 out
		t.Errorf("0 dB in should come out at -15 dB: %v", top*60-60)
	}
	if mid := s.pts[30][1]; math.Abs(mid-0.5) > 1e-9 { // under the threshold it passes
		t.Errorf("-30 dB in should pass: %v", mid*60-60)
	}
}

// A control a // set line sets is marked, and keeping a turn of it
// rewrites the line, so the code says what is heard.
func TestControlsFollowTheCode(t *testing.T) {
	a, f := synthy(t)
	a.ed.SetText("// lead plays Synthy\n// set \"Synthy\" \"Resonance\" 0.2\nlead: seq 60")
	a.openPlug(nil, "Synthy")
	text := strings.Join(a.drawText(140, 40), "\n")
	if !strings.Contains(text, "Resonance //") {
		t.Errorf("a control the code sets should say so\n%s", text)
	}
	onControl(t, a, "Resonance")
	a.plugKey(rk('+'))
	if strings.Contains(a.ed.Text(), "0.22") || lastSet(f) != "Synthy Resonance=0.22" {
		t.Errorf("a turn is heard at once and written when kept: %v\n%s", f.sets, a.ed.Text())
	}
	a.plugKey(rk('k'))
	if !strings.Contains(a.ed.Text(), `// set "Synthy" "Resonance" 0.22`) || a.unkeptOf("Synthy") != 0 {
		t.Errorf("k should rewrite its line in the set: %q\n%s", a.status, a.ed.Text())
	}
	onControl(t, a, "Glide")
	a.plugKey(rk('+'))
	a.plugKey(rk('k')) // the set has no file: no sound file to keep it in
	if strings.Contains(a.ed.Text(), "Glide") || !strings.Contains(a.status, "save the set first") {
		t.Errorf("a control with no line is not written into the code: %q\n%s", a.status, a.ed.Text())
	}
}

// sketchOf is a face over controls whose values are said in words.
func sketchOf(kind string, names []string, words ...string) faceCtx {
	m := &plugModel{kind: kind, params: params(names...)}
	return faceCtx{m: m, bpm: 120, val: func(int) float64 { return 1 },
		text: func(i int, _ float64) (string, bool) { return words[i], words[i] != "" }}
}

// A gate, an expander and a limiter each have their own transfer curve.
func TestGateExpanderLimiterSketches(t *testing.T) {
	out := func(s sketch, in float64) float64 { return s.pts[int((in+60)*2)][1]*60 - 60 }
	g, ok := sketchOf("gate", []string{"Threshold", "Range"}, "-20 dB", "-30 dB").gate()
	if !ok || math.Abs(out(g, -10)+10) > 1e-9 || math.Abs(out(g, -25)+55) > 1e-9 {
		t.Errorf("a gate passes over its threshold and turns down under it: %v %v", out(g, -10), out(g, -25))
	}
	e, ok := sketchOf("expander", []string{"Threshold", "Ratio"}, "-20 dB", "2:1").expander()
	if !ok || math.Abs(out(e, -10)+10) > 1e-9 || math.Abs(out(e, -30)+40) > 1e-9 {
		t.Errorf("an expander doubles the fall under its threshold: %v %v", out(e, -10), out(e, -30))
	}
	l, ok := sketchOf("limiter", []string{"Threshold", "Output Ceiling"}, "-12 dB", "-1 dB").limiter()
	if !ok || math.Abs(out(l, 0)+1) > 1e-9 || math.Abs(out(l, -20)+9) > 1e-9 {
		t.Errorf("a limiter stops at its ceiling: %v %v", out(l, 0), out(l, -20))
	}
	for _, s := range []sketch{g, e, l} {
		if len(s.handles) == 0 {
			t.Errorf("%s has nothing to take hold of", s.title)
		}
	}
}

// An oscillator's waveform is drawn from the name its control gives it.
func TestWaveSketch(t *testing.T) {
	s, ok := sketchOf("synth", []string{"LFO Wave", "Osc Waveform", "Pulse Width"}, "Sine", "Square", "").wave()
	if !ok || s.title != "wave · square · 95% up" || s.handles[0].cx != 1 || s.handles[0].cy != 2 {
		t.Errorf("the oscillator's wave, not the LFO's: %q %+v", s.title, s.handles)
	}
	if _, ok := sketchOf("synth", []string{"Wave"}, "Wavetable 7").wave(); ok {
		t.Error("a wave with no name it knows is not drawn")
	}
}

// An EQ's shelves and cuts are told from a band's type or its name.
func TestShelvesAndCuts(t *testing.T) {
	c := sketchOf("EQ", []string{"Frequency 1", "Gain 1", "Filter type 1", "Frequency L", "Boost/Cut L", "Low Cut"},
		"1000 Hz", "6 dB", "Hi-shelf", "100 Hz", "-6 dB", "40 Hz")
	s, ok := c.eq()
	if !ok || s.title != "EQ · 3 bands · ±18dB" || len(s.handles) != 3 {
		t.Fatalf("three bands: %q %+v", s.title, s.handles)
	}
	db := func(k int) float64 { return s.pts[k][1]*36 - 18 }
	if db(60) < 5.5 || db(10) > -4 || db(0) > -12 { // 20 kHz on the high shelf; 63 Hz on the low one; 20 Hz cut as well
		t.Errorf("shelves and a cut: %v %v %v", db(60), db(10), db(0))
	}
	if h := s.handles[2]; h.name != "low cut" || h.cx != 5 || h.cy != -1 {
		t.Errorf("a cut's handle moves its frequency: %+v", h)
	}
}

// A delay that follows the tempo says the note it keeps and how long that
// is, and its handle moves the note.
func TestSyncedDelaySketch(t *testing.T) {
	c := sketchOf("delay", []string{"Time", "Feedback", "Sync", "Division"}, "300 ms", "50 %", "", "1/8")
	c.m.params[2].Max = 1
	s, ok := c.delay()
	if !ok || s.title != "echoes · 1/8 · 250ms at 120 bpm · feedback 50%" || s.handles[0].cx != 3 {
		t.Errorf("in time: %q %+v", s.title, s.handles)
	}
	c.val = func(i int) float64 { return 0 } // the switch off
	if s, _ := c.delay(); s.title != "echoes · every 300ms · feedback 50%" || s.handles[0].cx != 0 {
		t.Errorf("free: %q %+v", s.title, s.handles)
	}
}

// The face shows the sound as it plays: an effect's level in and out, a
// compressor's gain reduction, and an instrument's held keys lit.
func TestLiveDisplays(t *testing.T) {
	was := term.TestProfile().ASCIIOnly
	term.TestProfile().ASCIIOnly = false
	t.Cleanup(func() { term.TestProfile().ASCIIOnly = was })
	a, f := synthy(t)
	f.live = &plughost.Live{Out: 0.5, Keys: []int{60, 64}}
	a.openPlug(nil, "Synthy")
	rows := a.drawText(140, 40)
	text := strings.Join(rows, "\n")
	if !strings.Contains(text, "out env ·") || strings.Contains(text, "in  out") || strings.Count(text, "█") < 2 {
		t.Errorf("an instrument shows its level out and its held keys\n%s", text)
	}
	if !strings.Contains(text, "env · A10ms") {
		t.Errorf("the curves stay beside the meters\n%s", text)
	}
	f.live.Keys = nil
	if text := strings.Join(a.drawText(140, 40), "\n"); strings.Contains(text, "█") && !strings.Contains(text, "▇") {
		t.Errorf("no key is lit when none is held\n%s", text)
	}
	if text := strings.Join(a.drawText(140, 16), "\n"); strings.Contains(text, "▇▃▇") {
		t.Error("a short panel has no face, so no keys")
	}

	// a compressor turning the sound down 12 dB
	m := &plugModel{kind: "dynamics", params: params("Threshold", "Makeup")}
	l := plughost.Live{Effect: true, In: 1, Out: 0.5}
	if metersW(l, m.kind) != 10 || metersW(l, "reverb") != 7 || metersW(plughost.Live{}, "synth") != 4 {
		t.Error("in, out and gr for dynamics; in and out for other effects; out for an instrument")
	}
	now := time.Unix(100, 0)
	a.ps.meters = liveMeters{}
	got := a.meters("Comp", l, 6, now) // 6 dB quieter out, and 6 dB of makeup: 12 dB down
	if math.Abs(got.gr-12.02) > 0.05 || got.in != 0 {
		t.Errorf("gain reduction is level in less level out, the makeup taken off: %+v", got)
	}
	l.In, l.Out = 0, 0
	if got := a.meters("Comp", l, 6, now.Add(100*time.Millisecond)); got.in > -3 || got.in < -4 || got.gr > 9 {
		t.Errorf("a meter falls back, not all at once: %+v", got)
	}
}

// Surge XT and Dexed have panels tuned by hand: Surge XT's strip is scene
// A's sound, not its unnamed macros, with both envelopes drawn; Dexed's
// operators are bars and its first operator's envelope has four points.
func TestSurgeAndDexedPanels(t *testing.T) {
	surge := params("M1: -", "A Filter 1 Cutoff", "A Filter 1 Resonance", "A Amp EG Attack", "A Amp EG Decay", "A Amp EG Sustain", "A Amp EG Release",
		"A Filter EG Attack", "A Filter EG Decay", "A Filter EG Sustain", "A Filter EG Release", "A Osc 1 Type", "A Volume")
	m := buildModel("Surge XT", true, surge, plugin.Desc{Pages: []plugin.Page{{Name: "Macros", Params: []uint32{1}}}}, noFav, plugOverride{})
	if m.tune == nil || m.pages[0].name != "Play" || m.params[m.pages[0].ctls[0]].Name != "A Filter 1 Cutoff" || len(m.pages) != 2 {
		t.Fatalf("Surge XT's strip: %+v", m.pages)
	}
	c := faceCtx{m: m, val: func(int) float64 { return 0.5 }, text: func(int, float64) (string, bool) { return "", false }}
	var titles []string
	for _, s := range c.sketches() {
		titles = append(titles, strings.SplitN(s.title, " · ", 2)[0])
	}
	if got := strings.Join(titles, ","); got != "amp,low-pass,filter env" {
		t.Errorf("Surge XT's curves: %s", got)
	}

	var names []string
	for op := 1; op <= 6; op++ {
		for k := 1; k <= 4; k++ {
			names = append(names, fmt.Sprintf("OP%d Eg Rate%d", op, k), fmt.Sprintf("OP%d Eg Level%d", op, k))
		}
		names = append(names, fmt.Sprintf("Op%d switch", op), fmt.Sprintf("OP%d Output Level", op))
	}
	names = append(names, "Algorithm", "Cutoff", "Resonance")
	d := buildModel("Dexed", true, params(names...), plugin.Desc{}, noFav, plugOverride{})
	vals := map[string]float64{"OP1 Eg Rate1": 1, "OP1 Eg Level1": 1, "OP2 Output Level": 0.8, "Op2 switch": 1, "Op3 switch": 0, "OP3 Output Level": 0.9}
	c = faceCtx{m: d, val: func(i int) float64 { return vals[d.params[i].Name] }, text: func(int, float64) (string, bool) { return "", false }}
	sk := c.sketches()
	if len(sk) != 3 || sk[0].title != "operators 1–6 · 1 on" || len(sk[0].handles) != 6 || sk[0].pts[1][1] != 0.8 || sk[0].pts[2][1] != 0 {
		t.Fatalf("Dexed's operators: %+v", sk)
	}
	if env := sk[1]; len(env.handles) != 4 || !env.handles[0].invX || env.handles[0].y != 1 || env.handles[0].x >= env.handles[1].x {
		t.Errorf("Dexed's envelope: %+v", sk[1].handles)
	}
}
