package live

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
)

func playedText(p []engine.Played) string {
	out := ""
	for _, n := range p {
		out += fmt.Sprintf("%.4f:%v ", float64(n.At)/engine.SampleRate, n.Note)
	}
	return out
}

const twoSections = "// bpm 120\n// section a 1 bar: all\n// section b 1 bar: all\n// song repeat\nlead: seq 60 62 64 65 >> sawsynth 0.01 0.1 >> mul 0.2\n"

// A section in another key plays every note moved, from its first note on
// the bar line, and the section after it is back in the set's key.
func TestASectionPlaysInItsOwnKey(t *testing.T) {
	played := collect(t, twoSections+"// b key +12\n", 5.9)
	want := []float64{60, 62, 64, 65, 72, 74, 76, 77, 60, 62, 64, 65}
	if len(played) != len(want) {
		t.Fatalf("%d notes: %s", len(played), playedText(played))
	}
	for i, n := range played {
		at := float64(i) * 0.5
		if n.Note != want[i] || math.Abs(float64(n.At)/engine.SampleRate-at) > 2.0/engine.SampleRate {
			t.Errorf("note %d: %v at %.5f s, want %v at %.2f\n%s", i, n.Note, float64(n.At)/engine.SampleRate, want[i], at, playedText(played))
		}
	}
}

// A section at another tempo begins on its bar line, to the frame, plays
// its bar at that tempo, and the next begins on the bar line it ends at.
func TestASectionPlaysAtItsOwnTempo(t *testing.T) {
	played := collect(t, twoSections+"// b tempo 240\n// b key -12\n", 5.9)
	// a: a bar of two seconds; b: a bar of one; a again; b again
	at := []float64{0, 0.5, 1, 1.5, 2, 2.25, 2.5, 2.75, 3, 3.5, 4, 4.5, 5, 5.25, 5.5, 5.75}
	note := []float64{60, 62, 64, 65, 48, 50, 52, 53, 60, 62, 64, 65, 48, 50, 52, 53}
	if len(played) != len(at) {
		t.Fatalf("%d notes: %s", len(played), playedText(played))
	}
	for i, n := range played {
		if n.Note != note[i] || math.Abs(float64(n.At)/engine.SampleRate-at[i]) > 2.0/engine.SampleRate {
			t.Errorf("note %d: %v at %.5f s, want %v at %.2f\n%s", i, n.Note, float64(n.At)/engine.SampleRate, note[i], at[i], playedText(played))
		}
	}
}

// Live: the engine's tempo is the section's while it plays, a run in the
// section keeps its key and tempo, and stopping puts the set's tempo back.
func TestASectionsTempoIsTheEnginesWhileItPlays(t *testing.T) {
	code := "// section a 1 bar: all\n// section b 2 bars: all\n// b tempo 150\n// b key +2\n// song repeat\nlead: seq 60 62 64 65 >> sawsynth 0.01 0.1 >> mul 0.2\n"
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	s.Eng.SetBPM(100) // the set names no tempo: the engine's is its own
	s.Run(code, 1)
	play(s, 1.0)
	if bpm := s.Eng.BPM(); bpm != 100 || s.Song().Current != "a" {
		t.Fatalf("in a: %v bpm, %+v", bpm, s.Song())
	}
	play(s, 1.9) // a's bar is 2.4 s
	if bpm := s.Eng.BPM(); bpm != 150 || s.Song().Current != "b" {
		t.Fatalf("in b: %v bpm, %+v", bpm, s.Song())
	}
	s.SetChangeOn(OnNow)
	s.Run(code+"// a comment more\n", 2) // run again in b: still b's tempo
	play(s, 0.5)
	if bpm := s.Eng.BPM(); bpm != 150 || s.Song().Current != "b" {
		t.Fatalf("after a run in b: %v bpm, %+v", bpm, s.Song())
	}
	for _, n := range s.Notes() {
		if n.Kind == "err" || n.Warn {
			t.Errorf("said: %s", n.Text)
		}
	}
	play(s, 3.2) // b's two bars are 3.2 s: a again, at the set's tempo
	if bpm := s.Eng.BPM(); bpm != 100 || s.Song().Current != "a" {
		t.Fatalf("in a again: %v bpm, %+v", bpm, s.Song())
	}
	play(s, 2.4)
	if s.Song().Current != "b" || s.Eng.BPM() != 150 {
		t.Fatalf("in b again: %v bpm, %+v", s.Eng.BPM(), s.Song())
	}
	s.Stop(false)
	if bpm := s.Eng.BPM(); bpm != 100 {
		t.Errorf("stopped in b, the tempo is %v", bpm)
	}
}

// A section at another tempo strikes its first notes once: Glicol's clock
// comes to a bar line that is no whole frame a frame before the engine's,
// and played the first of the bar there too, in the old key and chords. A
// plug-in then held both chords.
func TestASectionAtAnotherTempoIsStruckOnce(t *testing.T) {
	for _, bpm := range []string{"118", "120", "123", "131"} {
		for _, own := range []string{"126", "127.5", "97"} {
			code := "// bpm " + bpm + "\n// section a 2 bars: all\n// section b 1 bar: all\n// section c 1 bar: all\n// a chords C G\n// b chords F#\n// b tempo " + own +
				"\n// c chords C\n// pad follows chords\npad: seq 60 >> trisynth 0.01 0.5 >> mul 0.2\n"
			var got []string
			lines, err := Events(engine.New(), testCache, code, 8, "")
			if err != nil {
				t.Fatal(err)
			}
			for _, l := range lines {
				if f := strings.Fields(l); f[1] == "note" && len(got) < 12 { // the four bars'
					got = append(got, strings.TrimSuffix(f[3], ".00"))
				}
			}
			if want := "55 60 64 55 59 62 58 61 66 55 60 64"; strings.Join(got, " ") != want {
				t.Errorf("%s then %s: %s, want %s", bpm, own, got, want)
			}
		}
	}
}
