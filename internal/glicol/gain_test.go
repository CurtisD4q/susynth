package glicol

import (
	"strings"
	"testing"
)

func TestGainLines(t *testing.T) {
	code := "// lead gain +6 dB\n// pad gain -3\n// lead gain 9.5db\n// a b gain 2\n// ghost gain 4\n// lead gain 40\nlead: seq 60 >> sawsynth 0.01 0.1\npad: seq 60 >> sawsynth 0.01 0.1\na: sin 1\nb: sin 2"
	got := map[string]float64{}
	for _, g := range Gains(code) {
		got[g.Chain] = g.DB
	}
	if got["lead"] != 24 || got["pad"] != -3 || got["a"] != 2 || got["b"] != 2 || len(got) != 5 {
		t.Errorf("gains: %v", got)
	}
	var said []string
	for _, m := range Mistakes(code) {
		said = append(said, m.Text)
	}
	all := strings.Join(said, "\n")
	if !strings.Contains(all, "no chain called ghost") || !strings.Contains(all, "plays at 24 dB") {
		t.Errorf("mistakes:\n%s", all)
	}
	if m := Mistakes("// lead gain loud\nlead: sin 1"); len(m) != 1 || !strings.Contains(m[0].Text, "// CHAIN gain DB") {
		t.Errorf("a gain line not read should say how one reads: %v", m)
	}
}
