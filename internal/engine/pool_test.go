package engine

import (
	"slices"
	"sync/atomic"
	"testing"

	"github.com/susynth/susynth-sonicpi/internal/synth"
)

// Every item is done once, whoever does it, and first before share returns.
func TestShareDoesEveryItemOnce(t *testing.T) {
	var j job
	j.shared = true
	for _, n := range []int{0, 1, 2, 7, 100} {
		done := make([]atomic.Int32, n)
		var first atomic.Bool
		workPool.share(&j, n, false, func() { first.Store(true) }, func(i int) { done[i].Add(1) })
		for i := range done {
			if got := done[i].Load(); got != 1 {
				t.Fatalf("%d items: item %d done %d times", n, i, got)
			}
		}
		if !first.Load() {
			t.Fatalf("%d items: first was not done", n)
		}
	}
}

// A set made with its work shared over the cores is the same, to the bit,
// as one made on one thread: voices and effects are made side by side and
// added up in the order they always were. (Run with -race, it also shows
// that nothing made side by side touches anything another is making.)
func TestSharedRenderIsTheSame(t *testing.T) {
	render := func(s Share) []float32 {
		e := New()
		e.ShareWork(s)
		e.Play()
		for _, tr := range []string{"a", "b", "c"} {
			e.ThreadStarted(tr, true)
		}
		e.Schedule(
			Hit{At: 0, Track: "a", Unit: &UnitOp{Op: "open", ID: 1, Name: "reverb", Opts: map[string]float64{"room": 0.8}}},
			Hit{At: 0, Track: "a", Unit: &UnitOp{Op: "open", ID: 2, Parent: 1, Name: "echo", Opts: map[string]float64{"phase": 0.1}}},
			Hit{At: 0, Track: "b", Unit: &UnitOp{Op: "open", ID: 3, Name: "distortion"}},
			Hit{At: 0, Track: "b", Unit: &UnitOp{Op: "open", ID: 4, Name: "flanger"}},
		)
		for i := 0; i < 40; i++ {
			at := int64(i) * 2400
			e.Schedule(
				Hit{At: at, Track: "a", Word: "60", Gate: 9600, Bus: 2, Params: synth.Params{Wave: "supersaw", Gain: 0.3, Release: 0.2}},
				Hit{At: at + 100, Track: "a", Word: "67", Gate: 4800, Bus: 1, Params: synth.Params{Wave: "piano", Gain: 0.3}},
				Hit{At: at, Track: "b", Word: "40", Gate: 2400, Bus: 3, Params: synth.Params{Wave: "tb303", Gain: 0.4}},
				Hit{At: at + 50, Track: "b", Word: "72", Gate: 2400, Bus: 4, Params: synth.Params{Wave: "prophet", Gain: 0.3}},
				Hit{At: at, Track: "c", Word: "bd", Params: synth.Params{Gain: 1}},
			)
		}
		var out []float32
		for i := 0; i < 220; i++ {
			out = append(out, e.Render(480)...)
		}
		return out
	}
	one, shared := render(ShareNever), render(ShareAlways)
	if !slices.Equal(one, shared) {
		for i := range one {
			if one[i] != shared[i] {
				t.Fatalf("shared over the cores, the sound differs first at sample %d: %g against %g", i, shared[i], one[i])
			}
		}
	}
	if peak := slices.Max(one); peak < 0.05 {
		t.Fatalf("the test made next to no sound (peak %g)", peak)
	}
}
