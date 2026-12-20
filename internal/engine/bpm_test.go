package engine

import (
	"math"
	"testing"
)

// A tempo that is no tempo (0/0 from a set's JavaScript, an endless one)
// leaves the tempo as it was, and every tempo a set or Link may give, up
// to 999, is played as it is.
func TestATempoIsATempo(t *testing.T) {
	e := New()
	e.SetBPM(130)
	for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 0, -5} {
		e.SetBPM(bad)
		if e.BPM() != 130 {
			t.Fatalf("SetBPM(%v): the tempo is %v, want 130 still", bad, e.BPM())
		}
		e.SetGrid(Grid{BPM: bad})
		if e.BPM() != 130 {
			t.Fatalf("SetGrid with %v: the tempo is %v, want 130 still", bad, e.BPM())
		}
	}
	e.SetBPM(800)
	if e.BPM() != 800 {
		t.Fatalf("a set at 800 bpm plays at %v", e.BPM())
	}
	e.SetBPM(5000)
	if e.BPM() != MaxBPM {
		t.Fatalf("5000 bpm plays at %v, want %v", e.BPM(), MaxBPM)
	}
}
