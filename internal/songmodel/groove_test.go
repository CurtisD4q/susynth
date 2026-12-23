package songmodel

import (
	"reflect"
	"testing"

	"github.com/susynth/susynth-glicol/internal/lang"
	"github.com/susynth/susynth-glicol/internal/lang/langtest"
	"github.com/susynth/susynth-glicol/internal/score"
)

func TestGrooveLines(t *testing.T) {
	for _, mark := range marks {
		lines := under(mark,
			"swing 60", "hat swing 66.7% 16ths", "humanise 8 level 20", "pad humanize 0ms",
			"lead vel 127 - 64", "lead len 0.5 1 -", "kick swing 50",
			"swing 90", "ghost swing 55", "humanise 80", "lead vel 200", "lead len 100", "the swing of it")
		g := ReadGrooves(lines)
		for part, want := range map[string]Groove{
			"hat":  {Swing: 66.7, Unit: 16, Human: 8, HumanLevel: 20},
			"pad":  {Swing: 60, Unit: 8},
			"kick": {Swing: 50, Unit: 8, Human: 8, HumanLevel: 20},
			"lead": {Swing: 60, Unit: 8, Human: 8, HumanLevel: 20},
			"":     {Swing: 60, Unit: 8, Human: 8, HumanLevel: 20},
		} {
			if got := g.Of(part); got != want {
				t.Errorf("%s %q: %+v, want %+v", mark, part, got, want)
			}
		}
		if !reflect.DeepEqual(g.Vels, map[string][]float64{"lead": {1, 0, 64.0 / 127}}) || !reflect.DeepEqual(g.Lens, map[string][]float64{"lead": {0.5, 1, 0}}) {
			t.Errorf("%s: vels %v lens %v", mark, g.Vels, g.Lens)
		}
		has := func(p string) bool { return p != "ghost" }
		got := SwingMistakes(lines, Words{Mark: mark, Part: "loop"}, has)
		want := []lang.Mistake{
			{Line: 8, Text: mark + " swing 90: swing is from 50 (straight) to 75"},
			{Line: 9, Text: "swing: the code has no loop called ghost"},
			{Line: 10, Text: mark + " humanise 80: a note may be up to 50 ms off, and up to 50% quieter"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v", mark, got)
		}
		w := Words{Mark: mark, Part: "loop"}
		if VelMistake(lines[10], w) != mark+" lead vel 200: a level is from 1 to 127" || VelMistake(lines[4], w) != "" ||
			LenMistake(lines[11], w) != mark+" lead len 100: a length is from 1/64 of a beat to 64 beats" || LenMistake(lines[5], w) != "" {
			t.Errorf("%s: vel and len mistakes: %q %q", mark, VelMistake(lines[10], w), LenMistake(lines[11], w))
		}
	}
	if (Groove{Swing: 50, Unit: 8}).Straight() != true || (Groove{Swing: 58, Unit: 8}).Straight() || (Groove{Swing: 50, Human: 3}).Straight() {
		t.Errorf("Straight")
	}
	if g := (Grooves{}).Of("x"); g != (Groove{Swing: MinSwing, Unit: 8}) {
		t.Errorf("no grooves: %+v", g)
	}
}

func TestANumberIsFinite(t *testing.T) {
	for _, w := range []string{"NaN", "inf", "+Inf", "-Infinity", "x", ""} {
		if _, err := Number(w); err == nil {
			t.Errorf("%q is a number", w)
		}
	}
	if v, err := Number("-0.5"); err != nil || v != -0.5 {
		t.Errorf("-0.5: %v %v", v, err)
	}
	if _, ok := ReadPattern("1 NaN", 0, 10); ok {
		t.Errorf("a pattern with NaN is read")
	}
}

// A set in the toy language swings as a Glicol set does.
func TestAGrooveInAnotherLanguage(t *testing.T) {
	code := "# swing 62 16\nlead: 60 _ 64 67\n# lead vel 100 50\n"
	var lines []score.Line
	for _, c := range langtest.Taps.Read(code).Comments {
		lines = append(lines, score.Line{No: c.Line, Text: c.Text})
	}
	g := ReadGrooves(lines)
	if g.Of("lead") != (Groove{Swing: 62, Unit: 16}) || len(g.Vels["lead"]) != 2 {
		t.Errorf("%+v", g)
	}
}
