package ui

import (
	"math"
	"testing"
)

func newTap() *tapTest {
	t := &tapTest{}
	for i := range tapClicks {
		t.clicks = append(t.clicks, 10+float64(i)*tapEvery)
	}
	return t
}

// Steady taps 70 ms after the playhead's clicks: the output is 70 ms later
// than susynth-sonicpi took it to be. Taps while finding the beat do not count.
func TestTapTestFindsHowLateTheOutputIs(t *testing.T) {
	tp := newTap()
	jitter := []float64{-0.012, 0.008, 0, 0.015, -0.006}
	for i, c := range tp.clicks {
		at := c + 0.07 + jitter[i%len(jitter)]
		if i < tapWarmUp {
			at = c + 0.25 // finding the beat
		}
		tp.taps = append(tp.taps, at)
	}
	late, spread, n := tp.result()
	if n != tapClicks-tapWarmUp {
		t.Fatalf("%d taps counted, want %d", n, tapClicks-tapWarmUp)
	}
	if math.Abs(late-0.07) > 0.002 || spread > 0.015 {
		t.Fatalf("late %v spread %v, want 0.07 and little", late, spread)
	}
}

// Taps before the playhead's clicks (the output is quicker than taken)
// come out negative; taps all over the place come out uneven.
func TestTapTestEarlyAndUneven(t *testing.T) {
	tp := newTap()
	for _, c := range tp.clicks {
		tp.taps = append(tp.taps, c-0.04)
	}
	if late, _, _ := tp.result(); math.Abs(late+0.04) > 1e-9 {
		t.Fatalf("late %v, want -0.04", late)
	}
	tp = newTap()
	for i, c := range tp.clicks {
		tp.taps = append(tp.taps, c+[]float64{-0.2, 0.15, 0, 0.25, -0.1}[i%5])
	}
	if _, spread, _ := tp.result(); spread <= tapUneven {
		t.Fatalf("spread %v, want more than %v", spread, tapUneven)
	}
}
