package main

import (
	"math"
	"testing"
)

// A track that grows all the way, by more than 6 dB, is said; one that
// grows and falls back, or grows a little, or is heard twice, is not.
func TestRising(t *testing.T) {
	n := math.NaN()
	for _, c := range []struct {
		db   []float64
		want bool
	}{
		{[]float64{-28, n, -26, -20, -20}, true},
		{[]float64{-28, -26, -30, -20}, false},
		{[]float64{-28, -27, -25}, false},
		{[]float64{-28, n, -18}, false},
	} {
		if got := rising(c.db) > 0; got != c.want {
			t.Errorf("rising(%v) = %v, want %v", c.db, got, c.want)
		}
	}
}
