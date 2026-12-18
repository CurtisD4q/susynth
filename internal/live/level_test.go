package live

import (
	"math"
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/glicol"
)

// What a set says of one note (how hard, how long) goes with that note
// wherever its notes go; a note it says nothing of is as it always was.
func TestWhatTheSetSaysOfANoteGoesWithIt(t *testing.T) {
	const bar = 2 * engine.SampleRate // 120 bpm
	f := &feed{sentBPM: 120, anchors: map[string]int64{"lead": 0}, steps: map[string]glicol.Steps{
		"lead": {Speed: 1, Name: glicol.Span{Line: 1, From: 0, To: 4, Text: "lead"}, Steps: []glicol.Step{
			{At: 0, Note: 60, Span: glicol.Span{Line: 1, From: 10, To: 12, Text: "60"}},
			{At: 0.25, Note: 62, Span: glicol.Span{Line: 1, From: 13, To: 15, Text: "62"}, Level: 0.5},
			{At: 0.5, Note: 64, Span: glicol.Span{Line: 1, From: 16, To: 18, Text: "64"}, Level: 0.9, Beats: 2},
		}},
	}}
	for _, c := range []struct {
		at            int64
		note          float64
		level, length float64
		text          string
	}{
		{0, 60, 0, 0.3, "60"},
		{bar / 4, 62, 0.5, 0.3, "62"},
		{bar / 2, 64, 0.9, 1, "64"},       // two beats at 120 are a second
		{bar + bar/2, 64, 0.9, 1, "64"},   // and again, the next time round
		{3 * bar / 4, 67, 0, 0.3, "lead"}, // a note no step names: nothing is said of it
	} {
		cn := engine.ChainNote{Chain: "lead", Note: c.note, Length: 0.3}
		f.light(&cn, "lead", c.at)
		if cn.Level != c.level || math.Abs(cn.Length-c.length) > 1e-9 || cn.Text != c.text {
			t.Errorf("at %d: level %v length %v lit %q, want %v %v %q", c.at, cn.Level, cn.Length, cn.Text, c.level, c.length, c.text)
		}
	}
}

// Nothing says a note's level yet, so no set's notes have one: the notes
// written down in testdata/sound.txt (the corpus tests) are told as they were.
func TestNoSetGivesItsNotesALevelYet(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol")
	}
	played, _, _, err := Collect(engine.New(), testCache, "// bpm 120\nlead: seq 60 62 64 65 >> sawsynth 0.01 0.1 >> mul 0.2", 2)
	if err != nil || len(played) < 4 {
		t.Fatalf("%d notes, %v", len(played), err)
	}
	for _, p := range played {
		if p.Level != 0 || p.Length == 0 {
			t.Errorf("%+v", p)
		}
	}
}
