package songmodel

import (
	"reflect"
	"testing"

	"github.com/susynth/susynth-glicol/internal/lang"
)

func TestRecordAndFitLines(t *testing.T) {
	for _, mark := range marks {
		lines := under(mark,
			`record \take 4 beats`, `record \riff 8 beats from lead`, `record \long 100 beats`, `record \b 1 beat from ghost`,
			`fit \guitar 4 beats`, `fit \vocal 8 beats tones`, `fit \take to 16ths`, `fit \loop to 8ths at 60%`,
			`fit \x 4 beats sideways`, `fit \y 200 beats`, `record take 4 beats`, `fit in`)
		takes := Takes(lines)
		want := []Take{{Name: "take", Beats: 4, Line: 1}, {Name: "riff", Beats: 8, From: "lead", Line: 2}, {Name: "long", Beats: 100, Line: 3}, {Name: "b", Beats: 1, From: "ghost", Line: 4}}
		if !reflect.DeepEqual(takes, want) {
			t.Fatalf("%s: takes %+v", mark, takes)
		}
		fits, bad := Fits(lines)
		if len(fits) != 5 || fits[0].Name != "guitar" || fits[0].Beats != 4 || fits[0].Line != 5 || !fits[1].Tones || fits[2].Grid != 0.25 || fits[3].Pull != 0.6 || !reflect.DeepEqual(bad, []int{9}) {
			t.Fatalf("%s: fits %+v, bad %v", mark, fits, bad)
		}
		missing := func(p string) string {
			if p == "ghost" {
				return "no such loop"
			}
			return ""
		}
		got := TakeMistakes(takes, fits, bad, Words{Mark: mark, Part: "loop"}, missing)
		wrong := []lang.Mistake{
			{Line: 3, Text: `record \long: from a beat to 64 beats`},
			{Line: 4, Text: `record \b: no such loop`},
			{Line: 9, Text: "a fit line is " + mark + ` fit \NAME 4 beats, then tones for a melody, then to 16ths (4ths, 8ths, 32nds, triplets) for its hits to be moved there, at 60% for part of the way`},
			{Line: 8, Text: `fit \loop: say how many beats it is (` + mark + ` fit \loop 4 beats to 16ths); only a recording the set makes is known`},
			{Line: 10, Text: `fit \y: from a beat to 64 beats`},
		}
		if !reflect.DeepEqual(got, wrong) {
			t.Errorf("%s: %+v", mark, got)
		}
	}
}
