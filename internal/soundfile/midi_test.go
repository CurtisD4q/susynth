package soundfile

import (
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/glicol"
)

// A sound file's midi lines are the song's wiring: the set's own line for
// a control wins, a knob moves one thing, a tag is only read, and what
// Glicol says of a line is placed at the sound file's own line.
func TestMidiLinesOfASoundFile(t *testing.T) {
	sf, err := Parse(strings.NewReader(`# wiring
midi cc 20 level drums        # fader 1, MIDI device
midi cc 21 level bass         # knob 1, Launchkey Mini
midi cc 22 master
midi cc 22 filter drums
midi cc 23 channel 2 plugin "Surge XT" "A Filter 1 Cutoff"
midi note 36 next section     # pad 1, MIDI device
midi notes play bass
`))
	if err != nil || len(sf.Problems) > 0 {
		t.Fatal(err, sf.Problems)
	}
	set := "// midi cc 21 filter bass\n// midi notes play lead\nlead: seq 60 >> sawsynth 0.01 0.1\nbass: seq 40 >> sawsynth 0.01 0.1\ndrums: seq 60 >> bd 0.1\n"
	got := sf.Merge(set, "//")
	for _, want := range []string{"// midi cc 20 level drums\n", "// midi cc 22 master\n", `// midi cc 23 channel 2 plugin "Surge XT" "A Filter 1 Cutoff"` + "\n", "// midi note 36 next section\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q should be given to Glicol:\n%s", want, got)
		}
	}
	for _, not := range []string{"level bass", "cc 22 filter", "play bass", "#", "Launchkey"} {
		if strings.Contains(got, not) {
			t.Errorf("%q should not be given to Glicol:\n%s", not, got)
		}
	}
	// what Glicol's reader makes of it: each control once, the keys the set's
	parsed := glicol.Parse(got)
	seen := map[int]string{}
	for _, m := range parsed.MidiMaps {
		if m.Bad != "" {
			t.Errorf("line %d: %s", m.Line, m.Bad)
		}
		if m.CC {
			if was, twice := seen[m.Number]; twice {
				t.Errorf("cc %d does two things: %s and %s", m.Number, was, m.Text())
			}
			seen[m.Number] = m.Text()
		}
	}
	if seen[21] != "filter bass" || seen[22] != "master" || seen[23] != `plugin "Surge XT" "A Filter 1 Cutoff"` {
		t.Errorf("what the controls do: %v", seen)
	}
	if len(parsed.MidiPlays) != 1 || parsed.MidiPlays[0].Chain != "lead" {
		t.Errorf("the keys play %+v, want the set's lead", parsed.MidiPlays)
	}
	// what is hidden, and why, at the sound file's lines
	hidden := sf.Hidden(set, "//")
	if len(hidden) != 3 || hidden[0].Line != 3 || !strings.Contains(hidden[0].Text, "the set says cc 21 itself (line 1)") ||
		hidden[1].Line != 5 || !strings.Contains(hidden[1].Text, "line 4 has cc 22 already") ||
		hidden[2].Line != 8 || !strings.Contains(hidden[2].Text, "which chain the keys play itself (line 2)") {
		t.Errorf("hidden: %v", hidden)
	}
	// where a merged line came from
	lines := strings.Split(got, "\n")
	for i, l := range lines {
		w := sf.Where(set, "//", i+1)
		switch {
		case i < 5 && w != 0:
			t.Errorf("line %d is the set's, not the sound file's line %d", i+1, w)
		case strings.Contains(l, "cc 20") && w != 2, strings.Contains(l, "cc 22") && w != 4, strings.Contains(l, "note 36") && w != 7:
			t.Errorf("%q is said to be the sound file's line %d", l, w)
		}
	}
	// tags, by control
	if sf.Tag(true, 20, 1) != "fader 1, MIDI device" || sf.Tag(false, 36, 10) != "pad 1, MIDI device" || sf.Tag(true, 22, 0) != "" || sf.Tag(true, 99, 0) != "" {
		t.Errorf("tags: %q %q %q", sf.Tag(true, 20, 1), sf.Tag(false, 36, 10), sf.Tag(true, 22, 0))
	}
	// one channel's line does not hide another's
	two, _ := Parse(strings.NewReader("midi cc 1 channel 2 level bass\nmidi cc 1 channel 3 level drums\nmidi cc 1 level lead\n"))
	if h := two.Hidden("", "//"); len(h) != 1 || h[0].Line != 3 {
		t.Errorf("channels 2 and 3 are two knobs, and a line for any channel meets both: %v", h)
	}
	// a set with no midi lines hides nothing; no sound file is no trouble
	if h := sf.Hidden("lead: seq 60", "//"); len(h) != 1 || h[0].Line != 5 {
		t.Errorf("with a bare set only the second cc 22 is hidden: %v", h)
	}
	var none *File
	if none.Hidden(set, "//") != nil || none.Where(set, "//", 9) != 0 || none.Tag(true, 1, 0) != "" {
		t.Error("a set with no sound file")
	}
}

// The song's wiring is written into a sound file's text: a control does
// one thing, the keys play one chain, and takes are logged with one in use.
func TestWritingMidiLinesAndTakes(t *testing.T) {
	text := "# my song\nmix lead level 0.7\nmidi cc 21 level bass  # knob 1, Launchkey Mini\n"
	text = PutMidi(text, true, 20, 0, "level drums", "fader 1, MIDI device")
	text = PutMidi(text, true, 21, 1, "filter bass", "fader 2, MIDI device") // over the line for any channel
	text = PutMidi(text, false, 36, 0, "next section", "")
	text = PutMidiPlay(text, "lead")
	text = PutMidiPlay(text, "bass")
	want := "# my song\nmix lead level 0.7\nmidi cc 21 channel 1 filter bass  # fader 2, MIDI device\nmidi cc 20 level drums  # fader 1, MIDI device\nmidi note 36 next section\nmidi notes play bass\n"
	if text != want {
		t.Fatalf("got:\n%s\nwant:\n%s", text, want)
	}
	text = PutMidi(text, true, 20, 0, "", "")
	text = DropMidiDoing(text, "filter bass")
	text = PutMidiPlay(text, "")
	if want := "# my song\nmix lead level 0.7\nmidi note 36 next section\n"; text != want {
		t.Fatalf("after taking lines out:\n%s", text)
	}
	// takes
	text = PutTake(text, Take{Chain: "lead", N: 1, Notes: 8, Bars: 2, Device: "MIDI device", When: "2026-12-20 14:02", InUse: true})
	text = PutTake(text, Take{Chain: "lead", N: 2, Notes: 1, Bars: 1, Device: "a script (OSC)", When: "2026-12-20 14:05", InUse: true})
	text = PutTake(text, Take{Chain: "bass", N: 1, Notes: 3, Bars: 4, Device: "", When: "2026-12-20 14:06", InUse: true})
	if !strings.Contains(text, "take lead 1 · 8 notes over 2 bars · MIDI device · 2026-12-20 14:02\n") ||
		!strings.Contains(text, "take lead 2 · 1 note over 1 bar · a script (OSC) · 2026-12-20 14:05 · in use\n") ||
		!strings.Contains(text, "take bass 1 · 3 notes over 4 bars · by hand · 2026-12-20 14:06 · in use\n") {
		t.Fatalf("the log:\n%s", text)
	}
	text = UseTake(text, "lead", 1)
	sf, err := Parse(strings.NewReader(text + "take lead soon\ntake plays Dexed\n"))
	if err != nil || len(sf.Takes) != 3 || !sf.Takes[0].InUse || sf.Takes[1].InUse || !sf.Takes[2].InUse || sf.Takes[1].Device != "a script (OSC)" || sf.Takes[1].Notes != 1 {
		t.Errorf("takes read back: %+v %v", sf.Takes, err)
	}
	if len(sf.Problems) != 1 || !strings.Contains(sf.Problems[0].Text, "a take line is") {
		t.Errorf("a take line that is not one should be told of, and a chain called take left be: %v", sf.Problems)
	}
	if got := sf.Merge("x: sin 1", "//"); strings.Contains(got, "take lead") || !strings.Contains(got, "// take plays Dexed") {
		t.Errorf("the log is not Glicol's to read, and a chain called take is:\n%s", got)
	}
	if got := UseTake(text, "lead", 0); strings.Contains(got, "14:02 · in use") || !strings.Contains(got, "14:06 · in use") {
		t.Errorf("the notes before the takes are no logged take:\n%s", got)
	}
}

// The log keeps only the takes the set has.
func TestKeepTakes(t *testing.T) {
	text := "# mine\nmidi notes play lead\n" +
		"take lead 1 · 3 notes over 1 bar · MIDI device · 2026-12-20 14:02\n" +
		"take lead 2 · 1 note over 1 bar · MIDI device · 2026-12-20 14:05 · in use\n" +
		"take bass 1 · 2 notes over 2 bars · a script (OSC) · 2026-12-20 14:06 · in use\n"
	out, n := KeepTakes(text, func(chain string, k int) bool { return chain == "lead" && k == 1 })
	if n != 2 || out != "# mine\nmidi notes play lead\ntake lead 1 · 3 notes over 1 bar · MIDI device · 2026-12-20 14:02\n" {
		t.Errorf("%d dropped:\n%s", n, out)
	}
	if out, n := KeepTakes(text, func(string, int) bool { return true }); n != 0 || out != text {
		t.Errorf("all kept: %d\n%s", n, out)
	}
}
