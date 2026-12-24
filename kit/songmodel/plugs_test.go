package songmodel

import (
	"reflect"
	"strings"
	"testing"
)

func TestPlugLines(t *testing.T) {
	isFX := func(name string) bool { return name == "reverb" }
	for _, mark := range marks {
		lines := under(mark,
			`lead plays Surge XT preset Warm Pad`, `lead through reverb room 0.8`, `lead through Dragonfly Hall off`,
			`keys plays sfz piano`, `pad plays voice ah oo`, `pad through Comp sidechain kick`,
			`melody through MaGigaverb; a choir-like pad.`,
			`set "Surge XT" "Filter 1 Cutoff" 0.42`, `set Dexed Volume 1`,
			`lfo "Surge XT" "Cutoff" sine 4 beats depth 0.3`, `lfo "surge xt" "cutoff" Saw 2 beats depth 1`,
			`lfo "Kars" "Mix" wobble 4 beats depth 0.3`, `lfo "Kars" "Mix" sine 0 beats depth 0.3`, `lfo "Kars"`)
		plugs, prosed, copies := Plugs(lines, isFX)
		if len(plugs) != 6 || !reflect.DeepEqual(prosed, []int{7}) || copies != nil {
			t.Fatalf("%s: plugs %+v, prose %v, copies %v", mark, plugs, prosed, copies)
		}
		if u := plugs[0]; u.Part != "lead" || u.Effect || u.Name != "Surge XT" || u.Preset != "Warm Pad" || u.Line != 1 {
			t.Errorf("%s: %+v", mark, u)
		}
		if u := plugs[1]; !u.Builtin || !u.Effect || u.Name != "reverb" || u.Opts["room"] != 0.8 {
			t.Errorf("%s: %+v", mark, u)
		}
		if !plugs[2].Off || plugs[2].Name != "Dragonfly Hall" || !plugs[3].SFZ || plugs[3].Name != "piano" || !plugs[4].Voice || plugs[5].Key != "kick" || plugs[5].Name != "Comp" {
			t.Errorf("%s: %+v", mark, plugs[2:])
		}
		if got := PlugSays("lead", "Surge XT", false, "Warm Pad"); got != lines[0].Text {
			t.Errorf("%s: says %q", mark, got)
		}
		w := Words{Mark: mark, Part: "loop"}
		if m := ProseMistakes(prosed, w); len(m) != 1 || m[0].Line != 7 || !strings.Contains(m[0].Text, "a loop's name") {
			t.Errorf("%s: %+v", mark, m)
		}
		sets := PlugSets(lines)
		if !reflect.DeepEqual(sets, []PlugSet{{Plug: "Surge XT", Control: "Filter 1 Cutoff", Value: 0.42, Line: 8}}) || PlugSetSays("Surge XT", "Filter 1 Cutoff", 0.42) != lines[7].Text {
			t.Errorf("%s: sets %+v", mark, sets)
		}
		lfos := LFOs(lines)
		if !reflect.DeepEqual(lfos, []LFO{{Plug: "surge xt", Control: "cutoff", Shape: "saw", Beats: 2, Depth: 1, Line: 11}}) {
			t.Errorf("%s: lfos %+v", mark, lfos)
		}
		if got := lfos[0].Says(); got != `lfo "surge xt" "cutoff" saw 2 beats depth 1` {
			t.Errorf("%s: says %q", mark, got)
		}
		bad := LFOMistakes(lines, under(mark, `lfo Kars Mix sine 4 beats depth 1`, `lfo is a word`), w)
		if len(bad) != 4 || bad[0].Line != 12 || !strings.Contains(bad[0].Text, "wobble is not a shape") || !strings.Contains(bad[1].Text, "0 beats is not how long") ||
			!strings.HasPrefix(bad[2].Text, mark+` lfo "Kars" is not read: a control moves by itself with `+mark+" lfo ") || bad[3].Line != 1 {
			t.Errorf("%s: %+v", mark, bad)
		}
	}
}

func TestPlugCopies(t *testing.T) {
	lines := under("#", `c1 plays Kars`, `c2 plays Kars#2`, `c3 plays Kars#3`, `d plays Solo#2`)
	lines[1].No, lines[2].No = 1, 1 // one line for three parts
	_, _, copies := Plugs(lines, func(string) bool { return false })
	if !reflect.DeepEqual(copies, map[string][]string{"kars": {"Kars#2", "Kars#3"}}) {
		t.Errorf("copies %v", copies)
	}
}
