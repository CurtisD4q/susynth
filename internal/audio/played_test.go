package audio

import (
	"testing"
	"time"
)

// Silence the server played while the engine had not kept up holds the
// engine's frame still; frames dropped to catch up move it on.
func TestPlayTrackMapsSilenceAndDrops(t *testing.T) {
	var p playTrack
	p.gave(1000, 0)  // engine 0-999
	p.gave(500, 200) // engine 1000-1299, then 200 silent
	p.dropped(100)   // engine 1300-1399 never played
	p.gave(1000, 0)  // engine 1400-2399
	for _, c := range []struct{ stream, engine int64 }{
		{0, 0}, {999, 999}, {1299, 1299}, {1300, 1300}, {1450, 1300}, {1500, 1400}, {2499, 2399},
	} {
		p.report(c.stream, time.Now())
		if h, _, ok := p.Heard(); !ok || h != c.engine {
			t.Errorf("stream frame %d: engine frame %d %v, want %d", c.stream, h, ok, c.engine)
		}
	}
}

// Before the server has played anything (its own delay still filling),
// nothing has been heard.
func TestPlayTrackNothingHeardYet(t *testing.T) {
	var p playTrack
	p.gave(4800, 0)
	p.report(-1200, time.Now())
	if _, _, ok := p.Heard(); ok {
		t.Fatal("heard before anything played")
	}
}
