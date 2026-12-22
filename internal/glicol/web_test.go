package glicol

import (
	"strings"
	"testing"
)

func TestWeb(t *testing.T) {
	code := "// bpm 90\n// glicol: fixed\n// lead plays voice ah ee tenor\n// lead gain +6\n// bass plays Nekobi\n" +
		"lead: speed 0.5 >> seq 57 _ 60_62 >> sawsynth 0.05 0.6 >> mul 0.3\nbass: seq 36 >> sawsynth 0.01 0.2"
	got, notes := Web(code)
	for _, want := range []string{
		"##setBPM(90)#",
		// three notes and two vowels: the seq twice over, at half its speed
		"~lead_ah_t: speed 0.25 >> seq 57 _ _ _ _ _ _ _ 62 _ _ _ _ _ _ 60 _ _\n",
		"~lead_ee_t: speed 0.25 >> seq _ _ _ _ _ _ 60 _ _ 57 _ _ _ _ _ _ _ 62\n",
		"~lead_ah: saw ~lead_ah_p >> mul ~lead_ah_e\n",
		"\nlead: ~lead_ah_1 >> add ",
		"// bass plays Nekobi\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	for _, not := range []string{"plays voice", "gain", "fixed", "mul 0.3"} {
		if strings.Contains(got, not) {
			t.Errorf("%q is left in\n%s", not, got)
		}
	}
	if len(notes) != 2 || notes[0].Line != 2 || notes[1].Line != 5 {
		t.Errorf("notes: %v", notes)
	}
	// a chain that is not a seq and a synth is left, and said
	odd := "// a plays voice\na: ~t >> sawsynth 0.1 0.2\n~t: seq 60"
	if got, notes := Web(odd); got != odd || len(notes) == 0 {
		t.Errorf("%v\n%s", notes, got)
	}
}
