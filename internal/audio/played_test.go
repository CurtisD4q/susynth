package audio

import (
	"sync"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/pcm"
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

// What the device has taken, and how much of it was silence made up, is
// what the engine keeps time by.
func TestPulledCountsWhatTheDeviceTook(t *testing.T) {
	var p playTrack
	if _, _, _, _, ok := p.Pulled(); ok {
		t.Fatal("pulled before the device took anything")
	}
	p.gave(480, 0)
	p.gave(480, 100)
	p.ranDry(7)
	frames, short, later, at, ok := p.Pulled()
	if !ok || frames != 960 || short != 107 || later != 100 || time.Since(at) > time.Second {
		t.Fatalf("pulled %d frames, %d short, %d later, %v ago, %v: want 960, 107, 100, just now", frames, short, later, time.Since(at), ok)
	}
}

// The native output counts what the sound system reads from it, and the
// silence it hands over when it has nothing.
func TestNativeSinkCountsWhatIsTaken(t *testing.T) {
	s := &nativeSink{enc: pcm.NewEncoder(pcm.Float32)}
	s.cond = sync.NewCond(&s.mu)
	if err := s.Write(make([]float32, 2*480)); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 480*frameBytes)
	if n, _ := s.Read(buf); n != 480*frameBytes {
		t.Fatalf("read %d bytes of the 480 frames written", n)
	}
	n, _ := s.Read(buf) // nothing left: after 50 ms, a little silence
	frames, short, _, _, ok := s.Pulled()
	if !ok || frames != 480+int64(n/frameBytes) || short != int64(n/frameBytes) || short == 0 {
		t.Fatalf("pulled %d frames, %d short after reading 480 and %d of silence", frames, short, n/frameBytes)
	}
}
