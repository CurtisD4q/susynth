package engine

import (
	"math"
	"testing"
)

// Stems rendered with OnlyTrack add up to the full mix, sample for sample
// (here the set is quiet, so the master limiter does nothing).
func TestStemsAddUpToTheMix(t *testing.T) {
	play := func(only string) ([]float32, []string) {
		e := New()
		e.Play()
		e.OnlyTrack(only)
		e.ThreadStarted("drums", true)
		e.ThreadStarted("bass", true)
		var hs []Hit
		for i := int64(0); i < 4; i++ {
			d := hit(100+i*12000, "drums", "bd")
			d.Params.Gain = 0.2
			b := hit(500+i*12000, "bass", "sn")
			b.Params.Gain = 0.2
			hs = append(hs, d, b)
		}
		e.Schedule(hs...)
		return e.Render(60000), e.Played()
	}
	mix, played := play("")
	drums, _ := play("drums")
	bass, _ := play("bass")
	if len(played) != 2 || played[0] != "drums" || played[1] != "bass" {
		t.Fatal(played)
	}
	var worst, peak float64
	for i := range mix {
		worst = math.Max(worst, math.Abs(float64(mix[i]-drums[i]-bass[i])))
		peak = math.Max(peak, math.Abs(float64(mix[i])))
	}
	if peak < 0.01 {
		t.Fatal("silent")
	}
	if worst > 1e-5 {
		t.Errorf("stems differ from the mix by %v (peak %v)", worst, peak)
	}
	if rmsOf(drums) == 0 || rmsOf(bass) == 0 {
		t.Fatal("a stem is silent")
	}
}

// A loud mix trips the limiter; the stems, using the full mix's limiter
// gain, still add up to it.
func TestLoudStemsAddUpToTheMix(t *testing.T) {
	var trace *LimiterTrace
	play := func(only string) []float32 {
		e := New()
		e.Play()
		if only == "" {
			trace = e.TraceLimiter()
		}
		var replay *LimiterTrace
		if only != "" {
			replay = e.ReplayLimiter(trace)
		}
		e.OnlyTrack(only)
		e.ThreadStarted("a", true)
		e.ThreadStarted("b", true)
		var hs []Hit
		for i := int64(0); i < 4; i++ {
			a := hit(100+i*12000, "a", "bd")
			a.Params.Gain = 2
			b := hit(100+i*12000, "b", "bd")
			b.Params.Gain = 2
			hs = append(hs, a, b)
		}
		e.Schedule(hs...)
		out := e.Render(60000)
		if replay != nil && replay.Mismatched() {
			t.Error("replay did not line up")
		}
		return out
	}
	mix := play("")
	a := play("a")
	b := play("b")
	limited := false
	for _, blk := range trace.blocks {
		if blk != nil {
			limited = true
		}
	}
	if !limited {
		t.Fatal("the mix was not loud enough to limit")
	}
	var worst float64
	for i := range mix {
		worst = math.Max(worst, math.Abs(float64(mix[i]-a[i]-b[i])))
	}
	if worst > 1e-5 {
		t.Errorf("stems differ from the limited mix by %v", worst)
	}
}
