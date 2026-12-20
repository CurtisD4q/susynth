package engine

import (
	"fmt"
	"testing"

	"github.com/susynth/susynth-glicol/internal/synth"
)

// Render makes each 10 ms block of sound on the audio thread: four loops
// of saw notes, two sounding at once each.
func BenchmarkRender(b *testing.B) {
	e := New()
	e.Play()
	names := []string{"a", "b", "c", "d"}
	for _, n := range names {
		e.ThreadStarted(n, true)
	}
	at := int64(0)
	keep := func() {
		for e.clockSamples()+48000 > at {
			for i, n := range names {
				e.Schedule(Hit{At: at, Track: n, Word: "60", Gate: 9600, Params: synth.Params{Gain: 0.3, Wave: "saw", Note: 48 + float64(i*7)}})
			}
			at += 4800
		}
	}
	keep()
	e.Render(48000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i%100 == 0 {
			b.StopTimer()
			keep()
			b.StartTimer()
		}
		e.Render(480)
	}
}

// The audio loops render into one buffer over and over: what is left in it
// from the last block must not reach the next.
func TestRenderIntoMatchesRender(t *testing.T) {
	mk := func() *Engine {
		e := New()
		e.Play()
		e.ThreadStarted("a", true)
		for i := int64(0); i < 8; i++ {
			e.Schedule(Hit{At: i * 2400, Track: "a", Word: "60", Gate: 2000, Params: synth.Params{Gain: 0.5, Wave: "saw", Note: 60 + float64(i)}})
		}
		return e
	}
	fresh, reused := mk(), mk()
	buf := make([]float32, 960)
	for b := 0; b < 40; b++ {
		for i := range buf {
			buf[i] = 9 // last block's sound, or anything
		}
		want, got := fresh.Render(480), reused.renderInto(buf)
		for i := range want {
			if want[i] != got[i] {
				t.Fatalf("block %d sample %d: %v, want %v", b, i, got[i], want[i])
			}
		}
	}
}

// What the audio loop does each block: no allocation of its own.
func BenchmarkRenderInto(b *testing.B) {
	e := New()
	e.Play()
	buf := make([]float32, 960)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		e.renderInto(buf)
	}
}

// What the audio loop does each block with twelve tracks: past eight,
// a map made afresh each block was made on the heap.
func BenchmarkRenderTwelve(b *testing.B) {
	e := New()
	e.Play()
	var names []string
	for i := 0; i < 12; i++ {
		names = append(names, fmt.Sprint("t", i))
		e.ThreadStarted(names[i], true)
	}
	at := int64(0)
	keep := func() {
		for e.clockSamples()+48000 > at {
			for i, n := range names {
				e.Schedule(Hit{At: at, Track: n, Word: "60", Gate: 9600, Params: synth.Params{Gain: 0.1, Wave: "saw", Note: 48 + float64(i)}})
			}
			at += 4800
		}
	}
	keep()
	buf := make([]float32, 960)
	e.renderInto(buf)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i%100 == 0 {
			b.StopTimer()
			keep()
			b.StartTimer()
		}
		e.renderInto(buf)
	}
}
