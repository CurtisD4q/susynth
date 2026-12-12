package engine

import (
	"context"
	"math"
	"testing"
	"time"
)

// A click for the output delay's tap test starts on its own sample.
func TestClicksPlayOnTheirSample(t *testing.T) {
	e := New()
	e.Clicks(0.25)
	out := e.Render(SampleRate / 2)
	first := -1
	for i := 0; i < len(out); i += 2 {
		if out[i] != 0 {
			first = i / 2
			break
		}
	}
	if first-Latency() < SampleRate/4 || first-Latency() > SampleRate/4+3 {
		t.Fatalf("the click starts at frame %d, want %d", first-Latency(), SampleRate/4)
	}
}

// While an effect in use gives its sound out late, the whole mix is held
// back to meet it, so the playhead is that much later too.
func TestPlayheadAllowsForDelayCompensation(t *testing.T) {
	e := New()
	e.samples, e.lead = SampleRate, SampleRate/10
	before := e.Heard()
	e.chainLate = SampleRate / 100
	if d := before - e.Heard(); math.Abs(d-0.01) > 1e-9 {
		t.Fatalf("the playhead moved %v s back, want 0.01", d)
	}
	e.wallBegin, e.internal, e.outputDelay = time.Now(), true, 0
	want := 10*time.Millisecond + time.Duration(Latency())*time.Second/SampleRate
	if d := e.wallAt(0).Sub(e.wallBegin); d != want {
		t.Fatalf("a sound is heard %v after its sample's moment, want %v", d, want)
	}
}

// A change of the output's delay moves the playhead while Run goes on.
func TestSetSinkLatencyMovesThePlayhead(t *testing.T) {
	e := New()
	now := time.Now()
	e.wallBegin, e.samplesAtBegin = now.Add(-time.Second), 0
	e.SetSinkLatency(100 * time.Millisecond)
	look := float64(Latency()) / SampleRate // the limiter's look-ahead
	if h, _ := e.HeardAt(now); math.Abs(h-(0.9-look)) > 1e-4 {
		t.Fatalf("heard at %v s, want %v", h, 0.9-look)
	}
	e.SetSinkLatency(250 * time.Millisecond)
	if h, _ := e.HeardAt(now); math.Abs(h-(0.75-look)) > 1e-4 {
		t.Fatalf("heard at %v s, want %v", h, 0.75-look)
	}
}

// An output that says what has been heard moves the playhead to it: here
// the speakers are 300 ms behind the wall clock, where the output guessed
// 100 ms.
func TestPlayheadFollowsWhatTheOutputHeard(t *testing.T) {
	e := New()
	begin := time.Now()
	e.SetHeardFrom(func() (int64, time.Time, bool) {
		now := time.Now()
		return int64((now.Sub(begin) - 300*time.Millisecond).Seconds() * SampleRate), now, true
	}, 100*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	if err := e.Run(ctx, func([]float32) error { return nil }, 100*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if m := e.OutputMiss(); m < 190*time.Millisecond || m > 210*time.Millisecond {
		t.Fatalf("measured the output %v later than its guess, want 200ms", m)
	}
}

// Readings close together are smoothed; a jump is taken at once.
func TestFollowMiss(t *testing.T) {
	e := New()
	e.followMiss(4800)
	e.followMiss(4800 + 80)
	if e.sinkMiss != 4810 {
		t.Fatalf("smoothed to %d, want 4810", e.sinkMiss)
	}
	e.followMiss(9600)
	if e.sinkMiss != 9600 {
		t.Fatalf("a jump gave %d, want 9600", e.sinkMiss)
	}
}
