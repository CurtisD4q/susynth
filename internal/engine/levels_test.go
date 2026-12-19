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
	if in, out := db(bins[5]), db(bins[15]); in < -40 || out > -90 {
		t.Errorf("the tone is %.0f dB while it plays and %.0f dB once left out", in, out)
	}
}
