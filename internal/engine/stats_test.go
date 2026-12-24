package engine

import (
	"testing"
	"time"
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
