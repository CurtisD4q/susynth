package main

import (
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
