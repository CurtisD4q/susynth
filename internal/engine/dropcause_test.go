package engine

import (
	"testing"
	"time"
)

func TestDropCauses(t *testing.T) {
	ms := time.Millisecond
	for _, c := range []struct {
		fell            bool
		work, late, ahd time.Duration
		rt              bool
		want            DropCause
	}{
		{false, 1 * ms, 0, 60 * ms, true, DropOutput},    // sound was ready: the output's buffer
		{false, 40 * ms, 0, 60 * ms, true, DropBusy},     // a long render kept it waiting
		{true, 20 * ms, 5 * ms, 60 * ms, true, DropBusy}, // the render took the time
		{true, 1 * ms, 30 * ms, 60 * ms, false, DropWaitedNoRT},
		{true, 1 * ms, 30 * ms, 60 * ms, true, DropWaited},
	} {
		if got := dropCauseOf(c.fell, c.work, c.late, c.ahd, c.rt); got != c.want {
			t.Errorf("%+v: %s, want %s", c, got.Short(), c.want.Short())
		}
	}
}

// The low-latency look-ahead follows the output's buffer, with a margin
// for the render to wake late.
func TestLowLatencyAheadFollowsTheBuffer(t *testing.T) {
	e := New()
	e.SetLowLatency(true)
	if e.RunAhead() != 60*time.Millisecond {
		t.Errorf("default %v, want 60 ms (40 ms and its margin)", e.RunAhead())
	}
	e.SetLowLatencyBuffer(20 * time.Millisecond)
	if e.RunAhead() != 30*time.Millisecond {
		t.Errorf("20 ms buffer: %v", e.RunAhead())
	}
	e.SetLowLatency(false)
	if e.RunAhead() != lookAhead {
		t.Errorf("not low: %v", e.RunAhead())
	}
}
