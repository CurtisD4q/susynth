package live

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// notesPlayed is what each chain plays from beat from to beat to: a line a
// note, in order, the set going out under the names it had. do is what is
// done at a beat, in quarters, on the way.
func notesPlayed(t *testing.T, on, code string, from, to float64, do map[float64]func(*Seq)) []string {
	t.Helper()
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	s.SetChangeOn(on)
	type note struct {
		at int64
		engine.ChainNote
	}
	var played []note
	s.feed.record = func(at int64, ns []engine.ChainNote) { // the engine is locked here
		for _, n := range ns {
			played = append(played, note{at + int64(n.Frame), n})
		}
	}
	s.Run(code, 0)
	for beat := 0.0; beat < to; beat += 0.25 {
		if f := do[beat]; f != nil {
			f(s)
		}
		play(s, 0.25*60/s.Eng.BPM())
	}
	for _, n := range s.Notes() {
		if n.Kind == "err" {
			t.Errorf("said: %s", n.Text)
		}
	}
	var out []string
	for _, n := range played {
		// a chain new to what plays begins with the block that reaches the
		// bar line, 128 frames before it at the most
		beat := math.Round(s.Eng.BeatAt(n.at)*24) / 24
		if beat < from || beat >= to {
			continue
		}
		out = append(out, fmt.Sprintf("%6.2f %s %.0f level %.2f for %.2f s, slid from %.0f, %q", beat, strings.TrimPrefix(n.Chain, engine.OldPrefix), n.Note, n.Level, n.Length, n.SlideFrom, n.Word))
	}
	slices.Sort(out)
	return out
}

// A set that is mixed out goes on playing the notes it played: those of
// the section it is in, in that section's key, as loud and as long, from
// where they were.
func TestASetMixedOutKeepsItsNotes(t *testing.T) {
	mix := func(code string) func(*Seq) {
		return func(s *Seq) {
			if _, err := s.MixIn(code); err != nil {
				t.Fatal(err)
			}
		}
	}
	const song = "// bpm 120\n// section a 1 bar: all\n// section b 60 bars: all\n"
	const lead = "\nlead: seq 60 62 64 65 >> sawsynth 0.01 0.1"
	const pad = "\npad: seq 60 60 >> sawsynth 0.01 0.1"
	for _, c := range []struct {
		name, old string
		on        string // when changes are heard, "": on the bar
		in        string // the set mixed in, "": one of no notes
		do        map[float64]func(*Seq)
		turns     bool // it needs a module that can turn a loop (lang.Turner)
	}{
		{name: "no song", old: "// bpm 120" + lead},
		{name: "levels and lengths", old: "// bpm 120\n// lead vel 100 50\n// lead len 0.5 0.25" + lead},
		{name: "a tempo whose bar is no whole number of blocks", old: "// bpm 126\n// lead vel 100 50" + lead, in: "// bpm 126\nnew: sig 0"},
		{name: "a section's key", old: song + "// b key +3" + lead + "\nkick: seq 60 _ 60 _ >> bd 0.1"},
		{name: "the first section's key", old: "// bpm 120\n// section a 60 bars: all\n// a key -5" + lead},
		{name: "a key that cannot be", old: song + "// b key +20\nlead: seq 60 120 >> sawsynth 0.01 0.1"},
		{name: "a key and a swing", old: song + "// b key +3\n// swing 66\nlead: seq 60 62 64 65 67 69 71 72 >> sawsynth 0.01 0.1"},
		{name: "a key and levels", old: song + "// b key +3\n// lead vel 100 50\n// lead len 0.5 0.25" + lead},
		{name: "a section's chords", old: song + "// chords C F\n// b chords Gm7\n// pad follows chords\n// bass follows roots" + pad + "\nbass: seq 36 >> sawsynth 0.01 0.1"},
		{name: "its chords, its key and their levels", old: song + "// chords C F\n// b chords Gm7\n// b key +2\n// pad follows chords\n// pad vel 127 64" + pad},
		{name: "chords of more than a bar", old: "// bpm 120\n// chords C | F | G | Am\n// pad follows chords" + pad},
		{name: "chords of more than a bar, from where the section has them", old: song + "// b chords Gm7 | Dm | Eb | F\n// pad follows chords" + pad},
		{name: "a section's pattern", old: song + "// pattern hook: 60 _ 67 _\n// lead in b: hook, up 12\n// b key -1\nlead: seq 72 >> sawsynth 0.01 0.1"},
		{name: "a drummer", old: song + "// drummer rock\n// b key +2\nkick: seq 60 >> bd 0.1\nsnare: seq 60 >> sn 0.1\nhat: seq 60 >> hh 0.02"},
		{name: "a slide", old: song + "// b key +2\n// lead slide 0.25" + lead},
		{name: "letters it picks from", old: song + "// b key +4\nlead: seq ~m ~m >> sawsynth 0.01 0.1\n~m: choose 60"},
		{name: "three-four time", old: "// bpm 120\n// time 3/4\n// section a 1 bar: all\n// section b 60 bars: all\n// b key +3\n// lead vel 100 50\nlead: seq 60 62 64 >> sawsynth 0.01 0.1", in: "// bpm 120\n// time 3/4\nnew: sig 0"},
		{name: "a set with a song of its own mixed in", old: song + "// b key +3\n// lead vel 100 50" + lead,
			in: "// bpm 120\n// section x 1 bar: all\n// section y 1 bar: all\n// y key +7\n// song repeat\nnew: sig 0"},
		{name: "changes heard at once", on: OnNow, old: song + "// b key +3\n// lead vel 100 50" + lead},
		{name: "a set mixed in while another goes out", old: "// bpm 120\nfirst: seq 48 >> sawsynth 0.01 0.1",
			do: map[float64]func(*Seq){1: mix(song + "// b key +3\n// chords C F\n// b chords Gm7\n// pad follows chords" + lead + pad)}},
		{name: "every chain whose name begins alike", old: "// bpm 120\n~t1: seq 60 62 >> sawsynth 0.01 0.1\n~t2: seq 48 >> sawsynth 0.01 0.1\nlead: seq 72 74 >> sawsynth 0.01 0.1\nout: mix ~t.. >> mul 0.5",
			in: "// bpm 120\n~m1: sig 0\nnew: mix ~m.."},
		{name: "letters it picks from, beside a song in another key", old: "// bpm 120\nlead: seq ~m ~m >> sawsynth 0.01 0.1\n~m: choose 60",
			in: "// bpm 120\n// section x 60 bars: all\n// x key +7\nnew: sig 0"},
		{turns: true, name: "a loop of two bars", old: "// bpm 120\npad: speed 0.5 >> seq 48 _ 55 60 >> sawsynth 0.01 0.1"},
		{turns: true, name: "a loop of four bars, mixed out inside a word, with levels", old: "// bpm 120\n// pad vel 100 50 80\n// pad len 0.5 0.25\npad: speed 0.25 >> seq 48 50 55 _ 60 62 _ 65_67 70 >> sawsynth 0.01 0.1"},
		{turns: true, name: "a loop of two bars, in a section with a key and a swing", old: song + "// b key +3\n// swing 66\npad: speed 0.5 >> seq 48 _ 55 60 48 50 _ 60 62 _ 65 67 48 _ 55 60 >> sawsynth 0.01 0.1"},
		{turns: true, name: "a loop of two bars in a chain not heard by itself", old: "// bpm 120\n~a: speed 0.5 >> seq 48 50 55 60 >> sawsynth 0.01 0.1\npad: mix ~a >> mul 0.5"},
		{turns: true, name: "loops beside chords of more than a bar", old: "// bpm 120\n// chords C | F | G | Am\n// pad follows chords\nbass: speed 0.25 >> seq 36 38 40 41 43 45 47 48 >> sawsynth 0.01 0.1" + pad},
		{name: "a loop that began when it was added", old: "// bpm 120\nkick: seq 60 >> bd 0.1",
			do: map[float64]func(*Seq){2: func(s *Seq) {
				s.Run("// bpm 120\nkick: seq 60 >> bd 0.1\npad: speed 0.5 >> seq 48 _ 55 60 >> sawsynth 0.01 0.1", 0)
			}}},
		{name: "run again in another key", old: song + "// b key +3" + lead,
			do: map[float64]func(*Seq){6: func(s *Seq) { s.Run(song+"// b key +5"+lead, 0) }}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, can := lang.As[lang.Turner](chosen.Reader()); c.turns && !can {
				t.Skip("the Glicol module the tests are run with begins such a loop from its top")
			}
			on, in, bar := c.on, c.in, 4.0
			if on == "" {
				on = OnBar
			}
			if in == "" {
				in = "// bpm 120\nnew: sig 0"
			}
			if strings.Contains(c.old, "3/4") {
				bar = 3
			}
			do := map[float64]func(*Seq){}
			for b, f := range c.do {
				do[b] = f
			}
			from, to := 2*bar, 8*bar // the bar it is mixed out in, too
			want := notesPlayed(t, on, c.old, from, to, do)
			do[2.5*bar] = mix(in)
			// run again while the two play, as an edit to it is
			do[5.5*bar] = func(s *Seq) { s.Run(in+"\nmore: sig 0", 0) }
			got := notesPlayed(t, on, c.old, from, to, do)
			first := func(l string) bool { return strings.Contains(l, " first ") } // it goes when a third comes in
			want, got = slices.DeleteFunc(want, first), slices.DeleteFunc(got, first)
			if len(want) == 0 {
				t.Fatal("it plays nothing: nothing is tried")
			}
			if !slices.Equal(got, want) {
				i := 0
				for i < min(len(got), len(want)) && got[i] == want[i] {
					i++
				}
				t.Errorf("mixed out it plays, of %d notes,\n%s\nand by itself, of %d,\n%s", len(got), strings.Join(got[i:min(i+6, len(got))], "\n"), len(want), strings.Join(want[i:min(i+6, len(want))], "\n"))
			}
		})
	}
}

// A chain that is new to a set already playing has the levels and the
// lengths the set gives it, as it has when the set is played from its start.
func TestAChainAddedWhileItPlaysHasItsLevels(t *testing.T) {
	const kick = "// bpm 120\nkick: seq 60 60 60 60 >> bd 0.1"
	for _, bpm := range []string{"120", "126", "90", "133.7"} {
		set := strings.Replace(kick, "120", bpm, 1)
		with := set + "\n// lead vel 100 50\n// lead len 0.5 0.25\nlead: seq 60 62 64 65 >> sawsynth 0.01 0.1"
		want := notesPlayed(t, OnBar, with, 8, 16, nil)
		got := notesPlayed(t, OnBar, set, 8, 16, map[float64]func(*Seq){5: func(s *Seq) { s.Run(with, 0) }})
		if len(want) != 16 || !slices.Equal(got, want) {
			t.Errorf("at %s, added it plays\n%s\nand from the start\n%s", bpm, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

// A section's own tempo stays as its set is mixed out by one that names
// none; one that does has the tempo.
func TestASectionsTempoIsKeptAsItIsMixedOut(t *testing.T) {
	for in, want := range map[string]float64{"new: sig 0": 150, "// bpm 100\nnew: sig 0": 100} {
		s := New(engine.New(), testCache)
		<-s.Ready()
		s.SetChangeOn(OnBar)
		s.Run("// bpm 120\n// section a 60 bars: all\n// a tempo 150\nlead: seq 60 62 64 65 >> sawsynth 0.01 0.1", 0)
		play(s, 1)
		if _, err := s.MixIn(in); err != nil {
			t.Fatal(err)
		}
		play(s, 3)
		s.Run(in+"\nmore: sig 0", 0)
		play(s, 1)
		if bpm := s.Eng.BPM(); bpm != want {
			t.Errorf("%q mixed in: it plays at %g, want %g", in, bpm, want)
		}
		s.Close()
	}
}
