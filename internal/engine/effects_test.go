package engine

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/fx"
)

// half is an effect a test brings: it halves what goes through it.
type half struct{ set map[string]float64 }

func (h *half) Set(o map[string]float64) { h.set = o }
func (h *half) KillDelay() float64       { return 0 }
func (h *half) Process(out, in []float32) {
	for i, x := range in {
		out[i] = x / 2
	}
}

type halves struct{}

func (halves) New(name string, sr float64, o map[string]float64) fx.Unit {
	if name != "half" {
		return nil
	}
	h := &half{}
	h.Set(o)
	return h
}
func (halves) Names() []string                       { return []string{"half"} }
func (halves) DefaultMix(string) float64             { return 1 }
func (halves) FromHz(_ string, o map[string]float64) { delete(o, "cutoff") }

// The engine takes its effects from a source and names none itself: with
// another source, an effect of that source's runs, and one of the
// compiled-in ones is not there.
func TestTheEngineTakesItsEffectsFromASource(t *testing.T) {
	old := UseEffects(halves{})
	t.Cleanup(func() { UseEffects(old) })
	e := New()
	st := e.builtinFX(nil, "half", map[string]float64{"cutoff": 800, "depth": 3}, false)
	h, ok := st.proc.(*half)
	if !ok || st.mix != 1 {
		t.Fatalf("made: %+v", st)
	}
	if _, has := h.set["cutoff"]; has || h.set["depth"] != 3 {
		t.Errorf("its options: %v", h.set)
	}
	buf := []float32{0.8, -0.4, 0.2, 0}
	runBuiltin(st, buf, nil)
	for i, want := range []float32{0.4, -0.2, 0.1, 0} {
		if d := buf[i] - want; d > 1e-6 || d < -1e-6 {
			t.Errorf("sample %d is %v, want %v", i, buf[i], want)
		}
	}
	if st := e.builtinFX(nil, "reverb", nil, false); st.proc != nil {
		t.Error("an effect the source has not was made")
	}
	// sources joined: each effect is its own source's, and the program's
	// routing is there beside what another source brings
	UseEffects(fx.Join(synth.Routing{}, halves{}))
	if st := e.builtinFX(nil, "half", nil, false); st.proc == nil {
		t.Error("joined, the second source's effect is not made")
	}
	if st := e.builtinFX(nil, "record", nil, false); st.proc == nil {
		t.Error("joined, the program's routing is not there")
	}
	if got := strings.Join(effects.Names(), " "); got != "half record scope_out sound_out sound_out_stereo" {
		t.Errorf("joined names: %s", got)
	}
	// no source: no effects, and a sound goes through as it is
	UseEffects(nil)
	st = e.builtinFX(nil, "half", nil, false)
	buf = []float32{0.8, -0.4}
	runBuiltin(st, buf, nil)
	if st.proc != nil || buf[0] != 0.8 {
		t.Errorf("with no source: %+v %v", st, buf)
	}
}

// One file of the engine says where its effects come from, and no other
// asks the compiled-in ones for an effect.
func TestOnlyOnePlaceNamesTheEffects(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	asks := regexp.MustCompile(`synth\.(NewFX|FXUnits|FXFromHz|FXDefaultMix|Effects|Routing|FX\b|Keyed)`)
	for _, f := range files {
		if f == "effects.go" || strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if m := asks.Find(b); m != nil {
			t.Errorf("%s asks for %s: the engine's effects come from effects (effects.go)", f, m)
		}
	}
}

// The effects of a chain that is gone are let go, whatever it was called;
// those of a chain that still has some go on as they are.
func TestAChainThatIsGoneLetsItsEffectsGo(t *testing.T) {
	old := UseEffects(halves{})
	t.Cleanup(func() { UseEffects(old) })
	e := New()
	through := ChainPlug{FX: []ChainFX{{FX: "half"}}}
	play := func(names ...string) {
		m := map[string]ChainPlug{}
		for _, n := range names {
			m[n] = through
		}
		e.SetChainPlugs(m)
		for _, n := range names {
			e.runChainFX(n, through, make([]float32, 8), nil)
		}
	}
	play("keys", "extra1")
	keys := e.chainFX["keys"][0]
	for _, n := range []string{"extra2", "extra3", "extra4"} {
		play("keys", n)
	}
	if len(e.chainFX) != 2 {
		t.Errorf("two chains have effects, and those of %d are kept", len(e.chainFX))
	}
	if e.chainFX["keys"][0] != keys {
		t.Error("the effect of the chain that stayed was made again")
	}
	if e.SetChainPlugs(nil); len(e.chainFX) != 0 {
		t.Errorf("no chain has effects, and those of %d are kept", len(e.chainFX))
	}
}
