package engine

import (
	"math"
	"testing"
)

// The levels kept are each track's sound by tenths of a second, with the
// sections' marks: a tone that plays, then is left out, shows as that.
func TestLevelsKeepEachTrackBySection(t *testing.T) {
	e := New()
	e.KeepLevels()
	e.SetChains(&toneFeed{names: []string{"lead"}, level: 0.1})
	e.Play()
	e.MarkSection(0, "in")
	e.SilenceFrom(SampleRate, map[string]bool{"lead": true})
	e.MarkSection(SampleRate, "out")
	for range 100 {
		e.Render(SampleRate / 50) // two seconds
	}
	tracks, marks := e.Levels()
	if len(marks) != 2 || marks[0].Name != "in" || marks[1].At != SampleRate {
		t.Fatalf("marks %+v", marks)
	}
	bins := tracks["lead"]
	if len(bins) < 19 {
		t.Fatalf("%d bins for two seconds", len(bins))
	}
	db := func(ms float64) float64 { return 10 * math.Log10(ms+1e-20) }
	if pk := e.LevelPeaks()["lead"]; len(pk) != len(bins) || pk[5] < 0.05 || pk[5] > 0.2 || pk[15] > 1e-4 {
		t.Errorf("the tone's peaks: %v while it plays, %v once left out", pk[5], pk[15])
	}
	if in, out := db(bins[5]), db(bins[15]); in < -40 || out > -90 {
		t.Errorf("the tone is %.0f dB while it plays and %.0f dB once left out", in, out)
	}
}

// A section change is heard to the frame: a track the next section leaves
// out is silent from its first frame, and one it brings back is at its
// level by then, so a note on the bar line is neither let through nor
// softened.
func TestASectionChangeIsHeardToTheFrame(t *testing.T) {
	e := New()
	e.SetChains(&toneFeed{names: []string{"lead"}, level: 0.1})
	e.Play()
	out := map[string]bool{"lead": true}
	e.SilenceFrom(SampleRate/2+123, out) // out from a frame inside a block
	var mix []float32
	for range 40 {
		mix = append(mix, e.Render(SampleRate/50)...)
	}
	e.SilenceFrom(SampleRate+77, nil) // back in, said ahead as a song says it
	for range 60 {
		mix = append(mix, e.Render(SampleRate/50)...)
	}
	late := Latency() // the limiter's look-ahead delays what comes out
	at := func(frame int) float32 { f := frame + late; return max(mix[2*f], -mix[2*f]) }
	if v := at(SampleRate/2 + 123); v > 1e-4 {
		t.Errorf("left out at frame %d, it is still at %v there", SampleRate/2+123, v)
	}
	if v := at(SampleRate/2 + 600); v > 1e-4 {
		t.Errorf("left out, it is at %v after", v)
	}
	if a, b := at(SampleRate+77), at(SampleRate+5000); b > 0 && a < 0.9*b {
		t.Errorf("back in at frame %d, it is at %v there and %v later", SampleRate+77, a, b)
	}
}
