package songmodel

import (
	"math"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// What a set's comments say is read the same way in every language, from a
// set anyone may have written. Whatever they say, reading them ends without
// a panic, says nothing of lines the set does not have, and gives numbers
// that are numbers.
func FuzzComments(f *testing.F) {
	for _, seed := range []string{
		"bpm 128", "bpm nan", "bpm 1e300", "time 7/8\nsection a 4 bars: x y\na tempo 90\na key -3\nsong repeat",
		"section a 99999999999999999999 bars: x", "x level nan", "x level 1e300", "move 1e300 level x 1e300 over 1e300", "move -1 filter x -1",
		"x through reverb room 1e300 mix nan", "bus b echo phase 1e300\nx sends 1e300 to b\nx ducks under y 1e300 release nan",
		"record r 1e300\nfit r 1e300 tones", "x plays voice ah\nx plays sfz /dev/null\nx plays \\s in 99999999999 slices",
		"swing 1e300\nhumanise 1e300\nx vel 1 2 nan\nx len 0 -1", "lfo \"a\" \"b\" sine 1e300", "midi cc 999999 sets ~a 1e300 nan\nmidi note -1 next section",
		"chords Cm7 Fm7*999999999\nx follows tones", "set \"\" \"\" nan", "", "\x00", ":",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, said string) {
		if len(said) > 4000 {
			return
		}
		lines := strings.Split(said, "\n")
		r := lang.Reading{Parts: []lang.Part{{Name: "x", First: 1, Last: 1, Heard: true}, {Name: "y", First: 1, Last: 1, Heard: true}}}
		for i, l := range lines {
			r.Comments = append(r.Comments, lang.Comment{Line: i + 1, Text: l})
		}
		d := lang.Description{Name: "t", Kind: lang.Notes, CommentMark: "#", PartWord: "part", MinTempo: 20, MaxTempo: 999}
		s := SetOf("# "+strings.Join(lines, "\n# "), r, d, func(name string) bool { return name == "reverb" || name == "echo" })
		if s == nil {
			t.Fatal("no set")
		}
		if sec := s.Song.Seconds(120); math.IsNaN(sec) || sec < 0 {
			t.Fatalf("the song lasts %v seconds:\n%s", sec, said)
		}
		if s.Tempo != 0 && !(s.Tempo >= 20 && s.Tempo <= 999) {
			t.Fatalf("the tempo is %v:\n%s", s.Tempo, said)
		}
		for _, vs := range []map[string][]float64{s.Vels, s.Lens} {
			for part, v := range vs {
				for _, x := range v {
					if math.IsNaN(x) || math.IsInf(x, 0) || x < 0 {
						t.Fatalf("a note of %s has %v:\n%s", part, x, said)
					}
				}
			}
		}
	})
}
