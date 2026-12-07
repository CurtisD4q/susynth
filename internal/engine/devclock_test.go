package engine

import (
	"context"
	"math"
	"sync"
	"testing"
	"time"
)

// fakeDevice is a sound card that takes a lump of frames at a time at its
// own rate (rate 1.05: five per cent faster than the computer's clock),
// from what the engine has written.
type fakeDevice struct {
	mu                   sync.Mutex
	queued, taken, short int64
	most                 int64 // the most ever queued
	at                   time.Time
}

func (d *fakeDevice) write(b []float32) error {
	d.mu.Lock()
	d.queued += int64(len(b) / 2)
	d.most = max(d.most, d.queued)
	d.mu.Unlock()
	return nil
}

func (d *fakeDevice) pulled() (frames, short int64, at time.Time, ok bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.taken, d.short, d.at, !d.at.IsZero()
}

func (d *fakeDevice) run(ctx context.Context, rate float64) {
	const lump = 960 // 20 ms of sound
	begin := time.Now()
	for n := int64(1); ctx.Err() == nil; n++ {
		time.Sleep(time.Until(begin.Add(time.Duration(float64(n*lump) / (SampleRate * rate) * float64(time.Second)))))
		d.mu.Lock()
		if d.queued < lump {
			d.short += lump - d.queued
			d.queued = lump
		}
		d.queued -= lump
		d.taken += lump
		d.at = time.Now()
		d.mu.Unlock()
	}
}

func playTo(rate float64, byDevice bool, secs float64) (*fakeDevice, Stats) {
	e, d := New(), &fakeDevice{}
	if byDevice {
		e.SetPulledFrom(d.pulled)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(secs*float64(time.Second)))
	defer cancel()
	stopped := make(chan struct{})
	go func() { d.run(ctx, rate); close(stopped) }()
	e.Run(ctx, d.write, 0)
	<-stopped // the device is still: its counts can be read
	return d, e.Stats()
}

// A device five per cent faster or slower than the computer's clock: by
// the device's clock the engine keeps its look-ahead in front of it for
// as long as it plays. By the computer's it runs the device dry, or piles
// sound up in front of it.
func TestEngineKeepsTimeByTheDevice(t *testing.T) {
	const ms = SampleRate / 1000
	for _, c := range []struct {
		name string
		rate float64
	}{{"fast", 1.05}, {"slow", 0.95}} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var wg sync.WaitGroup
			var dev, wall *fakeDevice
			var st Stats
			wg.Add(2)
			go func() { defer wg.Done(); dev, st = playTo(c.rate, true, 7) }()
			go func() { defer wg.Done(); wall, _ = playTo(c.rate, false, 7) }()
			wg.Wait()
			if dev.short > 60*ms || dev.most > 260*ms {
				t.Errorf("by the device's clock: %d ms of silence made up, %d ms queued at most; want next to none, and about 120",
					dev.short/ms, dev.most/ms)
			}
			if !st.DeviceClock || !st.DriftKnown || math.Abs(st.Drift-(c.rate-1)*1e6) > 15000 {
				t.Errorf("device clock %v, drift %.0f parts in a million (known %v); want about %.0f",
					st.DeviceClock, st.Drift, st.DriftKnown, (c.rate-1)*1e6)
			}
			// the test has teeth: the computer's clock does go wrong here
			if c.rate > 1 && wall.short < 100*ms {
				t.Errorf("by the computer's clock a fast device was short only %d ms: the test shows nothing", wall.short/ms)
			}
			if c.rate < 1 && wall.most < 300*ms {
				t.Errorf("by the computer's clock a slow device had only %d ms queued: the test shows nothing", wall.most/ms)
			}
		})
	}
}

// Lumps of sound taken at uneven moments come out as a steady position.
func TestDevClockSmoothsLumps(t *testing.T) {
	var c devClock
	begin := time.Now()
	at := begin
	var taken int64
	for i := 0; i < 400; i++ {
		// 20 ms lumps, each taken up to 4 ms early or late
		at = begin.Add(time.Duration(i+1)*20*time.Millisecond + time.Duration((i*7919)%9-4)*time.Millisecond)
		taken += 960
		c.read(taken, at, begin)
	}
	want := float64(taken) - at.Sub(begin).Seconds()*SampleRate // within the jitter of the last lump
	if got := float64(c.pos(at, begin)) - at.Sub(begin).Seconds()*SampleRate; math.Abs(got) > 0.001*SampleRate {
		t.Errorf("the position is %.0f frames from the computer's clock; a device at its rate should be within 48 (last reading %.0f)", got, want)
	}
	if d, ok := c.drift(at, begin); !ok || math.Abs(d) > 300 {
		t.Errorf("drift %.0f parts in a million (known %v), want about none", d, ok)
	}
}
