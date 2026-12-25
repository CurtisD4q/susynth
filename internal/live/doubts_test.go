package live

import (
	"strings"
	"testing"
)

// A comment line that is all but one that does something is told of, at
// its line; one that is only words, and one that is right, are left alone.
func TestDoubts(t *testing.T) {
	const parts = "\nkeys: seq 60 >> sawsynth 0.01 0.1\nkick: seq 60 >> bd 0.1\n"
	for line, want := range map[string]string{
		"// keys pan 2x":                 "a chain is panned by an effect, // keys through pan pan 0.5",
		"// keys pan -0.5":               "is not read",
		"// key C majr":                  "names no scale (did you mean major?)",
		"// key F# minr":                 "did you mean minor?",
		"// time 4/x":                    "a time signature is two numbers, as in // time 3/4",
		"// time 4/":                     "is not read",
		"// keys through reverb rom 0.8": "keys: reverb has no option rom (did you mean room?), so it does nothing",
		"// keys through reverb room 0.8 wetness 1 off": "has no option wetness (it takes amp, damp, mix, room)",
		"// bus hall reverb rom 0.8":                    "bus hall: reverb has no option rom",
		"// keys through eq mid_frq 900 mid -0.2":       "did you mean mid_freq?",

		"// keys through reverb room 0.8 mix 0.5 amp 1.2":      "",
		"// keys through compressor sidechain kick":            "",
		"// keys through eq mid -0.2 mid_freq 1000":            "",
		"// keys through pan pan 0.5":                          "",
		"// keys pan":                                          "",
		"// keys pan slowly from left to right":                "",
		"// lead pan 0.5":                                      "",
		"// key C major":                                       "",
		"// key C harmonic minor":                              "",
		"// key change in the bridge":                          "",
		"// key A section of the song":                         "",
		"// time 3/4":                                          "",
		"// time of my life":                                   "",
		"// time and/or money":                                 "",
		"// section a 4 bar: keys":                             "", // read as 4 bars
		"// section a 1 bar: keys":                             "",
		"// the reverb rom 0.8 is a joke about a cartridge":    "",
		"// this set is in 4/x time, whatever that may mean":   "",
		"// a list of keys: pan 2x, key C majr and so on":      "",
		"// chords C F G\n// keys follows chords\n// time 3/4": "",
	} {
		got := Doubts(main.Reader(), line+parts)
		switch {
		case want == "" && len(got) != 0:
			t.Errorf("%s: said of it: %q", line, got[0].Text)
		case want != "" && (len(got) != 1 || got[0].Line != 1 || !got[0].Warning || !strings.Contains(got[0].Text, want)):
			t.Errorf("%s: %+v, want %q", line, got, want)
		}
	}
}

// The sets that come with susynth and the language's own are written as
// they are meant.
func TestTheSetsThatComeAreNotDoubted(t *testing.T) {
	for _, e := range Starters(main.Reader()) {
		if got := Doubts(main.Reader(), e.Example); len(got) != 0 {
			t.Errorf("%s: %+v", e.Name, got)
		}
	}
}
