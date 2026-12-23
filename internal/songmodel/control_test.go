package songmodel

import (
	"reflect"
	"strings"
	"testing"
)

func TestTempoTimeAndLinkLines(t *testing.T) {
	for _, mark := range marks {
		lines := under(mark, `bpm 90`, `bpm: 140.5`, `time 3/4`, `time 0/4`, `time 6/8`, `bpm link`, `link bpm 5`, `link bpm 128`, `link bpm 90`)
		if v := Tempo(lines); v != 140.5 {
			t.Errorf("%s: tempo %v", mark, v)
		}
		if v := Tempo(under(mark, `bpm 140`, `bpm 5`)); v != 0 {
			t.Errorf("%s: a tempo no set can have reads as %v", mark, v)
		}
		if n, d := Time(lines); n != 6 || d != 8 {
			t.Errorf("%s: time %d/%d", mark, n, d)
		}
		if n, d := Time(nil); n != 4 || d != 4 {
			t.Errorf("%s: no time line gives %d/%d", mark, n, d)
		}
		if follows, v := Link(lines); !follows || v != 128 {
			t.Errorf("%s: link %v %v", mark, follows, v)
		}
		bad := TimeMistakes(lines, Words{Mark: mark, Part: "loop"})
		if len(bad) != 2 || bad[0].Line != 4 || !strings.HasPrefix(bad[0].Text, mark+" time 0/4: ") || bad[1].Line != 5 || !strings.Contains(bad[1].Text, "already") {
			t.Errorf("%s: %+v", mark, bad)
		}
	}
}

func TestMidiLines(t *testing.T) {
	for _, mark := range marks {
		w := Words{Mark: mark, Part: "loop"}
		lines := under(mark,
			`midi cc 74 sets ~cut 200 4000`, `midi cc 1 channel 2 sets ~f 1 0 0 1`, `midi note 36 next section`,
			`midi note 37 toggles pad`, `midi cc 20 level drums`, `midi cc 7 master`, `midi cc 74 plugin "Surge XT" "Cutoff"`,
			`midi note 40 section verse`, `midi note 41 hold`, `midi notes play lead`,
			`midi note 50 level drums`, `midi cc 200 master`, `midi cc 3 channel 17 master`, `midi cc 3 dances`, `midi cc 3 sets cut 1 2 3 4 5`)
		maps := MidiMaps(lines, w)
		if len(maps) != 14 {
			t.Fatalf("%s: %d maps: %+v", mark, len(maps), maps)
		}
		want := []MidiMap{
			{CC: true, Number: 74, Do: "sets", Part: "~cut", From: 200, To: 4000, Line: 1},
			{CC: true, Number: 1, Channel: 2, Do: "sets", Part: "~f", Node: 1, Param: 0, From: 0, To: 1, Line: 2},
			{Number: 36, Do: "next", Line: 3},
			{Number: 37, Do: "toggles", Part: "pad", Line: 4},
			{CC: true, Number: 20, Do: "level", Part: "drums", Line: 5},
			{CC: true, Number: 7, Do: "master", Line: 6},
			{CC: true, Number: 74, Do: "plugin", Plug: "Surge XT", Control: "Cutoff", Line: 7},
			{Number: 40, Do: "section", Section: "verse", Line: 8},
			{Number: 41, Do: "hold", Line: 9},
		}
		if !reflect.DeepEqual(maps[:9], want) {
			t.Errorf("%s: maps %+v", mark, maps[:9])
		}
		for i, m := range maps[:9] {
			if said := "midi " + m.What() + " " + m.Text(); i != 1 && said != lines[i].Text {
				t.Errorf("%s: %q says %q", mark, lines[i].Text, said)
			}
		}
		for i, say := range []string{"moved by a cc", "0 to 127", "1 to 16", "toggles LOOP", "sets wants a loop"} {
			if bad := maps[9+i].Bad; !strings.Contains(bad, say) || strings.Contains(strings.ToLower(bad), "chain") {
				t.Errorf("%s: %q: bad is %q", mark, lines[10+i].Text, bad)
			}
		}
		if plays := MidiPlays(lines); !reflect.DeepEqual(plays, []MidiPlay{{Part: "lead", Line: 10}}) {
			t.Errorf("%s: plays %+v", mark, plays)
		}
	}
}
