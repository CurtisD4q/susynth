package glicol

import (
	"strings"
	"testing"
)

func TestWhatMidiPlaysAndMoves(t *testing.T) {
	code := "// section a 4 bars: all\n// midi notes play lead\n// midi cc 20 level lead\n// midi cc 21 filter bass\n// midi note 36 next section\n// midi cc 22 sets ~cut 1 0 200 4000\nlead: seq 60 >> sawsynth 0.01 0.1 >> lpf ~cut 1.0\nbass: seq 36 >> sawsynth 0.01 0.1\n~cut: sig 800\n"
	s := Parse(code)
	if ms := Mistakes(code); len(ms) != 0 {
		t.Fatalf("mistakes: %+v", ms)
	}
	if len(s.MidiPlays) != 1 || s.MidiPlays[0] != (MidiPlay{Part: "lead", Line: 2}) {
		t.Fatalf("plays: %+v", s.MidiPlays)
	}
	var texts []string
	for _, m := range s.MidiMaps {
		texts = append(texts, m.Text())
	}
	if got := strings.Join(texts, " | "); got != "level lead | filter bass | next section | sets ~cut 1 200 4000" {
		t.Errorf("maps: %s", got)
	}
	for line, why := range map[string]string{
		"// midi notes play nothing": "no chain called nothing",
		"// midi notes play ~cut":    "",
		"// midi note 40 level lead": "moved by a cc",
		"// midi cc 30 level drums":  "no chain called drums",
		"// midi cc 30 filter ~cut":  "~cut",
	} {
		ms := Mistakes(code + line + "\n")
		if why == "" {
			continue // someone's own words, or a reference: nothing is asked of it here
		}
		if len(ms) != 1 || !strings.Contains(ms[0].Text, why) {
			t.Errorf("%s: %+v", line, ms)
		}
	}
	// a pad or fader is given something to do in a line of its own
	r, err := s.SetMidi(false, 37, "toggles bass")
	if got := apply(t, r, err); !strings.Contains(got, "// midi cc 22 sets ~cut 1 0 200 4000\n// midi note 37 toggles bass\nlead:") {
		t.Errorf("a new pad:\n%s", got)
	}
	r, err = s.SetMidi(true, 20, "filter lead")
	if got := apply(t, r, err); !strings.Contains(got, "// midi cc 20 filter lead\n") || strings.Contains(got, "level lead") {
		t.Errorf("a fader changed:\n%s", got)
	}
	r, err = s.SetMidi(true, 20, "")
	if got := apply(t, r, err); strings.Contains(got, "cc 20") {
		t.Errorf("a fader taken out:\n%s", got)
	}
	r, err = Parse("a: sin 440\n").SetMidi(true, 20, "level a")
	if got := apply(t, r, err); strings.TrimRight(got, "\n") != "a: sin 440\n\n// midi cc 20 level a" {
		t.Errorf("the first: %q", got)
	}
	for _, bad := range []string{"level nothing", "dances", "section outro", "sets ~cut x y"} {
		if _, err := s.SetMidi(true, 23, bad); err == nil {
			t.Errorf("a fader was given %q to do", bad)
		}
	}
	r, err = s.SetMidiPlay("bass", true)
	if got := apply(t, r, err); !strings.Contains(got, "// midi notes play bass\nbass: seq") {
		t.Errorf("bass plays:\n%s", got)
	}
	r, err = s.SetMidiPlay("lead", false)
	if got := apply(t, r, err); strings.Contains(got, "notes play") {
		t.Errorf("lead plays no more:\n%s", got)
	}
	if _, err := s.SetMidiPlay("~cut", true); err == nil {
		t.Error("a chain that is not heard plays the notes")
	}
}
