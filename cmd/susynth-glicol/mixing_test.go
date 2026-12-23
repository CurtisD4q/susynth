package main

import (
	"regexp"
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/glicol"
)

// Every line the mixing guide gives is one that a set takes.
func TestMixingLinesHold(t *testing.T) {
	code := "// bpm 120\n"
	n := 0
	for _, l := range strings.Split(mixingText, "\n") {
		if m := regexp.MustCompile(`^     (// .*?)(?:   .*)?$`).FindStringSubmatch(l); m != nil {
			n++
			if strings.HasPrefix(m[1], "// keys through eq") && strings.Contains(code, "keys through eq") {
				continue
			}
			code += m[1] + "\n"
		}
	}
	code += "kick: seq 60 60 >> sp \\808bd >> mul 0.5\nbass: seq 33 >> sawsynth 0.01 0.2 >> mul 0.3\nkeys: seq 60 >> trisynth 0.01 0.2 >> mul 0.3\n"
	set := glicol.Parse(code)
	if wrong := glicol.Mistakes(code); len(wrong) > 0 || n < 7 || len(set.Ducks) != 1 {
		t.Errorf("%d lines, %v, ducks %v\n%s", n, wrong, set.Ducks, code)
	}
}
