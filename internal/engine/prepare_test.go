package engine

import (
	"sync"
	"testing"

	"github.com/susynth/susynth-glicol/internal/synth"
)

// Scheduling makes the voice and the effect ahead of time, and the render
// uses them: it asks for no voice or effect of its own.
func TestScheduleMakesVoicesAhead(t *testing.T) {
	e := New()
	hs := e.prepare([]Hit{
		{At: 100, Track: "a", Word: "bd"},
		{At: 200, Track: "a", Mix: MixerSet{"volume": 0.5}},
		{At: 300, Track: "a", Word: "no such sound"},
	})
	if hs[0].voice == nil {
		t.Error("the sample's voice was not made ahead")
	}
	if hs[1].voice != nil || hs[2].voice != nil {
		t.Error("something was made for a move, or for a sound there is not")
	}
}

// A voice made ahead starts on its own sample, like one made in the render.
func TestPreparedVoiceStartsOnItsSample(t *testing.T) {
	for _, at := range []int64{0, 1, 479, 480, 12345} {
		e := New()
		e.Play()
		e.Schedule(hit(at, "a", "bd"))
		var out []float32
		for i := 0; i < 60; i++ {
			out = append(out, e.Render(480)...)
		}
		if got := onset(out) - Latency(); got < int(at) || got > int(at)+3 {
			t.Errorf("hit at %d sounded at %d", at, got)
		}
	}
}

// Voices and effects are made by whoever schedules, while the render
// plays: every kind can be made on two threads at once (run with -race).
func TestMakingSoundsFromTwoThreads(t *testing.T) {
	var wg sync.WaitGroup
	for g := 0; g < 2; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			in, out := make([]float32, 64), make([]float32, 64)
			for _, name := range synth.FXUnits() {
				// record writes a buffer shared by its number: only the
				// render ever runs it, so here it is only made
				if f := synth.NewFX(name, SampleRate, nil); f != nil && name != "record" {
					f.Process(out, in)
				}
			}
			for _, w := range []string{"bd", "hh", "60", synth.Click} {
				if v, err := synth.New(w, SampleRate, 0, 2000, synth.Params{Gain: 1}, 1); err == nil {
					v.Next()
				}
			}
		}()
	}
	wg.Wait()
}

// Hits are queued in the order of their moments however they arrive, and
// ones at the same moment stay in the order they came.
func TestScheduleKeepsTheQueueInOrder(t *testing.T) {
	e := New()
	e.Schedule(Hit{At: 300, Track: "a", Label: 'a'}, Hit{At: 100, Track: "a", Label: 'b'})
	e.Schedule(Hit{At: 200, Track: "a", Label: 'c'})
	e.Schedule(Hit{At: 100, Track: "a", Label: 'd'}, Hit{At: 400, Track: "a", Label: 'e'}, Hit{At: 300, Track: "a", Label: 'f'})
	var got []byte
	for _, h := range e.queue {
		got = append(got, h.Label)
	}
	if string(got) != "bdcafe" {
		t.Fatalf("queue order %q, want %q", got, "bdcafe")
	}
}
