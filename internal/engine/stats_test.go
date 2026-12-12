package engine

import (
	"testing"
	"time"

	"github.com/susynth/susynth-sonicpi/internal/fpu"
	"github.com/susynth/susynth-sonicpi/internal/synth"
)

// The engine counts what it renders, and an event that arrives after its
// moment as late.
func TestStatsCountBlocksAndLateEvents(t *testing.T) {
	e := New()
	e.Play()
	e.Render(480)
	e.Render(480)
	e.ResetStats()
	e.Schedule(Hit{At: 100, Track: "a", Word: "bd"})  // its moment has gone
	e.Schedule(Hit{At: 2000, Track: "a", Word: "bd"}) // 1040 frames in hand
	for i := 0; i < 4; i++ {
		e.Render(480)
	}
	s := e.Stats()
	if s.Blocks != 4 || s.BlockFrames != 480 || s.Budget != 10*time.Millisecond {
		t.Errorf("blocks %d of %d frames, budget %v", s.Blocks, s.BlockFrames, s.Budget)
	}
	if s.Hits != 2 || s.LateHits != 1 {
		t.Errorf("%d events, %d late: want 2 and 1", s.Hits, s.LateHits)
	}
	if want := 860 * time.Second / SampleRate; s.LateWorst != want || s.MarginMin != -want {
		t.Errorf("worst late %v, least in hand %v: want %v and %v", s.LateWorst, s.MarginMin, want, -want)
	}
	if s.RenderMax <= 0 || s.Render50 > s.Render99 || s.Render99 > s.RenderMax || s.Load <= 0 {
		t.Errorf("render times out of order: %v %v %v load %v", s.Render50, s.Render99, s.RenderMax, s.Load)
	}
	if s.VoicesPeak < 1 {
		t.Errorf("voices peak %d", s.VoicesPeak)
	}
}

// A reverb's tail in silence costs no more than the reverb with sound in
// it: the render loop has denormal numbers off. (Left on, gverb's tail
// took twenty times as long.)
func TestSilentTailCostsNoMoreThanSound(t *testing.T) {
	if !fpu.Supported {
		t.Skip("this processor cannot be told to flush denormals")
	}
	cost := func(noisy bool) time.Duration {
		f := synth.NewFX("gverb", SampleRate, nil)
		in, out := make([]float32, 960), make([]float32, 960)
		in[0] = 1
		var took time.Duration
		for i := 0; i < 2600; i++ {
			if noisy {
				for j := range in {
					in[j] = float32((i*31+j*17)%200-100) / 1000
				}
			}
			began := time.Now()
			f.Process(out, in)
			if i >= 2400 { // the last two seconds of 26
				took += time.Since(began)
			}
			in[0] = 0
		}
		return took
	}
	done := make(chan [2]time.Duration)
	go func() {
		defer noDenormals()()
		done <- [2]time.Duration{cost(true), cost(false)}
	}()
	c := <-done
	if c[1] > 3*c[0] {
		t.Errorf("a silent tail took %v, the same with sound %v", c[1], c[0])
	}
}
