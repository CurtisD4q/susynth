package live

import (
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
)

// Events tells what a set does: its chains, each note and where it lights,
// a section starting, a change run halfway and what the log says.
func TestEvents(t *testing.T) {
	code := "// bpm 120\n// section a 1 bar: kick\nkick: seq 60 _ 60 _ >> bd 0.1\nhat: seq 60 60 60 60 >> hh 0.02"
	then := code + "\n// bus space revrb"
	lines, err := Events(engine.New(), testCache, code, 2, then)
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(lines, "\n")
	for _, want := range []string{"0 ran lines 1-4", "chains kick hat", "section a", "note kick 60.00 bd lights 3:10-12 60",
		"ran lines 1-5", "log line 5: bus space: there is no effect called revrb (did you mean reverb?)"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
}

// A set's ##...# JavaScript moves its code about as it runs; what lights
// up, and the line a refusal names, is still where it is written.
func TestJavaScriptKeepsPlaces(t *testing.T) {
	code := "##\nwindow.n = 60;\nreturn \"\"\n#\nkick: seq ##n# _ ##n# _ >> sp \\808bd >> mul 0.5\n"
	lines, err := Events(engine.New(), testCache, code, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(lines, "\n")
	if !strings.Contains(all, "lights 5:10-14 ##n#") || !strings.Contains(all, "lights 5:17-21 ##n#") {
		t.Errorf("the steps light elsewhere:\n%s", all)
	}
	s := New(engine.New(), testCache)
	defer s.Close()
	ns := s.Check("##\nwindow.n = 1;\nreturn \"\"\n#\na: sin ##n*220# >> nosuch 3\n")
	if len(ns) == 0 || ns[0].Line != 5 {
		t.Errorf("the refusal names line %v, want 5", ns)
	}
}
