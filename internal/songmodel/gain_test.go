package songmodel

import (
	"reflect"
	"testing"

	"github.com/susynth/susynth-glicol/internal/lang"
	"github.com/susynth/susynth-glicol/internal/score"
)

func TestGainLines(t *testing.T) {
	for _, mark := range marks {
		lines := under(mark, "lead gain +6 dB", "pad gain -3", "lead GAIN 9.5db", "ghost gain 4", "pad gain 40", "~mod gain 1", "the gain is high", "lead gain loud")
		want := []Gain{{"lead", 9.5, 3}, {"pad", 24, 5}, {"ghost", 4, 4}, {"~mod", 1, 6}}
		if got := Gains(lines); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: gains %v", mark, got)
		}
		has := func(p string) bool { return p == "lead" || p == "pad" || p == "~mod" }
		got := GainMistakes(lines, Words{Mark: mark, Part: "loop"}, has)
		wrong := []lang.Mistake{
			{Line: 4, Text: mark + " ghost gain 4: there is no loop called ghost"},
			{Line: 5, Text: mark + " pad gain 40: a gain goes from -24 to +24 dB, so this one plays at 24 dB"},
		}
		if !reflect.DeepEqual(got, wrong) {
			t.Errorf("%s: mistakes %+v", mark, got)
		}
	}
	if IsGain("lead gain loud") || IsGain("gain 3") || !IsGain("Lead gain -2.5DB") {
		t.Errorf("IsGain")
	}
}

func TestLevelLines(t *testing.T) {
	for text, want := range map[string]struct {
		part  string
		value float64
	}{"bass level 0.8": {"bass", 0.8}, "~x   level  1": {"~x", 1}, "a_1 level .5": {"a_1", 0.5}} {
		if p, v, ok := ReadLevel(score.Line{No: 1, Text: text}); !ok || p != want.part || v != want.value || !IsLevel(text) {
			t.Errorf("%q: %q %v %v", text, p, v, ok)
		}
	}
	for _, text := range []string{"bass level", "Bass level 1", "bass level -1", "bass level 1 dB", "level 1", "the bass level 1"} {
		if _, _, ok := ReadLevel(score.Line{Text: text}); ok || IsLevel(text) {
			t.Errorf("%q is read as a level", text)
		}
	}
}
