package engine

import (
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
	e.pdcIn = SampleRate / 100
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
