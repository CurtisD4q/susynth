package glicol

import (
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/plan"
)

// A part written into a set changes the lines that are its own and the
// sections it plays in, and not a letter of the rest.
func TestAPartLeavesTheRestAlone(t *testing.T) {
	const text = "tempo: 120\nkey: C major\nsection a 2 bars\nparts: bass lead\nchords: C\nsection b 2 bars\nparts: bass\nchords: F\n" +
		"part bass\nsound: saw, warm, decay 200 ms\nrange: C2 to C3\nrhythm: R _\npart lead\nsound: bell, glassy\nrange: C5 to C6\nrhythm: x _\nnotes: tones\n"
	p, problems := plan.Read(text)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	mine := "// a song of mine\n// bpm 120\n// glicol: fixed\n// section a 2 bars: hum lead\n// a key +2\n// section b 2 bars: hum\n// section c 1 bar: hum\n\n" +
		"// hum lead sends 0.2 to wet\n// bus wet reverb room 0.5\n// lead plays voice ah\n// pattern old: 72 _ 74 _\n// lead in a: old\n" +
		"hum: saw 55.0   >> mul 0.1 // just so\nlead: seq 72 >> sawsynth 0.1 0.2\n"
	if _, _, err := AddPart(mine, p, "lead", false); err == nil {
		t.Error("lead is there, and was written over unasked")
	}
	got, parts, err := AddPart(mine, p, "bass", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 1 || parts["bass"] == nil {
		t.Errorf("%v", parts)
	}
	for _, l := range strings.Split(mine, "\n") {
		if !strings.Contains(l, "section ") && !strings.Contains(got, l+"\n") {
			t.Errorf("%q is gone from\n%s", l, got)
		}
	}
	for _, want := range []string{"// section a 2 bars: hum lead bass\n", "// section b 2 bars: hum bass\n", "// section c 1 bar: hum\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	got, _, err = AddPart(got, p, "lead", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"voice ah", "pattern old", "seq 72 >> sawsynth", "in a: old"} {
		if strings.Contains(got, gone) {
			t.Errorf("the old lead's %q is left in\n%s", gone, got)
		}
	}
	for _, stays := range []string{"// hum lead sends 0.2 to wet\n", "hum: saw 55.0   >> mul 0.1 // just so\n", "// lead plays tone bell"} {
		if !strings.Contains(got, stays) {
			t.Errorf("no %q in\n%s", stays, got)
		}
	}
	for set, want := range map[string]string{
		strings.Replace(mine, "bpm 120", "bpm 121", 1):                   "121 bpm and the plan at 120",
		strings.Replace(mine, "// glicol: fixed\n", "", 1):               "glicol: fixed",
		strings.Replace(mine, "section b 2 bars", "section b 3 bars", 1): "3 bars in the set and 2 in the plan",
	} {
		if _, _, err := AddPart(set, p, "bass", false); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
}

// A section that no part was in until now goes where the song has it, and
// not at the end.
func TestASectionComesInItsPlace(t *testing.T) {
	text := "tempo: 120\nkey: C major\norder: a b c b\n"
	for _, x := range []string{"a 1 bar\nparts: one", "b 1 bar\nparts: two\nlevel: -3 dB", "c 1 bar\nparts: one"} {
		text += "section " + x + "\nchords: C\n"
	}
	for _, x := range []string{"one", "two"} {
		text += "part " + x + "\njob: bass\nsound: saw, warm, decay 200 ms\nrange: C2 to C3\nrhythm: R\n"
	}
	p, problems := plan.Read(text)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	code := ""
	for _, n := range []string{"one", "two"} {
		var err error
		if code, _, err = AddPart(code, p, n, false); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	for _, s := range SongOf(code).Sections {
		got = append(got, s.Name)
	}
	if strings.Join(got, " ") != "a b c b2" {
		t.Errorf("%v in\n%s", got, code)
	}
}
