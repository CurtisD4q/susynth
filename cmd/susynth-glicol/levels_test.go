package main

import (
	"math"
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
)

// A section's level is of the bins wholly inside it: the bin across its
// edge, which holds the first moments of the section after (a kick on the
// bar line, which read as -37 dB in an intro it is not in), is not its.
func TestBinsInside(t *testing.T) {
	const bin = engine.LevelBin
	for _, c := range []struct {
		a, b     int64
		n        int
		from, to int
	}{
		{0, 10 * bin, 100, 0, 10},                // on the bins' edges: all ten
		{0, 85*bin + 3429, 100, 0, 85},           // ends inside bin 85: not that bin
		{85*bin + 3429, 100 * bin, 100, 86, 100}, // starts inside bin 85: not that bin
		{bin / 2, bin + bin/2, 100, 1, 1},        // inside one bin and the next: none wholly
		{0, 200 * bin, 100, 0, 100},              // past the last bin: to the last
	} {
		if from, to := binsInside(c.a, c.b, c.n); from != c.from || to != c.to {
			t.Errorf("binsInside(%d, %d, %d) = %d, %d; want %d, %d", c.a, c.b, c.n, from, to, c.from, c.to)
		}
	}
}

// A track's crest is its peak above its level: a steady tone's is small
// (a sine's is 3 dB), a click's large, and the bar is longer for it.
func TestCrest(t *testing.T) {
	sine := crestDB(1, 0.5)         // a full sine: mean square a half
	click := crestDB(1, 1.0/4800.0) // one full sample in a tenth of a second
	if math.Abs(sine-3.01) > 0.01 || click < 30 {
		t.Errorf("crest of a sine %.2f dB (want 3.01), of a click %.1f dB (want over 30)", sine, click)
	}
	if a, b := peakBar(-30), peakBar(-3); a != "██" || len(b) <= len(a) {
		t.Errorf("bars %q and %q: a block each 3 dB above -36, longer for the higher peak", a, b)
	}
	if peakBar(math.NaN()) != "" || peakBar(-50) != "" {
		t.Error("a track that does not play, or peaks under -36 dB, has no bar")
	}
}
