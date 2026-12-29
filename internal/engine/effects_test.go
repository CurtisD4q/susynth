package engine

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/fx"
)

// half is an effect a test brings: it halves what goes through it.
type half struct {
	set   map[string]float64
	freed int // how often it was given back
}

func (h *half) Set(o map[string]float64) { h.set = o }
func (h *half) KillDelay() float64       { return 0 }
func (h *half) Free()                    { h.freed++ }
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

// playThrough has the chains named go through an effect, and no others,
// and plays a moment of each.
func playThrough(e *Engine, names ...string) {
	through := ChainPlug{FX: []ChainFX{{FX: "half"}}}
	m := map[string]ChainPlug{}
	for _, n := range names {
		m[n] = through
	}
	e.SetChainPlugs(m)
	for _, n := range names {
		e.runChainFX(n, through, make([]float32, 8), nil)
	}
}

// extras are n chains' names, in order.
func extras(n int) []string {
	var out []string
	for i := range n {
		out = append(out, fmt.Sprintf("extra%02d", i))
	}
	return out
}

// A chain that is taken away and brought back goes on with the effects it
// had, and so does one whose effect's line is taken out and put back. Its
// effects are let go once more than othersGone others have gone since; those
// of a chain that stays never are.
func TestAChainBroughtBackHasItsEffects(t *testing.T) {
	old := UseEffects(halves{})
	t.Cleanup(func() { UseEffects(old) })
	e := New()
	playThrough(e, "keys", "bass")
	keys, bass := e.chainFX["keys"][0], e.chainFX["bass"][0]
	freed := func(st *fxState) int { return st.proc.(*half).freed }
	same := func(what string) {
		t.Helper()
		if e.chainFX["keys"][0] != keys {
			t.Errorf("%s: its effect is a new one", what)
		}
		if e.chainFX["bass"][0] != bass {
			t.Errorf("%s: the effect of the chain that stayed was made again", what)
		}
		if freed(keys)+freed(bass) != 0 {
			t.Errorf("%s: an effect that is kept was given back", what)
		}
	}
	playThrough(e, "bass")
	playThrough(e, "bass", "keys")
	same("taken away and brought back")
	e.SetChainPlugs(map[string]ChainPlug{"bass": {FX: []ChainFX{{FX: "half"}}}, "keys": {Sends: []ChainSend{{Bus: "room", Level: 1}}}})
	playThrough(e, "bass", "keys")
	same("its effect's line taken out and put back")

	// others come and go while it is away
	away := func(others []string) {
		playThrough(e, "bass")
		for _, n := range others {
			playThrough(e, "bass", n)
			playThrough(e, "bass")
		}
	}
	away(extras(othersGone))
	playThrough(e, "bass", "keys") // back, it is no longer gone, and is the newest when it goes again
	same(fmt.Sprintf("after %d others went", othersGone))
	away(extras(othersGone))
	playThrough(e, "bass", "keys")
	same("a second time")
	away(extras(othersGone + 1))
	if e.chainFX["keys"] != nil {
		t.Errorf("%d others have gone since it went, and its effect is kept", othersGone+1)
	}
	if freed(keys) != 1 || freed(bass) != 0 {
		t.Errorf("let go, it was given back %d times, and that of the chain that stayed %d", freed(keys), freed(bass))
	}
	if len(e.chainFX) != 1+othersGone+1 || e.chainFX["bass"][0] != bass {
		t.Errorf("one chain plays, and the effects of %d are held, want %d", len(e.chainFX), 1+othersGone+1)
	}
	playThrough(e, "bass", "keys")
	if e.chainFX["keys"][0] == keys {
		t.Error("an effect that was let go is back")
	}
}

// However many chains go at once, the same ones keep their effects.
func TestOfChainsThatGoAtOnceTheSameAreKept(t *testing.T) {
	old := UseEffects(halves{})
	t.Cleanup(func() { UseEffects(old) })
	const kept = othersGone + 1
	all := extras(3 * kept)
	want := all[len(all)-kept:]
	for range 20 {
		e := New()
		playThrough(e, all...)
		e.SetChainPlugs(nil)
		if got := slices.Sorted(maps.Keys(e.chainFX)); !slices.Equal(got, want) {
			t.Fatalf("kept are %v, want %v", got, want)
		}
		e.SetChainPlugs(nil) // no change: they are as gone as they were
		if len(e.chainFX) != kept || !slices.Equal(e.goneFX, want) {
			t.Fatalf("with nothing changed %d are kept, in the order %v", len(e.chainFX), e.goneFX)
		}
	}
}

// slow is an effect in a helper that does not answer: it is waited for, and
// the sound goes by it.
type slow struct {
	half
	most, gave time.Duration
}

func (s *slow) Process(out, in []float32) {
	time.Sleep(s.most)
	s.gave, s.most = s.gave+s.most, 0
	copy(out, in)
}

func (s *slow) Unanswered() time.Duration {
	d := s.gave
	s.gave = 0
	return d
}

type slows struct{ halves }

func (slows) New(string, float64, map[string]float64) fx.Unit {
	return &slow{most: 700 * time.Millisecond}
}

// A dropout that comes of waiting for an effect that does not answer is
// said to, and not to be the system's.
func TestADropoutOfAnEffectThatHangs(t *testing.T) {
	old := UseEffects(slows{})
	defer UseEffects(old)
	tried(t, func() string {
		e := New()
		e.SetChains(&toneFeed{names: []string{"lead"}, level: 0.1})
		e.SetChainPlugs(map[string]ChainPlug{"lead": {FX: []ChainFX{{FX: "half"}}}})
		e.Play()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		e.Run(ctx, func([]float32) error {
			if e.Snapshot().Underruns >= 1 {
				cancel()
			}
			return nil
		}, 0)
		if v := e.Snapshot(); v.DropCause != DropEffect {
			return fmt.Sprintf("%d dropouts, the last said to be %q", v.Underruns, v.DropCause.Short())
		}
		return ""
	})
}

// shifts is a source that has a pitch_shift, and keeps what it was made with.
type shifts struct {
	halves
	made []map[string]float64
}

func (s *shifts) New(_ string, _ float64, o map[string]float64) fx.Unit {
	s.made = append(s.made, maps.Clone(o))
	return &half{}
}

// A render gives an effect the options that the code has, and no others: so it sounds
// as it does live.
func TestARenderGivesAnEffectWhatIsHeardLive(t *testing.T) {
	src := &shifts{}
	old := UseEffects(src)
	t.Cleanup(func() { UseEffects(old) })
	e := New()
	o := map[string]float64{"pitch": 7}
	e.builtinFX(nil, "pitch_shift", o, false)
	asked := false
	err := e.RenderOffline(0.05, func(float64) error {
		if !asked {
			asked = true
			e.builtinFX(nil, "pitch_shift", o, false)
		}
		return nil
	}, func([]float32) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if len(src.made) != 2 || !maps.Equal(src.made[0], o) || !maps.Equal(src.made[1], o) {
		t.Errorf("live, and in a render: %v", src.made)
	}
}

// timed is halves that says which options of its effect are times.
type timed struct {
	halves
	times []string
}

func (t timed) Times(string) ([]string, bool) { return t.times, t.times != nil }

// A set gives an effect's times in beats, and the effect has them in seconds: those that its source
// says are times, and no others; and where it does not say, five by their names.
func TestTheTimesOfAnEffectAreItsSourcesToSay(t *testing.T) {
	for want, s := range map[string]fx.Source{
		"1 0.5 0.5": timed{times: []string{"hold", "phase"}}, "0.5 0.5 1": halves{}, "0.5 0.5 1 ": timed{}, "1 1 1": timed{times: []string{}},
	} {
		old := UseEffects(fx.Join(s))
		e := New() // 120 beats a minute
		e.SetBPM(120)
		h := e.builtinFX(nil, "half", map[string]float64{"decay": 1, "phase": 1, "hold": 1}, false).proc.(*half)
		if got := fmt.Sprint(h.set["decay"], h.set["phase"], h.set["hold"]); got != strings.TrimSpace(want) {
			t.Errorf("%+v: decay, phase and hold are %s, want %s", s, got, want)
		}
		UseEffects(old)
	}
}
