package live

import (
	"testing"

	"github.com/CurtisD4q/susynth/internal/glicoltest"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/music"
)

// What Alt+y writes plays in Glicol as it is: nothing refused, nothing
// said against it, heard on both sides and well under full scale.
func TestChordsAndScalesPlay(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol")
	}
	texts := []string{"Cm7", "Am F C G", "C13 Dm/A G5", "D dorian", "F# blues @2"}
	if raceOn {
		texts = []string{"Am F C G", "D dorian"} // chords and a scale: the rest run without the race detector
	}
	writes, ok := lang.As[lang.NoteWriter](glicoltest.Lang())
	if !ok {
		t.Fatal("Glicol writes no notes")
	}
	for _, text := range texts {
		what, err := music.Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		var code string
		if what.Scale != nil {
			code = writes.ScaleCode("scale", text, what.Scale.Notes)
		} else {
			var chords [][]int
			for _, c := range what.Chords {
				chords = append(chords, c.Notes)
			}
			code = writes.ChordsCode("chords", text, chords)
		}
		out, notes, _ := render(t, code, 4)
		for _, n := range notes {
			if n.Kind == "err" || n.Warn {
				t.Errorf("%s, line %d: %s\n%s", text, n.Line, n.Text, code)
			}
		}
		if p := peak(out); p < 0.05 || p > 0.7 {
			t.Errorf("%s: peak %.3f, want it heard and well under full scale\n%s", text, p, code)
		}
	}
}
