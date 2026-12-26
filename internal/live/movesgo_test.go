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
