package modhost

import (
	"math"
	"testing"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// What a module says of a set made ready is held to what can be: the
// beat it counts from and its key go back into what the sequencer works
// out, and a step's numbers to the instrument that plays its note.
func TestASetMadeReadyIsHeldToWhatCanBe(t *testing.T) {
	good := lang.Readied{Made: true, Code: "o: sin 1", Section: "a", At: 128, Key: -songmodel.MaxKey}
	if got, ok := readied(&good); !ok || got != good {
		t.Errorf("a good one: %+v, %v", got, ok)
	}
	for what, change := range map[string]func(*lang.Readied){
		"a beat past any":       func(r *lang.Readied) { r.At = 1e300 },
		"a beat before any":     func(r *lang.Readied) { r.At = -1e300 },
		"a beat without end":    func(r *lang.Readied) { r.At = math.Inf(1) },
		"a beat that is no one": func(r *lang.Readied) { r.At = math.NaN() },
		"a key past any":        func(r *lang.Readied) { r.Key = songmodel.MaxKey + 1 },
		"a key before any":      func(r *lang.Readied) { r.Key = math.MinInt },
	} {
		bad := good
		change(&bad)
		if got, ok := readied(&bad); ok || got.Made {
			t.Errorf("%s was taken: %+v", what, got)
		}
	}

	step := lang.Step{At: 0.75, Note: 60, Span: lang.Span{Line: 2, From: 3, To: 5, Text: "60"}, Level: 1, Beats: 0.5, From: 48, Glide: 0.1}
	if !stepIn(step) || !stepIn(lang.Step{}) || !spanIn(step.Span, 2) || !spanIn(lang.Span{}, 1) {
		t.Error("a good step was not taken")
	}
	for what, change := range map[string]func(*lang.Step){
		"louder than all":        func(s *lang.Step) { s.Level = 1000 },
		"a level below none":     func(s *lang.Step) { s.Level = -1 },
		"a level that is no one": func(s *lang.Step) { s.Level = math.NaN() },
		"held for ever":          func(s *lang.Step) { s.Beats = 1e300 },
		"held for less than 0":   func(s *lang.Step) { s.Beats = -1 },
		"a slide for ever":       func(s *lang.Step) { s.Glide = math.Inf(1) },
		"a slide from no note":   func(s *lang.Step) { s.From = 1 << 40 },
		"a place past any":       func(s *lang.Step) { s.At = -1e300 },
		"a note past any":        func(s *lang.Step) { s.Note = math.MaxInt },
	} {
		bad := step
		change(&bad)
		if stepIn(bad) {
			t.Errorf("%s was taken: %+v", what, bad)
		}
	}
	for _, s := range []lang.Span{{Line: 3}, {Line: -1}, {Line: 1, From: -1}, {Line: 1, From: 4, To: 2}, {Line: 1, To: math.MaxInt}} {
		if spanIn(s, 2) {
			t.Errorf("a place that is not in two lines of code was taken: %+v", s)
		}
	}
}
