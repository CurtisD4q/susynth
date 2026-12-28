package live

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
)

// The moves of a set go when it does: a song's last one, which turns the
// sound off, does not fall on the set that plays after it, nor on the same
// song where the line is another by then. Those of a set that is run again
// with its moves as they were go on.
func TestASetsMovesGoWithIt(t *testing.T) {
	const beat = "// bpm 240\nkick: seq 60 60 >> bd 0.1 >> mul 0.1\n"
	const ends = beat + "// move 4 mixer volume 0.5\n// move 12 mixer volume 0\n"
	for _, c := range []struct {
		what string
		then func(s *Seq)
		want float64
	}{
		{"nothing changed", func(s *Seq) {}, 0},
		{"another line of it changed", func(s *Seq) { s.Run(strings.Replace(ends, "60 60", "60 48", 1), 0) }, 0},
		{"another set with no moves", func(s *Seq) { s.Run(beat, 0) }, 0.5},
		{"another set with moves", func(s *Seq) { s.Run(beat+"// move 0 mixer volume 0.8\n", 0) }, 0.8},
		{"its last move later", func(s *Seq) { s.Run(strings.Replace(ends, "move 12", "move 99", 1), 0) }, 0.5},
		{"another set mixed in", func(s *Seq) {
			if _, err := s.MixIn("// bpm 240\npad: saw 110 >> mul 0.05\n"); err != nil {
				t.Fatal(err)
			}
		}, 0.5},
	} {
		s := New(engine.New(), testCache)
		<-s.Ready()
		if err := s.Err(); err != nil {
			t.Fatal(err)
		}
		s.SetChangeOn(OnBar)
		s.Run(ends, 0)
		play(s, 1.5) // six beats: past the first move, and not the second
		c.then(s)
		play(s, 4)
		if got := s.Eng.Mixer().Controls()["volume"]; got != c.want {
			t.Errorf("%s: the volume is %g, want %g", c.what, got, c.want)
		}
		s.Close()
	}
}

// What a set's moves did to the mix ends with it: the next set, or the same song
// run again after its end, has the master, and the chains of the same name,
// where they were before the first move. What was changed by hand since stays.
func TestWhatMovesDidGoesWithTheirSet(t *testing.T) {
	const a = "// bpm 240\nkick: seq 60 60 >> bd 0.1 >> mul 0.1\n// move 1 mixer hpf 200\n// move 2 mixer volume 0.5\n// move 3 mixer volume 0\n// move 3 level kick 0.2\n// move 3 mute kick 1\n// move 3 filter kick 500\n"
	const b = "// bpm 240\nkick: seq 60 60 >> bd 0.1 >> mul 0.2\n"
	as := func(s *Seq, set int, code string) { s.OfSet(set); s.Run(code, 0) }
	for _, c := range []struct {
		what   string
		then   func(s *Seq)
		volume float64
	}{
		{"another set", func(s *Seq) { as(s, 2, b) }, 0.7},
		{"the same set, changed", func(s *Seq) { as(s, 1, a+"// it goes on\n") }, 0},
		{"another set after a stop", func(s *Seq) { s.Stop(false); as(s, 2, b) }, 0.7},
		{"the same set after a stop", func(s *Seq) { s.Stop(false); as(s, 1, b) }, 0.7},
		{"by hand before the other set", func(s *Seq) { s.Eng.SetMixer(engine.MixerSet{"volume": 0.4}); as(s, 2, b) }, 0.4},
		{"another set mixed in", func(s *Seq) {
			s.OfSet(2)
			if _, err := s.MixIn("// bpm 240\npad: saw 110 >> mul 0.05\n"); err != nil {
				t.Fatal(err)
			}
		}, 0.7},
	} {
		s := New(engine.New(), testCache)
		<-s.Ready()
		s.SetChangeOn(OnBar)
		s.Eng.SetMixer(engine.MixerSet{"volume": 0.7})
		as(s, 1, a)
		play(s, 1.5)
		if m := s.Eng.Mixer(); m.Amp != 0 || m.HPF != 200 {
			t.Fatalf("%s: the moves were not made: %+v", c.what, m)
		}
		c.then(s)
		play(s, 2)
		m := s.Eng.Mixer()
		if m.Amp != c.volume || (m.HPF == 0) == (c.volume == 0) {
			t.Errorf("%s: the volume is %g and the high-pass %g, want %g", c.what, m.Amp, m.HPF, c.volume)
		}
		for _, tr := range s.Eng.Snapshot().Tracks {
			if moved := tr.Mute || tr.Level != 1 || tr.LPF != 0; tr.Name == "kick" && moved != (c.volume == 0) {
				t.Errorf("%s: the kick is %+v", c.what, tr)
			}
		}
		s.Close()
	}
}

// Two sets whose move lines read the same have each its own: the second's fall
// on its own beats, and not where the first's were still to come.
func TestSetsWithTheSameMovesHaveEachItsOwn(t *testing.T) {
	const moves = "// move 0 mixer volume 0.9\n// move 4 mixer volume 0.5\n// move 12 mixer volume 0\n"
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	s.SetChangeOn(OnBar)
	s.OfSet(1)
	s.Run("// bpm 240\nkick: seq 60 60 >> bd 0.1 >> mul 0.1\n"+moves, 0)
	play(s, 1.25) // beat 5
	s.OfSet(2)
	s.Run("// bpm 240\npad: saw 110 >> mul 0.05\n"+moves, 0)                                          // it begins on beat 8
	for _, c := range []struct{ seconds, want float64 }{{1.25, 0.9}, {1, 0.5}, {1.25, 0.5}, {1, 0}} { // beats 10, 14, 19 and 23
		play(s, c.seconds)
		if got := s.Eng.Mixer().Amp; got != c.want {
			t.Errorf("at beat %g the volume is %g, want %g", s.Eng.BeatAt(int64(s.Eng.Now()*engine.SampleRate)), got, c.want)
		}
	}
}
