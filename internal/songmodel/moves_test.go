package songmodel

import (
	"reflect"
	"testing"

	"github.com/susynth/susynth-glicol/internal/score"
)

func TestMoveLines(t *testing.T) {
	for _, mark := range marks {
		lines := under(mark,
			"move 1 level drums 0.75",
			"move 2.5 filter bass 1200 over 1",
			"move 4 mute keys on",
			"move 4 mixer volume 0.8 over 2",
			`move 6 set "Surge XT" "Cutoff" 0.4 over 1`,
			"move 16 snapshot chorus",
			"bass level 0.8",
			"move 1 level drums NaN", "move 1 mute keys 1", "move 1 level drums 1 over -1", "move 1 snapshot a b", "move fast", "a word")
		want := []Move{
			{Beat: 1, Kind: "level", Name: "drums", Value: 0.75, Line: 1},
			{Beat: 2.5, Kind: "filter", Name: "bass", Value: 1200, Over: 1, Line: 2},
			{Beat: 4, Kind: "mute", Name: "keys", Value: 1, Line: 3},
			{Beat: 4, Kind: "mixer", Name: "volume", Value: 0.8, Over: 2, Line: 4},
			{Beat: 6, Kind: "set", Name: "Surge XT", Control: "Cutoff", Value: 0.4, Over: 1, Line: 5},
			{Beat: 16, Kind: "snapshot", Name: "chorus", Line: 6},
			{Kind: "level", Name: "bass", Value: 0.8, Line: 7},
		}
		got := Moves(lines)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: %+v", mark, got)
		}
		// each move line is written as it was read
		for i, m := range got[:6] {
			if m.Says() != lines[i].Text {
				t.Errorf("%s: %q is written %q", mark, lines[i].Text, m.Says())
			}
			if again, ok := ReadMove(score.Line{No: m.Line, Text: m.Says()}); !ok || again != m {
				t.Errorf("%s: %q is read back %+v", mark, m.Says(), again)
			}
		}
		if got := Targets(got); !reflect.DeepEqual(got, []string{"level drums", "filter bass", "mute keys", "mixer volume", `set "Surge XT" "Cutoff"`, "level bass"}) {
			t.Errorf("%s: targets %q", mark, got)
		}
	}
}

func TestWhereAControlIs(t *testing.T) {
	moves := MovesOn([]Move{
		{Beat: 8, Kind: "level", Name: "a", Value: 1, Over: 4},
		{Beat: 0, Kind: "level", Name: "a", Value: 0.5},
		{Beat: 2, Kind: "level", Name: "b", Value: 0.1},
	}, "level a")
	for beat, want := range map[float64]float64{0: 0.5, 7.9: 0.5, 10: 0.75, 12: 1, 99: 1} {
		if v, ok := ValueAt(moves, beat); !ok || v != want {
			t.Errorf("at %v: %v %v, want %v", beat, v, ok, want)
		}
	}
	if _, ok := ValueAt(moves[1:], 3); ok {
		t.Errorf("a control is somewhere before its first move")
	}
}

func TestAControlAsTyped(t *testing.T) {
	w := Words{Mark: "#", Part: "loop"}
	for typed, want := range map[string]Move{
		"level drums":             {Kind: "level", Name: "drums"},
		" mixer volume ":          {Kind: "mixer", Name: "volume"},
		`set "Surge XT" "Cutoff"`: {Kind: "set", Name: "Surge XT", Control: "Cutoff"},
	} {
		if m, err := ReadTarget(typed, w); err != nil || m != want {
			t.Errorf("%q: %+v %v", typed, m, err)
		}
	}
	for _, typed := range []string{"", "level", "level a b", "volume 1", `set "a"`, `set "a" "b" 3`} {
		if _, err := ReadTarget(typed, w); err == nil || err.Error() != `a control is level LOOP, filter LOOP, mute LOOP, mixer CONTROL or set "PLUG-IN" "CONTROL"` {
			t.Errorf("%q: %v", typed, err)
		}
	}
	for _, bad := range []Move{{Kind: "level", Name: "a", Value: 1.6}, {Kind: "filter", Name: "a", Value: 5}, {Kind: "level", Name: "a", Beat: -1}, {Kind: "level", Name: "a", Over: -1}} {
		if CheckMove(bad, w) == nil {
			t.Errorf("%+v is a move that can be made", bad)
		}
	}
	if err := CheckMove(Move{Kind: "level", Value: 2}, w); err == nil || err.Error() != "a level is from 0 to 1.5 (1 is as the loop is)" {
		t.Errorf("%v", err)
	}
	if CheckMove(Move{Kind: "level", Name: "a", Value: 1.5, Beat: 4, Over: 2}, w) != nil {
		t.Errorf("a good move is refused")
	}
}
