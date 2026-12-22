package live

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
)

// A song's chords, patterns and arpeggio play from each section's bar, on
// the sample, whatever the length of the sections before.
func TestScoreInSections(t *testing.T) {
	const set = `// bpm 240
// section a 1 bars: all
// section b 3 bars: all
// section c 2 bars: all
// chords C F
// b chords Gm7
// pad follows chords
// pad vel 127 64
// bass follows roots
// c key +2
// c tempo 120
// pattern hook: 60 _ 67 _
// lead in b: hook, up 12
pad: seq 60 60 >> sawsynth 0.01 0.1
bass: seq 36 >> sawsynth 0.01 0.1
lead: seq 72 >> sawsynth 0.01 0.1`
	played, _, notes, err := Collect(engine.New(), testCache, set, 7.9)
	if err != nil {
		t.Fatal(notes, err)
	}
	at := map[string][]string{}
	for _, p := range played {
		at[p.Chain] = append(at[p.Chain], fmt.Sprintf("%g:%d", float64(p.At)/engine.SampleRate, int(math.Round(p.Note))))
		if p.Chain == "pad" {
			bar := 1.0
			if p.At >= 4*engine.SampleRate {
				bar = 2
			}
			want := 1.0
			if x := math.Mod(float64(p.At)/engine.SampleRate, bar); x > bar/4 {
				want = 64.0 / 127
			}
			if p.Level != want {
				t.Errorf("pad at %d plays at %g, want %g", p.At, p.Level, want)
			}
		}
	}
	want := map[string][]string{
		"bass": {"0:36", "1:31", "2:31", "3:31", "4:38", "6:43"},
		"lead": {"0:72", "1:72", "1.5:79", "2:72", "2.5:79", "3:72", "3.5:79", "4:74", "6:74"},
	}
	for name, w := range want {
		if !slices.Equal(at[name], w) {
			t.Errorf("%s: %v, want %v", name, at[name], w)
		}
	}
	// two chords a bar: three notes in a and c, four in b
	if n := len(at["pad"]); n != 2*3+6*4+4*3 {
		t.Errorf("pad: %d notes: %v", n, at["pad"])
	}
}

// What a set says of a chain's notes (vel) holds in a section in another
// key, on a chain no line of the score shapes.
func TestLevelsInAnotherKey(t *testing.T) {
	played, _, _, err := Collect(engine.New(), testCache, "// bpm 240\n// section a 1 bars: all\n// section b 1 bars: all\n// b key +2\n// pad vel 127 64\npad: seq 99 60 >> sawsynth 0.01 0.1", 1.9)
	if err != nil || len(played) != 4 {
		t.Fatal(played, err)
	}
	for i, p := range played {
		if want := []float64{1, 64.0 / 127}[i%2]; p.Level != want {
			t.Errorf("note %d (%g) plays at %g, want %g", i, p.Note, p.Level, want)
		}
	}
}

// In 3/4 every bar has three beats: sections, chords, seqs, the drummer and
// what is held, at any tempo.
func TestThreeFour(t *testing.T) {
	const set = `// bpm 240
// time 3/4
// section a 2 bars: all
// section b 1 bars: all
// b tempo 120
// chords Am F
// bass follows roots
// drummer rock, busy 0
// bass len 1
bass: seq 36 _ 36 >> sawsynth 0.01 0.1
snare: seq 60 >> sn 0.1`
	eng := engine.New()
	played, _, _, err := Collect(eng, testCache, set, 2.9)
	if err != nil {
		t.Fatal(err)
	}
	at := map[string][]string{}
	for _, p := range played {
		at[p.Chain] = append(at[p.Chain], fmt.Sprintf("%g:%d", math.Round(float64(p.At)/engine.SampleRate*1000)/1000, int(math.Round(p.Note))))
		if want := 0.25; p.Chain == "bass" && p.At < 72000 && math.Abs(p.Length-want) > 1e-9 {
			t.Errorf("a beat is held %g s, want %g", p.Length, want)
		}
	}
	for name, want := range map[string][]string{
		"bass":  {"0:33", "0.5:33", "0.75:41", "1.25:41", "1.5:33", "2.5:33"},
		"snare": {"0.25:60", "0.5:60", "1:60", "1.25:60", "2:60", "2.5:60"},
	} {
		if !slices.Equal(at[name], want) {
			t.Errorf("%s: %v, want %v", name, at[name], want)
		}
	}
	if v := eng.Snapshot(); v.Beats != 3 {
		t.Errorf("a bar is counted in %d", v.Beats)
	}
}
