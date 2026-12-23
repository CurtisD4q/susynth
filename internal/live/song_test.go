package live

import (
	"math"
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
)

func levels(s *Seq) map[string]float64 {
	out := map[string]float64{}
	for _, tr := range s.Eng.Snapshot().Tracks {
		out[tr.Name] = tr.Meter.RMS
	}
	return out
}

// A song plays its sections in turn, each with its own chains, and stops
// after the last; Alt+j goes to the next at the end of this one, Alt+} at
// the next bar, Alt+h holds.
func TestSong(t *testing.T) {
	code := "// bpm 120\n// section intro 1 bar: drums\n// section verse 1 bar: pad\n" +
		"drums: seq 60 60 60 60 >> bd 0.1 >> mul 0.6\npad: saw 110 >> lpf 800.0 1.0 >> mul 0.2"
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	s.Run(code, 1)
	play(s, 1.2)
	l := levels(s)
	if l["drums"] < 0.01 || l["pad"] > 0.005 {
		t.Fatalf("intro: %v", l)
	}
	if v := s.Song(); v.Current != "intro" || len(v.Sections) != 2 {
		t.Errorf("song %+v", v)
	}
	play(s, 1.8) // into the verse, at 2 s
	l = levels(s)
	if l["pad"] < 0.01 || l["drums"] > 0.02 {
		t.Fatalf("verse: %v", l)
	}
	if v := s.Song(); v.Current != "verse" {
		t.Errorf("song %+v", v)
	}
	play(s, 0.6) // a beat from its end: what comes next is known
	if v := s.Song(); v.Next != "the end" {
		t.Errorf("song %+v", v)
	}
	play(s, 0.6+songTail) // past its end at 4 s, and what rings on
	if s.Running() {
		t.Error("the song did not stop after its last section")
	}

	// held, it stays; Alt+} goes on at the next bar
	s.Run("// song repeat\n"+code, 2)
	play(s, 0.5)
	if err := s.HoldSection(); err != nil {
		t.Fatal(err)
	}
	play(s, 2.5) // past the intro's end
	if v := s.Song(); v.Current != "intro" || !v.Hold {
		t.Fatalf("held: %+v", v)
	}
	s.HoldSection()
	if err := s.GotoSection("verse", true); err != nil {
		t.Fatal(err)
	}
	play(s, 2.1)
	if v := s.Song(); v.Current != "verse" {
		t.Fatalf("Alt+} to the verse: %+v", v)
	}
	if err := s.GotoSection("bridge", false); err == nil {
		t.Error("a section that is not there")
	}
	play(s, 2)
	if v := s.Song(); v.Current != "intro" || !s.Running() {
		t.Errorf("song repeat goes round: %+v", v)
	}
}

// A render plays a song's sections too.
func TestRenderPlaysTheSong(t *testing.T) {
	code := "// bpm 240\n// section a 1 bar: tone\n// section b 1 bar: other\n" +
		"tone: sin 440 >> mul 0.3\nother: sin 660 >> mul 0.3"
	var out []float32
	if _, err := Render(engine.New(), testCache, code, 2.5, func(b []float32) error { out = append(out, b...); return nil }); err != nil {
		t.Fatal(err)
	}
	// a bar is a second: a tone for one, the other for one, then silence
	peak := func(from, to float64) (p float32) {
		for _, x := range out[int(from*engine.SampleRate)*2 : int(to*engine.SampleRate)*2] {
			p = max(p, x, -x)
		}
		return p
	}
	if peak(0.2, 0.8) < 0.05 || peak(1.2, 1.8) < 0.05 || peak(2.2, 2.5) > 0.01 {
		t.Errorf("peaks %v %v %v", peak(0.2, 0.8), peak(1.2, 1.8), peak(2.2, 2.5))
	}
}

// A song added while a set plays is not said to be in its first section
// until that section is heard.
func TestSongStartsWhenHeard(t *testing.T) {
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	s.SetChangeOn(OnBar)
	s.Run("// bpm 120\no: sin 440 >> mul 0.1", 1)
	play(s, 1.0) // half a bar in
	s.Run("// bpm 120\n// section a 1 bar: o\no: sin 440 >> mul 0.1", 2)
	play(s, 0.6) // the song waits for the bar at 2 s
	if v := s.Song(); v.Current != "" {
		t.Errorf("before its bar: %+v", v)
	}
	play(s, 0.6)
	if v := s.Song(); v.Current != "a" {
		t.Errorf("after its bar: %+v", v)
	}
}

// What rings on at a song's end dies away, and is not cut; no part plays
// on with it, and then the set stops. Run while it rings, the song begins
// again.
func TestTheEndRingsOut(t *testing.T) {
	const code = "// bpm 240\n// section a 1 bar: tone\n// bus hall reverb room 0.9\n// tone sends 0.6 to hall\ntone: sin 440 >> mul 0.3"
	var out []float32
	if _, err := Render(engine.New(), testCache, code, 6, func(b []float32) error { out = append(out, b...); return nil }); err != nil {
		t.Fatal(err)
	}
	level := func(from, to float64) float64 {
		s, n := 0.0, 0
		for _, x := range out[int(from*engine.SampleRate)*2 : int(to*engine.SampleRate)*2] {
			s, n = s+float64(x)*float64(x), n+1
		}
		return math.Sqrt(s / float64(n))
	}
	a, b, c, d := level(.5, .9), level(1.1, 1.3), level(2, 2.2), level(5.3, 5.9)
	if b < a/300 || b > a/2 || c >= b || c < 1e-6 || d > 1e-6 {
		t.Errorf("playing %g, then %g, %g and at last %g", a, b, c, d)
	}

	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	s.Run(code, 1)
	play(s, 1.6)
	if v := s.Song(); v.Current != "" || v.Next != "the end" || !s.Running() {
		t.Errorf("as it rings: %+v", v)
	}
	if s.GotoSection("a", false) == nil {
		t.Error("a song that is over goes to a section")
	}
	s.Run(code, 1)
	play(s, 0.5)
	if v := s.Song(); v.Current != "a" {
		t.Errorf("run as it rings: %+v", v)
	}
	play(s, 5.5)
	if s.Running() {
		t.Error("it never stops")
	}
}
